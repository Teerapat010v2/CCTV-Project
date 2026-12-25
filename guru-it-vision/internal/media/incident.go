package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Incident watch (optional, off by default): looks at one picture of each camera in turn and asks a
// vision model whether it shows a fire, smoke or a crash. It is slow (seconds per picture), so it
// only looks again when the picture changed, and it wants the same answer twice before it alarms.
// The model and its runner are downloaded when the owner turns it on, see incident_install.go.

// IncidentLabels are the incidents that can be watched. The question also names "fallen" and
// "fight" because it was tested that way; those answers are ignored until they have been tested.
var IncidentLabels = []string{"fire", "smoke", "crash"}

const incidentQuestion = `You check security camera pictures for emergencies. Look for:
fire: real flames burning
smoke: thick smoke from something burning
crash: vehicles that have collided
fallen: a person lying on the ground
fight: people hitting each other
Most pictures are normal. Answer with only one word: fire, smoke, crash, fallen, fight or normal.`

const (
	incGap      = 10 * time.Second // look at one camera at most this often
	incForce    = time.Minute      // ask again after this long even if nothing moved
	incOngoing  = 15 * time.Minute // the same incident seen again within this time is not a new event
	incMaxFails = 5                // so many pictures in a row without an answer: restart the model and show the error
	incGrid     = 32
	incCellDiff = 12
)

var incConfirmWait = 3 * time.Second

// IncidentStatus is the answer of /api/ai/incident.
type IncidentStatus struct {
	Supported bool     `json:"supported"`
	FFmpeg    bool     `json:"ffmpeg"`
	Installed bool     `json:"installed"`
	On        bool     `json:"on"`
	Labels    []string `json:"labels"`
	State     string   `json:"state"` // off, downloading, starting, running, error
	Percent   int      `json:"percent"`
	Error     string   `json:"error"`
	Cameras   int      `json:"cameras"`
	Looks     int64    `json:"looks"`
	AvgMs     int64    `json:"avgMs"`
}

var inc struct {
	sync.Mutex
	on     bool
	labels map[string]bool
	cams   map[string]string // camera id -> go2rtc stream
	state  string
	err    string
	got    int64
	looks  int64
	avgMs  float64
	cancel context.CancelFunc
	done   chan struct{}
}

