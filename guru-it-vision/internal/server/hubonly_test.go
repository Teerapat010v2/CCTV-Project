package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"giv/internal/auth"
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
		{"GET", "/api/devices"}, {"GET", "/api/ai"}, {"PUT", "/api/ai/incident"}, {"GET", "/api/notify"}, {"GET", "/api/detect/zone?cam=a"},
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

// With hubView on, the customer's own people may watch through the hub; settings, devices and updates stay shut.
func TestHubViewOptIn(t *testing.T) {
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.SetSettings(store.Obj{"hubView": false}) }) // settings are cached across tests
	store.SetSettings(store.Obj{"hubView": false})
	s := &Server{}
	store.SetSettings(store.Obj{"hubView": true})
	for _, p := range []string{"/api/stream.m3u8?src=cam_a_1_main", "/api/hls/x.ts", "/api/recordings?cam=cam_a_1", "/api/events", "/api/detect/live?cam=a"} {
		if c := callLocal(t, s, hubPrincipal, "GET", p); c == 403 {
			t.Errorf("hub GET %s = 403 with hubView on", p)
		}
	}
	for _, b := range []struct{ m, p string }{
		{"GET", "/api/devices"}, {"GET", "/api/ai"}, {"PUT", "/api/ai/incident"}, {"GET", "/api/notify"}, {"GET", "/api/detect/zone?cam=a"},
		{"POST", "/api/update/apply"}, {"PUT", "/api/storage"}, {"POST", "/api/devices/test"}, {"DELETE", "/api/recordings"},
	} {
		if c := callLocal(t, s, hubPrincipal, b.m, b.p); c != 403 {
			t.Errorf("hub %s %s = %d with hubView on, want 403", b.m, b.p, c)
		}
	}
}

func TestHubSocketNeedsHubViewAndNeverTalks(t *testing.T) {
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.SetSettings(store.Obj{"hubView": false}) }) // settings are cached across tests
	store.SetSettings(store.Obj{"hubView": false})
	tok := store.NewHubToken()
	s := &Server{}
	req := func(src string) int {
		r := httptest.NewRequest("GET", "/api/ws?src="+src, nil)
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("Connection", "Upgrade")
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		if err := s.handleUpgrade(w, r); err != nil {
			t.Fatal(err)
		}
		return w.Code
	}
	if c := req("cam_a_1_main"); c != http.StatusForbidden {
		t.Errorf("hubView off: %d, want 403", c)
	}
	store.SetSettings(store.Obj{"hubView": true})
	if c := req("cam_a_1_main"); c == http.StatusForbidden {
		t.Errorf("hubView on, view socket: 403")
	}
	if c := req("cam_a_1_talk"); c != http.StatusForbidden {
		t.Errorf("talk-back through the hub: %d, want 403", c)
	}
}

// On the hub: the provider's staff (admin) see status only; a customer signed in as a viewer may watch.
func TestHubRolesOnCustomerSite(t *testing.T) {
	store.DataDir = t.TempDir()
	cust := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // a customer server that allows viewing
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/cameras" {
			io.WriteString(w, `[{"id":"c1","name":"Gate","online":true,"problem":null,"streams":["rtsp://secret"]}]`)
			return
		}
		io.WriteString(w, `{"ok":true}`)
	}))
	defer cust.Close()
	store.SetSites([]store.Obj{{"id": "s1", "name": "Shop", "url": cust.URL, "token": "k"}})
	staff := store.Obj{"username": "staff", "role": "admin", "ver": 1}
	viewer := store.Obj{"username": "cust", "role": "viewer", "sites": []any{"s1"}, "ver": 1}
	store.SetUsers([]store.Obj{staff, viewer})
	s := &Server{ctx: context.Background()}
	call := func(u store.Obj, method, path string) (int, string) {
		r := httptest.NewRequest(method, "/s/s1"+path, nil)
		r.AddCookie(&http.Cookie{Name: auth.Cookie, Value: auth.MakeToken(u)})
		w := httptest.NewRecorder()
		if err := s.siteRequest(w, r, "s1", path, ""); err != nil {
			handleErr(w, err, false)
		}
		return w.Code, w.Body.String()
	}
	if c, b := call(staff, "GET", "/api/cameras"); c != 200 || !strings.Contains(b, "Gate") || strings.Contains(b, "secret") {
		t.Errorf("staff camera list = %d %s, want name and state only", c, b)
	}
	for _, p := range []string{"/api/stream.m3u8", "/api/recordings", "/api/events", "/api/hls/x.ts"} {
		if c, _ := call(staff, "GET", p); c != 403 {
			t.Errorf("staff GET %s = %d, want 403", p, c)
		}
	}
	if c, b := call(viewer, "GET", "/api/cameras"); c != 200 || !strings.Contains(b, "secret") {
		t.Errorf("customer camera list = %d %s, want the full list", c, b)
	}
	if c, _ := call(viewer, "GET", "/api/stream.m3u8"); c != 200 {
		t.Errorf("customer GET stream = %d, want 200", c)
	}
	if c, _ := call(viewer, "POST", "/api/devices"); c != 403 {
		t.Errorf("customer POST devices = %d, want 403", c)
	}
	// the staff socket
	r := httptest.NewRequest("GET", "/s/s1/api/ws?src=cam_c1_1_main", nil)
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Origin", "http://example.com")
	r.Host = "example.com"
	r.AddCookie(&http.Cookie{Name: auth.Cookie, Value: auth.MakeToken(staff)})
	w := httptest.NewRecorder()
	_ = s.handleUpgrade(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("staff video socket on a customer site = %d, want 403", w.Code)
	}
}

