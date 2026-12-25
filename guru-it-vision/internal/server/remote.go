package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	mimetype "mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"giv/internal/hub"
	"giv/internal/store"
)

// ---------------------------------------------------------------- remote sites (hub role)

type remoteTarget struct {
	scheme   string
	host     string // host:port as written in the URL (for the Host header)
	hostname string
	port     string
	prefix   string
	secure   bool
}

func targetOf(site store.Obj) remoteTarget {
	raw := store.Str(site, "url")
	if site["tunnel"] == true {
		raw = "http://tunnel.invalid"
	}
	u, err := url.Parse(raw)
	if err != nil {
		u = &url.URL{Scheme: "http", Host: "invalid.invalid"}
	}
	t := remoteTarget{scheme: u.Scheme, host: u.Host, hostname: u.Hostname(), port: u.Port(), prefix: strings.TrimRight(u.Path, "/"), secure: u.Scheme == "https"}
	if t.port == "" {
		t.port = "80"
		if t.secure {
			t.port = "443"
		}
	}
	return t
}

var directTransport = &http.Transport{
	Proxy:                 nil,
	DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: 15 * time.Second,
	MaxIdleConnsPerHost:   4,
	IdleConnTimeout:       30 * time.Second,
}

// transportFor: a site that dialled in is reached only through its tunnel sockets.
func transportFor(site store.Obj) http.RoundTripper {
	if site["tunnel"] == true {
		return hub.Default.Transport(store.Str(site, "id"))
	}
	return directTransport
}

func (t remoteTarget) url(pathAndQuery string) string {
	return t.scheme + "://" + t.host + t.prefix + pathAndQuery
}

// siteFetch is a GET to a remote site with its key; the body is read in full.
func siteFetch(ctx context.Context, site store.Obj, p string, timeout time.Duration) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", targetOf(site).url(p), nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+store.Str(site, "token"))
	resp, err := (&http.Client{Transport: transportFor(site)}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return resp.StatusCode, b, err
}

func (s *Server) checkSite(site store.Obj) {
	id := store.Str(site, "id")
	ok := false
	if !(site["tunnel"] == true && hub.IdleCount(id) == 0) {
		st, _, err := siteFetch(s.ctx, site, "/api/health", 4*time.Second)
		ok = err == nil && st >= 200 && st < 300
	}
	s.mu.Lock()
	s.siteOnline[id] = ok
	s.mu.Unlock()
}

func (s *Server) siteSummary(site store.Obj) store.Obj {
	id := store.Str(site, "id")
	s.mu.Lock()
	v, known := s.siteOnline[id]
	s.mu.Unlock()
	var online any
	if known {
		online = v
	}
	return store.Obj{"id": id, "name": site["name"], "local": false, "online": online}
}

func (s *Server) testSite(site store.Obj) store.Obj {
	st, body, err := siteFetch(s.ctx, site, "/api/cameras", 6*time.Second)
	bad := store.Obj{"ok": false, "error": "เชื่อมต่อไม่ได้ — เช็ก URL, VPN และว่าเซิร์ฟเวอร์ปลายทางเปิดอยู่"}
	if err != nil {
		return bad
	}
	if st == 401 {
		return store.Obj{"ok": false, "error": "กุญแจเชื่อมต่อไม่ถูกต้อง"}
	}
	if st < 200 || st >= 300 {
		return store.Obj{"ok": false, "error": fmt.Sprintf("ปลายทางตอบกลับ %d", st)}
	}
	var cams any
	if json.Unmarshal(body, &cams) != nil {
		return bad
	}
	n := 0
	if arr, ok := cams.([]any); ok {
		n = len(arr)
	}
	return store.Obj{"ok": true, "cameras": n}
}

// Camera names of remote sites, for readable audit entries (cached 60 s).
type camCache struct {
	at   time.Time
	list []any
}

var (
	remoteCamsMu sync.Mutex
	remoteCams   = map[string]*camCache{}
)