// IncidentSupported: the runner is pinned for 64-bit Windows only.
func IncidentSupported() bool { return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" }

// SyncIncident tells the watch which cameras to look at.
func SyncIncident(wanted map[string]string) {
	inc.Lock()
	inc.cams = wanted
	inc.Unlock()
}

// SetIncident turns the watch on or off and chooses what it alarms for.
func SetIncident(on bool, labels []string) {
	inc.Lock()
	defer inc.Unlock()
	inc.labels = map[string]bool{}
	for _, l := range labels {
		inc.labels[l] = true
	}
	if on == inc.on {
		return
	}
	inc.on = on
	if !on {
		inc.cancel()
		inc.state, inc.err = "off", ""
		return
	}
	ctx, cancel := context.WithCancel(parentCtx())
	prev, done := inc.done, make(chan struct{})
	inc.cancel, inc.done, inc.state, inc.looks, inc.avgMs = cancel, done, "starting", 0, 0
	go func() {
		defer close(done)
		if prev != nil {
			<-prev // the previous run still owns the files and the model
		}
		incidentRun(ctx)
	}()
}

// StopIncident ends the watch and waits for the model process to exit.
func StopIncident() {
	SetIncident(false, nil)
	inc.Lock()
	done := inc.done
	inc.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
}

// Incident describes the watch.
func Incident() IncidentStatus {
	installed, ff := incidentInstalled(), FFmpegAvailable()
	inc.Lock()
	defer inc.Unlock()
	st := IncidentStatus{
		Supported: IncidentSupported(), FFmpeg: ff, Installed: installed, On: inc.on, Labels: []string{},
		State: inc.state, Error: inc.err, Cameras: len(inc.cams), Looks: inc.looks, AvgMs: int64(inc.avgMs),
		Percent: int(inc.got * 100 / incidentBytes()),
	}
	if st.State == "" {
		st.State = "off"
	}
	for _, l := range IncidentLabels {
		if inc.labels[l] {
			st.Labels = append(st.Labels, l)
		}
	}
	return st
}

// incState changes the shown state, unless the run was turned off meanwhile.
func incState(ctx context.Context, state string, err error) {
	inc.Lock()
	defer inc.Unlock()
	if ctx.Err() != nil {
		return
	}
	inc.state, inc.err = state, ""
	if err != nil {
		inc.err = err.Error()
	}
}

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func incidentRun(ctx context.Context) {
	for ctx.Err() == nil {
		err := incidentOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		log.Printf("[incident] %v", err)
		incState(ctx, "error", err)
		wait := time.Minute
		if errors.Is(err, errBadDownload) {
			wait = 6 * time.Hour // do not fetch 2 GB again and again
		}
		sleepCtx(ctx, wait)
	}
}

// incidentOnce installs what is missing, runs the model and watches the cameras until something fails.
func incidentOnce(ctx context.Context) error {
	if !incidentInstalled() {
		incState(ctx, "downloading", nil)
		if err := installIncident(ctx); err != nil {
			return err
		}
	}
	incState(ctx, "starting", nil)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m, err := startModel(ctx)
	if err != nil {
		return err
	}
	defer func() { cancel(); <-m.exited }()
	go func() { <-m.exited; cancel() }()
	if err := m.waitReady(ctx); err != nil {
		return err
	}
	incState(ctx, "running", nil)
	watch := map[string]*incCam{}
	fails := 0
	for ctx.Err() == nil {
		inc.Lock()
		wanted := make(map[string]string, len(inc.cams))
		for id, src := range inc.cams {
			wanted[id] = src
		}
		inc.Unlock()
		ids := make([]string, 0, len(wanted))
		for id := range wanted {
			ids = append(ids, id)
			if watch[id] == nil {
				watch[id] = &incCam{seen: map[string]time.Time{}}
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			c, src := watch[id], wanted[id]
			if ctx.Err() != nil || time.Since(c.looked) < incGap {
				continue
			}
			label, score, jpg, err := c.look(ctx, func() ([]byte, error) { return grabPicture(ctx, src) },
				func(b []byte) (string, float64, error) {
					l, p, err := m.ask(ctx, b)
					if err != nil {
						fails++
					} else {
						fails = 0
					}
					return l, p, err
				})
			c.looked = time.Now()
			if fails >= incMaxFails && ctx.Err() == nil {
				return fmt.Errorf("AI ตอบไม่ได้หลายครั้งติดกัน ระบบจะเริ่มใหม่เอง (%w)", err)
			}
			if err != nil {
				if ctx.Err() == nil && !errors.Is(err, errNoPicture) { // an offline camera is shown elsewhere
					log.Printf("[incident] %s: %v", id, err)
				}
				continue
			}
			if label != "" {
				saveIncident(id, label, score, jpg)
			}
		}
		sleepCtx(ctx, time.Second)
	}
	return m.exitError()
}

// ---------------------------------------------------------------- one camera

type incCam struct {
	grid   []int
	asked  time.Time            // when the model last saw this camera
	looked time.Time            // when a picture was last taken
	seen   map[string]time.Time // incident -> last time it was seen
}

// ongoing: this incident is already known. Smoke belongs to a fire that was reported; flames after smoke are news.
func (c *incCam) ongoing(label string) bool {
	recent := func(l string) bool { t, ok := c.seen[l]; return ok && time.Since(t) < incOngoing }
	return recent(label) || (label == "smoke" && recent("fire"))
}

// incKind: flames and smoke come and go in the same fire, so either one confirms the other.
func incKind(label string) string {
	if label == "smoke" {
		return "fire"
	}
	return label
}

func incWanted(label string) bool {
	inc.Lock()
	defer inc.Unlock()
	return inc.labels[label]
}

// look takes a picture and returns a new incident, or "" when there is none.
func (c *incCam) look(ctx context.Context, grab func() ([]byte, error), ask func([]byte) (string, float64, error)) (string, float64, []byte, error) {
	jpg, err := grab()
	if err != nil {
		return "", 0, nil, err
	}
	grid, err := brightness(jpg)
	if err != nil {
		return "", 0, nil, err
	}
	now := time.Now()
	if !gridChanged(c.grid, grid) && now.Sub(c.asked) < incForce {
		return "", 0, nil, nil
	}
	first, _, err := ask(jpg)
	if err != nil {
		return "", 0, nil, err
	}
	c.grid, c.asked = grid, now
	if !incWanted(first) {
		return "", 0, nil, nil
	}
	if c.ongoing(first) {
		c.seen[first] = now
		return "", 0, nil, nil
	}
	sleepCtx(ctx, incConfirmWait)
	if jpg, err = grab(); err != nil {
		return "", 0, nil, err
	}
	label, score, err := ask(jpg)
	if err != nil || incKind(label) != incKind(first) {
		return "", 0, nil, err
	}
	if first == "fire" || !incWanted(label) { // flames were seen, or the second word is one the owner did not choose
		label = first
	}
	c.seen[label] = time.Now()
	return label, score, jpg, nil
}

// brightness is the average brightness of the picture on a coarse grid.
func brightness(jpg []byte) ([]int, error) {
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	sum, n := make([]int, incGrid*incGrid), make([]int, incGrid*incGrid)
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			_, g, _, _ := img.At(x, y).RGBA()
			i := (y-b.Min.Y)*incGrid/b.Dy()*incGrid + (x-b.Min.X)*incGrid/b.Dx()
			sum[i] += int(g >> 8)
			n[i]++
		}
	}
	for i := range sum {
		sum[i] /= max(n[i], 1)
	}
	return sum, nil
}

