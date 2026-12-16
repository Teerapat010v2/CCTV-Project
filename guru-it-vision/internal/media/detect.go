package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Object detection for every camera that has it switched on (port of server/detect.js).
//   - One light ffmpeg per camera decodes only the key frames of the SD stream (little CPU).
//   - The AI runs only when the picture changed (motion), one frame at a time.
//   - An object that stays in place (a parked car) makes one event, not one per frame.
//
// Inference runs in a Node helper process (ai/helper.js, onnxruntime-node); everything else is Go.

// ---------------------------------------------------------------- configuration

type profileDef struct {
	File string
	Size int
}

// Four speed/accuracy levels, all YOLOX (Apache-2.0, trained on the public COCO dataset).
var (
	profileOrder = []string{"fast", "balanced", "accurate", "best"}
	profiles     = map[string]profileDef{
		"fast":     {"yolox_nano.onnx", 416},
		"balanced": {"yolox_tiny.onnx", 416},
		"accurate": {"yolox_s.onnx", 640},
		"best":     {"yolox_m.onnx", 640},
	}
)

func envNum(k string, def float64) float64 {
	if v, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(k)), 64); err == nil && v != 0 && !math.IsNaN(v) {
		return v
	}
	return def
}

func defaultAIDir() string {
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), "ai")
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	d, _ := filepath.Abs("ai")
	return d
}

var (
	// AIDir is GIV_AI_DIR (models and node_modules/onnxruntime-node live here), or <exe dir>/ai, or ./ai.
	AIDir    = envOr("GIV_AI_DIR", defaultAIDir())
	minConf  = envNum("GIV_AI_MIN_CONF", 0.5)  // below this the AI is guessing
	maxArea  = envNum("GIV_AI_MAX_AREA", 0.35) // a box covering more of the picture than this is a mistake
	maxLive  = int(envNum("GIV_AI_LIVE_MAX", 2))
	liveFPS  = envNum("GIV_AI_LIVE_FPS", 10)
	aiThread = int(envNum("GIV_AI_THREADS", 2))
	aiScore  = envNum("GIV_AI_SCORE", 0.45)
)

const (
	minGapMs   = 1000  // at most one frame per second per camera
	forceMs    = 60000 // look at least once a minute even without motion
	forgetMs   = 90000 // an object unseen this long counts as new when it returns
	jobTimeout = 60 * time.Second
	gridN      = 52
)

// ---------------------------------------------------------------- zones

var (
	zmu   sync.RWMutex
	zones = map[string][][2]float64{}
)

// ParseZone converts a decoded-JSON polygon (any shape of nested numbers) to points.
func ParseZone(z any) ([][2]float64, bool) {
	if z == nil {
		return nil, false
	}
	b, err := json.Marshal(z)
	if err != nil {
		return nil, false
	}
	var raw [][]*float64
	if json.Unmarshal(b, &raw) != nil || len(raw) < 3 || len(raw) > 24 {
		return nil, false
	}
	out := make([][2]float64, 0, len(raw))
	for _, p := range raw {
		if len(p) != 2 || p[0] == nil || p[1] == nil {
			return nil, false
		}
		for _, v := range p {
			if math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 || *v > 1 {
				return nil, false
			}
		}
		out = append(out, [2]float64{*p[0], *p[1]})
	}
	return out, true
}

// ValidZone: 3..24 points, each [x, y] with 0 <= x, y <= 1.
func ValidZone(z any) bool { _, ok := ParseZone(z); return ok }

// SetZones replaces the detection zones (camera id -> polygon); invalid ones are ignored.
func SetZones(obj map[string]any) {
	nz := map[string][][2]float64{}
	for id, z := range obj {
		if p, ok := ParseZone(z); ok {
			nz[id] = p
		}
	}
	zmu.Lock()
	zones = nz
	zmu.Unlock()
	// whatever is zoomed differently now restarts its ffmpeg (which reads the zone again)
	dmu.Lock()
	defer dmu.Unlock()
	for id, cam := range cams {
		if z := zoomOf(id, cam.src); !sameRect(z, cam.zoom) {
			cam.tracks, cam.hasGrid = nil, false
			cam.run.kill()
		}
	}
	for id, s := range liveSessions {
		if !sameRect(zoomOf(id, s.src), s.zoom) {
			s.run.kill()
		}
	}
}

