package media

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWarmerConnectsAndDisconnects(t *testing.T) {
	var open, total atomic.Int32
	var mu sync.Mutex
	srcs := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/stream.mp4" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		srcs[r.URL.Query().Get("src")] = true
		mu.Unlock()
		open.Add(1)
		total.Add(1)
		defer open.Add(-1)
		w.Header().Set("Content-Type", "video/mp4")
		fl := w.(http.Flusher)
		for {
			if _, err := w.Write(make([]byte, 1024)); err != nil {
				return
			}
			fl.Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}))
	defer srv.Close()

	SyncWarmer(srv.URL, []string{"cam_a_1_sub", "cam_b_1_sub"})
	waitFor(t, 5*time.Second, "two connections", func() bool { return open.Load() == 2 })
	SyncWarmer(srv.URL, []string{"cam_a_1_sub", "cam_b_1_sub"}) // no change: no new connections
	time.Sleep(100 * time.Millisecond)
	if total.Load() != 2 {
		t.Errorf("total connections = %d", total.Load())
	}
	SyncWarmer(srv.URL, []string{"cam_a_1_sub"})
	waitFor(t, 5*time.Second, "one connection", func() bool { return open.Load() == 1 })
	StopWarmer()
	waitFor(t, 5*time.Second, "no connections", func() bool { return open.Load() == 0 })
	mu.Lock()
	if !srcs["cam_a_1_sub"] || !srcs["cam_b_1_sub"] {
		t.Errorf("srcs = %v", srcs)
	}
	mu.Unlock()
	warmMu.Lock()
	n := len(warmWorkers)
	warmMu.Unlock()
	if n != 0 {
		t.Errorf("%d workers left", n)
	}
}

func TestWarmerBacksOffOnError(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "no", 500)
	}))
	defer srv.Close()
	SyncWarmer(srv.URL, []string{"cam_a_1_sub"})
	waitFor(t, 3*time.Second, "first try", func() bool { return hits.Load() >= 1 })
	time.Sleep(300 * time.Millisecond)
	StopWarmer()
	if hits.Load() != 1 {
		t.Errorf("hits = %d, a failing stream must be retried only after 30 s", hits.Load())
	}
}
