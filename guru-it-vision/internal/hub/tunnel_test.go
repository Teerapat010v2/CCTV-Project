package hub

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// hubServer is a minimal hub: /api/tunnel with a bearer token hands the socket to Accept.
func hubServer(t *testing.T, h *Hub, token, siteID string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tunnel" || BearerToken(r) != token {
			http.Error(w, "no", 401)
			return
		}
		if err := h.ServeUpgrade(w, r, siteID); err != nil {
			t.Log("upgrade:", err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestTunnelRoundTrip(t *testing.T) {
	h := NewHub()
	defer h.Close()
	srv := hubServer(t, h, "tok", "site1")
	c := NewClient()
	defer c.Close()
	var served sync.Map
	c.Connect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Store(r.URL.Path, true)
		fmt.Fprintf(w, "hello %s auth=%s", r.URL.Path, r.Header.Get("Authorization"))
	}), srv.URL, "tok")
	waitFor(t, "pool filled", func() bool { return h.IdleCount("site1") == Pool })
	if st := c.Status(); !st.Connected || st.Error != "" || st.Since == 0 || st.URL != srv.URL {
		t.Fatalf("status %+v", st)
	}
	if h.SeenAt("site1") == 0 {
		t.Fatal("seenAt")
	}

	cl := &http.Client{Transport: h.Transport("site1"), Timeout: 5 * time.Second}
	req, _ := http.NewRequest("GET", "http://tunnel.invalid/api/x", nil)
	req.Header.Set("Authorization", "Bearer sitekey")
	res, err := cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "hello /api/x auth=Bearer sitekey" {
		t.Fatalf("body %q", body)
	}
	// the used socket is replaced
	waitFor(t, "pool refilled", func() bool { return h.IdleCount("site1") == Pool })
}

func TestTunnelParallel(t *testing.T) {
	h := NewHub()
	defer h.Close()
	srv := hubServer(t, h, "tok", "s")
	c := NewClient()
	defer c.Close()
	c.Connect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Millisecond)
		io.WriteString(w, r.URL.Query().Get("n"))
	}), srv.URL, "tok")
	waitFor(t, "pool", func() bool { return h.IdleCount("s") == Pool })
	cl := &http.Client{Transport: h.Transport("s"), Timeout: 15 * time.Second}
	var wg sync.WaitGroup
	errs := make(chan error, 60)
	for i := 0; i < 60; i++ { // more than the pool: later ones wait for replacements
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res, err := cl.Get(fmt.Sprintf("http://tunnel.invalid/?n=%d", i))
			if err != nil {
				errs <- err
				return
			}
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if string(b) != fmt.Sprint(i) {
				errs <- fmt.Errorf("got %q want %d", b, i)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

func TestTunnelBadToken(t *testing.T) {
	h := NewHub()
	defer h.Close()
	srv := hubServer(t, h, "tok", "s")
	c := NewClient()
	defer c.Close()
	c.Connect(http.NotFoundHandler(), srv.URL, "wrong")
	waitFor(t, "error", func() bool { return c.Status().Error != "" })
	st := c.Status()
	if st.Connected || st.Error != "เซิร์ฟเวอร์กลางไม่รู้จักเครื่องนี้ (ถูกลบหรือกุญแจเปลี่ยน)" {
		t.Fatalf("%+v", st)
	}
	if h.IdleCount("s") != 0 {
		t.Fatal("idle")
	}
}

func TestInvalidURLAndRefused(t *testing.T) {
	c := NewClient()
	defer c.Close()
	c.Connect(http.NotFoundHandler(), "ftp://x", "t")
	if st := c.Status(); st.Error != "ที่อยู่เซิร์ฟเวอร์กลางไม่ถูกต้อง" {
		t.Fatalf("%+v", st)
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	c.Connect(http.NotFoundHandler(), "http://"+addr, "t")
	waitFor(t, "refused", func() bool {
		return strings.HasPrefix(c.Status().Error, "เชื่อมต่อเซิร์ฟเวอร์กลางไม่ได้")
	})
}

func TestTakeOfflineAndWaiter(t *testing.T) {
	h := NewHub()
	defer h.Close()
	t0 := time.Now()
	if _, err := h.Take("none", 100*time.Millisecond); err != ErrOffline || time.Since(t0) < 90*time.Millisecond {
		t.Fatalf("err %v", err)
	}
	// a Take that is waiting gets the next accepted socket directly
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	got := make(chan error, 1)
	go func() {
		c, err := h.Take("w", 2*time.Second)
		if c != nil {
			c.Close()
		}
		got <- err
	}()
	time.Sleep(50 * time.Millisecond)
	go io.Copy(io.Discard, b)
	if err := h.Accept(a, "w"); err != nil {
		t.Fatal(err)
	}
	if err := <-got; err != nil {
		t.Fatal(err)
	}
}

func TestDroppedIdleSocket(t *testing.T) {
	h := NewHub()
	defer h.Close()
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	var peers []net.Conn
	var mu sync.Mutex
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			peers = append(peers, c)
			mu.Unlock()
			h.Accept(c, "d")
		}
	}()
	var clients []net.Conn
	for i := 0; i < 3; i++ {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		clients = append(clients, c)
	}
	waitFor(t, "3 idle", func() bool { return h.IdleCount("d") == 3 })
	clients[0].Close() // the oldest dies silently
	waitFor(t, "2 idle", func() bool { return h.IdleCount("d") == 2 })
	clients[1].Close()
	// Take skips dead sockets and returns the live one, which works in both directions
	c, err := h.Take("d", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	go clients[2].Write([]byte("pong"))
	buf := make([]byte, 4)
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "pong" {
		t.Fatalf("%q %v", buf, err)
	}
	if h.IdleCount("d") != 0 {
		t.Fatal("idle should be 0")
	}
}

func TestClientReconnectsAfterHubDrop(t *testing.T) {
	old := BackoffStart
	BackoffStart = 20 * time.Millisecond
	defer func() { BackoffStart = old }()
	h := NewHub()
	srv := hubServer(t, h, "tok", "r")
	c := NewClient()
	defer c.Close()
	c.Connect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }), srv.URL, "tok")
	waitFor(t, "pool", func() bool { return h.IdleCount("r") == Pool })
	h.Forget("r") // hub drops all its idle sockets
	waitFor(t, "pool again", func() bool { return h.IdleCount("r") == Pool })
	if !c.Status().Connected {
		t.Fatal("not connected")
	}
}

func TestDisconnect(t *testing.T) {
	h := NewHub()
	srv := hubServer(t, h, "tok", "x")
	c := NewClient()
	c.Connect(http.NotFoundHandler(), srv.URL, "tok")
	waitFor(t, "pool", func() bool { return h.IdleCount("x") == Pool })
	c.Connect(nil, "", "")
	waitFor(t, "idle closed", func() bool { return h.IdleCount("x") == 0 })
	if st := c.Status(); st.Connected || st.URL != "" {
		t.Fatalf("%+v", st)
	}
	c.Close()
}