func sameRect(a, b *rect) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// rect is a part of the picture as fractions of the whole picture.
type rect struct{ x, y, w, h float64 }

// zoomOf: a camera with a detection zone is analysed zoomed in on that zone, taken from its main
// (full resolution) stream; small or odd-angle objects are not found in the 640 px SD picture.
// The zone's bounding box plus a margin, at least a quarter of the picture each way. nil = no zoom
// (no zone, a zone covering most of the picture, or a stream without a main/SD pair).
func zoomOf(camID, src string) *rect {
	if !strings.HasSuffix(src, "_sub") {
		return nil
	}
	zmu.RLock()
	poly := zones[camID]
	zmu.RUnlock()
	if poly == nil {
		return nil
	}
	x0, y0, x1, y1 := 1.0, 1.0, 0.0, 0.0
	for _, p := range poly {
		x0, y0, x1, y1 = math.Min(x0, p[0]), math.Min(y0, p[1]), math.Max(x1, p[0]), math.Max(y1, p[1])
	}
	grow := func(lo, hi float64) (float64, float64) { // margin, then the minimum size, kept inside 0..1
		lo, hi = lo-0.04, hi+0.04
		if hi-lo < 0.25 {
			mid := (lo + hi) / 2
			lo, hi = mid-0.125, mid+0.125
		}
		if lo < 0 {
			lo, hi = 0, math.Min(1, hi-lo)
		}
		if hi > 1 {
			lo, hi = math.Max(0, lo-(hi-1)), 1
		}
		return lo, hi
	}
	x0, x1 = grow(x0, x1)
	y0, y1 = grow(y0, y1)
	if (x1-x0)*(y1-y0) > 0.6 {
		return nil
	}
	return &rect{x0, y0, x1 - x0, y1 - y0}
}

// filter is the ffmpeg crop for this part of the picture ("" for nil).
func (r *rect) filter() string {
	if r == nil {
		return ""
	}
	return fmt.Sprintf("crop=iw*%.4f:ih*%.4f:iw*%.4f:ih*%.4f,", r.w, r.h, r.x, r.y)
}

// source is the stream to read: the main stream when zoomed in, else src.
func (r *rect) source(src string) string {
	if r == nil {
		return src
	}
	return strings.TrimSuffix(src, "_sub") + "_main"
}

// pointInPolygon is the ray-casting test.
func pointInPolygon(poly [][2]float64, x, y float64) bool {
	c := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if (yi > y) != (yj > y) && x < ((xj-xi)*(y-yi))/(yj-yi)+xi {
			c = !c
		}
	}
	return c
}

// Keep drops detections that are almost certainly wrong, and anything outside the camera's zone.
// Boxes are in pixels of a w x h picture; the point that must lie in the zone is the object's feet.
func Keep(camID string, objects []Object, w, h int) []Object {
	return keepIn(camID, objects, w, h, nil)
}

// keepIn is Keep for a picture that shows only the part zoom of the camera's full picture.
func keepIn(camID string, objects []Object, w, h int, zoom *rect) []Object {
	zmu.RLock()
	poly := zones[camID]
	zmu.RUnlock()
	out := []Object{}
	for _, o := range objects {
		x1, y1, x2, y2 := o.Box[0], o.Box[1], o.Box[2], o.Box[3]
		if o.Score < minConf {
			continue
		}
		if ((x2-x1)*(y2-y1))/float64(w*h) > maxArea {
			continue
		}
		if poly != nil {
			px, py := (x1+x2)/2/float64(w), math.Min(1, y2/float64(h))
			if zoom != nil {
				px, py = zoom.x+px*zoom.w, zoom.y+py*zoom.h
			}
			if !pointInPolygon(poly, px, py) {
				continue
			}
		}
		out = append(out, o)
	}
	return out
}

// ---------------------------------------------------------------- state

type track struct {
	label string
	box   [4]float64
	seen  int64
}

type detCam struct {
	src       string
	size      int
	cancel    context.CancelFunc
	tracks    []*track
	grid      [gridN * gridN]byte
	hasGrid   bool
	zoom      *rect     // what the running ffmpeg shows (nil = the whole SD picture)
	run       runHolder // lets SetZones restart ffmpeg
	lastLook  int64
	lastFrame int64
}

type frameItem struct {
	frame []byte
	at    int64
	size  int
	zoom  *rect // the frame shows only this part of the camera picture
}

