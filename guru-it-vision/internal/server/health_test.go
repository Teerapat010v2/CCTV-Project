package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"giv/internal/store"
)

func TestHealthChanges(t *testing.T) {
	seen := map[string]*healthSeen{}
	t0 := time.Now()
	step := func(after time.Duration, problem string, unknown bool) (int, int) {
		down, up := healthChanges(seen, []healthItem{{key: "cam:1", name: "Gate", problem: problem, unknown: unknown}}, t0.Add(after))
		return len(down), len(up)
	}
	for i, c := range []struct {
		at       time.Duration
		problem  string
		unknown  bool
		down, up int
	}{
		{0, "", false, 0, 0},
		{time.Minute, "off", false, 0, 0},
		{2 * time.Minute, "", false, 0, 0}, // short: nobody is told, neither of the end
		{3 * time.Minute, "off", false, 0, 0},
		{6 * time.Minute, "off", false, 1, 0},
		{7 * time.Minute, "off", false, 0, 0}, // once
		{8 * time.Minute, "", true, 0, 0},     // cannot tell: not "back"
		{9 * time.Minute, "", false, 0, 1},
		{10 * time.Minute, "off", false, 0, 0},
		{14 * time.Minute, "off", false, 0, 0}, // comes and goes: held back
		{37 * time.Minute, "off", false, 1, 0},
	} {
		if d, u := step(c.at, c.problem, c.unknown); d != c.down || u != c.up {
			t.Fatalf("step %d: down %d up %d, want %d %d", i, d, u, c.down, c.up)
		}
	}
	healthChanges(seen, nil, t0)
	if len(seen) != 0 {
		t.Fatal("a deleted camera is remembered")
	}
}

func TestAliveGap(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	now := time.Now()
	for i, c := range []struct {
		at  time.Duration
		gap bool
	}{{0, false}, {time.Minute, false}, {3 * time.Hour, true}, {3*time.Hour + time.Minute, false}, {time.Hour, false}} {
		if _, _, gap := aliveGap(now.Add(c.at)); gap != c.gap {
			t.Fatalf("step %d: %v", i, gap)
		}
	}
}

func TestDeliverTriesAgain(t *testing.T) {
	var telegram, line atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			line.Add(1)
			http.Error(w, "bad token", 401)
			return
		}
		if telegram.Add(1) < 3 {
			http.Error(w, "busy", 502)
		}
	}))
	defer srv.Close()
	oldDir, oldT, oldL, oldE := store.DataDir, telegramAPI, lineAPI, alertRetryEvery
	store.DataDir, telegramAPI, lineAPI, alertRetryEvery = t.TempDir(), srv.URL, srv.URL, time.Millisecond
	t.Cleanup(func() {
		store.SetSettings(store.Obj{"notify": map[string]any{}}) // settings are kept in memory
		store.DataDir, telegramAPI, lineAPI, alertRetryEvery = oldDir, oldT, oldL, oldE
	})
	store.SetSettings(store.Obj{"notify": map[string]any{"telegramToken": "T", "telegramChat": "5", "lineToken": "L", "lineTo": "U1"}})
	deliver(context.Background(), "fire", "", true)
	if telegram.Load() != 3 || line.Load() != 1 { // sent once it works; a refused token is not tried again
		t.Fatalf("telegram %d line %d", telegram.Load(), line.Load())
	}
	telegram.Store(0)
	deliver(context.Background(), "a car", "", false)
	if telegram.Load() != 1 {
		t.Fatalf("an ordinary alert was sent %d times", telegram.Load())
	}
}
