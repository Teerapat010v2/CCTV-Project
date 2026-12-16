package cam

import (
	"bufio"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Checks an RTSP URL really works: connects, sends DESCRIBE, answers the camera's Digest/Basic
// login challenge, and reports whether the username/password and stream path are right.

// Check results.
const (
	ResultOK          = "ok"
	ResultBadPassword = "bad-password"
	ResultNotFound    = "not-found"
	ResultUnreachable = "unreachable"
	ResultError       = "error"
)

// CheckResult is the outcome of RTSPCheck.
type CheckResult struct {
	Result string `json:"result"` // ok | bad-password | not-found | unreachable | error
	Status int    `json:"status,omitempty"`
	Codec  string `json:"codec,omitempty"` // H264, H265, MJPEG or ""
}

// DetectResult is the outcome of RTSPDetect.
type DetectResult struct {
	Result    string `json:"result"` // ok | bad-password | not-found | unreachable
	Label     string `json:"label,omitempty"`
	PathMain  string `json:"pathMain,omitempty"`
	PathSub   string `json:"pathSub,omitempty"`
	CodecMain string `json:"codecMain,omitempty"`
	CodecSub  string `json:"codecSub,omitempty"`
}

// Challenge is one parsed WWW-Authenticate header.
type Challenge struct {
	Scheme string // lower case: "digest" or "basic"
	Params map[string]string
}

var paramRE = regexp.MustCompile(`(\w+)=(?:"([^"]*)"|([^,\s]*))`)

// ParseChallenges extracts the WWW-Authenticate challenges from headers (key lower-cased).
func ParseChallenges(headers [][2]string) []Challenge {
	var out []Challenge
	for _, h := range headers {
		if h[0] != "www-authenticate" {
			continue
		}
		v := h[1]
		scheme := ""
		if f := strings.Fields(v); len(f) > 0 {
			scheme = strings.ToLower(f[0])
		}
		params := map[string]string{}
		for _, m := range paramRE.FindAllStringSubmatchIndex(v, -1) {
			val := ""
			if m[4] >= 0 {
				val = v[m[4]:m[5]]
			} else if m[6] >= 0 {
				val = v[m[6]:m[7]]
			}
			params[strings.ToLower(v[m[2]:m[3]])] = val
		}
		out = append(out, Challenge{Scheme: scheme, Params: params})
	}
	return out
}

func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// AuthHeader builds the Authorization header value answering ch.
func AuthHeader(ch Challenge, method, uri, user, pass string) string {
	return authHeaderWith(ch, method, uri, user, pass, randHex(8))
}

func authHeaderWith(ch Challenge, method, uri, user, pass, cnonce string) string {
	if ch.Scheme == "basic" {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
	}
	realm, nonce, qop, opaque, algorithm := ch.Params["realm"], ch.Params["nonce"], ch.Params["qop"], ch.Params["opaque"], ch.Params["algorithm"]
	ha1 := md5hex(user + ":" + realm + ":" + pass)
	ha2 := md5hex(method + ":" + uri)
	h := fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s"`, user, realm, nonce, uri)
	if qop != "" && strings.Contains(qop, "auth") {
		nc := "00000001"
		h += fmt.Sprintf(`, response="%s", qop=auth, nc=%s, cnonce="%s"`,
			md5hex(ha1+":"+nonce+":"+nc+":"+cnonce+":auth:"+ha2), nc, cnonce)
	} else {
		h += fmt.Sprintf(`, response="%s"`, md5hex(ha1+":"+nonce+":"+ha2))
	}
	if opaque != "" {
		h += fmt.Sprintf(`, opaque="%s"`, opaque)
	}
	if algorithm != "" {
		h += ", algorithm=" + algorithm
	}
	return h
}

type rtspResponse struct {
	status  int
	headers [][2]string
	body    string
}

var statusRE = regexp.MustCompile(`^RTSP/\d\.\d\s+(\d{3})`)

const maxRTSPBody = 1 << 20

// readRTSPResponse reads one response (status line + headers + Content-Length body).
func readRTSPResponse(br *bufio.Reader) (*rtspResponse, error) {
	var lines []string
	for {
		l, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		l = strings.TrimRight(l, "\r\n")
		if l == "" {
			if len(lines) == 0 {
				continue // stray blank line before the status line
			}
			break
		}
		lines = append(lines, l)
		if len(lines) > 200 {
			return nil, errors.New("too many header lines")
		}
	}
	r := &rtspResponse{}
	if m := statusRE.FindStringSubmatch(lines[0]); m != nil {
		r.status, _ = strconv.Atoi(m[1])
	}
	clen := 0
	for _, l := range lines[1:] {
		i := strings.IndexByte(l, ':')
		if i < 0 {
			continue
		}
		k, v := strings.ToLower(strings.TrimSpace(l[:i])), strings.TrimSpace(l[i+1:])
		r.headers = append(r.headers, [2]string{k, v})
		if k == "content-length" && clen == 0 {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				clen = n
			}
		}
	}
	if clen > maxRTSPBody {
		clen = maxRTSPBody
	}
	if clen > 0 {
		body := make([]byte, clen)
		if _, err := io.ReadFull(br, body); err != nil {
			return nil, err
		}
		r.body = string(body)
	}
	return r, nil
}

