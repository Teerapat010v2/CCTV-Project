package server

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"giv/internal/audit"
	"giv/internal/auth"
	"giv/internal/store"
)

// Version is reported by /api/health and compared by the updater; keep it equal to package.json.
var Version = "0.1.0"

// Config comes from the environment (same variables as the Node server).
type Config struct {
	Port         int
	Listen       string
	TrustProxy   bool
	CookieSecure bool
	PublicFS     fs.FS // the web UI
}

func ConfigFromEnv(ui fs.FS) Config {
	c := Config{Port: 18080, Listen: "0.0.0.0", TrustProxy: os.Getenv("GIV_TRUST_PROXY") == "1", CookieSecure: os.Getenv("GIV_COOKIE_SECURE") == "1", PublicFS: ui}
	if n, err := strconv.Atoi(os.Getenv("GIV_PORT")); err == nil && n > 0 {
		c.Port = n
	}
	if l := os.Getenv("GIV_LISTEN"); l != "" {
		c.Listen = l
	}
	if d := os.Getenv("GIV_PUBLIC_DIR"); d != "" { // serve the UI from disk (development)
		c.PublicFS = os.DirFS(d)
	}
	return c
}

// Server holds the live state of this install: camera login/online state, remote-site state, background jobs.
type Server struct {
	cfg Config

	mu         sync.Mutex
	online     map[string]bool
	loginState map[string]*loginInfo
	siteOnline map[string]bool
	health     map[string]*healthSeen // used by checkHealth only
	infoAsked  sync.Map               // device id: details re-read once in this run

	pairMu    sync.Mutex
	pairFails map[string]*pairFail

	ctx    context.Context
	cancel context.CancelFunc
	http   *http.Server
	deps
}

type pairFail struct {
	n     int
	until time.Time
}

func New(cfg Config) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		cfg: cfg, ctx: ctx, cancel: cancel,
		online: map[string]bool{}, loginState: map[string]*loginInfo{}, siteOnline: map[string]bool{}, health: map[string]*healthSeen{}, pairFails: map[string]*pairFail{},
	}
	s.initDeps()
	return s
}

// statusWriter remembers whether the response has started, so an error after that point only drops the connection.
type statusWriter struct {
	http.ResponseWriter
	wrote bool
}

func (w *statusWriter) WriteHeader(c int) { w.wrote = true; w.ResponseWriter.WriteHeader(c) }
func (w *statusWriter) Write(b []byte) (int, error) {
	w.wrote = true
	return w.ResponseWriter.Write(b)
}
func (w *statusWriter) Flush() {
	w.wrote = true
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w := &statusWriter{ResponseWriter: rw}
	securityHeaders(w)
	defer func() {
		if v := recover(); v != nil {
			if v == http.ErrAbortHandler {
				panic(v)
			}
			log.Printf("panic: %v", v)
			if !w.wrote {
				send(w, 500, store.Obj{"error": "เกิดข้อผิดพลาดในระบบ"})
			}
		}
	}()
	p := r.URL.EscapedPath()
	var err error
	if isUpgrade(r) {
		err = s.handleUpgrade(w, r)
	} else if site := siteRE.FindStringSubmatch(p); site != nil || strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/go2rtc/") {
		switch {
		case isMutating(r) && !sameOrigin(r):
			err = fail(403, "ไม่อนุญาต")
		case site != nil:
			err = s.siteRequest(w, r, site[1], site[2], r.URL.RawQuery)
		default:
			err = s.api(w, r, p, r.URL.Query(), nil)
		}
	} else if p == "/manifest.webmanifest" {
		s.manifest(w)
	} else {
		s.serveStatic(w, r, p)
	}
	if err != nil {
		handleErr(w, err, w.wrote)
	}
}

// Run serves until Stop. It returns when the listener closes.
func (s *Server) Run() error {
	ln, err := net.Listen("tcp", net.JoinHostPort(s.cfg.Listen, strconv.Itoa(s.cfg.Port)))
	if err != nil {
		return err
	}
	s.http = &http.Server{Handler: s, ReadHeaderTimeout: 20 * time.Second, IdleTimeout: 120 * time.Second, ErrorLog: log.New(os.Stderr, "http: ", 0)}
	log.Printf("%s v%s listening on http://%s:%d", store.Settings()["appName"], Version, s.cfg.Listen, s.cfg.Port)
	s.startBackground()
	if err := s.http.Serve(ln); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Stop ends background jobs and closes the listener.
func (s *Server) Stop() {
	s.cancel()
	s.stopAll()
	if s.http != nil {
		ctx, c := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer c()
		_ = s.http.Shutdown(ctx)
		_ = s.http.Close()
	}
}

// ---------------------------------------------------------------- audit helper

func (s *Server) audit(typ string, who store.Obj, extra store.Obj) {
	e := store.Obj{"type": typ}
	for k, v := range who {
		e[k] = v
	}
	for k, v := range extra {
		e[k] = v
	}
	audit.Log(e)
}

// ---------------------------------------------------------------- static files

var mime = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
	".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon", ".json": "application/json",
}