func gridChanged(a, b []int) bool {
	if len(a) != len(b) {
		return true
	}
	n := 0
	for i := range a {
		if d := a[i] - b[i]; d > incCellDiff || d < -incCellDiff {
			n++
		}
	}
	return n >= 2
}

var errNoPicture = errors.New("no picture from the camera")

func grabPicture(ctx context.Context, src string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := ffmpegCmd(ctx, false, "-hide_banner", "-loglevel", "error", "-nostdin", "-rtsp_transport", "tcp", "-timeout", "15000000",
		"-skip_frame", "nokey", "-i", RTSPBase+"/"+src, "-an", "-frames:v", "1", "-vf", "scale=512:512:force_original_aspect_ratio=decrease",
		"-c:v", "mjpeg", "-q:v", "3", "-f", "image2pipe", "pipe:1").Output()
	if err != nil || len(out) == 0 {
		return nil, errNoPicture
	}
	return out, nil
}

func saveIncident(camID, label string, score float64, jpg []byte) {
	at := nowMs()
	ev := Event{T: at, Labels: []string{label}, Counts: map[string]int{label: 1}, Score: int(math.Round(score * 100)),
		Boxes: []EventBox{}, Thumb: fmt.Sprintf("%d.jpg", at)}
	if err := AddEvent(camID, ev); err != nil {
		log.Printf("[incident] cannot save event: %v", err) // still alarm
	}
	_ = os.WriteFile(filepath.Join(EventCamDir(camID), ev.Thumb), jpg, 0o600)
	if f := OnEvent; f != nil {
		f(camID, ev)
	}
}

// ---------------------------------------------------------------- the model process

type model struct {
	url, key string
	cmd      *exec.Cmd
	stderr   *lastLineWriter
	exited   chan struct{}
}