const rtspTimeout = 6 * time.Second

// RTSPCheck connects, sends DESCRIBE and answers a Digest/Basic challenge once. A wrong password is
// never retried: a second failure (or silence/hang-up after the login was sent) is "bad-password".
func RTSPCheck(ctx context.Context, rtspURL string) CheckResult {
	return rtspCheck(ctx, rtspURL, rtspTimeout)
}

func rtspCheck(parent context.Context, rtspURL string, timeout time.Duration) CheckResult {
	u, err := url.Parse(rtspURL)
	if err != nil || (u.Scheme != "rtsp" && u.Scheme != "rtsps") {
		return CheckResult{Result: ResultError}
	}
	secure := u.Scheme == "rtsps"
	user, pass := "", ""
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		port = 554
		if secure {
			port = 322
		}
	}
	u.User = nil
	uri := u.String()

	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	answered := false // sent a login after the camera's 401
	// Some cameras (UNV) stay silent or hang up on a wrong password instead of sending a second 401.
	silent := func(r CheckResult) CheckResult {
		if parent.Err() != nil {
			return CheckResult{Result: ResultError}
		}
		if answered {
			return CheckResult{Result: ResultBadPassword}
		}
		return r
	}
	// classify maps an I/O failure to the result the Node socket events produced.
	classify := func(err error) CheckResult {
		var ne net.Error
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return silent(CheckResult{Result: ResultError}) // 'close'
		}
		if ctx.Err() != nil || (errors.As(err, &ne) && ne.Timeout()) {
			return silent(CheckResult{Result: ResultUnreachable})
		}
		return silent(CheckResult{Result: ResultUnreachable}) // 'error'
	}

	addr := net.JoinHostPort(u.Hostname(), strconv.Itoa(port))
	var conn net.Conn
	if secure {
		d := tls.Dialer{NetDialer: &net.Dialer{}, Config: &tls.Config{InsecureSkipVerify: true}}
		conn, err = d.DialContext(ctx, "tcp", addr)
	} else {
		var d net.Dialer
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return silent(CheckResult{Result: ResultUnreachable})
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	br := bufio.NewReader(conn)

	describe := func(cseq int, auth string) error {
		req := fmt.Sprintf("DESCRIBE %s RTSP/1.0\r\nCSeq: %d\r\nAccept: application/sdp\r\nUser-Agent: GuruITVision\r\n", uri, cseq)
		if auth != "" {
			req += "Authorization: " + auth + "\r\n"
		}
		_, werr := io.WriteString(conn, req+"\r\n")
		return werr
	}

	if err := describe(1, ""); err != nil {
		return classify(err)
	}
	r, err := readRTSPResponse(br)
	if err != nil {
		return classify(err)
	}
	if r.status == 401 {
		chs := ParseChallenges(r.headers)
		var ch *Challenge
		for i := range chs {
			if chs[i].Scheme == "digest" {
				ch = &chs[i]
				break
			}
		}
		if ch == nil {
			for i := range chs {
				if chs[i].Scheme == "basic" {
					ch = &chs[i]
					break
				}
			}
		}
		if ch == nil {
			return CheckResult{Result: ResultError, Status: 401}
		}
		answered = true
		if err := describe(2, AuthHeader(*ch, "DESCRIBE", uri, user, pass)); err != nil {
			return classify(err)
		}
		r, err = readRTSPResponse(br)
		if err != nil {
			return classify(err)
		}
	}
	switch r.status {
	case 200:
		return CheckResult{Result: ResultOK, Status: 200, Codec: videoCodec(r.body)}
	case 401, 403:
		return CheckResult{Result: ResultBadPassword, Status: r.status}
	case 404:
		return CheckResult{Result: ResultNotFound, Status: 404}
	}
	return CheckResult{Result: ResultError, Status: r.status}
}

