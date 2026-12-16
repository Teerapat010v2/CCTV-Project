package media

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const testCam = "cam_0123abcd_1"

func setupRec(t *testing.T) string {
	t.Helper()
	oldDir, oldRoot, oldDS := RecDir, AllowRootDisk, diskSpaceFn
	RecDir, AllowRootDisk = t.TempDir(), true
	diskSpaceFn = func() DiskSpaceInfo { return DiskSpaceInfo{Total: 1 << 40, Free: 1 << 39} }
	usageMu.Lock()
	usageCache = nil
	usageMu.Unlock()
	t.Cleanup(func() {
		StopRecorders()
		RecDir, AllowRootDisk, diskSpaceFn = oldDir, oldRoot, oldDS
	})
	return RecDir
}

func writeSeg(t *testing.T, cam, name string, size int, mtime time.Time) string {
	t.Helper()
	dir := filepath.Join(RecDir, cam)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return p
}

func ms(s string) int64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t.UnixMilli()
}

func TestSegments(t *testing.T) {
	setupRec(t)
	t0 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	writeSeg(t, testCam, "20240101-000000.mp4", 2048, t0.Add(300*time.Second))
	writeSeg(t, testCam, "20240101-000500.mp4", 100, t0.Add(600*time.Second))                 // too small: still being created
	writeSeg(t, testCam, "20240101-001000.mp4", 5000, t0.Add(10*time.Minute+400*time.Second)) // mtime later than the segment length
	writeSeg(t, testCam, "20240101-003000.mp4", 5000, t0.Add(31*time.Minute))                 // outside the range
	writeSeg(t, testCam, "notes.mp4", 5000, t0)
	writeSeg(t, testCam, "20240101-0000.mp4", 5000, t0)
	writeSeg(t, testCam, "20240101-000000.mp4.tmp", 5000, t0)

	got := Segments(testCam, ms("2024-01-01T00:00:00Z"), ms("2024-01-01T00:20:00Z"))
	if len(got) != 2 {
		t.Fatalf("segments = %+v", got)
	}
	if got[0].Name != "20240101-000000.mp4" || got[0].Start != ms("2024-01-01T00:00:00Z") || got[0].End != ms("2024-01-01T00:05:00Z") || got[0].Size != 2048 {
		t.Errorf("first = %+v", got[0])
	}
	// end is capped at start + SEGMENT_SEC + 60 s
	if got[1].Name != "20240101-001000.mp4" || got[1].End != ms("2024-01-01T00:16:00Z") {
		t.Errorf("second = %+v", got[1])
	}
	b, _ := json.Marshal(got[0])
	if string(b) != `{"name":"20240101-000000.mp4","start":1704067200000,"end":1704067500000,"size":2048}` {
		t.Errorf("json = %s", b)
	}
	// a segment that ended before the range is skipped, a range before every start gives nothing
	if s := Segments(testCam, ms("2024-01-01T00:06:00Z"), ms("2024-01-01T00:07:00Z")); len(s) != 0 {
		t.Errorf("expected none, got %+v", s)
	}
	if s := Segments(testCam, ms("2023-12-31T00:00:00Z"), ms("2023-12-31T01:00:00Z")); s == nil || len(s) != 0 {
		t.Errorf("expected empty non-nil, got %#v", s)
	}
	for _, bad := range []string{"../etc", "cam_0123abcd", "cam_0123ABCD_1", testCam + "/..", ""} {
		if s := Segments(bad, 0, 1<<50); len(s) != 0 {
			t.Errorf("Segments(%q) = %v", bad, s)
		}
	}
}

func TestFilePathRejectsTraversal(t *testing.T) {
	setupRec(t)
	ok := FilePath(testCam, "20240101-000000.mp4")
	if ok != filepath.Join(RecDir, testCam, "20240101-000000.mp4") {
		t.Fatalf("path = %q", ok)
	}
	bad := [][2]string{
		{testCam, "../20240101-000000.mp4"}, {testCam, "..\\20240101-000000.mp4"}, {testCam, "a/20240101-000000.mp4"},
		{testCam, "20240101-000000.mp4\n"}, {testCam, "20240101-000000.mp4.x"}, {testCam, ""},
		{"..", "20240101-000000.mp4"}, {"cam_0123abcd_1/../cam_0123abcd_2", "20240101-000000.mp4"},
		{"cam_0123abcd_123", "20240101-000000.mp4"}, {"cam_0123abcg_1", "20240101-000000.mp4"}, {testCam + "\n", "20240101-000000.mp4"},
	}
	for _, c := range bad {
		if p := FilePath(c[0], c[1]); p != "" {
			t.Errorf("FilePath(%q,%q) = %q, want empty", c[0], c[1], p)
		}
	}
}

