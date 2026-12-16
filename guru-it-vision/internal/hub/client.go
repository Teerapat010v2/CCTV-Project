package hub

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Site-side tunables (Node: POOL, ROTATE_MS, 15 s handshake timeout, 2 s..60 s backoff).
var (
	Pool             = 6
	Rotate           = 4 * time.Minute
	HandshakeTimeout = 15 * time.Second
	BackoffStart     = 2 * time.Second
	BackoffMax       = 60 * time.Second
)

// ClientStatus is the JSON the UI reads next to {hub, name} in /api/connect.
type ClientStatus struct {
	URL       string `json:"url"`
	Connected bool   `json:"connected"`
	Error     string `json:"error"`
	Since     int64  `json:"since"` // Unix ms of the first live socket, 0 when none
}

// Client dials out to a hub and serves the requests that arrive over the sockets it gets.
type Client struct {
	mu   sync.Mutex
	sess *session
}

// NewClient makes an idle Client.
func NewClient() *Client { return &Client{} }

var defaultClient = NewClient()

// session is one Connect() configuration; replacing it leaves requests in flight to finish.
type session struct {
	handler http.Handler
	rawURL  string
	u       *url.URL
	token   string

	mu      sync.Mutex
	idle    int
	pending int
	err     string
	since   time.Time
	backoff time.Duration
	timer   *time.Timer
	closed  bool
	unused  map[*siteConn]struct{}

	ctx    context.Context
	cancel context.CancelFunc
	ln     *chanListener
	srv    *http.Server
}

// Connect (re)starts dialling hubURL with the site token and serves handler on the tunnel sockets.
// An empty hubURL stops it (Node: connect(server, null, ”)). Existing sockets that already carry a
// request keep running; idle ones of the previous configuration are closed.
func (c *Client) Connect(handler http.Handler, hubURL, token string) {
	c.mu.Lock()
	old := c.sess
	c.sess = nil
	var s *session
	if hubURL != "" {
		s = newSession(handler, hubURL, token)
		c.sess = s
	}
	c.mu.Unlock()
	if old != nil {
		old.stop(false)
	}
	if s != nil {
		s.start()
	}
}

// Status is the current ClientStatus.
func (c *Client) Status() ClientStatus {
	c.mu.Lock()
	s := c.sess
	c.mu.Unlock()
	if s == nil {
		return ClientStatus{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := ClientStatus{URL: s.rawURL, Connected: s.idle > 0, Error: s.err}
	if !s.since.IsZero() {
		st.Since = s.since.UnixMilli()
	}
	return st
}

// Close stops dialling and closes every tunnel socket, including ones serving a request.
func (c *Client) Close() {
	c.mu.Lock()
	old := c.sess
	c.sess = nil
	c.mu.Unlock()
	if old != nil {
		old.stop(true)
	}
}

// Connect is Client.Connect on the default client.
func Connect(handler http.Handler, hubURL, token string) {
	defaultClient.Connect(handler, hubURL, token)
}

// TunnelStatus is Client.Status on the default client (Node: clientStatus()).
func TunnelStatus() ClientStatus { return defaultClient.Status() }

// Disconnect is Connect(nil, "", "") on the default client.
func Disconnect() { defaultClient.Connect(nil, "", "") }

// Stop closes the default client completely.
func Stop() { defaultClient.Close() }

func newSession(h http.Handler, rawURL, token string) *session {
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{handler: h, rawURL: rawURL, token: token, ctx: ctx, cancel: cancel, unused: map[*siteConn]struct{}{}}
	s.ln = newChanListener()
	s.srv = &http.Server{Handler: h}
	if u, err := url.Parse(rawURL); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" {
		s.u = u
	} else {
		s.err = "ที่อยู่เซิร์ฟเวอร์กลางไม่ถูกต้อง"
	}
	return s
}

func (s *session) start() {
	if s.u == nil {
		return // Node spins forever here; we just report the error
	}
	go func() { _ = s.srv.Serve(s.ln) }()
	s.mu.Lock()
	s.fill()
	s.mu.Unlock()
}

// stop ends the session. hard also kills sockets that are serving a request.
func (s *session) stop(hard bool) {
	s.mu.Lock()
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	var idle []*siteConn
	for c := range s.unused {
		idle = append(idle, c)
	}
	s.mu.Unlock()
	s.cancel()
	s.ln.Close()
	for _, c := range idle {
		c.Close()
	}
	if hard {
		_ = s.srv.Close()
	}
}

// fill opens sockets up to Pool; s.mu held.
func (s *session) fill() {
	for !s.closed && s.idle+s.pending < Pool {
		s.pending++
		go s.dial()
	}
}

// retryLater schedules a fill with exponential backoff; s.mu held.
func (s *session) retryLater() {
	if s.timer != nil || s.closed {
		return
	}
	if s.backoff == 0 {
		s.backoff = BackoffStart
	}
	s.backoff *= 2
	if s.backoff > BackoffMax {
		s.backoff = BackoffMax
	}
	s.timer = time.AfterFunc(s.backoff, func() {
		s.mu.Lock()
		s.timer = nil
		s.fill()
		s.mu.Unlock()
	})
}

func errCode(err error) string {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "ETIMEDOUT"
	}
	m := err.Error()
	switch {
	case strings.Contains(m, "refused"):
		return "ECONNREFUSED"
	case strings.Contains(m, "no such host"):
		return "ENOTFOUND"
	case strings.Contains(m, "reset"):
		return "ECONNRESET"
	}
	return m
}

