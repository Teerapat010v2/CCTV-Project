// Package hub is the Go port of server/tunnel.js (reverse tunnel, hub and site side) and of
// server/updater.js + server/apply-update.js (signed self-update of the single binary).
package hub

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrOffline is returned by Take when no tunnel socket shows up in time (Node: Error('tunnel offline')).
var ErrOffline = errors.New("tunnel offline")

// TakeTimeout is how long Take waits for the site to open another socket (Node: 5000 ms).
var TakeTimeout = 5 * time.Second

const upgradeResponse = "HTTP/1.1 101 Switching Protocols\r\nUpgrade: giv-tunnel\r\nConnection: Upgrade\r\n\r\n"

// BearerToken extracts the token of an "Authorization: Bearer <token>" header ("" if absent).
func BearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(h[7:])
}

func tuneConn(c net.Conn) {
	for i := 0; i < 4 && c != nil; i++ {
		switch t := c.(type) {
		case *net.TCPConn:
			_ = t.SetKeepAlive(true)
			_ = t.SetKeepAlivePeriod(30 * time.Second)
			_ = t.SetNoDelay(true)
			return
		case *tls.Conn:
			c = t.NetConn()
		default:
			return
		}
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// ---------------------------------------------------------------- hub side

type idleConn struct {
	conn   net.Conn
	done   chan struct{} // closed when the watcher goroutine has returned
	taking bool          // guarded by Hub.mu
	pre    byte
	hasPre bool
	rerr   error
}

type waiter struct{ ch chan net.Conn }

type siteState struct {
	idle    []*idleConn // oldest first
	waiting []*waiter
	seen    time.Time
}

// Hub keeps the idle sockets that customer servers opened towards it.
type Hub struct {
	mu         sync.Mutex
	sites      map[string]*siteState
	closed     bool
	transports map[string]*http.Transport
}

// NewHub makes an empty Hub.
func NewHub() *Hub {
	return &Hub{sites: map[string]*siteState{}, transports: map[string]*http.Transport{}}
}

// Default is the process-wide hub used by the package-level functions.
var Default = NewHub()

func (h *Hub) site(id string) *siteState {
	s := h.sites[id]
	if s == nil {
		s = &siteState{}
		h.sites[id] = s
	}
	return s
}

// Accept takes over an already hijacked connection from a site: it answers 101 and keeps the socket
// idle until Take hands it out. On error the connection is closed.
func (h *Hub) Accept(conn net.Conn, siteID string) error {
	if _, err := io.WriteString(conn, upgradeResponse); err != nil {
		conn.Close()
		return err
	}
	tuneConn(conn)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		conn.Close()
		return ErrOffline
	}
	s := h.site(siteID)
	s.seen = time.Now()
	if len(s.waiting) > 0 {
		w := s.waiting[0]
		s.waiting = s.waiting[1:]
		h.mu.Unlock()
		w.ch <- conn // buffered, never blocks
		return nil
	}
	ic := &idleConn{conn: conn, done: make(chan struct{})}
	s.idle = append(s.idle, ic)
	h.mu.Unlock()
	go h.watch(siteID, ic)
	return nil
}

// watch notices a dead idle socket (the site never speaks first, so any read result means trouble).
func (h *Hub) watch(siteID string, ic *idleConn) {
	defer close(ic.done)
	var b [1]byte
	n, err := ic.conn.Read(b[:])
	if n > 0 {
		ic.pre, ic.hasPre = b[0], true
	}
	ic.rerr = err
	h.mu.Lock()
	if ic.taking {
		h.mu.Unlock()
		return
	}
	if s := h.sites[siteID]; s != nil {
		for i, x := range s.idle {
			if x == ic {
				s.idle = append(s.idle[:i], s.idle[i+1:]...)
				break
			}
		}
	}
	h.mu.Unlock()
	ic.conn.Close()
}

type prefixConn struct {
	net.Conn
	pre []byte
}

func (p *prefixConn) Read(b []byte) (int, error) {
	if len(p.pre) > 0 {
		n := copy(b, p.pre)
		p.pre = p.pre[n:]
		return n, nil
	}
	return p.Conn.Read(b)
}

// reclaim stops the watcher of a popped idle conn and returns a usable conn, or nil if it was dead.
func reclaim(ic *idleConn) net.Conn {
	_ = ic.conn.SetReadDeadline(time.Unix(1, 0))
	<-ic.done
	if ic.rerr != nil && !isTimeout(ic.rerr) {
		ic.conn.Close()
		return nil
	}
	_ = ic.conn.SetReadDeadline(time.Time{})
	if ic.hasPre {
		return &prefixConn{Conn: ic.conn, pre: []byte{ic.pre}}
	}
	return ic.conn
}

// Take hands out the oldest idle socket of a site, waiting up to timeout for one (ErrOffline otherwise).
func (h *Hub) Take(siteID string, timeout time.Duration) (net.Conn, error) {
	for {
		h.mu.Lock()
		s := h.site(siteID)
		if len(s.idle) == 0 {
			break // still holding the lock
		}
		ic := s.idle[0]
		s.idle = s.idle[1:]
		ic.taking = true
		h.mu.Unlock()
		if c := reclaim(ic); c != nil {
			h.mu.Lock()
			h.site(siteID).seen = time.Now()
			h.mu.Unlock()
			return c, nil
		}
	}
	if h.closed {
		h.mu.Unlock()
		return nil, ErrOffline
	}
	s := h.site(siteID)
	w := &waiter{ch: make(chan net.Conn, 1)}
	s.waiting = append(s.waiting, w)
	h.mu.Unlock()

	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case c := <-w.ch:
		if c == nil {
			return nil, ErrOffline
		}
		h.mu.Lock()
		h.site(siteID).seen = time.Now()
		h.mu.Unlock()
		return c, nil
	case <-t.C:
	}
	h.mu.Lock()
	found := false
	for i, x := range s.waiting {
		if x == w {
			s.waiting = append(s.waiting[:i], s.waiting[i+1:]...)
			found = true
			break
		}
	}
	h.mu.Unlock()
	if !found { // handed a socket in the same instant
		if c := <-w.ch; c != nil {
			return c, nil
		}
	}
	return nil, ErrOffline
}

