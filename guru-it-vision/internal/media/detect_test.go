package media

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func resetDetect(t *testing.T) {
	t.Helper()
	oldDir, oldThumb := AIDir, saveThumbFn
	oldMin, oldMax := minConf, maxArea
	dmu.Lock()
	profile, curSize = "balanced", 416
	cams, liveSessions = map[string]*detCam{}, map[string]*liveSession{}
	failure, stats = "", detStats{}
	pend.clear()
	dmu.Unlock()
	SetZones(nil)
	AIDir = t.TempDir()
	saveThumbFn = func(string, []byte, string, int) {}
	t.Cleanup(func() {
		StopDetect()
		AIDir, saveThumbFn, minConf, maxArea = oldDir, oldThumb, oldMin, oldMax
		dmu.Lock()
		profile, curSize = "balanced", 416
		failure = ""
		dmu.Unlock()
		SetZones(nil)
	})
}

func TestPointInPolygon(t *testing.T) {
	sq := [][2]float64{{0.2, 0.2}, {0.8, 0.2}, {0.8, 0.8}, {0.2, 0.8}}
	tri := [][2]float64{{0, 0}, {1, 0}, {0.5, 1}}
	conc := [][2]float64{{0, 0}, {1, 0}, {1, 1}, {0.5, 0.4}, {0, 1}} // notch at the bottom
	cases := []struct {
		poly [][2]float64
		x, y float64
		in   bool
	}{
		{sq, 0.5, 0.5, true}, {sq, 0.1, 0.5, false}, {sq, 0.5, 0.9, false}, {sq, 0.9, 0.9, false},
		{tri, 0.5, 0.5, true}, {tri, 0.1, 0.9, false}, {tri, 0.9, 0.1, true},
		{conc, 0.5, 0.9, false}, {conc, 0.5, 0.2, true}, {conc, 0.05, 0.9, true},
	}
	for _, c := range cases {
		if got := pointInPolygon(c.poly, c.x, c.y); got != c.in {
			t.Errorf("pointInPolygon(%v, %v,%v) = %v", c.poly, c.x, c.y, got)
		}
	}
}

