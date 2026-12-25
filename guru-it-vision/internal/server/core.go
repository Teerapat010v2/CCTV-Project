// Package server is the HTTP layer: routing, sessions, roles, the API and the static UI.
package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"giv/internal/auth"
	"giv/internal/httpx"
	"giv/internal/store"
)

const (
	Local   = "local"
	maxBody = 64 * 1024
)

var siteRE = regexp.MustCompile(`^/s/([a-z0-9-]{1,40})(/.*)$`)

// Principal is who is calling: a signed-in user, or a central hub using its bearer token.
type Principal struct {
	Username string
	Role     string
	Sites    []string
	Hub      bool
	Hash     string
}

func (p *Principal) Admin() bool { return p.Role == "admin" }

var hubPrincipal = &Principal{Username: "hub", Role: "admin", Sites: []string{"*"}, Hub: true}

func principalOf(u store.Obj) *Principal {
	p := &Principal{Username: store.Str(u, "username"), Role: store.Str(u, "role"), Hash: store.Str(u, "hash")}
	if arr, ok := u["sites"].([]any); ok {
		for _, x := range arr {
			if s, ok := x.(string); ok {
				p.Sites = append(p.Sites, s)
			}
		}
	}
	return p
}

// ---------------------------------------------------------------- responses

func send(w http.ResponseWriter, status int, body any, headers ...string) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	for i := 0; i+1 < len(headers); i += 2 {
		h.Add(headers[i], headers[i+1])
	}
	w.WriteHeader(status)
	if body == nil {
		return
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(body)
	_, _ = w.Write(bytes.TrimRight(buf.Bytes(), "\n"))
}

func fail(status int, msg string) error { return httpx.Fail(status, msg) }

// readJSON reads a small JSON object body ({} when empty or not an object).
func readJSON(r *http.Request) (store.Obj, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		return nil, fail(400, "รูปแบบข้อมูลไม่ถูกต้อง")
	}
	if len(b) > maxBody {
		return nil, fail(413, "ข้อมูลใหญ่เกินไป")
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return store.Obj{}, nil
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fail(400, "รูปแบบข้อมูลไม่ถูกต้อง")
	}
	if o, ok := v.(map[string]any); ok {
		return o, nil
	}
	return store.Obj{}, nil
}

// jsString mirrors JavaScript String(v) for JSON values (what the Node code did with request fields).
func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%f", x), "0"), ".")
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// field is String(body[key] || ”): missing, null, false, 0 and "" all become "".
func field(o store.Obj, key string) string {
	switch x := o[key].(type) {
	case nil:
		return ""
	case bool:
		if !x {
			return ""
		}
	case float64:
		if x == 0 {
			return ""
		}
	}
	return jsString(o[key])
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// ---------------------------------------------------------------- request facts

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Host == r.Host
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return strings.TrimPrefix(host, "::ffff:")
}

// Forwarded headers are believed only from the HTTPS proxy on this same machine.
func fromLocalProxy(r *http.Request) bool {
	ip := remoteIP(r)
	return ip == "127.0.0.1" || ip == "::1"
}

func (s *Server) isSecure(r *http.Request) bool {
	return (fromLocalProxy(r) && r.Header.Get("X-Forwarded-Proto") == "https") || s.cfg.CookieSecure
}

func (s *Server) clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" && (s.cfg.TrustProxy || fromLocalProxy(r)) {
		var last string
		for _, p := range strings.Split(xff, ",") {
			if p = strings.TrimSpace(p); p != "" {
				last = p
			}
		}
		if last != "" {
			return strings.TrimPrefix(last, "::ffff:")
		}
	}
	if ip := remoteIP(r); ip != "" {
		return ip
	}
	return "?"
}

func isMutating(r *http.Request) bool {
	return r.Method != http.MethodGet && r.Method != http.MethodHead
}

func safeEqual(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Content-Security-Policy",
		"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; "+
			"media-src 'self' blob:; connect-src 'self' ws: wss:; frame-ancestors 'self'")
}

// ---------------------------------------------------------------- who is calling

func principal(r *http.Request) *Principal {
	if u := auth.UserFromRequest(r); u != nil {
		return principalOf(u)
	}
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		if tok := store.HubToken(); tok != "" && safeEqual(strings.TrimSpace(h[7:]), tok) {
			return hubPrincipal
		}
	}
	return nil
}

func siteAllowed(p *Principal, siteID string) bool {
	if p.Admin() {
		return true
	}
	for _, s := range p.Sites {
		if s == "*" || s == siteID {
			return true
		}
	}
	return false
}

var adminSitePath = regexp.MustCompile(`^/api/(update/(check|apply)|devices/(test|discover|set-ip|activate|[a-f0-9]{8}|[a-f0-9]{8}/info|[a-f0-9]{8}/(set-codec|camera|record)))$`)

// hubView: the customer lets people sign in at the central server watch this server's cameras (off until the
// customer's administrator turns it on).
func hubView() bool { return store.Settings()["hubView"] == true }

// viewGET: the read-only calls a viewer may make: live video, recordings, events.
func viewGET(path string) bool {
	switch path {
	case "/api/cameras", "/api/health", "/api/stream.m3u8", "/api/recordings", "/api/recordings/file",
		"/api/recordings/export", "/api/events", "/api/events/thumb", "/api/detect/live":
		return true
	}
	return strings.HasPrefix(path, "/api/hls/")
}

// hubMay: what the central server (the hub token) may ask of a customer server. Status always: whether cameras
// and the disk are fine. Video, recordings and events only when the customer turned hubView on, for the
// customer's own people who sign in at the hub. Settings, devices, talk-back and updates never.
// shortcut: the hub decides who may watch (hubWatchers); a hub run by the provider could change that, so this is
// a policy the customer accepts by switching hubView on, not a technical wall. End-to-end keys would be one.
func hubMay(method, path string) bool {
	if method != http.MethodGet {
		return false
	}
	return statusGET(path) || (hubView() && viewGET(path))
}

// statusGET: the calls that only say whether things work.
func statusGET(path string) bool {
	return path == "/api/health" || path == "/api/cameras" || path == "/api/storage"
}

// hubCameraView: a camera as the central server sees it: name and state, nothing about streams or codecs.
func hubCameraView(list []store.Obj) []store.Obj {
	out := make([]store.Obj, 0, len(list))
	for _, c := range list {
		out = append(out, store.Obj{"id": c["id"], "name": c["name"], "online": c["online"], "problem": c["problem"]})
	}
	return out
}

// siteActionAllowed: which site-scoped calls a role may make (same rule for this server and remote sites).
func siteActionAllowed(method, path, role string) bool {
	if method == http.MethodGet && viewGET(path) {
		return true
	}
	if role != "admin" {
		return false
	}
	switch path {
	case "/api/brands", "/api/devices", "/api/storage", "/api/ai", "/api/ai/incident", "/api/detect/zone", "/api/update", "/api/notify", "/api/notify/test":
		return true
	}
	return adminSitePath.MatchString(path)
}

// ---------------------------------------------------------------- errors

// handleErr turns an error from a handler into the JSON error response.
func handleErr(w http.ResponseWriter, err error, headersSent bool) {
	var he *httpx.Error
	status, msg := 500, "เกิดข้อผิดพลาดในระบบ"
	if errors.As(err, &he) {
		status, msg = he.Status, he.Msg
	}
	if status >= 500 {
		log.Println("error:", err)
	}
	if headersSent {
		return
	}
	send(w, status, store.Obj{"error": msg})
}
