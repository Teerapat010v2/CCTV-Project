package media

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"giv/internal/store"
)

func setupEvents(t *testing.T) string {
	t.Helper()
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	return store.DataDir
}

func evAt(t int64, labels ...string) Event {
	return Event{T: t, Labels: labels, Counts: map[string]int{labels[0]: 1}, Score: 80,
		Boxes: []EventBox{{L: labels[0], B: [4]float64{0.1, 0.2, 0.3, 0.4}}}, Thumb: "x.jpg"}
}

func TestEventsAddSearch(t *testing.T) {
	dir := setupEvents(t)
	cam := testCam
	day1 := ms("2024-03-01T23:59:00Z")
	day2 := ms("2024-03-02T00:01:00Z")
	day3 := ms("2024-03-03T12:00:00Z")
	for _, e := range []Event{evAt(day1, "person"), evAt(day2, "car"), evAt(day3, "person", "dog")} {
		if err := AddEvent(cam, e); err != nil {
			t.Fatal(err)
		}
	}
	AddEvent("cam_ffffffff_2", evAt(day2+1000, "person"))
	// on-disk layout: events/<cam>/<UTC day>.jsonl, one JSON line each
	b, err := os.ReadFile(filepath.Join(dir, "events", cam, "20240302.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(b), "\n") || strings.Count(string(b), "\n") != 1 {
		t.Fatalf("file = %q", b)
	}
	var back map[string]any
	_ = json.Unmarshal(b, &back)
	for _, k := range []string{"t", "labels", "counts", "score", "boxes", "thumb"} {
		if _, ok := back[k]; !ok {
			t.Errorf("event lacks %q: %s", k, b)
		}
	}

	from, to := ms("2024-03-01T00:00:00Z"), ms("2024-03-04T00:00:00Z")
	all := SearchEvents([]string{cam, "cam_ffffffff_2"}, from, to, nil, 0)
	if len(all) != 4 {
		t.Fatalf("got %d events", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i]["t"].(float64) > all[i-1]["t"].(float64) {
			t.Fatal("not newest first")
		}
	}
	if all[0]["cam"] != cam || all[0]["t"].(float64) != float64(day3) {
		t.Errorf("first = %v", all[0])
	}
	// labels filter, limit, camera isolation, range is [from, to)
	if got := SearchEvents([]string{cam}, from, to, []string{"dog", "car"}, 0); len(got) != 2 {
		t.Errorf("label filter: %d", len(got))
	}
	if got := SearchEvents([]string{cam}, from, to, nil, 2); len(got) != 2 {
		t.Errorf("limit: %d", len(got))
	}
	if got := SearchEvents([]string{cam}, day2, day3, nil, 0); len(got) != 1 || got[0]["t"].(float64) != float64(day2) {
		t.Errorf("range: %v", got)
	}
	if got := SearchEvents([]string{cam}, day1, day2, nil, 0); len(got) != 1 {
		t.Errorf("to is exclusive: %v", got)
	}
	if got := SearchEvents([]string{"../evil", "not a cam"}, from, to, nil, 0); len(got) != 0 {
		t.Errorf("invalid cameras must be skipped: %v", got)
	}
	if err := AddEvent("../evil", evAt(day1, "person")); err == nil {
		t.Error("AddEvent must reject an invalid camera id")
	}
}

func TestEventsReadsNodeFilesAndKeepsUnknownFields(t *testing.T) {
	dir := setupEvents(t)
	cam := testCam
	if err := os.MkdirAll(filepath.Join(dir, "events", cam), 0o700); err != nil {
		t.Fatal(err)
	}
	t1 := ms("2024-03-02T10:00:00Z")
	lines := `{"t":` + itoa(t1) + `,"labels":["person"],"counts":{"person":2},"score":77,"boxes":[{"l":"person","b":[0.1,0.2,0.3,0.4]}],"thumb":"` + itoa(t1) + `.jpg","extra":{"k":1}}` + "\n" +
		"this is not json\n\n" +
		`{"t":` + itoa(t1+1000) + `,"labels":"oops"}` + "\n" + // malformed labels: never matches a filter
		`{"t":"bad"}` + "\n"
	os.WriteFile(filepath.Join(dir, "events", cam, "20240302.jsonl"), []byte(lines), 0o600)
	got := SearchEvents([]string{cam}, ms("2024-03-02T00:00:00Z"), ms("2024-03-03T00:00:00Z"), nil, 0)
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	if got[1]["extra"].(map[string]any)["k"].(float64) != 1 || got[1]["score"].(float64) != 77 {
		t.Errorf("unknown fields lost: %v", got[1])
	}
	if got := SearchEvents([]string{cam}, ms("2024-03-02T00:00:00Z"), ms("2024-03-03T00:00:00Z"), []string{"person"}, 0); len(got) != 1 {
		t.Errorf("label filter on malformed line: %v", got)
	}
	// and the JSON that goes back to the web UI keeps the integer time
	b, _ := json.Marshal(got[1])
	if !strings.Contains(string(b), `"t":`+itoa(t1)+`,`) {
		t.Errorf("json = %s", b)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestThumbPath(t *testing.T) {
	dir := setupEvents(t)
	if p := ThumbPath(testCam, "1709377200000.jpg"); p != filepath.Join(dir, "events", testCam, "1709377200000.jpg") {
		t.Errorf("path = %q", p)
	}
	for _, c := range [][2]string{
		{testCam, "../1709377200000.jpg"}, {testCam, "1709377200000.jpg/"}, {testCam, "170937720000.jpg"},
		{testCam, "17093772000000.jpg"}, {testCam, "1709377200000.png"}, {testCam, "1709377200000.jpg\n"},
		{"..", "1709377200000.jpg"}, {testCam + "/..", "1709377200000.jpg"}, {"", ""},
	} {
		if p := ThumbPath(c[0], c[1]); p != "" {
			t.Errorf("ThumbPath(%q,%q) = %q", c[0], c[1], p)
		}
	}
}

func TestCleanupEvents(t *testing.T) {
	dir := setupEvents(t)
	cam := testCam
	cd := filepath.Join(dir, "events", cam)
	os.MkdirAll(cd, 0o700)
	now := time.Now().UTC()
	put := func(name string) { os.WriteFile(filepath.Join(cd, name), []byte("x"), 0o600) }
	oldDay := now.Add(-10 * 24 * time.Hour)
	newDay := now.Add(-1 * 24 * time.Hour)
	put(oldDay.Format("20060102") + ".jsonl")
	put(newDay.Format("20060102") + ".jsonl")
	put(itoa(oldDay.UnixMilli()) + ".jpg")
	var fresh []string
	for i := 0; i < 5; i++ {
		n := itoa(now.Add(-time.Duration(5-i)*time.Hour).UnixMilli()) + ".jpg"
		fresh = append(fresh, n)
		put(n)
	}
	put("keep.txt")
	os.MkdirAll(filepath.Join(dir, "events", "not_a_cam"), 0o700)
	put2 := filepath.Join(dir, "events", "not_a_cam", oldDay.Format("20060102")+".jsonl")
	os.WriteFile(put2, nil, 0o600)

	CleanupEvents(3, 3) // keep 3 days, at most 3 snapshots
	left := map[string]bool{}
	ents, _ := os.ReadDir(cd)
	for _, e := range ents {
		left[e.Name()] = true
	}
	want := []string{newDay.Format("20060102") + ".jsonl", fresh[2], fresh[3], fresh[4], "keep.txt"}
	if len(left) != len(want) {
		t.Fatalf("left %v", left)
	}
	for _, w := range want {
		if !left[w] {
			t.Errorf("%s was removed", w)
		}
	}
	if _, err := os.Stat(put2); err != nil {
		t.Error("folder that is not a camera must be untouched")
	}
	CleanupEvents(3, 5000) // idempotent; missing dir is fine
	os.RemoveAll(filepath.Join(dir, "events"))
	CleanupEvents(3, 5000)
}