// A customer server must not get a page or script to run under the hub's address.
func TestHubNeverRepeatsActiveContent(t *testing.T) {
	store.DataDir = t.TempDir()
	var ct []string
	cust := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header()["Content-Type"] = ct // nil: no header at all
		io.WriteString(w, "<html><script src=x></script>")
	}))
	defer cust.Close()
	site := store.Obj{"id": "s1", "name": "Shop", "url": cust.URL, "token": "k"}
	s := &Server{ctx: context.Background()}
	const plain = "application/octet-stream"
	for _, c := range []struct {
		in   []string
		want string
	}{
		{nil, plain}, {[]string{"text/html"}, plain}, {[]string{"TEXT/HTML; charset=utf-8"}, plain}, {[]string{"text/javascript"}, plain},
		{[]string{"image/svg+xml"}, plain}, {[]string{"application/xhtml+xml"}, plain}, {[]string{"video/mp4, text/html"}, plain},
		{[]string{"application/json; charset=utf-8"}, "application/json"}, {[]string{"video/mp4"}, "video/mp4"}, {[]string{"video/mp2t"}, "video/mp2t"},
		{[]string{"image/jpeg"}, "image/jpeg"}, {[]string{"application/vnd.apple.mpegurl"}, "application/vnd.apple.mpegurl"}, {[]string{"text/event-stream"}, "text/event-stream"},
	} {
		ct = c.in
		w := httptest.NewRecorder()
		if err := s.proxyRemote(w, httptest.NewRequest("GET", "/s/s1/api/health", nil), site, "/api/health"); err != nil {
			t.Fatal(err)
		}
		if got := w.Result().Header.Get("Content-Type"); got != c.want {
			t.Errorf("customer sent %q: hub answered %q, want %q", c.in, got, c.want)
		}
	}
}

// Joining a hub points the update button at that hub, unless the admin already chose a source.
func TestPairHubSetsUpdateSource(t *testing.T) {
	hubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"name":"Central"}`)
	}))
	defer hubSrv.Close()
	prev := store.Settings()["hub"]
	t.Cleanup(func() { store.SetSettings(store.Obj{"updateUrl": "", "hub": prev}) })
	t.Setenv("GIV_UPDATE_URL", "")

	store.SetSettings(store.Obj{"updateUrl": ""})
	if _, _, _, err := PairHub(context.Background(), hubSrv.URL, "ABCD-1234"); err != nil {
		t.Fatal(err)
	}
	if got := store.Str(store.Settings(), "updateUrl"); got != hubSrv.URL+"/updates" {
		t.Errorf("updateUrl = %q, want the hub's /updates", got)
	}
	store.SetSettings(store.Obj{"updateUrl": "https://own.example/updates"})
	if _, _, _, err := PairHub(context.Background(), hubSrv.URL, "ABCD-1234"); err != nil {
		t.Fatal(err)
	}
	if got := store.Str(store.Settings(), "updateUrl"); got != "https://own.example/updates" {
		t.Errorf("an admin's own update source was overwritten: %q", got)
	}
}
