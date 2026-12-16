package media

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// End to end with fake ffmpeg (frames) and the real ai/helper.js running against a fake onnxruntime:
// frames -> motion test -> helper -> tracks -> event on disk; live watch; profile switch; clean stop.
func TestDetectEndToEnd(t *testing.T) {
	node, script := nodeAvailable(t), helperScript(t)
	_ = node
	resetDetect(t)
	setupEvents(t)
	t.Setenv("GIV_AI_HELPER", script)
	mod := filepath.Join(AIDir, "node_modules", "onnxruntime-node")
	os.MkdirAll(mod, 0o755)
	os.WriteFile(filepath.Join(mod, "index.js"), []byte(fakeORT), 0o644)
	installModels(t, "yolox_tiny.onnx", "yolox_s.onnx")
	useFakeFFmpeg(t, "ffmpeg-frames")

	if st := Status(); !st.Installed || !st.FFmpeg || st.Profile != "balanced" {
		t.Fatalf("status = %+v", st)
	}
	SyncDetect(map[string]string{testCam: testCam + "_sub"})
	if st := Status(); st.Cameras != 1 {
		t.Fatalf("cameras = %d", st.Cameras)
	}
	waitFor(t, 30*time.Second, "an event", func() bool { return eventCount(testCam) >= 1 })
	evs := SearchEvents([]string{testCam}, nowMs()-86400000, nowMs()+86400000, nil, 0)
	if len(evs) != 1 {
		t.Fatalf("events = %v", evs)
	}
	labels := evs[0]["labels"].([]any)
	if len(labels) != 2 || labels[0] != "person" || labels[1] != "car" {
		t.Errorf("labels = %v", labels)
	}
	st := Status()
	if st.Frames == 0 || st.Analysed == 0 || st.Events != 1 || st.Running != 1 || st.Error != "" {
		t.Errorf("status = %+v", st)
	}

	// live watch: boxes for viewers; a second viewer shares the session
	msgs := make(chan LiveMessage, 100)
	push := func(m any) { msgs <- m.(LiveMessage) }
	stop1, errMsg := Watch(testCam, testCam+"_sub", push)
	if errMsg != "" {
		t.Fatal(errMsg)
	}
	stop2, errMsg := Watch(testCam, testCam+"_sub", func(any) {})
	if errMsg != "" {
		t.Fatal(errMsg)
	}
	select {
	case m := <-msgs:
		if len(m.Objects) != 2 || m.Objects[0].L != "person" || m.Objects[0].S != 90 {
			t.Errorf("live message = %+v", m)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("no live message")
	}
	// limit of live cameras
	s3, e3 := Watch("cam_aaaaaaaa_1", "x", push)
	s4, e4 := Watch("cam_bbbbbbbb_1", "x", push)
	if (s3 == nil) == (s4 == nil) && e3 == "" && e4 == "" {
		t.Error("only two live cameras are allowed")
	}
	if e := e3 + e4; e != "เปิด AI สดพร้อมกันได้ 2 กล้อง ปิดกล้องอื่นก่อน" {
		t.Errorf("limit message = %q", e)
	}
	for _, s := range []func(){s3, s4} {
		if s != nil {
			s()
		}
	}
	stop1()
	stop1() // idempotent
	dmu.Lock()
	n := len(liveSessions)
	dmu.Unlock()
	if n != 1 {
		t.Errorf("session must live while a viewer remains: %d", n)
	}
	stop2()
	dmu.Lock()
	n = len(liveSessions)
	dmu.Unlock()
	if n != 0 {
		t.Errorf("sessions left: %d", n)
	}

	// profile switch: 640 model, detectors restart with the new frame size and keep producing events
	before := eventCount(testCam)
	if msg := SetProfile("accurate"); msg != "" {
		t.Fatal(msg)
	}
	if st := Status(); st.Cameras != 0 || st.Profile != "accurate" || st.Size != 640 {
		t.Errorf("after switch = %+v", st)
	}
	SyncDetect(map[string]string{testCam: testCam + "_sub"})
	waitFor(t, 30*time.Second, "an event after the switch", func() bool { return eventCount(testCam) > before })

	start := time.Now()
	StopDetect()
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("stop took %v", d)
	}
	if _, err := os.Stat(filepath.Join(AIDir, "released.txt")); err != nil {
		t.Errorf("helper did not release the session before exit: %v", err)
	}
	if st := Status(); st.Cameras != 0 {
		t.Errorf("cameras after stop = %d", st.Cameras)
	}
}
