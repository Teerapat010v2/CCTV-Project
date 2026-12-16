package cam

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDigestKnownVector(t *testing.T) {
	// RFC 2617 section 3.5 example.
	ch := Challenge{Scheme: "digest", Params: map[string]string{
		"realm": "testrealm@host.com", "nonce": "dcd98b7102dd2f0e8b11d0f600bfb0c093", "qop": "auth",
		"opaque": "5ccc069c403ebaf9f0171e9517f40e41"}}
	got := authHeaderWith(ch, "GET", "/dir/index.html", "Mufasa", "Circle Of Life", "0a4f113b")
	want := `Digest username="Mufasa", realm="testrealm@host.com", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", uri="/dir/index.html", ` +
		`response="6629fae49393a05397450978507c4ef1", qop=auth, nc=00000001, cnonce="0a4f113b", opaque="5ccc069c403ebaf9f0171e9517f40e41"`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	// no qop: response = md5(ha1:nonce:ha2); algorithm appended
	ch2 := Challenge{Scheme: "digest", Params: map[string]string{"realm": "r", "nonce": "n", "algorithm": "MD5"}}
	got = authHeaderWith(ch2, "DESCRIBE", "rtsp://h/x", "u", "p", "c")
	ha1, ha2 := md5hex("u:r:p"), md5hex("DESCRIBE:rtsp://h/x")
	want = fmt.Sprintf(`Digest username="u", realm="r", nonce="n", uri="rtsp://h/x", response="%s", algorithm=MD5`, md5hex(ha1+":n:"+ha2))
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	if b := authHeaderWith(Challenge{Scheme: "basic"}, "X", "/", "u", "p", ""); b != "Basic dTpw" {
		t.Fatal(b)
	}
}

func TestParseChallenges(t *testing.T) {
	chs := ParseChallenges([][2]string{
		{"cseq", "1"},
		{"www-authenticate", `Digest realm="IP Camera(C1234)", nonce="abc123", stale="FALSE"`},
		{"www-authenticate", `Basic realm="x y"`},
		{"www-authenticate", `Digest realm="", qop="auth,auth-int", algorithm=MD5`},
	})
	if len(chs) != 3 || chs[0].Scheme != "digest" || chs[1].Scheme != "basic" {
		t.Fatalf("%+v", chs)
	}
	if chs[0].Params["realm"] != "IP Camera(C1234)" || chs[0].Params["nonce"] != "abc123" || chs[0].Params["stale"] != "FALSE" {
		t.Errorf("%+v", chs[0].Params)
	}
	if r, ok := chs[2].Params["realm"]; !ok || r != "" || chs[2].Params["qop"] != "auth,auth-int" || chs[2].Params["algorithm"] != "MD5" {
		t.Errorf("%+v", chs[2].Params)
	}
}

func TestVideoCodec(t *testing.T) {
	cases := map[string]string{
		"v=0\r\nm=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\nm=audio 0 RTP/AVP 0\r\na=rtpmap:0 PCMU/8000\r\n": "H264",
		"v=0\r\nm=audio 0 RTP/AVP 0\r\na=rtpmap:0 PCMU/8000\r\nm=video 0 RTP/AVP 98\r\na=rtpmap:98 H265/90000\r\n": "H265",
		"v=0\r\nm=video 0 RTP/AVP 98\r\na=rtpmap:98 HEVC/90000\r\n":                                                "H265",
		"v=0\r\nm=video 0 RTP/AVP 26\r\na=control:x\r\n":                                                           "MJPEG",
		"v=0\r\nm=video 0 RTP/AVP 96\r\na=rtpmap:96 JPEG/90000\r\n":                                                "MJPEG",
		"v=0\r\nm=audio 0 RTP/AVP 0\r\na=rtpmap:0 PCMU/8000\r\n":                                                   "",
		"": "",
	}
	for sdp, want := range cases {
		if got := videoCodec(sdp); got != want {
			t.Errorf("%q: got %q want %q", sdp, got, want)
		}
	}
}