// IdleCount is the number of idle sockets currently held for a site.
func (h *Hub) IdleCount(siteID string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sites[siteID]; s != nil {
		return len(s.idle)
	}
	return 0
}

// SeenAt is when a socket of the site was last accepted or taken, in Unix milliseconds (0 = never).
func (h *Hub) SeenAt(siteID string) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sites[siteID]; s != nil && !s.seen.IsZero() {
		return s.seen.UnixMilli()
	}
	return 0
}

// Forget closes and drops everything held for a site (use when a site is deleted).
func (h *Hub) Forget(siteID string) {
	h.mu.Lock()
	s := h.sites[siteID]
	delete(h.sites, siteID)
	tr := h.transports[siteID]
	delete(h.transports, siteID)
	h.mu.Unlock()
	if tr != nil {
		tr.CloseIdleConnections()
	}
	drop(s)
}

func drop(s *siteState) {
	if s == nil {
		return
	}
	for _, ic := range s.idle {
		ic.conn.Close()
	}
	for _, w := range s.waiting {
		w.ch <- nil
	}
}

// Close shuts the hub: closes every idle socket and fails every waiting Take. Later Accepts are refused.
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	all := h.sites
	h.sites = map[string]*siteState{}
	h.mu.Unlock()
	for _, s := range all {
		drop(s)
	}
}

// ServeUpgrade is the glue for the /api/tunnel route: after the caller has authenticated the site
// (see BearerToken) it hijacks the request and hands the socket to Accept.
func (h *Hub) ServeUpgrade(w http.ResponseWriter, r *http.Request, siteID string) error {
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return errors.New("hub: response writer cannot hijack")
	}
	conn, _, err := hj.Hijack()
	if err != nil {
		return err
	}
	return h.Accept(conn, siteID)
}

// DialContext returns a dial function that ignores the address and hands out a tunnel socket of the
// site: for http.Transport.DialContext (what tunnelAgent does in app.js).
func (h *Hub) DialContext(siteID string) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		return h.TakeContext(ctx, siteID, TakeTimeout)
	}
}

// Transport returns a (cached) http.Transport that sends every request over its own tunnel socket,
// without connection reuse, like the Node tunnelAgent. Requests should use the URL http://tunnel.invalid/...
func (h *Hub) Transport(siteID string) *http.Transport {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t := h.transports[siteID]; t != nil {
		return t
	}
	t := &http.Transport{DialContext: h.DialContext(siteID), DisableKeepAlives: true, Proxy: nil}
	h.transports[siteID] = t
	return t
}

// Splice copies both ways between a and b until either side ends, then closes both
// (the websocket path of pipeUpgrade).
func Splice(a, b net.Conn) {
	var wg sync.WaitGroup
	cp := func(dst, src net.Conn) {
		defer wg.Done()
		_, _ = io.Copy(dst, src)
		dst.Close()
		src.Close()
	}
	wg.Add(2)
	go cp(a, b)
	go cp(b, a)
	wg.Wait()
}

// Package-level helpers on the Default hub.

// Accept is Default.Accept.
func Accept(conn net.Conn, siteID string) error { return Default.Accept(conn, siteID) }

// Take is Default.Take.
func Take(siteID string, timeout time.Duration) (net.Conn, error) {
	return Default.Take(siteID, timeout)
}

// IdleCount is Default.IdleCount.
func IdleCount(siteID string) int { return Default.IdleCount(siteID) }

// SeenAt is Default.SeenAt.
func SeenAt(siteID string) int64 { return Default.SeenAt(siteID) }

// TakeContext is Take that also gives up when ctx is cancelled.
func (h *Hub) TakeContext(ctx context.Context, siteID string, timeout time.Duration) (net.Conn, error) {
	type res struct {
		c   net.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() {
		c, err := h.Take(siteID, timeout)
		ch <- res{c, err}
	}()
	select {
	case r := <-ch:
		return r.c, r.err
	case <-ctx.Done():
		go func() { // do not leak a socket that arrives after the caller left
			if r := <-ch; r.c != nil {
				r.c.Close()
			}
		}()
		return nil, ctx.Err()
	}
}
