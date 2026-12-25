package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"giv/internal/media"
	"giv/internal/store"
)

func TestAlertText(t *testing.T) {
	ev := media.Event{T: 1_700_000_000_000, Counts: map[string]int{"person": 2}, Score: 87}
	got := alertText("Gate", ev, []string{"person"})
	if !strings.Contains(got, "Gate") || !strings.Contains(got, "คน ×2") || !strings.Contains(got, "87%") {
		t.Fatalf("bad text: %q", got)
	}
}

func TestLoadNotifyDefaults(t *testing.T) {
	store.DataDir = t.TempDir()
	c := loadNotify()
	if c.telegramOn() || c.lineOn() || !c.labels["person"] || len(c.labels) != 1 || c.cooldown.Seconds() != 60 {
		t.Fatalf("defaults wrong: %+v", c)
	}
	store.SetSettings(store.Obj{"notify": map[string]any{"telegramToken": "T", "telegramChat": "5", "labels": " Car, dog ", "cooldown": float64(10)}})
	c = loadNotify()
	if !c.telegramOn() || c.lineOn() || !c.labels["car"] || !c.labels["dog"] || c.cooldown.Seconds() != 10 {
		t.Fatalf("saved config wrong: %+v", c)
	}
}

func TestSendAlert(t *testing.T) {
	var gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotPath, gotAuth, gotBody = r.URL.Path, r.Header.Get("Authorization"), string(b)
		if strings.Contains(r.URL.Path, "bad") {
			http.Error(w, "nope", 401)
		}
	}))
	defer srv.Close()
	telegramAPI, lineAPI = srv.URL, srv.URL
	c := notifyCfg{telegramToken: "SECRET", telegramChat: "42", lineToken: "LT", lineTo: "U" + strings.Repeat("a", 32)}

	photo := filepath.Join(t.TempDir(), "e.jpg")
	_ = os.WriteFile(photo, []byte("JPEGDATA"), 0o600)
	res := sendAlert(context.Background(), c, "hello", photo)
	if res["telegram"] != nil || res["line"] != nil {
		t.Fatalf("send failed: %v", res)
	}
	if gotPath != "/v2/bot/message/push" || gotAuth != "Bearer LT" || !strings.Contains(gotBody, `"hello"`) {
		t.Fatalf("line request wrong: %s %s %s", gotPath, gotAuth, gotBody)
	}

	c.telegramToken = "bad" // the fake server answers 401 for this path
	res = sendAlert(context.Background(), c, "x", "")
	if res["telegram"] == nil || !strings.Contains(res["telegram"].Error(), "HTTP 401") {
		t.Fatalf("expected a 401 error: %v", res["telegram"])
	}
	telegramAPI = "http://127.0.0.1:1" // refused: the error must not leak the token in the URL
	c.telegramToken = "SECRETTOKEN"
	res = sendAlert(context.Background(), c, "x", "")
	if res["telegram"] == nil || strings.Contains(res["telegram"].Error(), "SECRETTOKEN") {
		t.Fatalf("token leaked or no error: %v", res["telegram"])
	}
}

func TestNotifyEventFilterAndCooldown(t *testing.T) {
	store.DataDir = t.TempDir()
	var n int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { mu.Lock(); n++; mu.Unlock() }))
	defer srv.Close()
	telegramAPI = srv.URL
	store.SetSettings(store.Obj{"notify": map[string]any{"telegramToken": "T", "telegramChat": "5", "labels": "person", "cooldown": float64(60)}})
	s := &Server{ctx: context.Background()}
	ev := func(at int64, labels ...string) media.Event {
		return media.Event{T: at, Labels: labels, Counts: map[string]int{"person": 1}, Score: 90, Thumb: "x.jpg"}
	}
	notifyLast = map[string]int64{}
	s.notifyEvent("cam_00000001_1", ev(1_000_000, "car"))           // not a wanted label
	s.notifyEvent("cam_00000001_1", ev(1_000_000, "person"))        // sent
	s.notifyEvent("cam_00000001_1", ev(1_030_000, "person"))        // 30 s later: inside the cool-down
	s.notifyEvent("cam_00000002_1", ev(1_030_000, "person"))        // other camera: sent
	s.notifyEvent("cam_00000001_1", ev(1_000_000+61_000, "person")) // after the cool-down: sent
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := n
		mu.Unlock()
		if got >= 3 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond) // a 4th (wrong) alert would arrive by now
	mu.Lock()
	defer mu.Unlock()
	if n != 3 {
		t.Fatalf("want 3 alerts, got %d", n)
	}
}

// A fire must be sent even when "fire" is not in the object list and another alert just went out.
func TestIncidentAlertIgnoresCooldown(t *testing.T) {
	store.DataDir = t.TempDir()
	got := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- string(b)
	}))
	defer srv.Close()
	oldLine := lineAPI
	lineAPI = srv.URL
	t.Cleanup(func() { lineAPI = oldLine; store.SetSettings(store.Obj{"notify": nil}) })
	store.SetSettings(store.Obj{"notify": map[string]any{"lineToken": "LT", "lineTo": "U" + strings.Repeat("a", 32), "labels": "car"}})
	s := &Server{ctx: context.Background()}
	now := time.Now().UnixMilli()
	s.notifyEvent("cam_0000beef_1", media.Event{T: now, Labels: []string{"car"}, Counts: map[string]int{"car": 1}})
	s.notifyEvent("cam_0000beef_1", media.Event{T: now + 1, Labels: []string{"fire"}, Counts: map[string]int{"fire": 1}})
	all := ""
	for range 2 {
		select {
		case b := <-got:
			all += b
		case <-time.After(5 * time.Second):
			t.Fatalf("only got %q", all)
		}
	}
	if !strings.Contains(all, "รถยนต์") || !strings.Contains(all, "ไฟไหม้") {
		t.Fatalf("alerts: %q", all)
	}
}
