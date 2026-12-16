// Package media records, indexes and analyses camera streams: ffmpeg segment recorders, detection
// events, the go2rtc stream list, the live-stream warmer and the AI detector.
//
// NVR-style continuous recording (port of server/recorder.js):
//   - One ffmpeg per camera channel copies the stream (no re-encoding) into 5-minute MP4 files:
//     <RecDir>/<camera>/<YYYYMMDD-HHMMSS>.mp4 (UTC start time).
//   - ffmpeg reads from go2rtc's local RTSP re-stream, so no camera password is in a process list.
//   - Crashed or stalled recorders restart; old footage is deleted after the retention period and
//     the oldest footage is overwritten when the disk is nearly full.
package media

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Configuration (environment, like the Node version). Tests may overwrite these variables.
var (
	// RecDir is GIV_REC_DIR, or ./recordings.
	RecDir = envOr("GIV_REC_DIR", func() string { d, _ := filepath.Abs("recordings"); return d }())
	// FFMPEG is GIV_FFMPEG, or "ffmpeg" (looked up in PATH).
	FFMPEG = envOr("GIV_FFMPEG", "ffmpeg")
	// RTSPBase is GIV_RTSP_URL (go2rtc's RTSP re-stream), without trailing slashes.
	RTSPBase = strings.TrimRight(envOr("GIV_RTSP_URL", "rtsp://127.0.0.1:18554"), "/")
	// AllowRootDisk is GIV_REC_ALLOW_ROOT_DISK=1: allow recording on the operating system's disk.
	AllowRootDisk = os.Getenv("GIV_REC_ALLOW_ROOT_DISK") == "1"
)

const (
	// SegmentSec is the length of one recorded file.
	SegmentSec = 300
	// DefaultReserveBytes is the minimum free space kept by CleanupRecordings (10 GiB).
	DefaultReserveBytes int64 = 10 << 30
)