// ---- fake RTSP camera

type fakeRTSP struct {
	ln        net.Listener
	user      string
	pass      string
	paths     map[string]bool // valid paths (without auth being required for non-listed => 404)
	mode      string          // "digest" (default), "basic", "noauth", "silent-after-auth", "hang", "401-no-challenge", "close-after-auth"
	describes atomic.Int32
	authed    atomic.Int32 // DESCRIBEs that carried Authorization
	sdp       string
}

func newFakeRTSP(t *testing.T, f *fakeRTSP) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f.ln = ln
	if f.sdp == "" {
		f.sdp = "v=0\r\nm=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\n"
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return ln.Addr().String()
}

func (f *fakeRTSP) serve(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	if f.mode == "hang" {
		time.Sleep(3 * time.Second)
		return
	}
	for {
		var lines []string
		for {
			l, err := br.ReadString('\n')
			if err != nil {
				return
			}
			l = strings.TrimRight(l, "\r\n")
			if l == "" {
				break
			}
			lines = append(lines, l)
		}
		if len(lines) == 0 {
			return
		}
		f.describes.Add(1)
		parts := strings.Fields(lines[0])
		uri := parts[1]
		hdr := map[string]string{}
		for _, l := range lines[1:] {
			k, v, _ := strings.Cut(l, ":")
			hdr[strings.ToLower(k)] = strings.TrimSpace(v)
		}
		cseq := hdr["cseq"]
		reply := func(code string, extra string, body string) {
			fmt.Fprintf(c, "RTSP/1.0 %s\r\nCSeq: %s\r\n%s", code, cseq, extra)
			if body != "" {
				fmt.Fprintf(c, "Content-Type: application/sdp\r\nContent-Length: %d\r\n", len(body))
			}
			fmt.Fprint(c, "\r\n"+body)
		}
		path := uri[strings.Index(uri[7:], "/")+7:]
		ok := f.paths[path]
		auth := hdr["authorization"]
		if auth != "" {
			f.authed.Add(1)
		}
		switch f.mode {
		case "noauth":
			if ok {
				reply("200 OK", "", f.sdp)
			} else {
				reply("404 Not Found", "", "")
			}
			continue
		case "401-no-challenge":
			reply("401 Unauthorized", "", "")
			continue
		}
		if auth == "" {
			if f.mode == "basic" {
				reply("401 Unauthorized", "WWW-Authenticate: Basic realm=\"cam\"\r\n", "")
			} else {
				reply("401 Unauthorized", "WWW-Authenticate: Digest realm=\"cam\", nonce=\"nonce123\", qop=\"auth\"\r\n", "")
			}
			continue
		}
		valid := false
		if f.mode == "basic" {
			valid = auth == "Basic "+b64(f.user+":"+f.pass)
		} else {
			valid = digestValid(auth, "DESCRIBE", uri, f.user, f.pass, "cam")
		}
		if !valid {
			switch f.mode {
			case "silent-after-auth":
				return // hang up without an answer
			case "second-401":
				reply("401 Unauthorized", "WWW-Authenticate: Digest realm=\"cam\", nonce=\"nonce456\"\r\n", "")
				continue
			}
			reply("401 Unauthorized", "WWW-Authenticate: Digest realm=\"cam\", nonce=\"nonce123\", qop=\"auth\"\r\n", "")
			continue
		}
		if !ok {
			reply("404 Not Found", "", "")
			continue
		}
		reply("200 OK", "", f.sdp)
	}
}

func TestRTSPCheckDigestOK(t *testing.T) {
	f := &fakeRTSP{user: "admin", pass: "p@ss:1", paths: map[string]bool{"/stream1": true}}
	addr := newFakeRTSP(t, f)
	r := RTSPCheck(context.Background(), "rtsp://admin:p%40ss%3A1@"+addr+"/stream1")
	if r.Result != "ok" || r.Status != 200 || r.Codec != "H264" {
		t.Fatalf("%+v", r)
	}
	if f.describes.Load() != 2 {
		t.Errorf("describes %d", f.describes.Load())
	}
}

