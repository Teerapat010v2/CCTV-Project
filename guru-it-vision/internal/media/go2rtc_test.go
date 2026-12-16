package media

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"sync"
	"testing"
)

// fakeGo2rtc is a minimal go2rtc stream API.
type fakeGo2rtc struct {
	mu      sync.Mutex
	streams map[string][]string
	log     []string
	failPut bool
	persist bool // PUT answers 500 but still creates the stream
}

func (f *fakeGo2rtc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path != "/api/streams" {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	switch r.Method {
	case "GET":
		out := map[string]any{}
		for k, v := range f.streams {
			out[k] = map[string]any{"producers": v}
		}
		json.NewEncoder(w).Encode(out)
	case "PUT":
		f.log = append(f.log, "PUT "+q.Get("name"))
		if f.failPut {
			if f.persist {
				f.streams[q.Get("name")] = q["src"]
			}
			http.Error(w, "save failed", 500)
			return
		}
		f.streams[q.Get("name")] = q["src"]
	case "DELETE":
		f.log = append(f.log, "DELETE "+q.Get("src"))
		delete(f.streams, q.Get("src"))
	}
}

func setupGo2rtc(t *testing.T) *fakeGo2rtc {
	t.Helper()
	f := &fakeGo2rtc{streams: map[string][]string{}}
	srv := httptest.NewServer(f)
	old := BASE
	BASE = srv.URL
	g2Mu.Lock()
	applied = map[string]string{}
	g2Mu.Unlock()
	t.Cleanup(func() { srv.Close(); BASE = old })
	return f
}

func (f *fakeGo2rtc) names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n []string
	for k := range f.streams {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

func TestSyncStreams(t *testing.T) {
	f := setupGo2rtc(t)
	f.streams["other"] = []string{"x"}       // not ours: never touched
	f.streams["cam_stale_1"] = []string{"y"} // ours but no longer wanted
	f.streams["cam_keep_1"] = []string{"old"}
	tricky := "rtsp://admin:p&ss+w ord=1@10.0.0.5:554/Streaming/Channels/101?x=1&y=2"
	desired := map[string][]string{
		"cam_new_1":     {tricky},
		"cam_new_1_sub": {"rtsp://a/1", "ffmpeg:rtsp://a/1#video=h264"},
		"cam_keep_1":    {"new"},
	}
	if !Alive() {
		t.Fatal("go2rtc should be alive")
	}
	SyncStreams(desired)
	want := []string{"cam_keep_1", "cam_new_1", "cam_new_1_sub", "other"}
	if got := f.names(); !reflect.DeepEqual(got, want) {
		t.Fatalf("streams = %v, want %v", got, want)
	}
	f.mu.Lock()
	if !reflect.DeepEqual(f.streams["cam_new_1"], []string{tricky}) {
		t.Errorf("source was mangled in transit: %q", f.streams["cam_new_1"])
	}
	if !reflect.DeepEqual(f.streams["cam_new_1_sub"], []string{"rtsp://a/1", "ffmpeg:rtsp://a/1#video=h264"}) {
		t.Errorf("multi source = %q", f.streams["cam_new_1_sub"])
	}
	if !reflect.DeepEqual(f.streams["cam_keep_1"], []string{"new"}) {
		t.Errorf("changed stream was not replaced: %q", f.streams["cam_keep_1"])
	}
	f.log = nil
	f.mu.Unlock()

	// unchanged wish: streams that exist and match what we pushed are not touched again
	SyncStreams(map[string][]string{"cam_new_1": {tricky}, "cam_new_1_sub": {"rtsp://a/1", "ffmpeg:rtsp://a/1#video=h264"}, "cam_keep_1": {"new"}})
	f.mu.Lock()
	if len(f.log) != 0 {
		t.Errorf("redundant calls: %v", f.log)
	}
	f.mu.Unlock()
	// a stream that vanished from go2rtc is pushed again
	f.mu.Lock()
	delete(f.streams, "cam_new_1")
	f.mu.Unlock()
	SyncStreams(map[string][]string{"cam_new_1": {tricky}})
	if got := f.names(); !reflect.DeepEqual(got, []string{"cam_new_1", "other"}) {
		t.Errorf("streams = %v", got)
	}
}

func TestSyncStreamsAcceptsStreamThatExistsAfterFailedSave(t *testing.T) {
	f := setupGo2rtc(t)
	f.failPut, f.persist = true, true
	SyncStreams(map[string][]string{"cam_a_1": {"rtsp://a"}})
	g2Mu.Lock()
	_, ok := applied["cam_a_1"]
	g2Mu.Unlock()
	if !ok {
		t.Error("stream exists in go2rtc, so it must count as applied")
	}
	f.mu.Lock()
	f.log = nil
	f.mu.Unlock()
	SyncStreams(map[string][]string{"cam_a_1": {"rtsp://a"}})
	f.mu.Lock()
	n := len(f.log)
	f.mu.Unlock()
	if n != 0 {
		t.Errorf("should not retry: %v", f.log)
	}
}

func TestSyncStreamsFailureNotApplied(t *testing.T) {
	f := setupGo2rtc(t)
	f.failPut = true
	SyncStreams(map[string][]string{"cam_a_1": {"rtsp://a"}})
	g2Mu.Lock()
	_, ok := applied["cam_a_1"]
	g2Mu.Unlock()
	if ok {
		t.Error("must not be marked applied")
	}
	f.failPut = false
	SyncStreams(map[string][]string{"cam_a_1": {"rtsp://a"}})
	if got := f.names(); !reflect.DeepEqual(got, []string{"cam_a_1"}) {
		t.Errorf("retry failed: %v", got)
	}
}

func TestAliveAndDeadGo2rtc(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	old := BASE
	defer func() { BASE = old }()
	BASE = srv.URL
	if Alive() {
		t.Error("404 on /api/streams is not alive")
	}
	srv.Close()
	if Alive() {
		t.Error("closed server is not alive")
	}
	SyncStreams(map[string][]string{"cam_a_1": {"x"}}) // must not panic or hang
	if g := BASE; g == "" {
		t.Fail()
	}
}

func TestEncodeURIComponent(t *testing.T) {
	if got := encodeURIComponent("a b&c=d+e/é"); got != "a%20b%26c%3Dd%2Be%2F%C3%A9" {
		t.Errorf("got %q", got)
	}
}