func TestCleanupRetention(t *testing.T) {
	setupRec(t)
	now := time.Now().UTC()
	name := func(d time.Time) string { return d.Format("20060102-150405") + ".mp4" }
	old1 := name(now.Add(-10 * 24 * time.Hour))
	old2 := name(now.Add(-3 * 24 * time.Hour))
	new1 := name(now.Add(-24 * time.Hour))
	new2 := name(now.Add(-time.Hour))
	other := "cam_ffffffff_2"
	for _, c := range []string{testCam, other} {
		for _, n := range []string{old1, old2, new1, new2} {
			writeSeg(t, c, n, 2000, now)
		}
	}
	writeSeg(t, testCam, "readme.txt", 10, now)
	writeSeg(t, "not_a_cam", old1, 10, now)
	if n := CleanupRecordings(2, DefaultReserveBytes); n != 4 {
		t.Fatalf("removed %d, want 4", n)
	}
	for _, c := range []string{testCam, other} {
		got := listFiles(c)
		if len(got) != 2 || got[0] != new1 || got[1] != new2 {
			t.Errorf("%s left %v", c, got)
		}
	}
	if _, err := os.Stat(filepath.Join(RecDir, testCam, "readme.txt")); err != nil {
		t.Error("non-recording file must be left alone")
	}
	if _, err := os.Stat(filepath.Join(RecDir, "not_a_cam", old1)); err != nil {
		t.Error("folders that are not camera folders must be left alone")
	}
}

func TestCleanupFreeSpace(t *testing.T) {
	setupRec(t)
	now := time.Now().UTC()
	name := func(h int) string { return now.Add(-time.Duration(h)*time.Hour).Format("20060102-150405") + ".mp4" }
	other := "cam_ffffffff_2"
	// 8 files of 10000 bytes, oldest first: cam A has hours 8,6,4,2 and cam B 7,5,3,1
	for i, h := range []int{8, 6, 4, 2} {
		_ = i
		writeSeg(t, testCam, name(h), 10000, now)
	}
	for _, h := range []int{7, 5, 3, 1} {
		writeSeg(t, other, name(h), 10000, now)
	}
	// total 1 MB: reserve = max(minimum, 5 %) = 50000; free 0 -> need 50000 -> five oldest files go
	diskSpaceFn = func() DiskSpaceInfo { return DiskSpaceInfo{Total: 1_000_000, Free: 0} }
	if n := CleanupRecordings(30, 1000); n != 5 {
		t.Fatalf("removed %d, want 5", n)
	}
	if a, b := listFiles(testCam), listFiles(other); len(a) != 1 || len(b) != 2 || a[0] != name(2) || b[0] != name(3) {
		t.Fatalf("left %v %v", a, b)
	}
	// the two newest files are never deleted, however full the disk is
	if n := CleanupRecordings(30, 1<<40); n != 1 {
		t.Fatalf("second pass removed %d, want 1 (keeps the two newest)", n)
	}
	if len(listFiles(testCam))+len(listFiles(other)) != 2 {
		t.Fatal("two files must remain")
	}
	// plenty of space: nothing removed
	diskSpaceFn = func() DiskSpaceInfo { return DiskSpaceInfo{Total: 1_000_000, Free: 900_000} }
	if n := CleanupRecordings(30, 1000); n != 0 {
		t.Fatalf("removed %d with free disk", n)
	}
}

func TestRecorderStatusShape(t *testing.T) {
	setupRec(t)
	t0 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	writeSeg(t, testCam, "20240101-000000.mp4", 3000, t0)
	writeSeg(t, testCam, "20240101-000500.mp4", 4000, t0)
	writeSeg(t, "cam_ffffffff_2", "20240101-000500.mp4", 1, t0)
	os.Remove(filepath.Join(RecDir, "cam_ffffffff_2", "20240101-000500.mp4"))
	b, err := json.Marshal(RecorderStatus())
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"dir", "ffmpeg", "disk", "total", "free", "recordingBytes", "segmentSeconds", "recorders", "usage"} {
		if _, ok := m[k]; !ok {
			t.Errorf("status lacks %q: %s", k, b)
		}
	}
	if m["segmentSeconds"].(float64) != 300 || m["recordingBytes"].(float64) != 7000 {
		t.Errorf("status = %s", b)
	}
	if r, ok := m["recorders"].(map[string]any); !ok || len(r) != 0 {
		t.Errorf("recorders must be an empty object: %s", b)
	}
	u := m["usage"].(map[string]any)[testCam].(map[string]any)
	if u["bytes"].(float64) != 7000 || u["files"].(float64) != 2 || u["oldest"].(float64) != float64(t0.UnixMilli()) {
		t.Errorf("usage = %v", u)
	}
	if e := m["usage"].(map[string]any)["cam_ffffffff_2"].(map[string]any); e["oldest"] != nil || e["newest"] != nil {
		t.Errorf("empty camera must have null oldest/newest: %v", e)
	}
	if d := m["disk"].(map[string]any); d["ok"] != true || len(d) != 1 {
		t.Errorf("disk = %v", d)
	}
}