func TestRTSPCheckBasic(t *testing.T) {
	f := &fakeRTSP{user: "u", pass: "p", paths: map[string]bool{"/": true}, mode: "basic"}
	addr := newFakeRTSP(t, f)
	if r := RTSPCheck(context.Background(), "rtsp://u:p@"+addr+"/"); r.Result != "ok" {
		t.Fatalf("%+v", r)
	}
	if r := RTSPCheck(context.Background(), "rtsp://u:wrong@"+addr+"/"); r.Result != "bad-password" || r.Status != 401 {
		t.Fatalf("%+v", r)
	}
}

func TestRTSPCheckBadPasswordSendsOneLogin(t *testing.T) {
	f := &fakeRTSP{user: "u", pass: "right", paths: map[string]bool{"/s": true}}
	addr := newFakeRTSP(t, f)
	r := RTSPCheck(context.Background(), "rtsp://u:wrong@"+addr+"/s")
	if r.Result != "bad-password" || r.Status != 401 {
		t.Fatalf("%+v", r)
	}
	if f.authed.Load() != 1 || f.describes.Load() != 2 {
		t.Errorf("a wrong password must be sent exactly once: authed=%d describes=%d", f.authed.Load(), f.describes.Load())
	}
}

func TestRTSPCheckSilentAfterLoginIsBadPassword(t *testing.T) {
	f := &fakeRTSP{user: "u", pass: "right", paths: map[string]bool{"/s": true}, mode: "silent-after-auth"}
	addr := newFakeRTSP(t, f)
	if r := RTSPCheck(context.Background(), "rtsp://u:wrong@"+addr+"/s"); r.Result != "bad-password" {
		t.Fatalf("%+v", r)
	}
	if f.authed.Load() != 1 {
		t.Errorf("authed=%d", f.authed.Load())
	}
}

func TestRTSPCheckNotFoundAndNoAuth(t *testing.T) {
	f := &fakeRTSP{user: "u", pass: "p", paths: map[string]bool{"/real": true}}
	addr := newFakeRTSP(t, f)
	if r := RTSPCheck(context.Background(), "rtsp://u:p@"+addr+"/missing"); r.Result != "not-found" || r.Status != 404 {
		t.Fatalf("%+v", r)
	}
	g := &fakeRTSP{paths: map[string]bool{"/open": true}, mode: "noauth"}
	addr = newFakeRTSP(t, g)
	if r := RTSPCheck(context.Background(), "rtsp://"+addr+"/open"); r.Result != "ok" {
		t.Fatalf("%+v", r)
	}
	if g.describes.Load() != 1 {
		t.Error("no login should be sent when the camera never asks")
	}
}

func TestRTSPCheck401WithoutChallenge(t *testing.T) {
	f := &fakeRTSP{mode: "401-no-challenge"}
	addr := newFakeRTSP(t, f)
	if r := RTSPCheck(context.Background(), "rtsp://u:p@"+addr+"/x"); r.Result != "error" || r.Status != 401 {
		t.Fatalf("%+v", r)
	}
}

func TestRTSPCheckUnreachableAndInvalid(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	if r := RTSPCheck(context.Background(), "rtsp://u:p@"+addr+"/x"); r.Result != "unreachable" {
		t.Fatalf("%+v", r)
	}
	for _, u := range []string{"http://x/y", "not a url", "", "rtsp://%zz@h/"} {
		if r := RTSPCheck(context.Background(), u); r.Result != "error" {
			t.Errorf("%q %+v", u, r)
		}
	}
}

func TestRTSPCheckTimeout(t *testing.T) {
	f := &fakeRTSP{mode: "hang"}
	addr := newFakeRTSP(t, f)
	start := time.Now()
	r := rtspCheck(context.Background(), "rtsp://u:p@"+addr+"/x", 300*time.Millisecond)
	if r.Result != "unreachable" || time.Since(start) > 2*time.Second {
		t.Fatalf("%+v after %v", r, time.Since(start))
	}
}