// failed records a dial failure.
func (s *session) failed(msg string) {
	s.mu.Lock()
	s.pending--
	if !s.closed {
		s.err = msg
		s.retryLater()
	}
	s.mu.Unlock()
}

func (s *session) dial() {
	conn, br, status, err := s.handshake()
	if err != nil {
		s.failed(fmt.Sprintf("เชื่อมต่อเซิร์ฟเวอร์กลางไม่ได้ (%s)", errCode(err)))
		return
	}
	if status != http.StatusSwitchingProtocols {
		var msg string
		if status == 401 || status == 403 {
			msg = "เซิร์ฟเวอร์กลางไม่รู้จักเครื่องนี้ (ถูกลบหรือกุญแจเปลี่ยน)"
		} else {
			msg = fmt.Sprintf("เซิร์ฟเวอร์กลางตอบ %d", status)
		}
		conn.Close()
		s.failed(msg)
		return
	}
	tuneConn(conn)
	sc := &siteConn{Conn: conn, s: s}
	if n := br.Buffered(); n > 0 {
		pre, _ := br.Peek(n)
		sc.pre = append([]byte(nil), pre...)
	}
	s.mu.Lock()
	s.pending--
	if s.closed {
		s.mu.Unlock()
		conn.Close()
		return
	}
	s.idle++
	s.err = ""
	s.backoff = 0
	if s.since.IsZero() {
		s.since = time.Now()
	}
	s.unused[sc] = struct{}{}
	sc.rotate = time.AfterFunc(Rotate, func() { // an unused socket may have died silently: replace it
		s.mu.Lock()
		_, unused := s.unused[sc]
		s.mu.Unlock()
		if unused {
			sc.Close()
		}
	})
	s.mu.Unlock()
	if !s.ln.push(sc) {
		sc.Close()
	}
}

func (s *session) handshake() (net.Conn, *bufio.Reader, int, error) {
	u := s.u
	secure := u.Scheme == "https"
	port := u.Port()
	if port == "" {
		port = map[bool]string{true: "443", false: "80"}[secure]
	}
	ctx, cancel := context.WithTimeout(s.ctx, HandshakeTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return nil, nil, 0, err
	}
	if secure {
		tc := tls.Client(conn, &tls.Config{ServerName: u.Hostname()})
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, nil, 0, err
		}
		conn = tc
	}
	_ = conn.SetDeadline(time.Now().Add(HandshakeTimeout))
	req := &http.Request{
		Method: "GET", Host: u.Host,
		URL: &url.URL{Path: strings.TrimRight(u.Path, "/") + "/api/tunnel"},
		Header: http.Header{
			"Connection":    {"Upgrade"},
			"Upgrade":       {"giv-tunnel"},
			"Authorization": {"Bearer " + s.token},
		},
	}
	req.Proto, req.ProtoMajor, req.ProtoMinor = "HTTP/1.1", 1, 1
	if err := req.Write(conn); err != nil {
		conn.Close()
		return nil, nil, 0, err
	}
	br := bufio.NewReader(conn)
	res, err := http.ReadResponse(br, req)
	if err != nil {
		conn.Close()
		return nil, nil, 0, err
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		return conn, br, res.StatusCode, nil
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, br, res.StatusCode, nil
}

// siteConn is a tunnel socket handed to the local HTTP server. The first byte the hub sends marks it
// as used (a replacement is opened); closing it frees its slot.
type siteConn struct {
	net.Conn
	s      *session
	pre    []byte
	rotate *time.Timer
	once   sync.Once
	used   sync.Once
}

func (c *siteConn) Read(b []byte) (int, error) {
	var n int
	var err error
	if len(c.pre) > 0 {
		n = copy(b, c.pre)
		c.pre = c.pre[n:]
	} else {
		n, err = c.Conn.Read(b)
	}
	if n > 0 {
		c.used.Do(c.markUsed)
	}
	return n, err
}

func (c *siteConn) markUsed() {
	s := c.s
	s.mu.Lock()
	if _, ok := s.unused[c]; ok {
		delete(s.unused, c)
		s.idle--
		s.fill()
	}
	s.mu.Unlock()
	if c.rotate != nil {
		c.rotate.Stop()
	}
}

func (c *siteConn) Close() error {
	var err error
	c.once.Do(func() {
		err = c.Conn.Close()
		c.used.Do(c.markUsed)
		s := c.s
		s.mu.Lock()
		if s.idle == 0 && !s.closed {
			s.since = time.Time{}
			s.retryLater()
		}
		s.mu.Unlock()
	})
	return err
}

// chanListener feeds tunnel sockets to http.Server.Serve.
type chanListener struct {
	ch   chan net.Conn
	done chan struct{}
	once sync.Once
}

func newChanListener() *chanListener {
	return &chanListener{ch: make(chan net.Conn), done: make(chan struct{})}
}

func (l *chanListener) push(c net.Conn) bool {
	select {
	case l.ch <- c:
		return true
	case <-l.done:
		return false
	}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error { l.once.Do(func() { close(l.done) }); return nil }

type tunnelAddr struct{}

func (tunnelAddr) Network() string { return "giv-tunnel" }
func (tunnelAddr) String() string  { return "giv-tunnel" }

func (l *chanListener) Addr() net.Addr { return tunnelAddr{} }