var (
	fileRE = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})-(\d{2})(\d{2})(\d{2})\.mp4$`)
	// CamRE matches valid camera channel ids (guards every file path built from a camera id).
	CamRE = regexp.MustCompile(`^cam_[a-f0-9]{8}_\d{1,2}$`)
)

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// ---------------------------------------------------------------- shared process helpers

var (
	rootMu  sync.Mutex
	rootCtx = context.Background()
)

// SetContext sets the parent context of every ffmpeg / helper child started afterwards. When it
// ends, the children are killed. Call it once at start-up (default: context.Background()).
func SetContext(ctx context.Context) {
	rootMu.Lock()
	rootCtx = ctx
	rootMu.Unlock()
}

func parentCtx() context.Context {
	rootMu.Lock()
	defer rootMu.Unlock()
	return rootCtx
}

// ffmpegCmd builds an ffmpeg command bound to ctx. On cancel it sends SIGTERM first when graceful
// (Linux/macOS; Windows has no SIGTERM and is killed), then kills after a grace period.
func ffmpegCmd(ctx context.Context, graceful bool, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, FFMPEG, args...)
	cmd.Env = append(os.Environ(), "TZ=UTC")
	if graceful && runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 4 * time.Second
	} else {
		cmd.Cancel = func() error { return cmd.Process.Kill() }
		cmd.WaitDelay = 2 * time.Second
	}
	return cmd
}

var (
	ffmpegMu  sync.Mutex
	ffmpegOK  *bool
	ffmpegFor string
)

// FFmpegAvailable runs `ffmpeg -version` once (cached) and reports whether it works.
func FFmpegAvailable() bool {
	ffmpegMu.Lock()
	defer ffmpegMu.Unlock()
	if ffmpegOK == nil || ffmpegFor != FFMPEG {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ok := exec.CommandContext(ctx, FFMPEG, "-version").Run() == nil
		ffmpegOK, ffmpegFor = &ok, FFMPEG
	}
	return *ffmpegOK
}

func resetFFmpegCache() {
	ffmpegMu.Lock()
	ffmpegOK = nil
	ffmpegMu.Unlock()
}

// ---------------------------------------------------------------- environment checks

// DiskCheck is the answer of diskCheck: may we record here?
type DiskCheck struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

// onSystemDisk: is dir on the disk the operating system lives on?
func onSystemDisk(dir string) bool {
	if runtime.GOOS == "windows" {
		abs, _ := filepath.Abs(dir)
		sys := envOr("SystemDrive", "C:")
		return strings.EqualFold(filepath.VolumeName(abs), filepath.VolumeName(sys+`\`))
	}
	same, _ := onSameDeviceAsRoot(dir)
	return same
}

func diskCheck() DiskCheck {
	if err := os.MkdirAll(RecDir, 0o755); err != nil || !writable(RecDir) {
		return DiskCheck{Reason: fmt.Sprintf("เขียนโฟลเดอร์บันทึก %s ไม่ได้", RecDir)}
	}
	if !AllowRootDisk && onSystemDisk(RecDir) {
		return DiskCheck{Reason: "ยังไม่ได้ต่อฮาร์ดดิสก์สำหรับบันทึก (โฟลเดอร์บันทึกอยู่บนดิสก์ระบบ) — ระบบจะไม่บันทึกเพื่อป้องกันดิสก์ระบบเต็ม"}
	}
	return DiskCheck{OK: true}
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".giv-w-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// DiskSpaceInfo is the size of the recording disk in bytes.
type DiskSpaceInfo struct {
	Total int64 `json:"total"`
	Free  int64 `json:"free"`
}

// diskSpaceFn is replaceable in tests.
var diskSpaceFn = func() DiskSpaceInfo {
	t, f, err := statDisk(RecDir)
	if err != nil {
		return DiskSpaceInfo{}
	}
	return DiskSpaceInfo{Total: int64(t), Free: int64(f)}
}

// DiskSpace returns total and free bytes of the recording disk ({0,0} if unknown).
func DiskSpace() DiskSpaceInfo { return diskSpaceFn() }

// ---------------------------------------------------------------- files

func camDir(camID string) string { return filepath.Join(RecDir, camID) }

func parseStart(name string) (int64, bool) {
	m := fileRE.FindStringSubmatch(name)
	if m == nil {
		return 0, false
	}
	n := make([]int, 6)
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	return time.Date(n[0], time.Month(n[1]), n[2], n[3], n[4], n[5], 0, time.UTC).UnixMilli(), true
}

func listFiles(camID string) []string {
	ents, err := os.ReadDir(camDir(camID))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if fileRE.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// Segment is one recorded file overlapping a time range (JSON fields as in Node).
type Segment struct {
	Name  string `json:"name"`
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Size  int64  `json:"size"`
}

// Segments lists the files overlapping [fromMs, toMs) (UTC milliseconds), oldest first.
func Segments(camID string, fromMs, toMs int64) []Segment {
	out := []Segment{}
	if !CamRE.MatchString(camID) {
		return out
	}
	for _, name := range listFiles(camID) {
		start, _ := parseStart(name)
		if start >= toMs || start < fromMs-(SegmentSec+120)*1000 {
			continue
		}
		st, err := os.Stat(filepath.Join(camDir(camID), name))
		if err != nil {
			continue
		}
		end := st.ModTime().UnixMilli()
		if lim := start + (SegmentSec+60)*1000; end > lim {
			end = lim
		}
		if end <= fromMs || st.Size() < 1024 {
			continue
		}
		if end < start+1000 {
			end = start + 1000
		}
		out = append(out, Segment{Name: name, Start: start, End: end, Size: st.Size()})
	}
	return out
}

// FilePath returns the path of a recording file, or "" when camID or name are not valid
// (this is the path-traversal guard).
func FilePath(camID, name string) string {
	if !CamRE.MatchString(camID) || !fileRE.MatchString(name) {
		return ""
	}
	return filepath.Join(camDir(camID), name)
}

// ---------------------------------------------------------------- recorders

// RecWant describes one camera to record: go2rtc stream name and codec ("H265" adds the hvc1 tag).
type RecWant struct {
	Src   string
	Codec string
}

type recJob struct {
	src, codec string
	state      string
	errText    string
	since      int64
	restarts   int
	startedAt  time.Time
	timer      *time.Timer
	stopped    bool
	cancel     context.CancelFunc
	proc       *os.Process
	done       chan struct{} // closed when the current ffmpeg has exited
}

var (
	recMu sync.Mutex
	jobs  = map[string]*recJob{}
)

func nowMs() int64 { return time.Now().UnixMilli() }

func (j *recJob) setState(state, errText string) {
	if j.state != state {
		j.since = nowMs()
	}
	j.state, j.errText = state, errText
}

// lastLineWriter keeps the last line of the child's stderr (at most 200 characters).
type lastLineWriter struct {
	mu   sync.Mutex
	last string
}

func (w *lastLineWriter) Write(p []byte) (int, error) {
	s := strings.TrimSpace(string(p))
	if s != "" {
		if i := strings.LastIndex(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		if r := []rune(s); len(r) > 200 {
			s = string(r[:200])
		}
		w.mu.Lock()
		w.last = s
		w.mu.Unlock()
	}
	return len(p), nil
}

func (w *lastLineWriter) get() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

func recorderArgs(job *recJob, camID string) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-rtsp_transport", "tcp", "-timeout", "15000000",
		"-i", RTSPBase + "/" + job.src,
		"-map", "0:v:0", "-c", "copy",
	}
	if job.codec == "H265" {
		args = append(args, "-tag:v", "hvc1")
	}
	return append(args, "-an",
		"-f", "segment", "-segment_time", strconv.Itoa(SegmentSec), "-segment_atclocktime", "1",
		"-reset_timestamps", "1", "-strftime", "1", "-segment_format", "mp4",
		"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof",
		filepath.Join(camDir(camID), "%Y%m%d-%H%M%S.mp4"))
}

// startJob must be called without recMu held.
func startJob(camID string, job *recJob) {
	recMu.Lock()
	if job.stopped {
		recMu.Unlock()
		return
	}
	recMu.Unlock()

	fail := func(state, msg string) {
		recMu.Lock()
		job.setState(state, msg)
		scheduleRestartLocked(camID, job, 60*time.Second)
		recMu.Unlock()
	}
	if dc := diskCheck(); !dc.OK {
		fail("waiting", dc.Reason)
		return
	}
	if !FFmpegAvailable() {
		fail("waiting", "ยังไม่ได้ติดตั้ง FFmpeg (sudo apt install ffmpeg)")
		return
	}
	if err := os.MkdirAll(camDir(camID), 0o755); err != nil {
		fail("error", err.Error())
		return
	}

	ctx, cancel := context.WithCancel(parentCtx())
	cmd := ffmpegCmd(ctx, true, recorderArgs(job, camID)...)
	cmd.Stdin = nil
	stderr := &lastLineWriter{}
	cmd.Stderr = stderr

	recMu.Lock()
	if job.stopped { // stopped while we were checking the environment
		recMu.Unlock()
		cancel()
		return
	}
	if err := cmd.Start(); err != nil {
		cancel()
		job.setState("error", err.Error())
		scheduleRestartLocked(camID, job, 60*time.Second)
		recMu.Unlock()
		return
	}
	done := make(chan struct{})
	job.cancel, job.proc, job.done = cancel, cmd.Process, done
	job.startedAt = time.Now()
	job.setState("recording", "")
	recMu.Unlock()

	go func() {
		err := cmd.Wait()
		cancel()
		close(done)
		recMu.Lock()
		defer recMu.Unlock()
		if job.done == done {
			job.proc, job.cancel = nil, nil
		}
		if job.stopped {
			return
		}
		job.restarts++
		msg := stderr.get()
		if msg == "" {
			code := -1
			if cmd.ProcessState != nil {
				code = cmd.ProcessState.ExitCode()
			}
			_ = err
			msg = fmt.Sprintf("FFmpeg หยุดทำงาน (code %d)", code)
		}
		job.setState("error", msg)
		// 5 s, 10 s, 20 s ... up to 60 s between retries
		d := 5000 * (1 << uint(min(job.restarts-1, 4)))
		if d > 60000 {
			d = 60000
		}
		scheduleRestartLocked(camID, job, time.Duration(d)*time.Millisecond)
	}()
}

func scheduleRestartLocked(camID string, job *recJob, d time.Duration) {
	if job.timer != nil {
		job.timer.Stop()
	}
	if job.stopped {
		return
	}
	job.timer = time.AfterFunc(d, func() {
		recMu.Lock()
		cur := jobs[camID] == job
		recMu.Unlock()
		if cur {
			startJob(camID, job)
		}
	})
}

// stopJobLocked stops the job and returns the channel closed when its ffmpeg has exited (or nil).
func stopJobLocked(camID string) <-chan struct{} {
	job := jobs[camID]
	if job == nil {
		return nil
	}
	job.stopped = true
	if job.timer != nil {
		job.timer.Stop()
	}
	var done <-chan struct{}
	if job.cancel != nil {
		job.cancel() // SIGTERM (Windows: kill), then kill after the grace period
		done = job.done
	}
	delete(jobs, camID)
	return done
}

// SyncRecorders starts and stops recorders so that exactly the cameras in wanted are recorded
// (camera id -> stream and codec). Changed streams are restarted.
func SyncRecorders(wanted map[string]RecWant) {
	recMu.Lock()
	for camID, j := range jobs {
		w, ok := wanted[camID]
		if !ok || w.Src != j.src || w.Codec != j.codec {
			stopJobLocked(camID)
		}
	}
	var start []*recJob
	var ids []string
	for camID, w := range wanted {
		if _, ok := jobs[camID]; ok {
			continue
		}
		job := &recJob{src: w.Src, codec: w.Codec, state: "starting", since: nowMs()}
		jobs[camID] = job
		start = append(start, job)
		ids = append(ids, camID)
	}
	recMu.Unlock()
	for i, job := range start {
		startJob(ids[i], job)
	}
}

// Watchdog restarts a recorder that is "running" but has not written for 2 minutes. Call it every 30 s.
func Watchdog() {
	recMu.Lock()
	type item struct {
		id  string
		job *recJob
	}
	var list []item
	for id, job := range jobs {
		if job.proc != nil && time.Since(job.startedAt) >= 120*time.Second {
			list = append(list, item{id, job})
		}
	}
	recMu.Unlock()
	for _, it := range list {
		var newest int64
		if files := listFiles(it.id); len(files) > 0 {
			if st, err := os.Stat(filepath.Join(camDir(it.id), files[len(files)-1])); err == nil {
				newest = st.ModTime().UnixMilli()
			}
		}
		recMu.Lock()
		if nowMs()-newest > 120000 {
			if it.job.proc != nil {
				_ = it.job.proc.Kill()
			}
		} else if it.job.state == "recording" {
			it.job.restarts = 0
		}
		recMu.Unlock()
	}
}

// ---------------------------------------------------------------- retention / overwrite

func allCamDirs() []string {
	ents, err := os.ReadDir(RecDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if CamRE.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// CleanupRecordings deletes footage older than retentionDays and, when the disk is nearly full
// (free < max(reserveBytesMin, 5 % of the disk)), the oldest footage of all cameras (always keeping
// the two newest files). It returns the number of files removed. Pass DefaultReserveBytes if unsure.
func CleanupRecordings(retentionDays float64, reserveBytesMin int64) int {
	cutoff := nowMs() - int64(retentionDays*86400000)
	removed := 0
	for _, cam := range allCamDirs() {
		for _, name := range listFiles(cam) {
			if s, _ := parseStart(name); s >= cutoff {
				break // sorted: the rest are newer
			}
			if os.Remove(filepath.Join(camDir(cam), name)) == nil {
				removed++
			}
		}
	}
	space := diskSpaceFn()
	reserve := math.Max(float64(reserveBytesMin), float64(space.Total)*0.05)
	if space.Total > 0 && float64(space.Free) < reserve {
		type f struct {
			cam, name string
			start     int64
		}
		var all []f
		for _, cam := range allCamDirs() {
			for _, name := range listFiles(cam) {
				s, _ := parseStart(name)
				all = append(all, f{cam, name, s})
			}
		}
		sort.SliceStable(all, func(a, b int) bool { return all[a].start < all[b].start })
		need := reserve - float64(space.Free)
		n := len(all) - 2
		if n < 0 {
			n = 0
		}
		for _, x := range all[:n] {
			if need <= 0 {
				break
			}
			p := filepath.Join(camDir(x.cam), x.name)
			st, err := os.Stat(p)
			if err != nil {
				continue
			}
			if os.Remove(p) == nil {
				need -= float64(st.Size())
				removed++
			}
		}
	}
	return removed
}

// ---------------------------------------------------------------- status

// CamUsage is the footage of one camera on disk. Oldest/Newest are file start times (null if none).
type CamUsage struct {
	Bytes  int64  `json:"bytes"`
	Files  int    `json:"files"`
	Oldest *int64 `json:"oldest"`
	Newest *int64 `json:"newest"`
}

// RecorderInfo is the state of one running recorder.
type RecorderInfo struct {
	State string `json:"state"`
	Error string `json:"error"`
	Since int64  `json:"since"`
}

// RecStatus is the answer of RecorderStatus (same JSON as recorder.status() in Node).
type RecStatus struct {
	Dir            string                  `json:"dir"`
	FFmpeg         bool                    `json:"ffmpeg"`
	Disk           DiskCheck               `json:"disk"`
	Total          int64                   `json:"total"`
	Free           int64                   `json:"free"`
	RecordingBytes int64                   `json:"recordingBytes"`
	SegmentSeconds int                     `json:"segmentSeconds"`
	Recorders      map[string]RecorderInfo `json:"recorders"`
	Usage          map[string]CamUsage     `json:"usage"`
}

var (
	usageMu    sync.Mutex
	usageAt    time.Time
	usageCache map[string]CamUsage
)

func usage() map[string]CamUsage {
	usageMu.Lock()
	defer usageMu.Unlock()
	if usageCache != nil && time.Since(usageAt) < 60*time.Second {
		return usageCache
	}
	data := map[string]CamUsage{}
	for _, cam := range allCamDirs() {
		files := listFiles(cam)
		var bytes int64
		for _, n := range files {
			if st, err := os.Stat(filepath.Join(camDir(cam), n)); err == nil {
				bytes += st.Size()
			}
		}
		u := CamUsage{Bytes: bytes, Files: len(files)}
		if len(files) > 0 {
			o, _ := parseStart(files[0])
			n, _ := parseStart(files[len(files)-1])
			u.Oldest, u.Newest = &o, &n
		}
		data[cam] = u
	}
	usageCache, usageAt = data, time.Now()
	return data
}

// RecorderStatus describes the recording disk, the recorders and the footage per camera.
func RecorderStatus() RecStatus {
	disk := diskCheck()
	space := diskSpaceFn()
	use := usage()
	var rec int64
	for _, u := range use {
		rec += u.Bytes
	}
	cams := map[string]RecorderInfo{}
	recMu.Lock()
	for id, j := range jobs {
		cams[id] = RecorderInfo{State: j.state, Error: j.errText, Since: j.since}
	}
	recMu.Unlock()
	return RecStatus{
		Dir: RecDir, FFmpeg: FFmpegAvailable(), Disk: disk, Total: space.Total, Free: space.Free,
		RecordingBytes: rec, SegmentSeconds: SegmentSec, Recorders: cams, Usage: use,
	}
}

// StopRecorders stops every recorder and waits (up to 6 s) for the ffmpeg processes to exit.
func StopRecorders() {
	recMu.Lock()
	var waits []<-chan struct{}
	for id := range jobs {
		if d := stopJobLocked(id); d != nil {
			waits = append(waits, d)
		}
	}
	recMu.Unlock()
	waitAll(waits, 6*time.Second)
}

func waitAll(chans []<-chan struct{}, limit time.Duration) {
	deadline := time.After(limit)
	for _, c := range chans {
		select {
		case <-c:
		case <-deadline:
			log.Printf("[media] child process did not exit in time")
			return
		}
	}
}
