package server

import (
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"giv/internal/hub"
	"giv/internal/media"
	"giv/internal/store"
)

// ---------------------------------------------------------------- background jobs

func (s *Server) runCleanup() {
	set := store.Settings()
	days := jsNumber(set["retentionDays"])
	if days == 0 || math.IsNaN(days) {
		days = 30
	}
	reserve := jsNumber(set["reserveGB"])
	if reserve == 0 || math.IsNaN(reserve) {
		reserve = 10
	}
	func() {
		defer func() { recover() }()
		media.CleanupEvents(days, media.DefaultMaxThumbs)
	}()
	func() {
		defer func() { recover() }()
		media.CleanupRecordings(days, int64(reserve*1024*1024*1024))
	}()
}

func (s *Server) checkAll() {
	if !s.checking.CompareAndSwap(false, true) {
		return // the last round is still running (a camera may be slow)
	}
	defer s.checking.Store(false)
	var wg sync.WaitGroup
	for _, d := range store.Devices() {
		wg.Add(1)
		go func(d store.Obj) {
			defer wg.Done()
			defer func() { recover() }()
			s.checkDevice(d)
		}(d)
	}
	for _, st := range store.Sites() {
		wg.Add(1)
		go func(st store.Obj) {
			defer wg.Done()
			s.checkSite(st)
		}(st)
	}
	wg.Wait()
	media.SyncIncident(s.incidentWanted()) // cameras that went away or came back
}

func (s *Server) every(d time.Duration, f func()) {
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-t.C:
				func() {
					defer func() { recover() }()
					f()
				}()
			}
		}
	}()
}

func (s *Server) after(d time.Duration, f func()) {
	go func() {
		select {
		case <-s.ctx.Done():
		case <-time.After(d):
			func() {
				defer func() { recover() }()
				f()
			}()
		}
	}()
}

func (s *Server) startBackground() {
	media.SetContext(s.ctx)
	set := store.Settings()
	if h, ok := set["hub"].(map[string]any); ok && store.Str(h, "url") != "" && store.HubToken() != "" {
		hub.Connect(s, store.Str(h, "url"), store.HubToken())
	}
	media.OnEvent = s.notifyEvent
	if z, ok := set["aiZones"].(map[string]any); ok {
		media.SetZones(z)
	}
	if p := store.Str(set, "aiProfile"); p != "" {
		media.SetProfile(p) // ignored if that model is not installed
	}
	startIncident()
	s.after(time.Minute, hub.DefaultUpdater.EndTrial) // still running: keep this version
	go s.checkAll()
	s.resync()
	autoCheck := func(install bool) {
		if store.Str(store.Settings(), "updateUrl") == "" && getenv("GIV_UPDATE_URL") == "" && hub.DefaultUpdateURL == "" {
			return
		}
		if install && store.Settings()["autoUpdate"] != false {
			hub.AutoApply()
		} else {
			hub.Check()
		}
	}
	// Like other apps: install at start, then every night around 03:00 (a restart pauses recording for a few seconds).
	s.after(time.Minute, func() { autoCheck(true) })
	s.every(24*time.Hour, func() { autoCheck(false) })
	s.every(time.Hour, func() {
		if time.Now().Hour() == 3 {
			autoCheck(true)
		}
	})
	s.every(30*time.Second, s.checkAll)
	s.every(time.Minute, s.resync) // re-adds streams if go2rtc restarted
	s.every(30*time.Second, media.Watchdog)
	s.every(30*time.Second, s.checkHealth)
	s.every(10*time.Minute, s.runCleanup)
	s.after(20*time.Second, s.runCleanup)
}

func (s *Server) stopAll() {
	var wg sync.WaitGroup
	for _, f := range []func(){media.StopRecorders, media.StopWarmer, media.StopDetect, media.StopIncident, hub.Stop} {
		wg.Add(1)
		go func(f func()) { defer wg.Done(); f() }(f)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
	}
}

func (s *Server) serveUpdate(w http.ResponseWriter, r *http.Request, name string) {
	f, ok := hub.ReleaseFile(name)
	if !ok {
		send(w, 404, store.Obj{"error": "Not Found"})
		return
	}
	st, err := os.Stat(f)
	if err != nil || !st.Mode().IsRegular() {
		send(w, 404, store.Obj{"error": "Not Found"})
		return
	}
	ct := "application/gzip"
	if strings.HasSuffix(f, ".json") {
		ct = "application/json"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	h.Set("Cache-Control", "no-cache")
	w.WriteHeader(200)
	if r.Method == http.MethodHead {
		return
	}
	fh, err := os.Open(f)
	if err != nil {
		return
	}
	defer fh.Close()
	copyTo(w, fh)
}