type detJob struct {
	id      int64
	camID   string
	live    bool
	item    frameItem
	started time.Time
	timer   *time.Timer
}

// pendingQ keeps the latest frame per key in first-insertion order (like a JS Map).
type pendingQ struct {
	keys []string
	m    map[string]frameItem
}

func (q *pendingQ) set(k string, v frameItem) {
	if q.m == nil {
		q.m = map[string]frameItem{}
	}
	if _, ok := q.m[k]; !ok {
		q.keys = append(q.keys, k)
	}
	q.m[k] = v
}

func (q *pendingQ) del(k string) {
	if _, ok := q.m[k]; !ok {
		return
	}
	delete(q.m, k)
	for i, x := range q.keys {
		if x == k {
			q.keys = append(q.keys[:i], q.keys[i+1:]...)
			break
		}
	}
}

func (q *pendingQ) clear() { q.keys, q.m = nil, nil }

// pick returns the next key: someone watching live goes first.
func (q *pendingQ) pick() (string, bool) {
	for _, k := range q.keys {
		if strings.HasPrefix(k, "live:") {
			return k, true
		}
	}
	if len(q.keys) > 0 {
		return q.keys[0], true
	}
	return "", false
}

type detStats struct {
	Frames   int64   `json:"frames"`
	Analysed int64   `json:"analysed"`
	Events   int64   `json:"events"`
	LastMs   int64   `json:"lastMs"`
	AvgMs    float64 `json:"avgMs"`
}

type runHolder struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (h *runHolder) set(c context.CancelFunc) { h.mu.Lock(); h.cancel = c; h.mu.Unlock() }
func (h *runHolder) kill() {
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
	}
	h.mu.Unlock()
}

type liveSession struct {
	src       string
	listeners map[int]func(any)
	nextID    int
	cancel    context.CancelFunc
	run       runHolder
	zoom      *rect
}

var (
	dmu           sync.Mutex
	profile       = "balanced"
	curSize       = profiles["balanced"].Size
	cams          = map[string]*detCam{}
	liveSessions  = map[string]*liveSession{}
	helper        *aiClient
	helperReady   bool
	helperRetryAt time.Time
	failure       string
	busy          *detJob
	pend          pendingQ
	seq           int64
	stats         detStats
	detWG         sync.WaitGroup
	thumbWG       sync.WaitGroup

	// saveThumbFn writes the snapshot of an event (replaceable in tests).
	saveThumbFn = saveThumb
)

// ---------------------------------------------------------------- availability

func modelPath() string {
	if v := os.Getenv("GIV_AI_MODEL"); v != "" {
		return v
	}
	return filepath.Join(AIDir, profiles[profile].File)
}

func profileInstalled(name string) bool {
	_, err := os.Stat(filepath.Join(AIDir, profiles[name].File))
	return err == nil
}

type aiPaths struct{ node, script, model string }