func TestDiskCheck(t *testing.T) {
	setupRec(t)
	// not writable: RecDir is below a regular file
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o644)
	RecDir = filepath.Join(f, "rec")
	if dc := diskCheck(); dc.OK || !strings.HasPrefix(dc.Reason, "เขียนโฟลเดอร์บันทึก ") || !strings.HasSuffix(dc.Reason, " ไม่ได้") {
		t.Errorf("diskCheck = %+v", dc)
	}
	RecDir = t.TempDir()
	AllowRootDisk = false
	if runtime.GOOS == "windows" {
		t.Setenv("SystemDrive", filepath.VolumeName(RecDir))
		if dc := diskCheck(); dc.OK || !strings.HasPrefix(dc.Reason, "ยังไม่ได้ต่อฮาร์ดดิสก์สำหรับบันทึก") {
			t.Errorf("system disk must be refused: %+v", dc)
		}
		t.Setenv("SystemDrive", "Q:")
		if dc := diskCheck(); !dc.OK {
			t.Errorf("other drive must be accepted: %+v", dc)
		}
	}
	AllowRootDisk = true
	if dc := diskCheck(); !dc.OK {
		t.Errorf("allowed root disk: %+v", dc)
	}
}

func useFakeFFmpeg(t *testing.T, mode string) {
	t.Helper()
	old := FFMPEG
	FFMPEG = os.Args[0]
	t.Setenv("MEDIA_FAKE", mode)
	resetFFmpegCache()
	t.Cleanup(func() { FFMPEG = old; resetFFmpegCache() })
}

func fileMod(p string) time.Time {
	st, err := os.Stat(p)
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

func recState(id string) (string, string) {
	recMu.Lock()
	defer recMu.Unlock()
	if j := jobs[id]; j != nil {
		return j.state, j.errText
	}
	return "", ""
}

// assertStopped checks the fake ffmpeg no longer writes its heartbeat.
func assertStopped(t *testing.T, hb string) {
	t.Helper()
	time.Sleep(600 * time.Millisecond) // let a late write land
	m1 := fileMod(hb)
	time.Sleep(500 * time.Millisecond)
	if m2 := fileMod(hb); !m2.Equal(m1) {
		t.Fatal("ffmpeg child is still running after stop (orphaned process)")
	}
}

func TestRecorderLifecycleAndKill(t *testing.T) {
	setupRec(t)
	useFakeFFmpeg(t, "ffmpeg")
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("MEDIA_FAKE_ARGS", argsFile)
	SyncRecorders(map[string]RecWant{testCam: {Src: "cam_0123abcd_1", Codec: "H265"}})
	hb := filepath.Join(RecDir, testCam, "heartbeat")
	waitFor(t, 5*time.Second, "recorder heartbeat", func() bool { return fileMod(hb) != time.Time{} })
	if s, _ := recState(testCam); s != "recording" {
		t.Fatalf("state = %q", s)
	}
	args, _ := os.ReadFile(argsFile)
	for _, want := range []string{"rtsp://127.0.0.1:18554/cam_0123abcd_1", "-tag:v\nhvc1", "-segment_time\n300", "-c\ncopy", "-an", "movflags=+frag_keyframe+empty_moov+default_base_moof", "%Y%m%d-%H%M%S.mp4"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("ffmpeg args lack %q:\n%s", want, args)
		}
	}
	st := RecorderStatus()
	if info := st.Recorders[testCam]; info.State != "recording" || info.Since == 0 {
		t.Errorf("status recorder = %+v", info)
	}
	// same wish again: nothing restarts
	SyncRecorders(map[string]RecWant{testCam: {Src: "cam_0123abcd_1", Codec: "H265"}})
	// no longer wanted: stopped and process gone
	SyncRecorders(nil)
	if s, _ := recState(testCam); s != "" {
		t.Fatalf("job still registered: %q", s)
	}
	assertStopped(t, hb)
}