func (s *Server) remoteCameraName(site store.Obj, stream string) string {
	id := store.Str(site, "id")
	remoteCamsMu.Lock()
	c := remoteCams[id]
	remoteCamsMu.Unlock()
	if c == nil || time.Since(c.at) > 60*time.Second {
		st, body, err := siteFetch(s.ctx, site, "/api/cameras", 4*time.Second)
		if err != nil {
			return stream
		}
		c = &camCache{at: time.Now()}
		if st >= 200 && st < 300 {
			_ = json.Unmarshal(body, &c.list)
		}
		remoteCamsMu.Lock()
		remoteCams[id] = c
		remoteCamsMu.Unlock()
	}
	base := stream
	for _, suf := range []string{"_main", "_sub"} {
		base = strings.TrimSuffix(base, suf)
	}
	for _, x := range c.list {
		if o, ok := x.(map[string]any); ok && store.Str(o, "id") == base {
			return store.Str(o, "name")
		}
	}
	return stream
}

// flushCopy streams src to w, flushing as data arrives (live video, server-sent events).
func flushCopy(w http.ResponseWriter, src io.Reader) {
	fl, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}

// remoteType: the content type of a customer server's answer, as this server will repeat it. The answer appears under
// this server's own address, so a page or script from a customer would run with the signed-in user's rights here:
// only data and media types pass, anything else becomes a plain download.
func remoteType(ct string) string {
	t, _, _ := mimetype.ParseMediaType(ct)
	switch t {
	case "application/json", "text/event-stream", "image/jpeg", "application/vnd.apple.mpegurl", "application/x-mpegurl":
		return t
	}
	if strings.HasPrefix(t, "video/") || strings.HasPrefix(t, "audio/") {
		return t
	}
	return "application/octet-stream"
}