func findHelperScript() string {
	cands := []string{os.Getenv("GIV_AI_HELPER"), filepath.Join(AIDir, "helper.js")}
	if exe, err := os.Executable(); err == nil {
		cands = append(cands, filepath.Join(filepath.Dir(exe), "ai", "helper.js"))
	}
	if wd, err := os.Getwd(); err == nil {
		cands = append(cands, filepath.Join(wd, "ai", "helper.js"))
	}
	for _, c := range cands {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// aiLocate checks everything the AI needs: node, ai/helper.js, onnxruntime-node and the model.
func aiLocate() (aiPaths, bool) {
	node, ok := lookNode(AIDir)
	if !ok {
		return aiPaths{}, false
	}
	script := findHelperScript()
	if script == "" {
		return aiPaths{}, false
	}
	if st, err := os.Stat(filepath.Join(AIDir, "node_modules", "onnxruntime-node")); err != nil || !st.IsDir() {
		return aiPaths{}, false
	}
	model := modelPath()
	if _, err := os.Stat(model); err != nil {
		return aiPaths{}, false
	}
	return aiPaths{node, script, model}, true
}

func aiAvailable() bool { _, ok := aiLocate(); return ok }

// ---------------------------------------------------------------- helper process

func startHelperLocked() {
	if helper != nil || failure != "" || time.Now().Before(helperRetryAt) {
		return
	}
	p, ok := aiLocate()
	if !ok {
		return
	}
	args := []string{p.script, "--model", p.model, "--size", strconv.Itoa(curSize),
		"--threads", strconv.Itoa(aiThread), "--min-score", strconv.FormatFloat(aiScore, 'g', -1, 64), "--ai-dir", AIDir}
	c, err := startAIClient(parentCtx(), p.node, args, nil, aiEvents{
		onReady: onHelperReady, onFailed: onHelperFailed, onResult: onHelperResult, onExit: onHelperExit,
	})
	if err != nil {
		helperRetryAt = time.Now().Add(5 * time.Second)
		log.Printf("[detect] cannot start the AI helper: %v", err)
		return
	}
	helper, helperReady = c, false
}

func onHelperReady(c *aiClient) {
	dmu.Lock()
	defer dmu.Unlock()
	if helper != c {
		return
	}
	helperReady = true
	nextLocked()
}

func onHelperFailed(c *aiClient, msg string) {
	dmu.Lock()
	defer dmu.Unlock()
	if helper != c {
		return
	}
	failure = msg
	log.Printf("[detect] %s", msg)
}

func onHelperExit(c *aiClient) {
	dmu.Lock()
	defer dmu.Unlock()
	if helper != c {
		return
	}
	helper, helperReady = nil, false
	if busy != nil {
		if busy.timer != nil {
			busy.timer.Stop()
		}
		busy = nil
	}
	if failure == "" {
		if m := c.stderr.get(); m != "" {
			log.Printf("[detect] AI helper stopped: %s", m)
		}
		helperRetryAt = time.Now().Add(5 * time.Second)
	}
}

// stopHelperLocked detaches the helper and asks it to finish its job and release the model.
func stopHelperLocked() <-chan struct{} {
	if helper == nil {
		return nil
	}
	c := helper
	helper, helperReady = nil, false
	if busy != nil && busy.timer != nil {
		busy.timer.Stop()
	}
	busy = nil
	c.stop(10 * time.Second)
	return c.done
}

func nextLocked() {
	if !helperReady || busy != nil || helper == nil {
		return
	}
	var key string
	var item frameItem
	for {
		k, ok := pend.pick()
		if !ok {
			return
		}
		it := pend.m[k]
		pend.del(k)
		if it.size != curSize { // a frame from before a profile switch
			continue
		}
		key, item = k, it
		break
	}
	seq++
	job := &detJob{id: seq, camID: strings.TrimPrefix(key, "live:"), live: strings.HasPrefix(key, "live:"), item: item, started: time.Now()}
	busy = job
	stats.Analysed++
	h := helper
	job.timer = time.AfterFunc(jobTimeout, func() {
		dmu.Lock()
		stuck := busy == job && helper == h
		dmu.Unlock()
		if stuck {
			log.Printf("[detect] the AI helper did not answer, restarting it")
			h.kill()
		}
	})
	go func() {
		if err := h.send(job.id, item.frame); err != nil {
			h.kill()
		}
	}()
}

func onHelperResult(c *aiClient, id int64, objs []Object, errMsg string) {
	dmu.Lock()
	if helper != c {
		dmu.Unlock()
		return
	}
	job := busy
	busy = nil
	if job != nil && job.timer != nil {
		job.timer.Stop()
	}
	var listeners []func(any)
	if job != nil && job.id == id {
		stats.LastMs = time.Since(job.started).Milliseconds()
		if stats.AvgMs != 0 {
			stats.AvgMs = stats.AvgMs*0.8 + float64(stats.LastMs)*0.2
		} else {
			stats.AvgMs = float64(stats.LastMs)
		}
		if job.live {
			if s := liveSessions[job.camID]; s != nil {
				for _, fn := range s.listeners {
					listeners = append(listeners, fn)
				}
			}
		}
	} else {
		job = nil
	}
	nextLocked()
	dmu.Unlock()
	if errMsg != "" {
		log.Printf("[detect] inference error: %s", errMsg)
	}
	if job == nil {
		return
	}
	if job.live {
		publish(listeners, job.camID, objs, job.item.frame, job.item.size, job.item.zoom)
	} else {
		handle(job.camID, job.item.frame, objs, job.item.at, job.item.size, job.item.zoom)
	}
}

// ---------------------------------------------------------------- frames, motion, tracks

func isGrey(frame []byte, size, x, y int) bool {
	d := int(frame[(y*size+x)*3+1]) - 114
	return d >= -3 && d <= 3
}

// contentSize: the picture sits top-left in the square AI input; the rest is flat grey. Returns its size.
func contentSize(frame []byte, size int) (int, int) {
	if len(frame) < size*size*3 {
		return size, size
	}
	quarter := float64(size) / 4
	w, h := size, size
	for float64(w) > quarter {
		flat := true
		for i := 0; i < size; i += 4 {
			if !isGrey(frame, size, w-1, i) {
				flat = false
				break
			}
		}
		if !flat {
			break
		}
		w--
	}
	for float64(h) > quarter {
		flat := true
		for i := 0; i < size; i += 4 {
			if !isGrey(frame, size, i, h-1) {
				flat = false
				break
			}
		}
		if !flat {
			break
		}
		h--
	}
	return w, h
}

// changed is the cheap motion test on a coarse grid of the green channel. The first frame counts as motion.
func (c *detCam) changed(frame []byte, size int) bool {
	var grid [gridN * gridN]byte
	for y := 0; y < gridN; y++ {
		for x := 0; x < gridN; x++ {
			sy := int(math.Floor((float64(y) + 0.5) * float64(size) / gridN))
			sx := int(math.Floor((float64(x) + 0.5) * float64(size) / gridN))
			grid[y*gridN+x] = frame[(sy*size+sx)*3+1]
		}
	}
	prev, had := c.grid, c.hasGrid
	c.grid, c.hasGrid = grid, true
	if !had {
		return true
	}
	n := 0
	for i := range grid {
		d := int(grid[i]) - int(prev[i])
		if d < 0 {
			d = -d
		}
		if d > 22 {
			n++
		}
	}
	return n > 8
}

func onFrame(camID string, cam *detCam, frame []byte, size int) {
	dmu.Lock()
	defer dmu.Unlock()
	if cams[camID] != cam {
		return
	}
	now := nowMs()
	stats.Frames++
	cam.lastFrame = now
	if now-cam.lastLook < minGapMs {
		return
	}
	moved := cam.changed(frame, size)
	if !moved && now-cam.lastLook < forceMs {
		for _, t := range cam.tracks {
			t.seen = now // nothing moved: what was there is still there
		}
		return
	}
	cam.lastLook = now
	startHelperLocked()
	pend.set(camID, frameItem{frame: frame, at: now, size: size, zoom: cam.zoom})
	nextLocked()
}

func overlap(a, b [4]float64) float64 {
	w := math.Max(0, math.Min(a[2], b[2])-math.Max(a[0], b[0]))
	h := math.Max(0, math.Min(a[3], b[3])-math.Max(a[1], b[1]))
	d := (a[2]-a[0])*(a[3]-a[1]) + (b[2]-b[0])*(b[3]-b[1]) - w*h
	if d == 0 {
		d = 1
	}
	return (w * h) / d
}

func jsRound(x float64) float64 { return math.Floor(x + 0.5) }

// OnEvent, when set (before detection starts), is called after every stored event.
var OnEvent func(camID string, ev Event)

// handle matches the found objects against the camera's tracks and writes an event (and a
// snapshot) when something new appeared.
func handle(camID string, frame []byte, found []Object, at int64, size int, zoom *rect) {
	dmu.Lock()
	cam := cams[camID]
	if cam == nil {
		dmu.Unlock()
		return
	}
	cw, ch := contentSize(frame, size)
	objects := keepIn(camID, found, cw, ch, zoom)
	kept := cam.tracks[:0]
	for _, t := range cam.tracks {
		if at-t.seen < forgetMs {
			kept = append(kept, t)
		}
	}
	cam.tracks = kept
	var fresh []Object
	used := map[*track]bool{}
	for _, o := range objects {
		// same kind near the same place (or moved a little since the last look) = same object
		var match *track
		for _, k := range cam.tracks {
			if !used[k] && k.label == o.Label && (overlap(k.box, o.Box) > 0.3 || at-k.seen < 5000) {
				match = k
				break
			}
		}
		if match != nil {
			match.box, match.seen = o.Box, at
			used[match] = true
			continue
		}
		t := &track{label: o.Label, box: o.Box, seen: at}
		cam.tracks = append(cam.tracks, t)
		used[t] = true
		fresh = append(fresh, o)
	}
	dmu.Unlock()
	if len(fresh) == 0 {
		return
	}
	counts := map[string]int{}
	for _, o := range objects {
		counts[o.Label]++
	}
	var labels []string
	seen := map[string]bool{}
	best := 0.0
	for _, o := range fresh {
		if !seen[o.Label] {
			seen[o.Label] = true
			labels = append(labels, o.Label)
		}
		best = math.Max(best, o.Score)
	}
	ev := Event{T: at, Labels: labels, Counts: counts, Score: int(jsRound(best * 100)), Thumb: fmt.Sprintf("%d.jpg", at)}
	for i, o := range objects {
		if i >= 12 {
			break
		}
		var b [4]float64
		for k, v := range o.Box {
			b[k] = jsRound(v/float64(size)*1000) / 1000
		}
		ev.Boxes = append(ev.Boxes, EventBox{L: o.Label, B: b})
	}
	if err := AddEvent(camID, ev); err != nil {
		log.Printf("[detect] cannot save event: %v", err)
		return
	}
	dmu.Lock()
	stats.Events++
	dmu.Unlock()
	saveThumbFn(camID, frame, ev.Thumb, size)
	if f := OnEvent; f != nil {
		f(camID, ev)
	}
}

func saveThumb(camID string, frame []byte, name string, size int) {
	thumbWG.Add(1)
	go func() {
		defer thumbWG.Done()
		ctx, cancel := context.WithTimeout(parentCtx(), 30*time.Second)
		defer cancel()
		cmd := ffmpegCmd(ctx, false, "-hide_banner", "-loglevel", "error", "-f", "rawvideo", "-pix_fmt", "bgr24",
			"-s", fmt.Sprintf("%dx%d", size, size), "-i", "pipe:0", "-frames:v", "1", "-q:v", "6", "-y",
			filepath.Join(EventCamDir(camID), name))
		cmd.Stdin = bytes.NewReader(frame)
		_ = cmd.Run()
	}()
}

// frameLoop runs ffmpeg (args from build, which also returns the picture size) and calls onFrame
// for every full raw BGR frame, restarting after retry whenever ffmpeg ends, until ctx ends.
func frameLoop(ctx context.Context, retry time.Duration, h *runHolder, build func() ([]string, int), onFrame func(frame []byte, size int)) {
	defer detWG.Done()
	for ctx.Err() == nil {
		args, size := build()
		runCtx, cancel := context.WithCancel(ctx)
		if h != nil {
			h.set(cancel)
		}
		cmd := ffmpegCmd(runCtx, false, args...)
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			for runCtx.Err() == nil {
				frame := make([]byte, size*size*3)
				if _, err := io.ReadFull(out, frame); err != nil {
					break
				}
				if runCtx.Err() != nil {
					break
				}
				onFrame(frame, size)
			}
			cancel()
			_ = cmd.Wait()
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
	}
}

func sizeNow() int { dmu.Lock(); defer dmu.Unlock(); return curSize }

func padFilter(size int) string {
	return fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:0:0:color=0x727272", size, size, size, size)
}

// ---------------------------------------------------------------- live boxes
// While someone has AI mode open, decode that camera at a few frames per second and push every
// result to the viewers. Limited to a few cameras at once to protect the CPU.

// LiveObject is one box pushed to live viewers: label, score in percent, box as fractions of the picture.
type LiveObject struct {
	L string     `json:"l"`
	S int        `json:"s"`
	B [4]float64 `json:"b"`
}

// LiveMessage is what Watch's push callback receives ({"objects":[...]}).
type LiveMessage struct {
	Objects []LiveObject `json:"objects"`
}

// publish sends boxes as fractions of the picture itself, so they fit whichever stream is on screen.
func publish(listeners []func(any), camID string, objects []Object, frame []byte, size int, zoom *rect) {
	if len(listeners) == 0 {
		return
	}
	w, h := contentSize(frame, size)
	objects = keepIn(camID, objects, w, h, zoom)
	msg := LiveMessage{Objects: []LiveObject{}}
	for _, o := range objects {
		var b [4]float64
		for i, v := range o.Box {
			d := float64(w)
			if i%2 == 1 {
				d = float64(h)
			}
			f := math.Min(1, v/d)
			if zoom != nil { // fractions of the zoomed picture -> of the whole picture
				if i%2 == 0 {
					f = zoom.x + f*zoom.w
				} else {
					f = zoom.y + f*zoom.h
				}
			}
			b[i] = jsRound(f*10000) / 10000
		}
		msg.Objects = append(msg.Objects, LiveObject{L: o.Label, S: int(jsRound(o.Score * 100)), B: b})
	}
	for _, fn := range listeners {
		fn(msg)
	}
}

func startLive(camID string, s *liveSession) {
	ctx, cancel := context.WithCancel(parentCtx())
	s.cancel = cancel
	detWG.Add(1)
	go frameLoop(ctx, 3*time.Second, &s.run, func() ([]string, int) {
		size := sizeNow()
		z := zoomOf(camID, s.src)
		dmu.Lock()
		s.zoom = z
		dmu.Unlock()
		return []string{
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-rtsp_transport", "tcp", "-timeout", "15000000", "-fflags", "nobuffer", "-flags", "low_delay",
			"-i", RTSPBase + "/" + z.source(s.src), "-an",
			"-vf", fmt.Sprintf("fps=%s,", strconv.FormatFloat(liveFPS, 'g', -1, 64)) + z.filter() + padFilter(size),
			"-pix_fmt", "bgr24", "-f", "rawvideo", "pipe:1",
		}, size
	}, func(frame []byte, size int) {
		dmu.Lock()
		defer dmu.Unlock()
		if liveSessions[camID] != s {
			return
		}
		startHelperLocked()
		// only the newest frame waits for the AI, so boxes never fall further behind
		pend.set("live:"+camID, frameItem{frame: frame, at: nowMs(), size: size, zoom: s.zoom})
		nextLocked()
	})
}

func stopLiveLocked(camID string) {
	s := liveSessions[camID]
	if s == nil {
		return
	}
	delete(liveSessions, camID)
	pend.del("live:" + camID)
	if s.cancel != nil {
		s.cancel()
	}
}

// Watch starts (or joins) live detection for one camera: push receives a LiveMessage for every
// analysed frame. It returns a stop function (idempotent) and "" on success, or a nil stop and the
// Thai reason why live detection cannot start.
func Watch(camID, src string, push func(any)) (stop func(), errMsg string) {
	if !aiAvailable() {
		return nil, "เซิร์ฟเวอร์นี้ยังไม่ได้ติดตั้งส่วน AI (รัน install.sh อีกครั้ง)"
	}
	if !FFmpegAvailable() {
		return nil, "ยังไม่ได้ติดตั้ง FFmpeg"
	}
	dmu.Lock()
	defer dmu.Unlock()
	if failure != "" {
		return nil, "AI ทำงานไม่ได้: " + failure
	}
	s := liveSessions[camID]
	if s == nil {
		if len(liveSessions) >= maxLive {
			return nil, fmt.Sprintf("เปิด AI สดพร้อมกันได้ %d กล้อง ปิดกล้องอื่นก่อน", maxLive)
		}
		s = &liveSession{src: src, listeners: map[int]func(any){}}
		liveSessions[camID] = s
		startLive(camID, s)
	}
	s.nextID++
	id := s.nextID
	s.listeners[id] = push
	var once sync.Once
	return func() {
		once.Do(func() {
			dmu.Lock()
			defer dmu.Unlock()
			delete(s.listeners, id)
			if len(s.listeners) == 0 && liveSessions[camID] == s {
				stopLiveLocked(camID)
			}
		})
	}, ""
}

// ---------------------------------------------------------------- per-camera key-frame watcher

func startCam(camID string, cam *detCam) {
	ctx, cancel := context.WithCancel(parentCtx())
	cam.cancel = cancel
	detWG.Add(1)
	go frameLoop(ctx, 15*time.Second, &cam.run, func() ([]string, int) {
		z := zoomOf(camID, cam.src)
		dmu.Lock()
		cam.zoom = z
		dmu.Unlock()
		return []string{
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-rtsp_transport", "tcp", "-timeout", "15000000", "-skip_frame", "nokey",
			"-i", RTSPBase + "/" + z.source(cam.src), "-an",
			"-vf", z.filter() + padFilter(cam.size),
			"-fps_mode", "passthrough", "-pix_fmt", "bgr24", "-f", "rawvideo", "pipe:1",
		}, cam.size
	}, func(frame []byte, size int) { onFrame(camID, cam, frame, size) })
}

func stopCamLocked(camID string) {
	cam := cams[camID]
	if cam == nil {
		return
	}
	delete(cams, camID)
	pend.del(camID)
	if cam.cancel != nil {
		cam.cancel()
	}
}

// SyncDetect starts and stops the per-camera detectors: wanted maps camera id -> go2rtc stream
// name of its SD stream. Does nothing (stops all) when the AI or ffmpeg is not installed.
func SyncDetect(wanted map[string]string) {
	if !aiAvailable() || !FFmpegAvailable() {
		wanted = map[string]string{}
	}
	dmu.Lock()
	defer dmu.Unlock()
	for id, cam := range cams {
		if src, ok := wanted[id]; !ok || src != cam.src {
			stopCamLocked(id)
		}
	}
	for id, src := range wanted {
		if _, ok := cams[id]; ok {
			continue
		}
		cam := &detCam{src: src, size: curSize}
		cams[id] = cam
		startCam(id, cam)
	}
}

// SetProfile switches the model level (fast, balanced, accurate, best). It returns "" when done,
// otherwise the Thai reason it could not switch. Callers should SyncDetect afterwards.
func SetProfile(name string) string {
	p, ok := profiles[name]
	if !ok {
		return "ไม่รู้จักระดับนี้"
	}
	if !profileInstalled(name) {
		return "ยังไม่ได้ติดตั้งโมเดลระดับนี้ — รันตัวติดตั้งอีกครั้งเพื่อดาวน์โหลด"
	}
	dmu.Lock()
	defer dmu.Unlock()
	if name == profile {
		return ""
	}
	profile = name
	curSize = p.Size
	failure = ""
	for id := range cams {
		stopCamLocked(id)
	}
	pend.clear()
	stopHelperLocked() // finishes its current job first
	stats.AvgMs = 0
	// live viewers: ffmpeg restarts by itself (see frameLoop) with the new picture size
	for _, s := range liveSessions {
		s.run.kill()
	}
	return ""
}

// profilesInstalled marshals {"fast":bool,...} in the fixed order fast, balanced, accurate, best.
type profilesInstalled map[string]bool

func (p profilesInstalled) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range profileOrder {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%q:%t", k, p[k])
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// DetectStatus is the answer of /api/ai (same JSON as detect.status() in Node).
type DetectStatus struct {
	Profile   string            `json:"profile"`
	Size      int               `json:"size"`
	Profiles  profilesInstalled `json:"profiles"`
	Installed bool              `json:"installed"`
	FFmpeg    bool              `json:"ffmpeg"`
	Error     string            `json:"error"`
	Cameras   int               `json:"cameras"`
	Running   int               `json:"running"`
	Frames    int64             `json:"frames"`
	Analysed  int64             `json:"analysed"`
	Events    int64             `json:"events"`
	LastMs    int64             `json:"lastMs"`
	AvgMs     int64             `json:"avgMs"`
}

// Status describes the AI: profile, which models are installed, cameras watched and counters.
func Status() DetectStatus {
	installed := map[string]bool{}
	for _, k := range profileOrder {
		installed[k] = profileInstalled(k)
	}
	avail, ff := aiAvailable(), FFmpegAvailable()
	dmu.Lock()
	defer dmu.Unlock()
	running := 0
	now := nowMs()
	for _, c := range cams {
		if c.lastFrame != 0 && now-c.lastFrame < 90000 {
			running++
		}
	}
	return DetectStatus{
		Profile: profile, Size: curSize, Profiles: installed, Installed: avail, FFmpeg: ff, Error: failure,
		Cameras: len(cams), Running: running, Frames: stats.Frames, Analysed: stats.Analysed, Events: stats.Events,
		LastMs: stats.LastMs, AvgMs: int64(jsRound(stats.AvgMs)),
	}
}

// StopDetect stops every detector, live session and the AI helper (it finishes its job and
// releases the model), and waits for the child processes to exit.
func StopDetect() {
	dmu.Lock()
	for id := range cams {
		stopCamLocked(id)
	}
	for id := range liveSessions {
		stopLiveLocked(id)
	}
	pend.clear()
	done := stopHelperLocked()
	dmu.Unlock()
	finished := make(chan struct{})
	go func() {
		detWG.Wait()
		thumbWG.Wait()
		if done != nil {
			<-done
		}
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(12 * time.Second):
		log.Printf("[detect] stop timed out")
	}
}