func TestRecorderStopAllKills(t *testing.T) {
	setupRec(t)
	useFakeFFmpeg(t, "ffmpeg")
	SyncRecorders(map[string]RecWant{testCam: {Src: "a"}, "cam_ffffffff_2": {Src: "b"}})
	hb := filepath.Join(RecDir, testCam, "heartbeat")
	hb2 := filepath.Join(RecDir, "cam_ffffffff_2", "heartbeat")
	waitFor(t, 5*time.Second, "heartbeats", func() bool { return !fileMod(hb).IsZero() && !fileMod(hb2).IsZero() })
	StopRecorders()
	assertStopped(t, hb)
	assertStopped(t, hb2)
}

func TestRecorderParentContextKills(t *testing.T) {
	setupRec(t)
	useFakeFFmpeg(t, "ffmpeg")
	ctx, cancel := context.WithCancel(context.Background())
	SetContext(ctx)
	defer SetContext(context.Background())
	SyncRecorders(map[string]RecWant{testCam: {Src: "a"}})
	hb := filepath.Join(RecDir, testCam, "heartbeat")
	waitFor(t, 5*time.Second, "heartbeat", func() bool { return !fileMod(hb).IsZero() })
	cancel()
	assertStopped(t, hb)
}

func TestRecorderRestartsChangedSource(t *testing.T) {
	setupRec(t)
	useFakeFFmpeg(t, "ffmpeg")
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("MEDIA_FAKE_ARGS", argsFile)
	SyncRecorders(map[string]RecWant{testCam: {Src: "first"}})
	waitFor(t, 5*time.Second, "first args", func() bool { b, _ := os.ReadFile(argsFile); return strings.Contains(string(b), "/first") })
	SyncRecorders(map[string]RecWant{testCam: {Src: "second"}})
	waitFor(t, 5*time.Second, "second args", func() bool { b, _ := os.ReadFile(argsFile); return strings.Contains(string(b), "/second") })
}

func TestRecorderExitReportsError(t *testing.T) {
	setupRec(t)
	useFakeFFmpeg(t, "ffmpeg-exit")
	SyncRecorders(map[string]RecWant{testCam: {Src: "x"}})
	waitFor(t, 5*time.Second, "error state", func() bool { s, _ := recState(testCam); return s == "error" })
	if _, msg := recState(testCam); msg != "boom: connection refused" {
		t.Errorf("error = %q", msg)
	}
	recMu.Lock()
	r := jobs[testCam].restarts
	recMu.Unlock()
	if r != 1 {
		t.Errorf("restarts = %d", r)
	}
}

func TestRecorderWaitsWhenFFmpegMissing(t *testing.T) {
	setupRec(t)
	old := FFMPEG
	FFMPEG = "definitely-not-an-ffmpeg-binary"
	resetFFmpegCache()
	defer func() { FFMPEG = old; resetFFmpegCache() }()
	SyncRecorders(map[string]RecWant{testCam: {Src: "x"}})
	if s, msg := recState(testCam); s != "waiting" || msg != "ยังไม่ได้ติดตั้ง FFmpeg (sudo apt install ffmpeg)" {
		t.Errorf("state %q %q", s, msg)
	}
	if st := RecorderStatus(); st.FFmpeg {
		t.Error("ffmpeg must be reported missing")
	}
}

func TestRecorderWaitsWithoutDisk(t *testing.T) {
	setupRec(t)
	useFakeFFmpeg(t, "ffmpeg")
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o644)
	RecDir = filepath.Join(f, "rec")
	SyncRecorders(map[string]RecWant{testCam: {Src: "x"}})
	if s, msg := recState(testCam); s != "waiting" || !strings.HasPrefix(msg, "เขียนโฟลเดอร์บันทึก") {
		t.Errorf("state %q %q", s, msg)
	}
}

func TestWatchdogKillsStalledRecorder(t *testing.T) {
	setupRec(t)
	useFakeFFmpeg(t, "ffmpeg")
	SyncRecorders(map[string]RecWant{testCam: {Src: "x"}})
	hb := filepath.Join(RecDir, testCam, "heartbeat")
	waitFor(t, 5*time.Second, "heartbeat", func() bool { return !fileMod(hb).IsZero() })
	// young recorder: left alone
	Watchdog()
	time.Sleep(200 * time.Millisecond)
	if s, _ := recState(testCam); s != "recording" {
		t.Fatalf("young recorder was touched: %q", s)
	}
	// old recorder that has written nothing (no segment files) for 2 minutes: killed
	recMu.Lock()
	jobs[testCam].startedAt = time.Now().Add(-5 * time.Minute)
	recMu.Unlock()
	Watchdog()
	waitFor(t, 5*time.Second, "restart state", func() bool { s, _ := recState(testCam); return s == "error" })
}