func (s *Server) proxyRemote(w http.ResponseWriter, r *http.Request, site store.Obj, pathAndQuery string) error {
	var body io.Reader
	if r.Body != nil && r.Body != http.NoBody {
		body = r.Body
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, targetOf(site).url(pathAndQuery), body)
	if err != nil {
		return fail(502, fmt.Sprintf("เชื่อมต่อ %q ไม่ได้ (ออฟไลน์?)", store.Str(site, "name")))
	}
	req.ContentLength = r.ContentLength
	req.Header.Set("Authorization", "Bearer "+store.Str(site, "token"))
	acc := r.Header.Get("Accept")
	if acc == "" {
		acc = "*/*"
	}
	req.Header.Set("Accept", acc)
	for _, k := range []string{"Content-Type", "Range"} {
		if v := r.Header.Get(k); v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := (&http.Client{Transport: transportFor(site), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return fail(502, fmt.Sprintf("เชื่อมต่อ %q ไม่ได้ (ออฟไลน์?)", store.Str(site, "name")))
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 { // never pass a remote 401 through: it would log the user out here
		return fail(502, "กุญแจเชื่อมต่อพื้นที่นี้ไม่ถูกต้อง")
	}
	h := w.Header()
	h.Set("Content-Type", remoteType(resp.Header.Get("Content-Type"))) // always set: with none, Go would guess (maybe HTML)
	for _, k := range []string{"Content-Length", "Cache-Control", "Content-Range", "Accept-Ranges", "Content-Disposition"} {
		if v := resp.Header.Get(k); v != "" {
			h.Set(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	flushCopy(w, resp.Body)
	return nil
}

// statusCameras: a customer's camera list cut down to name and state, for the provider's staff.
func (s *Server) statusCameras(w http.ResponseWriter, site store.Obj) error {
	st, body, err := siteFetch(s.ctx, site, "/api/cameras", 6*time.Second)
	if err != nil {
		return fail(502, fmt.Sprintf("เชื่อมต่อ %q ไม่ได้ (ออฟไลน์?)", store.Str(site, "name")))
	}
	var list []store.Obj
	if st < 200 || st >= 300 || json.Unmarshal(body, &list) != nil {
		return fail(502, fmt.Sprintf("ปลายทางตอบกลับ %d", st))
	}
	send(w, 200, hubCameraView(list))
	return nil
}

// siteRequest: /s/<siteId>/api/... is a site-scoped call, for this server ("local") or proxied to a remote site.
func (s *Server) siteRequest(w http.ResponseWriter, r *http.Request, siteID, rest, rawQuery string) error {
	me := principal(r)
	if me == nil {
		return fail(401, "กรุณาเข้าสู่ระบบ")
	}
	if me.Hub {
		return fail(403, "ไม่อนุญาต") // a hub never chains through another hub
	}
	if !siteAllowed(me, siteID) {
		return fail(403, "ไม่มีสิทธิ์ดูพื้นที่นี้")
	}
	if !siteActionAllowed(r.Method, rest, me.Role) {
		return fail(403, "ไม่อนุญาต")
	}
	if siteID != Local && licenseExpired() { // local requests are checked in api()
		return fail(402, "รหัสใช้งานหมดอายุ")
	}
	if siteID == Local {
		q, _ := url.ParseQuery(rawQuery)
		return s.api(w, r, rest, q, me)
	}
	var site store.Obj
	for _, st := range store.Sites() {
		if store.Str(st, "id") == siteID {
			site = st
		}
	}
	if site == nil {
		return fail(404, "ไม่พบพื้นที่")
	}
	if me.Admin() { // the provider's own staff see status only; a customer signs in as a viewer to watch
		if r.Method != http.MethodGet || !statusGET(rest) {
			return fail(403, "ผู้ให้บริการดูได้เฉพาะสถานะของกล้องและดิสก์")
		}
		if rest == "/api/cameras" {
			return s.statusCameras(w, site)
		}
	}
	if isMutating(r) {
		s.audit("remote-admin", store.Obj{"user": me.Username, "ip": s.clientIP(r)}, store.Obj{"site": site["id"], "siteName": site["name"], "action": r.Method + " " + rest})
	}
	pq := rest
	if rawQuery != "" {
		pq += "?" + rawQuery
	}
	return s.proxyRemote(w, r, site, pq)
}

// ---------------------------------------------------------------- websocket (live video) and the tunnel

func isUpgrade(r *http.Request) bool {
	return r.Header.Get("Upgrade") != "" && strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

func rejectUpgrade(w http.ResponseWriter, code int) {
	w.Header().Set("Connection", "close")
	w.WriteHeader(code)
}

type wsTarget struct {
	host, port, hostHeader, path string
	secure                       bool
	authorization                string
	tunnelSite                   string
}

func (s *Server) handleUpgrade(w http.ResponseWriter, r *http.Request) error {
	p := r.URL.EscapedPath()
	m := siteRE.FindStringSubmatch(p)
	if p == "/api/tunnel" { // a customer server dialling in
		tok := hub.BearerToken(r)
		var siteID string
		if tok != "" {
			for _, st := range store.Sites() {
				if st["tunnel"] == true && safeEqual(store.Str(st, "token"), tok) {
					siteID = store.Str(st, "id")
				}
			}
		}
		if siteID == "" {
			rejectUpgrade(w, 401)
			return nil
		}
		return hub.Default.ServeUpgrade(w, r, siteID)
	}
	siteID, rest := Local, p
	if m != nil {
		siteID, rest = m[1], m[2]
	}
	if licenseExpired() { // this server's own key, whichever site is asked for
		rejectUpgrade(w, 402)
		return nil
	}
	if rest != "/api/ws" {
		rejectUpgrade(w, 404)
		return nil
	}
	if !sameOrigin(r) {
		rejectUpgrade(w, 403)
		return nil
	}
	src := r.URL.Query().Get("src")
	path := "/api/ws?src=" + url.QueryEscape(src)
	talk := strings.HasSuffix(src, "_talk") // speaking through a camera is for this server's administrators only
	me := principal(r)
	if me == nil {
		rejectUpgrade(w, 401)
		return nil
	}
	if !mayWatch(me, siteID, talk) {
		rejectUpgrade(w, 403)
		return nil
	}
	still := func() bool { p := principal(r); return p != nil && mayWatch(p, siteID, talk) && !licenseExpired() }
	typ := "view"
	if talk {
		typ = "talk"
	}
	if siteID == Local {
		if !s.hasStream(src) {
			rejectUpgrade(w, 404)
			return nil
		}
		if !me.Hub {
			s.audit(typ, store.Obj{"user": me.Username, "ip": s.clientIP(r)}, store.Obj{"site": Local, "siteName": store.Settings()["siteName"], "stream": src, "camera": s.cameraName(src)})
		}
		u, _ := url.Parse(s.go2rtcBase())
		port := u.Port()
		if port == "" {
			port = "80"
		}
		return s.pipeUpgrade(w, r, wsTarget{host: u.Hostname(), port: port, hostHeader: u.Host, path: path}, still)
	}
	var site store.Obj
	for _, st := range store.Sites() {
		if store.Str(st, "id") == siteID {
			site = st
		}
	}
	if site == nil || !camStreamRE.MatchString(src) {
		rejectUpgrade(w, 404)
		return nil
	}
	entry := store.Obj{"user": me.Username, "ip": s.clientIP(r), "site": site["id"], "siteName": site["name"], "stream": src}
	go func() {
		e := merge(entry, nil)
		e["camera"] = s.remoteCameraName(site, src)
		s.audit(typ, e, nil)
	}()
	t := targetOf(site)
	wt := wsTarget{host: t.hostname, port: t.port, hostHeader: t.host, path: t.prefix + path, secure: t.secure, authorization: "Bearer " + store.Str(site, "token")}
	if site["tunnel"] == true {
		wt.tunnelSite = store.Str(site, "id")
	}
	return s.pipeUpgrade(w, r, wt, still)
}

// mayWatch: may this person open (and keep open) live video of the site?
func mayWatch(me *Principal, siteID string, talk bool) bool {
	switch {
	case !siteAllowed(me, siteID),
		me.Hub && siteID != Local, // a hub never chains through another hub
		talk && (me.Hub || !me.Admin()),
		me.Hub && !hubView(),                     // the customer has not opened this server to the hub
		me.Admin() && !me.Hub && siteID != Local: // the provider's staff see status only
		return false
	}
	return true
}

// pipeUpgrade relays a WebSocket upgrade to the target (go2rtc, a remote site, or a site's tunnel socket) for as
// long as still says yes.
func (s *Server) pipeUpgrade(w http.ResponseWriter, r *http.Request, t wsTarget, still func() bool) error {
	var up net.Conn
	var err error
	switch {
	case t.tunnelSite != "":
		up, err = hub.Take(t.tunnelSite, hub.TakeTimeout)
	case t.secure:
		up, err = tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", net.JoinHostPort(t.host, t.port), &tls.Config{ServerName: t.host})
	default:
		up, err = net.DialTimeout("tcp", net.JoinHostPort(t.host, t.port), 10*time.Second)
	}
	if err != nil {
		rejectUpgrade(w, 502)
		return nil
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		up.Close()
		rejectUpgrade(w, 500)
		return nil
	}
	client, rw, err := hj.Hijack()
	if err != nil {
		up.Close()
		return nil
	}
	var head bytes.Buffer
	fmt.Fprintf(&head, "GET %s HTTP/1.1\r\nHost: %s\r\n", t.path, t.hostHeader)
	if t.authorization != "" {
		fmt.Fprintf(&head, "Authorization: %s\r\n", t.authorization)
	}
	for _, k := range []string{"Upgrade", "Connection", "Sec-Websocket-Key", "Sec-Websocket-Version", "Sec-Websocket-Extensions", "Sec-Websocket-Protocol"} {
		if v := r.Header.Get(k); v != "" {
			fmt.Fprintf(&head, "%s: %s\r\n", k, v)
		}
	}
	head.WriteString("\r\n")
	if _, err := up.Write(head.Bytes()); err != nil {
		up.Close()
		client.Close()
		return nil
	}
	// bytes the client sent right behind its request headers
	if n := rw.Reader.Buffered(); n > 0 {
		pending, _ := rw.Reader.Peek(n)
		_, _ = up.Write(pending)
	}
	done := make(chan struct{})
	go closeWhenNot(still, done, 10*time.Second, client, up)
	hub.Splice(client, up)
	close(done)
	return nil
}

// closeWhenNot cuts a running video relay once the viewer signed out, was removed or lost the site, or the
// install key has run out.
func closeWhenNot(still func() bool, done <-chan struct{}, every time.Duration, conns ...io.Closer) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			if !still() {
				for _, c := range conns {
					c.Close()
				}
				return
			}
		}
	}
}