// startModel runs llama-server on a free local port, reachable only with a random key.
func startModel(ctx context.Context) (*model, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	key := make([]byte, 24)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	m := &model{url: "http://127.0.0.1:" + strconv.Itoa(port), key: hex.EncodeToString(key), stderr: &lastLineWriter{}, exited: make(chan struct{})}
	threads := min(max(runtime.NumCPU()/2, 1), 4)
	m.cmd = exec.CommandContext(ctx, filepath.Join(incidentBin(), "llama-server.exe"),
		"-m", incidentPath(incModel), "--mmproj", incidentPath(incVision), "--host", "127.0.0.1", "--port", strconv.Itoa(port),
		"-t", strconv.Itoa(threads), "-c", "2048", "-np", "1", "-ngl", "all", "--cache-ram", "0", "--prio", "-1", "--no-ui", "--offline")
	m.cmd.Env = append(os.Environ(), "LLAMA_API_KEY="+m.key)
	m.cmd.Stderr = m.stderr
	m.cmd.WaitDelay = 2 * time.Second
	if err := m.cmd.Start(); err != nil {
		return nil, err
	}
	killWithParent(m.cmd.Process.Pid)
	go func() { _ = m.cmd.Wait(); close(m.exited) }()
	return m, nil
}

func (m *model) exitError() error {
	select {
	case <-m.exited:
	default:
		return errors.New("หยุดทำงาน")
	}
	if uint32(m.cmd.ProcessState.ExitCode()) == 0xC0000135 { // STATUS_DLL_NOT_FOUND
		return errors.New("เครื่องนี้ยังไม่มี Microsoft Visual C++ Redistributable (x64) ดาวน์โหลดได้จากเว็บไซต์ Microsoft แล้วเปิดใช้อีกครั้ง")
	}
	return fmt.Errorf("ตัววิเคราะห์ภาพหยุดทำงาน: %s", m.stderr.get())
}

func (m *model) waitReady(ctx context.Context) error {
	for end := time.Now().Add(5 * time.Minute); time.Now().Before(end); sleepCtx(ctx, time.Second) {
		if ctx.Err() != nil {
			return m.exitError()
		}
		if res, err := http.Get(m.url + "/health"); err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				return nil
			}
		}
	}
	return errors.New("ตัววิเคราะห์ภาพเปิดไม่สำเร็จภายใน 5 นาที")
}

// ask returns the model's one-word answer and how sure it is that the picture is not normal (0..1).
func (m *model) ask(ctx context.Context, jpg []byte) (string, float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute) // the very first picture is slow
	defer cancel()
	// the question goes first, so its tokens stay cached between pictures
	body, _ := json.Marshal(map[string]any{
		"temperature": 0, "max_tokens": 6, "logprobs": true, "top_logprobs": 10,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
		"messages": []any{
			map[string]any{"role": "system", "content": incidentQuestion},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "image_url",
				"image_url": map[string]any{"url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpg)}}}},
		},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", m.url+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.key)
	start := time.Now()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", 0, err
	}
	var a struct {
		Choices []struct {
			Message  struct{ Content string }
			Logprobs struct {
				Content []struct {
					TopLogprobs []struct {
						Token   string
						Logprob float64
					} `json:"top_logprobs"`
				}
			}
		}
	}
	if res.StatusCode != 200 || json.Unmarshal(b, &a) != nil || len(a.Choices) == 0 {
		return "", 0, fmt.Errorf("model answered HTTP %d", res.StatusCode)
	}
	normal := 0.0
	if lp := a.Choices[0].Logprobs.Content; len(lp) > 0 {
		for _, t := range lp[0].TopLogprobs {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(t.Token)), "norm") {
				normal += math.Exp(t.Logprob)
			}
		}
	}
	ms := float64(time.Since(start).Milliseconds())
	inc.Lock()
	inc.looks++
	switch inc.looks {
	case 1: // warming up, not typical
	case 2:
		inc.avgMs = ms
	default:
		inc.avgMs = inc.avgMs*0.9 + ms*0.1
	}
	inc.Unlock()
	return strings.ToLower(strings.TrimSpace(a.Choices[0].Message.Content)), 1 - min(normal, 1), nil
}