func TestRTSPCheckCancel(t *testing.T) {
	f := &fakeRTSP{mode: "hang"}
	addr := newFakeRTSP(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	r := RTSPCheck(ctx, "rtsp://u:p@"+addr+"/x")
	if r.Result != "error" || time.Since(start) > 2*time.Second {
		t.Fatalf("%+v after %v", r, time.Since(start))
	}
}

// ---- detect

func TestRTSPDetectFindsPathAndSub(t *testing.T) {
	f := &fakeRTSP{user: "u", pass: "p", paths: map[string]bool{"/cam/realmonitor?channel=1&subtype=0": true, "/cam/realmonitor?channel=1&subtype=1": true}}
	addr := newFakeRTSP(t, f)
	r := RTSPDetect(context.Background(), "rtsp://u:p@"+addr, "", "")
	want := DetectResult{Result: "ok", Label: "Dahua / Imou / Amcrest", PathMain: "/cam/realmonitor?channel=1&subtype=0", PathSub: "/cam/realmonitor?channel=1&subtype=1", CodecMain: "H264", CodecSub: "H264"}
	if !reflect.DeepEqual(r, want) {
		t.Fatalf("%+v", r)
	}
}

func TestRTSPDetectPrefersGivenPathAndFallsBackSub(t *testing.T) {
	f := &fakeRTSP{user: "u", pass: "p", paths: map[string]bool{"/mine": true}}
	addr := newFakeRTSP(t, f)
	r := RTSPDetect(context.Background(), "rtsp://u:p@"+addr, "/mine", "/mine-sub")
	if r.Result != "ok" || r.PathMain != "/mine" || r.PathSub != "/mine" || r.Label != "" {
		t.Fatalf("%+v", r)
	}
	// first try was the preferred path only
	if f.describes.Load() != 4 { // main (2) + sub (2)
		t.Errorf("describes %d", f.describes.Load())
	}
}

func TestRTSPDetectStopsAtBadPassword(t *testing.T) {
	f := &fakeRTSP{user: "u", pass: "right", paths: map[string]bool{"/live": true}}
	addr := newFakeRTSP(t, f)
	r := RTSPDetect(context.Background(), "rtsp://u:wrong@"+addr, "", "")
	if r.Result != "bad-password" {
		t.Fatalf("%+v", r)
	}
	if f.authed.Load() != 1 {
		t.Errorf("a wrong password must not be retried on the other paths: authed=%d", f.authed.Load())
	}
}

func TestRTSPDetectNotFoundAndUnreachable(t *testing.T) {
	f := &fakeRTSP{user: "u", pass: "p", paths: map[string]bool{}}
	addr := newFakeRTSP(t, f)
	r := RTSPDetect(context.Background(), "rtsp://u:p@"+addr, "", "")
	if r.Result != "not-found" {
		t.Fatalf("%+v", r)
	}
	if f.describes.Load() != int32(2*len(KnownPaths)) {
		t.Errorf("describes %d", f.describes.Load())
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := ln.Addr().String()
	ln.Close()
	if r := RTSPDetect(context.Background(), "rtsp://u:p@"+dead, "", ""); r.Result != "unreachable" {
		t.Fatalf("%+v", r)
	}
}

func TestRTSPDetectOrderAndDedupe(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	fake := func(_ context.Context, u string) CheckResult {
		mu.Lock()
		seen = append(seen, u)
		mu.Unlock()
		return CheckResult{Result: "not-found"}
	}
	rtspDetect(context.Background(), "B", "/Streaming/Channels/101", "", fake)
	if seen[0] != "B/Streaming/Channels/101" || len(seen) != len(KnownPaths) {
		t.Errorf("%d %v", len(seen), seen[:2])
	}
}