func TestValidZone(t *testing.T) {
	parse := func(s string) any {
		var v any
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	ok := []string{`[[0,0],[1,0],[0.5,1]]`, `[[0.1,0.1],[0.9,0.1],[0.9,0.9],[0.1,0.9]]`}
	bad := []string{`null`, `[]`, `[[0,0],[1,1]]`, `[[0,0],[1,0],[0.5,2]]`, `[[0,0],[1,0],[-0.1,1]]`, `[[0,0],[1,0],[0.5]]`,
		`[[0,0],[1,0],[0.5,1,1]]`, `[[0,0],[1,0],["0.5",1]]`, `[[0,0],[1,0],[null,1]]`, `"zone"`, `{"a":1}`, `[1,2,3]`}
	for _, s := range ok {
		if !ValidZone(parse(s)) {
			t.Errorf("%s should be valid", s)
		}
	}
	for _, s := range bad {
		if ValidZone(parse(s)) {
			t.Errorf("%s should be invalid", s)
		}
	}
	var many []any // 25 points: too many
	for i := 0; i < 25; i++ {
		many = append(many, []any{0.5, 0.5})
	}
	if ValidZone(many) {
		t.Error("25 points are too many")
	}
	if !ValidZone(many[:24]) {
		t.Error("24 points are allowed")
	}
	if !ValidZone([][2]float64{{0, 0}, {1, 0}, {1, 1}}) || !ValidZone([][]float64{{0, 0}, {1, 0}, {1, 1}}) {
		t.Error("typed polygons must work")
	}
}

func TestKeepFiltersAndZones(t *testing.T) {
	resetDetect(t)
	w, h := 400, 300
	obj := func(score float64, x1, y1, x2, y2 float64) Object {
		return Object{Label: "person", Score: score, Box: [4]float64{x1, y1, x2, y2}}
	}
	in := []Object{
		obj(0.9, 100, 100, 150, 200), // fine
		obj(0.3, 100, 100, 150, 200), // low confidence
		obj(0.9, 0, 0, 400, 200),     // covers 2/3 of the picture: a mistake
		obj(0.5, 100, 100, 150, 200), // exactly MIN_CONF is kept
		obj(0.9, 300, 100, 350, 280), // right side
	}
	got := Keep("camA", in, w, h)
	if len(got) != 3 || got[0].Score != 0.9 || got[1].Score != 0.5 {
		t.Fatalf("keep = %+v", got)
	}
	// zone: left half of the picture; the feet (bottom centre of the box) must be inside
	SetZones(map[string]any{"camA": []any{[]any{0.0, 0.0}, []any{0.5, 0.0}, []any{0.5, 1.0}, []any{0.0, 1.0}}, "bad": []any{[]any{1.0, 1.0}}})
	got = Keep("camA", in, w, h)
	if len(got) != 2 {
		t.Fatalf("zone keep = %+v", got)
	}
	for _, o := range got {
		if o.Box[0] != 100 {
			t.Errorf("object outside the zone kept: %+v", o)
		}
	}
	if len(Keep("camB", in, w, h)) != 3 {
		t.Error("another camera has no zone")
	}
	SetZones(nil)
	if len(Keep("camA", in, w, h)) != 3 {
		t.Error("zones cleared")
	}
}

func fillFrame(size int, v byte) []byte {
	f := make([]byte, size*size*3)
	for i := range f {
		f[i] = v
	}
	return f
}

// poke sets the green channel at the centre of grid cell (gx, gy).
func poke(frame []byte, size, gx, gy int, v byte) {
	sy := int((float64(gy) + 0.5) * float64(size) / gridN)
	sx := int((float64(gx) + 0.5) * float64(size) / gridN)
	frame[(sy*size+sx)*3+1] = v
}

func TestMotionDetection(t *testing.T) {
	const size = 416
	cam := &detCam{}
	base := fillFrame(size, 80)
	if !cam.changed(base, size) {
		t.Fatal("first frame counts as motion")
	}
	if cam.changed(fillFrame(size, 80), size) {
		t.Fatal("identical frame is no motion")
	}
	if cam.changed(fillFrame(size, 80+22), size) { // difference of exactly 22 is not above the threshold
		t.Fatal("a difference of 22 must not count")
	}
	cam = &detCam{}
	cam.changed(base, size)
	f := fillFrame(size, 80)
	for i := 0; i < 8; i++ {
		poke(f, size, i, 3, 200)
	}
	if cam.changed(f, size) {
		t.Fatal("8 changed cells are not enough")
	}
	cam = &detCam{}
	cam.changed(base, size)
	f = fillFrame(size, 80)
	for i := 0; i < 9; i++ {
		poke(f, size, i, 3, 200)
	}
	if !cam.changed(f, size) {
		t.Fatal("9 changed cells are motion")
	}
	// small brightness drift (noise) never triggers
	cam = &detCam{}
	cam.changed(base, size)
	if cam.changed(fillFrame(size, 95), size) {
		t.Fatal("noise must not trigger")
	}
	// works for the 640 models too
	cam = &detCam{}
	cam.changed(fillFrame(640, 10), 640)
	g := fillFrame(640, 10)
	for i := 0; i < 12; i++ {
		poke(g, 640, i, 10, 250)
	}
	if !cam.changed(g, 640) {
		t.Fatal("640 motion")
	}
}

func TestContentSize(t *testing.T) {
	const size = 416
	f := fillFrame(size, 114) // all grey
	for y := 0; y < 200; y++ {
		for x := 0; x < 300; x++ {
			f[(y*size+x)*3+1] = 30
		}
	}
	if w, h := contentSize(f, size); w != 300 || h != 200 {
		t.Errorf("content = %dx%d", w, h)
	}
	if w, h := contentSize(fillFrame(size, 30), size); w != size || h != size {
		t.Errorf("full picture = %dx%d", w, h)
	}
	if w, h := contentSize(fillFrame(size, 114), size); w != 104 || h != 104 { // never smaller than size/4
		t.Errorf("grey = %dx%d", w, h)
	}
}

func TestPendingQueueOrder(t *testing.T) {
	var q pendingQ
	q.set("a", frameItem{at: 1})
	q.set("b", frameItem{at: 2})
	q.set("a", frameItem{at: 3}) // newer frame replaces, keeps its place
	if k, _ := q.pick(); k != "a" || q.m["a"].at != 3 {
		t.Fatalf("pick = %q", k)
	}
	q.set("live:c", frameItem{at: 4})
	if k, _ := q.pick(); k != "live:c" {
		t.Fatalf("live goes first, got %q", k)
	}
	q.del("live:c")
	q.del("a")
	if k, _ := q.pick(); k != "b" || len(q.keys) != 1 {
		t.Fatalf("pick = %q", k)
	}
	q.del("zzz")
	q.clear()
	if _, ok := q.pick(); ok {
		t.Fatal("empty")
	}
}

func eventCount(cam string) int {
	n := 0
	ents, _ := os.ReadDir(EventCamDir(cam))
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".jsonl") {
			b, _ := os.ReadFile(filepath.Join(EventCamDir(cam), e.Name()))
			n += strings.Count(string(b), "\n")
		}
	}
	return n
}

