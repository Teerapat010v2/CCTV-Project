package media

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Keeps the live (SD) stream of every camera connected inside go2rtc, so opening Live view does not
// wait for go2rtc to dial the camera first. It reads go2rtc's local MP4 stream and discards the
// bytes (port of server/warmer.js).

type warmWorker struct {
	cancel context.CancelFunc
}

var (
	warmMu      sync.Mutex
	warmWorkers = map[string]*warmWorker{}
	warmWG      sync.WaitGroup
	warmHTTP    = &http.Client{} // no timeout: the stream is endless
)

func warmLoop(ctx context.Context, base, name string) {
	defer warmWG.Done()
	target := base + "/api/stream.mp4?src=" + url.QueryEscape(name)
	for {
		delay := warmOnce(ctx, target)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// warmOnce streams until it ends and returns how long to wait before reconnecting.
func warmOnce(ctx context.Context, target string) time.Duration {
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return 15 * time.Second
	}
	res, err := warmHTTP.Do(req)
	if err != nil {
		return 15 * time.Second
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return 30 * time.Second
	}
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		return 10 * time.Second
	}
	return 5 * time.Second
}

// SyncWarmer keeps one discard-reader per stream name connected to go2rtc at base.
func SyncWarmer(base string, names []string) {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	warmMu.Lock()
	defer warmMu.Unlock()
	for name, w := range warmWorkers {
		if !want[name] {
			w.cancel()
			delete(warmWorkers, name)
		}
	}
	for name := range want {
		if _, ok := warmWorkers[name]; ok {
			continue
		}
		ctx, cancel := context.WithCancel(parentCtx())
		warmWorkers[name] = &warmWorker{cancel: cancel}
		warmWG.Add(1)
		go warmLoop(ctx, base, name)
	}
}

// StopWarmer disconnects every warm stream and waits for the readers to end.
func StopWarmer() {
	SyncWarmer("", nil)
	done := make(chan struct{})
	go func() { warmWG.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}