var (
	sdpSplitRE = regexp.MustCompile(`\r?\nm=`)
	sdpVideoRE = regexp.MustCompile(`(?i)^(m=)?video`)
	rtpmapRE   = regexp.MustCompile(`a=rtpmap:\d+\s+([A-Za-z0-9.-]+)/`)
	sdpMjpegRE = regexp.MustCompile(`(?i)video\s+\d+\s+RTP/AVP\s+26\b`)
)

// videoCodec names the video codec in the SDP of a DESCRIBE answer: H264, H265, MJPEG or "".
func videoCodec(sdp string) string {
	video := ""
	for _, s := range sdpSplitRE.Split(sdp, -1) {
		if sdpVideoRE.MatchString(s) {
			video = s
			break
		}
	}
	if m := rtpmapRE.FindStringSubmatch(video); m != nil {
		c := strings.ToUpper(m[1])
		switch c {
		case "HEVC":
			return "H265"
		case "JPEG":
			return "MJPEG"
		}
		return c
	}
	if sdpMjpegRE.MatchString(video) {
		return "MJPEG"
	}
	return ""
}

// KnownPath is one brand's stream path pair.
type KnownPath struct{ Label, Main, Sub string }

// KnownPaths are the stream paths of many brands, tried in order by RTSPDetect.
var KnownPaths = []KnownPath{
	{"Hikvision / HiLook", "/Streaming/Channels/101", "/Streaming/Channels/102"},
	{"Hikvision รุ่นเก่า / EZVIZ", "/h264/ch1/main/av_stream", "/h264/ch1/sub/av_stream"},
	{"EZVIZ", "/H.264", "/H.264"},
	{"Dahua / Imou / Amcrest", "/cam/realmonitor?channel=1&subtype=0", "/cam/realmonitor?channel=1&subtype=1"},
	{"Uniview", "/unicast/c1/s0/live", "/unicast/c1/s1/live"},
	{"Uniview (เฟิร์มแวร์เก่า)", "/media/video1", "/media/video2"},
	{"Reolink", "/h264Preview_01_main", "/h264Preview_01_sub"},
	{"Reolink (ใหม่)", "/Preview_01_main", "/Preview_01_sub"},
	{"TP-Link VIGI / Tapo", "/stream1", "/stream2"},
	{"Axis", "/axis-media/media.amp", "/axis-media/media.amp?resolution=640x360"},
	{"Foscam", "/videoMain", "/videoSub"},
	{"ทั่วไป (XMeye / Jovision)", "/11", "/12"},
	{"ทั่วไป", "/live/ch00_0", "/live/ch00_1"},
	{"ทั่วไป", "/live/main", "/live/sub"},
	{"ทั่วไป", "/ch0_0.h264", "/ch0_1.h264"},
	{"ทั่วไป", "/live", "/live"},
	{"ทั่วไป", "/", "/"},
}

// RTSPDetect finds a working stream path on a camera. It stops at the first wrong-password or
// unreachable answer so the camera is not hammered with failed logins (a wrong path after a good
// login is harmless). base is e.g. "rtsp://user:pass@192.168.1.10:554"; preferMain/preferSub is
// tried first when preferMain is not empty.
func RTSPDetect(ctx context.Context, base, preferMain, preferSub string) DetectResult {
	return rtspDetect(ctx, base, preferMain, preferSub, func(c context.Context, u string) CheckResult { return RTSPCheck(c, u) })
}

func rtspDetect(ctx context.Context, base, preferMain, preferSub string, check func(context.Context, string) CheckResult) DetectResult {
	list := append([]KnownPath(nil), KnownPaths...)
	if preferMain != "" {
		sub := preferSub
		if sub == "" {
			sub = preferMain
		}
		list = append([]KnownPath{{"", preferMain, sub}}, list...)
	}
	tried := map[string]bool{}
	for _, p := range list {
		if tried[p.Main] {
			continue
		}
		tried[p.Main] = true
		if ctx.Err() != nil {
			return DetectResult{Result: ResultError}
		}
		r := check(ctx, base+p.Main)
		if r.Result == ResultBadPassword || r.Result == ResultUnreachable {
			return DetectResult{Result: r.Result}
		}
		if r.Result != ResultOK {
			continue
		}
		sub := CheckResult{Result: ResultOK, Codec: r.Codec}
		if p.Sub != p.Main {
			sub = check(ctx, base+p.Sub)
		}
		out := DetectResult{Result: ResultOK, Label: p.Label, PathMain: p.Main, PathSub: p.Main, CodecMain: r.Codec, CodecSub: r.Codec}
		if sub.Result == ResultOK {
			out.PathSub = p.Sub
			out.CodecSub = sub.Codec
		}
		return out
	}
	return DetectResult{Result: ResultNotFound}
}