func TestHandleTracksAndEvents(t *testing.T) {
	resetDetect(t)
	setupEvents(t)
	const size = 416
	cam := &detCam{src: "x", size: size}
	dmu.Lock()
	cams[testCam] = cam
	dmu.Unlock()
	frame := fillFrame(size, 50)
	person := Object{Label: "person", Score: 0.87, Box: [4]float64{100, 100, 150, 200}}
	car := Object{Label: "car", Score: 0.66, Box: [4]float64{200, 200, 300, 280}}
	t0 := int64(1_700_000_000_000)

	handle(testCam, frame, []Object{person}, t0, size, nil)
	if n := eventCount(testCam); n != 1 {
		t.Fatalf("events = %d", n)
	}
	// the same person again, slightly moved: same object, no new event
	moved := person
	moved.Box = [4]float64{104, 100, 154, 200}
	handle(testCam, frame, []Object{moved}, t0+3000, size, nil)
	handle(testCam, frame, []Object{moved}, t0+60000, size, nil)
	if n := eventCount(testCam); n != 1 {
		t.Fatalf("a parked object made %d events", n)
	}
	// a car appears: one new event, counts include the person
	handle(testCam, frame, []Object{moved, car}, t0+61000, size, nil)
	evs := SearchEvents([]string{testCam}, 1_699_900_000_000, 1_700_900_000_000, nil, 0)
	if len(evs) != 2 {
		t.Fatalf("events = %d", len(evs))
	}
	e := evs[0]
	if e["t"].(float64) != float64(t0+61000) || !reflect.DeepEqual(e["labels"], []any{"car"}) || e["score"].(float64) != 66 ||
		e["thumb"] != "1700000061000.jpg" || e["counts"].(map[string]any)["person"].(float64) != 1 || e["counts"].(map[string]any)["car"].(float64) != 1 {
		t.Errorf("event = %v", e)
	}
	boxes := e["boxes"].([]any)
	if len(boxes) != 2 {
		t.Fatalf("boxes = %v", boxes)
	}
	b0 := boxes[0].(map[string]any)
	if b0["l"] != "person" || !reflect.DeepEqual(b0["b"], []any{0.25, 0.24, 0.37, 0.481}) { // 104/416, 100/416, 154/416, 200/416
		t.Errorf("box = %v", b0)
	}
	// forgotten after 90 s: the person returns as a new event
	handle(testCam, frame, []Object{moved}, t0+61000+95000, size, nil)
	if n := eventCount(testCam); n != 3 {
		t.Fatalf("returning object: %d events", n)
	}
	// low confidence / out of zone detections never create events
	handle(testCam, frame, []Object{{Label: "dog", Score: 0.2, Box: [4]float64{1, 1, 50, 50}}}, t0+400000, size, nil)
	if n := eventCount(testCam); n != 3 {
		t.Fatalf("filtered detection made an event: %d", n)
	}
	// a camera that was switched off is ignored
	handle("cam_ffffffff_2", frame, []Object{person}, t0, size, nil)
	if eventCount("cam_ffffffff_2") != 0 {
		t.Fatal("event for an unknown camera")
	}
	if s := Status(); s.Events != 3 {
		t.Errorf("stats events = %d", s.Events)
	}
}

