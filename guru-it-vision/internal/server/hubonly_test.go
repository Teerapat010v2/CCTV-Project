package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"giv/internal/store"
)

// call runs one request through the local API as the given caller and returns the HTTP status.
func callLocal(t *testing.T, s *Server, me *Principal, method, target string) int {
	t.Helper()
	r := httptest.NewRequest(method, target, nil)
	w := httptest.NewRecorder()
	_, err := s.localAPI(w, r, r.URL.Path, r.URL.Query(), me, store.Obj{})
	if err != nil {
		handleErr(w, err, false)
	}
	return w.Code
}

func TestHubSeesStatusOnly(t *testing.T) {
	store.DataDir = t.TempDir()
	s := &Server{}
	for _, p := range []string{"/api/health", "/api/cameras", "/api/storage"} {
		if c := callLocal(t, s, hubPrincipal, "GET", p); c != 200 {
			t.Errorf("hub GET %s = %d, want 200", p, c)
		}
	}
	blocked := []struct{ m, p string }{
		{"GET", "/api/stream.m3u8?src=cam_a_1_main"}, {"GET", "/api/hls/x.ts"}, {"GET", "/go2rtc/video-rtc.js"},
		{"GET", "/api/recordings?cam=cam_a_1"}, {"GET", "/api/recordings/file?cam=a&name=b"}, {"GET", "/api/recordings/export"},
		{"GET", "/api/events"}, {"GET", "/api/events/thumb?cam=a&name=b"}, {"GET", "/api/detect/live?cam=a"},
		{"GET", "/api/devices"}, {"GET", "/api/ai"}, {"GET", "/api/notify"}, {"GET", "/api/detect/zone?cam=a"},
		{"POST", "/api/update/apply"}, {"PUT", "/api/storage"}, {"POST", "/api/devices/test"}, {"POST", "/api/notify/test"},
	}
	for _, b := range blocked {
		if c := callLocal(t, s, hubPrincipal, b.m, b.p); c != 403 {
			t.Errorf("hub %s %s = %d, want 403", b.m, b.p, c)
		}
	}
}

func TestSignedInAdminKeepsEverything(t *testing.T) {
	store.DataDir = t.TempDir()
	s := &Server{}
	admin := &Principal{Username: "a", Role: "admin", Sites: []string{"*"}}
	for _, p := range []string{"/api/health", "/api/cameras", "/api/storage"} {
		if c := callLocal(t, s, admin, "GET", p); c != 200 {
			t.Errorf("admin GET %s = %d, want 200", p, c)
		}
	}
}

func TestSignedInAdminNotBlockedFromEvents(t *testing.T) {
	store.DataDir = t.TempDir()
	admin := &Principal{Username: "a", Role: "admin", Sites: []string{"*"}}
	if c := callLocal(t, &Server{}, admin, "GET", "/api/events"); c == 403 {
		t.Errorf("admin GET /api/events = 403")
	}
}

func TestHubCameraViewDropsStreamDetails(t *testing.T) {
	in := []store.Obj{{"id": "cam_a_1", "deviceId": "a", "channel": 1, "name": "Gate", "site": "Front", "online": false, "problem": "wrong password", "codecMain": "h265", "codecSub": "h264"}}
	out := hubCameraView(in)
	if len(out) != 1 || len(out[0]) != 4 || out[0]["name"] != "Gate" || out[0]["online"] != false || out[0]["problem"] != "wrong password" || out[0]["id"] != "cam_a_1" {
		t.Fatalf("bad view: %v", out)
	}
}

func TestHubTokenNeverOpensVideoSocket(t *testing.T) {
	store.DataDir = t.TempDir()
	tok := store.NewHubToken()
	s := &Server{}
	req := func(auth string) int {
		r := httptest.NewRequest("GET", "/api/ws?src=cam_a_1_main", nil)
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("Connection", "Upgrade")
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		if err := s.handleUpgrade(w, r); err != nil {
			t.Fatal(err)
		}
		return w.Code
	}
	if c := req("Bearer " + tok); c != http.StatusForbidden {
		t.Errorf("hub token on /api/ws = %d, want 403", c)
	}
	if c := req(""); c != http.StatusUnauthorized {
		t.Errorf("no login on /api/ws = %d, want 401", c)
	}
	if strings.Contains(tok, " ") {
		t.Fatal("token has a space")
	}
}