func (s *Server) manifest(w http.ResponseWriter) {
	name := store.Str(store.Settings(), "appName")
	send(w, 200, store.Obj{
		"name": name, "short_name": name, "start_url": "/", "display": "standalone",
		"background_color": "#0b0d10", "theme_color": "#0b0d10",
		"icons": []store.Obj{{"src": "/icon.png", "sizes": "512x512", "type": "image/png", "purpose": "any"}},
	}, "Content-Type", "application/manifest+json; charset=utf-8")
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request, p string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		send(w, 405, store.Obj{"error": "Method Not Allowed"})
		return
	}
	if p == "/ca.crt" { // the LAN HTTPS certificate authority (public, safe to hand out)
		b, err := os.ReadFile(filepath.Join(store.DataDir, "lan-ca.crt"))
		if err != nil {
			send(w, 404, store.Obj{"error": "ยังไม่ได้เปิด HTTPS ในวง LAN"})
			return
		}
		w.Header().Set("Content-Type", "application/x-x509-ca-cert")
		w.Header().Set("Content-Disposition", `attachment; filename="guru-it-vision-ca.crt"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		w.WriteHeader(200)
		if r.Method != http.MethodHead {
			_, _ = w.Write(b)
		}
		return
	}
	if strings.HasPrefix(p, "/updates/") { // update packages this server publishes
		s.serveUpdate(w, r, p[len("/updates/"):])
		return
	}
	rel, err := url.PathUnescape(p)
	if err != nil {
		send(w, 400, store.Obj{"error": "Bad Request"})
		return
	}
	if rel == "/" || rel == "" {
		rel = "/index.html"
	}
	depth := 0 // a path that climbs out of the folder is refused, like the Node server did
	for _, seg := range strings.Split(rel, "/") {
		switch seg {
		case "", ".":
		case "..":
			if depth--; depth < 0 {
				send(w, 403, store.Obj{"error": "Forbidden"})
				return
			}
		default:
			depth++
		}
	}
	name := strings.TrimPrefix(path.Clean(rel), "/")
	f, err := s.cfg.PublicFS.Open(name)
	if err != nil {
		send(w, 404, store.Obj{"error": "Not Found"})
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		send(w, 404, store.Obj{"error": "Not Found"})
		return
	}
	ct := mime[strings.ToLower(path.Ext(name))]
	if ct == "" {
		ct = "application/octet-stream"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	h.Set("Cache-Control", "no-cache") // small files on a LAN; always fresh after an upgrade
	w.WriteHeader(200)
	if r.Method == http.MethodHead {
		return
	}
	copyTo(w, f)
}

// ---------------------------------------------------------------- the API

func (s *Server) api(w http.ResponseWriter, r *http.Request, p string, q url.Values, me *Principal) error {
	m := r.Method
	if me == nil {
		switch {
		case p == "/api/public" && m == "GET":
			send(w, 200, store.Obj{"appName": store.Settings()["appName"], "version": Version})
			return nil
		case p == "/api/login" && m == "POST":
			return s.login(w, r)
		case p == "/api/pair" && m == "POST":
			return s.pairSite(w, r)
		case p == "/api/logout" && m == "POST":
			if c, err := r.Cookie(auth.Cookie); err == nil {
				auth.Revoke(c.Value)
			}
			send(w, 200, store.Obj{"ok": true}, "Set-Cookie", auth.ClearCookie())
			return nil
		}
		if me = principal(r); me == nil {
			return fail(401, "กรุณาเข้าสู่ระบบ")
		}
	}
	who := store.Obj{"user": me.Username, "ip": s.clientIP(r)}

	if p == "/api/license" && m == "PUT" {
		return s.putLicense(w, r, me)
	}
	// a key that has run out: only who-am-I (the page needs it to ask for a new key) and, for the hub, camera status
	if licenseExpired() && p != "/api/me" && !(me.Hub && statusGET(p)) {
		return fail(402, "รหัสใช้งานหมดอายุ")
	}

	// this server's cameras (also what a hub calls on us)
	if handled, err := s.localAPI(w, r, p, q, me, who); handled {
		return err
	}

	// everything below is for people signed in to this server, not for a hub calling in
	if me.Hub {
		return fail(403, "ไม่อนุญาต")
	}
	switch {
	case p == "/api/me" && m == "GET":
		st := store.Settings()
		send(w, 200, store.Obj{"username": me.Username, "role": me.Role, "appName": st["appName"], "siteName": st["siteName"], "version": Version, "license": licenseState()})
		return nil
	case p == "/api/me/password" && m == "POST":
		return s.changeOwnPassword(w, r, me, who)
	case p == "/api/sites" && m == "GET":
		all := []store.Obj{{"id": Local, "name": store.Settings()["siteName"], "local": true, "online": true}}
		for _, st := range store.Sites() {
			all = append(all, s.siteSummary(st))
		}
		out := []store.Obj{}
		for _, x := range all {
			if siteAllowed(me, store.Str(x, "id")) {
				out = append(out, x)
			}
		}
		send(w, 200, out)
		return nil
	}

	// ---- admin only
	if !me.Admin() {
		return fail(403, "เฉพาะผู้ดูแลระบบ")
	}
	return s.adminAPI(w, r, p, q, me, who)
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	const hexd = "0123456789abcdef"
	out := make([]byte, n*2)
	for i, c := range b {
		out[i*2], out[i*2+1] = hexd[c>>4], hexd[c&15]
	}
	return string(out)
}

// Hijack lets the WebSocket relay and the tunnel take over the connection.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("server: response writer cannot hijack")
	}
	w.wrote = true
	return h.Hijack()
}