func TestHandleSavesThumbnailName(t *testing.T) {
	resetDetect(t)
	setupEvents(t)
	var mu sync.Mutex
	var got []string
	saveThumbFn = func(cam string, frame []byte, name string, size int) {
		mu.Lock()
		got = append(got, cam+"/"+name)
		mu.Unlock()
	}
	cam := &detCam{size: 416}
	dmu.Lock()
	cams[testCam] = cam
	dmu.Unlock()
	handle(testCam, fillFrame(416, 50), []Object{{Label: "person", Score: 0.9, Box: [4]float64{1, 1, 50, 80}}}, 1_700_000_000_123, 416, nil)
	if len(got) != 1 || got[0] != testCam+"/1700000000123.jpg" {
		t.Fatalf("thumbs = %v", got)
	}
	if ThumbPath(testCam, "1700000000123.jpg") == "" {
		t.Fatal("thumb name must pass ThumbPath")
	}
}

func installModels(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(AIDir, n), []byte("model"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProfiles(t *testing.T) {
	resetDetect(t)
	if msg := SetProfile("turbo"); msg != "ไม่รู้จักระดับนี้" {
		t.Errorf("unknown: %q", msg)
	}
	if msg := SetProfile("accurate"); msg != "ยังไม่ได้ติดตั้งโมเดลระดับนี้ — รันตัวติดตั้งอีกครั้งเพื่อดาวน์โหลด" {
		t.Errorf("not installed: %q", msg)
	}
	installModels(t, "yolox_tiny.onnx", "yolox_s.onnx", "yolox_nano.onnx")
	if msg := SetProfile("balanced"); msg != "" {
		t.Errorf("same profile: %q", msg)
	}
	st := Status()
	if st.Profile != "balanced" || st.Size != 416 || !st.Profiles["balanced"] || !st.Profiles["fast"] || !st.Profiles["accurate"] || st.Profiles["best"] {
		t.Errorf("status = %+v", st)
	}
	if msg := SetProfile("accurate"); msg != "" {
		t.Fatalf("switch: %q", msg)
	}
	if st := Status(); st.Profile != "accurate" || st.Size != 640 {
		t.Errorf("after switch: %+v", st)
	}
	if msg := SetProfile("fast"); msg != "" {
		t.Fatalf("switch: %q", msg)
	}
	if st := Status(); st.Size != 416 {
		t.Errorf("after switch: %+v", st)
	}
	if p := profiles["best"]; p.File != "yolox_m.onnx" || p.Size != 640 {
		t.Errorf("best = %+v", p)
	}
	if p := profiles["balanced"]; p.File != "yolox_tiny.onnx" || p.Size != 416 {
		t.Errorf("balanced = %+v", p)
	}
}

func TestStatusJSONShapeAndUnavailable(t *testing.T) {
	resetDetect(t) // AIDir is empty: nothing installed
	b, _ := json.Marshal(Status())
	want := `{"profile":"balanced","size":416,"profiles":{"fast":false,"balanced":false,"accurate":false,"best":false},` +
		`"installed":false,"ffmpeg":`
	if !strings.HasPrefix(string(b), want) {
		t.Fatalf("status json = %s", b)
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"error", "cameras", "running", "frames", "analysed", "events", "lastMs", "avgMs"} {
		if _, ok := m[k]; !ok {
			t.Errorf("status lacks %q", k)
		}
	}
	stop, msg := Watch(testCam, testCam+"_sub", func(any) {})
	if stop != nil || msg != "เซิร์ฟเวอร์นี้ยังไม่ได้ติดตั้งส่วน AI (รัน install.sh อีกครั้ง)" {
		t.Errorf("Watch = %v %q", stop == nil, msg)
	}
	// SyncDetect with the AI missing starts nothing
	SyncDetect(map[string]string{testCam: testCam + "_sub"})
	if s := Status(); s.Cameras != 0 {
		t.Errorf("cameras = %d", s.Cameras)
	}
}

func TestPublishFractions(t *testing.T) {
	resetDetect(t)
	const size = 416
	f := fillFrame(size, 114)
	for y := 0; y < 208; y++ { // content 312 x 208
		for x := 0; x < 312; x++ {
			f[(y*size+x)*3+1] = 30
		}
	}
	var got []any
	publish([]func(any){func(m any) { got = append(got, m) }}, testCam, []Object{
		{Label: "car", Score: 0.876, Box: [4]float64{31.2, 20.8, 156, 104}},
		{Label: "person", Score: 0.2, Box: [4]float64{1, 1, 5, 5}}, // filtered
	}, f, size, nil)
	if len(got) != 1 {
		t.Fatal("no message")
	}
	b, _ := json.Marshal(got[0])
	if string(b) != `{"objects":[{"l":"car","s":88,"b":[0.1,0.1,0.5,0.5]}]}` {
		t.Errorf("message = %s", b)
	}
	// no boxes: still a message with an empty list (the viewer clears its boxes)
	got = nil
	publish([]func(any){func(m any) { got = append(got, m) }}, testCam, nil, f, size, nil)
	b, _ = json.Marshal(got[0])
	if string(b) != `{"objects":[]}` {
		t.Errorf("message = %s", b)
	}
}

func TestZoomOf(t *testing.T) {
	resetDetect(t)
	SetZones(map[string]any{
		"small": [][]float64{{0.4, 0.4}, {0.6, 0.4}, {0.6, 0.6}},       // tiny: grown to the minimum size
		"big":   [][]float64{{0.02, 0.02}, {0.98, 0.02}, {0.98, 0.98}}, // covers nearly all: no zoom
		"edge":  [][]float64{{0.9, 0.5}, {1, 0.5}, {1, 0.7}},           // at the border: stays inside 0..1
		"noSub": [][]float64{{0.4, 0.4}, {0.6, 0.4}, {0.6, 0.6}},
	})
	if z := zoomOf("none", "none_sub"); z != nil {
		t.Errorf("no zone: %+v", z)
	}
	if z := zoomOf("big", "big_sub"); z != nil {
		t.Errorf("big zone must not zoom: %+v", z)
	}
	if z := zoomOf("noSub", "noSub"); z != nil {
		t.Errorf("a stream without the _sub name cannot be swapped for _main: %+v", z)
	}
	z := zoomOf("small", "small_sub")
	if z == nil || z.w < 0.25 || z.h < 0.25 || z.x < 0 || z.y < 0 || z.x+z.w > 1 || z.y+z.h > 1 {
		t.Fatalf("small zone: %+v", z)
	}
	e := zoomOf("edge", "edge_sub")
	if e == nil || e.x < 0 || e.x+e.w > 1.0000001 || e.w < 0.25 {
		t.Fatalf("edge zone: %+v", e)
	}
	if got := z.source("small_sub"); got != "small_main" {
		t.Errorf("source = %s", got)
	}
	if (*rect)(nil).source("a_sub") != "a_sub" || (*rect)(nil).filter() != "" {
		t.Error("nil rect must change nothing")
	}
	if f := (&rect{0.25, 0.5, 0.5, 0.25}).filter(); f != "crop=iw*0.5000:ih*0.2500:iw*0.2500:ih*0.5000," {
		t.Errorf("filter = %s", f)
	}
}

// A zoomed picture: boxes are in the zoomed picture, the zone is in the whole picture.
func TestKeepAndPublishWithZoom(t *testing.T) {
	resetDetect(t)
	zoom := &rect{0.5, 0.25, 0.5, 0.5} // right half, middle band
	SetZones(map[string]any{"camZ": [][]float64{{0.6, 0.3}, {0.9, 0.3}, {0.9, 0.7}, {0.6, 0.7}}})
	const w, h = 200, 100
	in := []Object{
		{Label: "person", Score: 0.9, Box: [4]float64{100, 20, 140, 80}}, // centre 0.6 -> 0.8 of the whole, foot 0.8 -> 0.65: inside
		{Label: "person", Score: 0.9, Box: [4]float64{0, 20, 20, 40}},    // 0.05 -> 0.525: left of the zone
	}
	got := keepIn("camZ", in, w, h, zoom)
	if len(got) != 1 || got[0].Box[0] != 100 {
		t.Fatalf("keep = %+v", got)
	}
	const size = 200
	f := fillFrame(size, 30) // content = whole 200x200 square
	var msgs []any
	publish([]func(any){func(m any) { msgs = append(msgs, m) }}, "camZ", []Object{
		{Label: "person", Score: 0.9, Box: [4]float64{100, 40, 140, 160}},
	}, f, size, zoom)
	b, _ := json.Marshal(msgs[0])
	// x: 0.5 + 0.5*0.5 = 0.75 .. 0.5 + 0.7*0.5 = 0.85 ; y: 0.25 + 0.2*0.5 = 0.35 .. 0.25 + 0.8*0.5 = 0.65
	if string(b) != `{"objects":[{"l":"person","s":90,"b":[0.75,0.35,0.85,0.65]}]}` {
		t.Errorf("message = %s", b)
	}
}
