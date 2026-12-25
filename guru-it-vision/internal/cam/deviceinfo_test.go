package cam

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"giv/internal/store"
)

func srvPort(t *testing.T, s *httptest.Server) (string, int) {
	t.Helper()
	h, p, _ := net.SplitHostPort(s.Listener.Addr().String())
	n, _ := strconv.Atoi(p)
	return h, n
}

// digestGate wraps next with an HTTP Digest login (counts the requests that carried credentials).
func digestGate(user, pass string, authed *atomic.Int32, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if a == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="cam", nonce="n1", qop="auth"`)
			w.WriteHeader(401)
			return
		}
		authed.Add(1)
		if !digestValid(a, r.Method, r.URL.RequestURI(), user, pass, "cam") {
			w.Header().Set("WWW-Authenticate", `Digest realm="cam", nonce="n2", qop="auth"`)
			w.WriteHeader(401)
			return
		}
		next(w, r)
	}
}

const hikDeviceInfo = `<?xml version="1.0"?><DeviceInfo xmlns="http://www.isapi.org/ver20/XMLSchema"><deviceName>Front</deviceName><deviceType>IPCamera</deviceType>` +
	`<model>DS-2CD2143G0-I</model><serialNumber>DS-2CD-123</serialNumber><macAddress>aa:bb:cc:dd:ee:ff</macAddress>` +
	`<firmwareVersion>V5.6.0</firmwareVersion><firmwareReleasedDate>build 200101</firmwareReleasedDate><hardwareVersion>0x0</hardwareVersion></DeviceInfo>`

const hikChannel = `<StreamingChannel><Video><videoCodecType>H.264</videoCodecType><videoResolutionWidth>2560</videoResolutionWidth>` +
	`<videoResolutionHeight>1440</videoResolutionHeight><videoQualityControlType>VBR</videoQualityControlType><vbrUpperCap>4096</vbrUpperCap>` +
	`<maxFrameRate>2500</maxFrameRate><GovLength>50</GovLength></Video></StreamingChannel>`

func hikHandler(authed *atomic.Int32) http.HandlerFunc {
	return digestGate("admin", "pw-hik-1", authed, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ISAPI/System/deviceInfo":
			fmt.Fprint(w, hikDeviceInfo)
		case "/ISAPI/Streaming/channels/101", "/ISAPI/Streaming/channels/102":
			fmt.Fprint(w, hikChannel)
		default:
			w.WriteHeader(404)
		}
	})
}

func TestTag(t *testing.T) {
	x := `<a:Manufacturer xmlns:a="x"> Acme &amp; Co </a:Manufacturer><Model>M1</Model><tt:Hardware-Id>7</tt:Hardware-Id>`
	if Tag(x, "Manufacturer") != "Acme &amp; Co" || Tag(x, "model") != "M1" || Tag(x, "Missing") != "" {
		t.Error("tag")
	}
	if Tag("<Value>x</Value>", "Value") != "x" || Tag("<Name/>", "Name") != "" {
		t.Error("tag2")
	}
}

func TestEsc(t *testing.T) {
	if Esc(`a<b>&'"c`) != "a&#60;b&#62;&#38;&#39;&#34;c" {
		t.Error(Esc(`a<b>&'"c`))
	}
}

func TestEnvelopeWSSecurity(t *testing.T) {
	nonce := []byte("0123456789abcdef")
	now := time.Date(2024, 5, 6, 7, 8, 9, 123000000, time.UTC)
	x := envelopeAt("adm<in", "pw", "<Inner/>", nonce, now)
	// SHA1(nonce + created + password), base64
	if !strings.Contains(x, "<Created") || !strings.Contains(x, ">2024-05-06T07:08:09.123Z</Created>") {
		t.Error(x)
	}
	if !strings.Contains(x, "<Username>adm&#60;in</Username>") || !strings.Contains(x, "<Nonce EncodingType") || !strings.Contains(x, "MDEyMzQ1Njc4OWFiY2RlZg==") {
		t.Error(x)
	}
	sum := sha1.Sum([]byte("0123456789abcdef" + "2024-05-06T07:08:09.123Z" + "pw"))
	if !strings.Contains(x, ">"+base64.StdEncoding.EncodeToString(sum[:])+"</Password>") {
		t.Error(x)
	}
	anon := envelopeAt("", "", "<Inner/>", nonce, now)
	if strings.Contains(anon, "Security") || !strings.HasSuffix(anon, "<s:Body><Inner/></s:Body></s:Envelope>") {
		t.Error(anon)
	}
}

func TestRequestDigestRetry(t *testing.T) {
	var authed atomic.Int32
	s := httptest.NewServer(digestGate("u", "p", &authed, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "hello "+r.URL.RawQuery) }))
	defer s.Close()
	h, p := srvPort(t, s)
	r := Request(context.Background(), h, p, "GET", "/x?a=b", "u", "p", "", nil)
	if r.Status != 200 || r.Body != "hello a=b" {
		t.Fatalf("%+v", r)
	}
	r = Request(context.Background(), h, p, "GET", "/x", "u", "bad", "", nil)
	if r.Status != 401 {
		t.Fatalf("%+v", r)
	}
	// no user: the 401 is returned as is, nothing retried
	before := authed.Load()
	if r = Request(context.Background(), h, p, "GET", "/x", "", "", "", nil); r.Status != 401 || authed.Load() != before {
		t.Fatalf("%+v", r)
	}
	// nothing listening
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	dh, dp, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	n, _ := strconv.Atoi(dp)
	if r = Request(context.Background(), dh, n, "GET", "/", "", "", "", nil); r.Status != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestReadInfoHikvision(t *testing.T) {
	var authed atomic.Int32
	s := httptest.NewServer(hikHandler(&authed))
	defer s.Close()
	h, p := srvPort(t, s)
	d := store.Obj{"host": h, "user": "admin", "pass": "pw-hik-1", "brand": "hikvision"}
	info := ReadInfoWith(context.Background(), d, ReadOptions{HTTPPort: p, ONVIFPort: p})
	if info["source"] != "Hikvision ISAPI" || info["manufacturer"] != "Hikvision" || info["model"] != "DS-2CD2143G0-I" ||
		info["serial"] != "DS-2CD-123" || info["firmware"] != "V5.6.0 build 200101" || info["mac"] != "aa:bb:cc:dd:ee:ff" ||
		info["deviceName"] != "Front" || info["hardware"] != "0x0" {
		t.Fatalf("%v", info)
	}
	main, _ := info["main"].(store.Obj)
	if main["resolution"] != "2560×1440" || main["fps"] != 25.0 || main["codec"] != "H264" || main["bitrateKbps"] != 4096.0 ||
		main["bitrateMode"] != "VBR" || main["gop"] != 50.0 {
		t.Fatalf("%v", main)
	}
	if _, ok := info["sub"].(store.Obj); !ok {
		t.Error("sub missing")
	}
	if _, err := time.Parse(time.RFC3339, store.Str(info, "fetchedAt")); err != nil {
		t.Error(err)
	}
}

func TestReadInfoWrongPasswordStops(t *testing.T) {
	var authed, other atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ISAPI/System/deviceInfo" {
			other.Add(1)
		}
		hikHandler(&authed)(w, r)
	}))
	defer s.Close()
	h, p := srvPort(t, s)
	d := store.Obj{"host": h, "user": "admin", "pass": "WRONG", "brand": "hikvision"}
	info := ReadInfoWith(context.Background(), d, ReadOptions{HTTPPort: p, ONVIFPort: p})
	if len(info) != 0 {
		t.Fatalf("%v", info)
	}
	if authed.Load() != 1 || other.Load() != 0 {
		t.Errorf("a refused web login must be sent once and nothing else tried: authed=%d other=%d", authed.Load(), other.Load())
	}
}

func TestReadInfoDahua(t *testing.T) {
	var authed atomic.Int32
	var first atomic.Value
	s := httptest.NewServer(digestGate("admin", "pw-dh-1", &authed, func(w http.ResponseWriter, r *http.Request) {
		if first.Load() == nil {
			first.Store(r.URL.Path)
		}
		switch r.URL.Query().Get("action") {
		case "getSystemInfo":
			fmt.Fprint(w, "serialNumber=4K0123\r\ndeviceType=IPC-HFW1\r\nhardwareVersion=1.00\r\n")
		case "getSoftwareVersion":
			fmt.Fprint(w, "version=2.800.0000000.0.R, Build Date: 2020-01-01\r\n")
		case "getVendor":
			fmt.Fprint(w, "vendor=Dahua\r\n")
		case "getMachineName":
			fmt.Fprint(w, "name=Lobby=1\r\n")
		case "getConfig":
			if r.URL.Query().Get("name") == "ChannelTitle" {
				fmt.Fprint(w, "table.ChannelTitle[0].Name=Back door\r\n")
				return
			}
			v := "table.Encode[0].MainFormat[0].Video."
			fmt.Fprint(w, v+"Width=2688\r\n"+v+"Height=1520\r\n"+v+"FPS=20\r\n"+v+"Compression=H.265\r\n"+v+"BitRate=4096\r\n"+v+"GOP=40\r\n")
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	h, p := srvPort(t, s)
	d := store.Obj{"host": h, "user": "admin", "pass": "pw-dh-1", "brand": "auto"}
	// hikvision is tried first on a non-dahua device (404 -> null), then dahua
	info := ReadInfoWith(context.Background(), d, ReadOptions{HTTPPort: p, ONVIFPort: p})
	if info["source"] != "Dahua CGI" || info["model"] != "IPC-HFW1" || info["serial"] != "4K0123" || info["manufacturer"] != "Dahua" ||
		info["firmware"] != "2.800.0000000.0.R, Build Date: 2020-01-01" || info["deviceName"] != "Lobby=1" || info["hardware"] != "1.00" {
		t.Fatalf("%v", info)
	}
	if main, _ := info["main"].(store.Obj); main["resolution"] != "2688×1520" || main["codec"] != "H265" || main["fps"] != 20.0 || info["sub"] != nil || info["channelName"] != "Back door" {
		t.Fatalf("%v", info)
	}
	// hint "Imou" tries dahua first
	first = atomic.Value{}
	ReadInfoWith(context.Background(), d, ReadOptions{HTTPPort: p, ONVIFPort: p, Hint: "/Imou/x"})
	if first.Load() != "/cgi-bin/magicBox.cgi" {
		t.Errorf("first request %v", first.Load())
	}
}

// onvifFake answers ONVIF SOAP calls by operation name.
func onvifFake(t *testing.T, calls *atomic.Int32, accept func(body string) bool, ops map[string]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body := string(b)
		if calls != nil {
			calls.Add(1)
		}
		if strings.Contains(body, "GetSystemDateAndTime") && !strings.Contains(body, "UsernameToken") {
			fmt.Fprint(w, `<s:Envelope><s:Body><tds:GetSystemDateAndTimeResponse><tds:SystemDateAndTime><tt:UTCDateTime><tt:Time><tt:Hour>1</tt:Hour><tt:Minute>2</tt:Minute><tt:Second>3</tt:Second></tt:Time>`+
				`<tt:Date><tt:Year>2020</tt:Year><tt:Month>1</tt:Month><tt:Day>2</tt:Day></tt:Date></tt:UTCDateTime></tds:SystemDateAndTime></tds:GetSystemDateAndTimeResponse></s:Body></s:Envelope>`)
			return
		}
		if accept != nil && !accept(body) {
			w.WriteHeader(400)
			fmt.Fprint(w, `<s:Envelope><s:Body><s:Fault><s:Reason><s:Text>Sender not Authorized</s:Text></s:Reason><s:Code><s:Subcode><s:Value>ter:NotAuthorized</s:Value></s:Subcode></s:Code></s:Fault></s:Body></s:Envelope>`)
			return
		}
		for op, resp := range ops {
			if strings.Contains(body, "<"+op+" ") || strings.Contains(body, "<"+op+">") || strings.Contains(body, "<"+op+"/>") {
				fmt.Fprint(w, resp)
				return
			}
		}
		w.WriteHeader(500)
		fmt.Fprint(w, `<s:Envelope><s:Body><s:Fault><s:Reason><s:Text>unknown op</s:Text></s:Reason></s:Fault></s:Body></s:Envelope>`)
	}))
}

const onvifDevInfo = `<s:Envelope><s:Body><tds:GetDeviceInformationResponse><tds:Manufacturer>Acme</tds:Manufacturer><tds:Model>X1</tds:Model>` +
	`<tds:FirmwareVersion>1.2</tds:FirmwareVersion><tds:SerialNumber>SN9</tds:SerialNumber><tds:HardwareId>HW</tds:HardwareId></tds:GetDeviceInformationResponse></s:Body></s:Envelope>`

func TestReadInfoONVIFWithWSSecurity(t *testing.T) {
	var calls atomic.Int32
	s := onvifFake(t, &calls, func(body string) bool { return strings.Contains(body, "<Username>oadmin</Username>") },
		map[string]string{"GetDeviceInformation": onvifDevInfo})
	defer s.Close()
	h, p := srvPort(t, s)
	d := store.Obj{"host": h, "user": "oadmin", "pass": "onvif-pw-1", "brand": "onvif"}
	info := ReadInfoWith(context.Background(), d, ReadOptions{HTTPPort: p, ONVIFPort: p})
	if info["source"] != "ONVIF" || info["manufacturer"] != "Acme" || info["model"] != "X1" || info["serial"] != "SN9" || info["firmware"] != "1.2" || info["hardware"] != "HW" {
		t.Fatalf("%v", info)
	}
}

func TestOnvifStreams(t *testing.T) {
	c := newOnvifCam(t)
	got := onvifStreams(context.Background(), c.device("onvif-pw-res"))
	main, _ := got["main"].(store.Obj)
	sub, _ := got["sub"].(store.Obj)
	if main["resolution"] != "1920×1080" || main["codec"] != "H264" || sub["resolution"] != "640×360" {
		t.Fatalf("%v", got)
	}
}

func TestSoapRefusedLoginPauses(t *testing.T) {
	var calls atomic.Int32
	s := onvifFake(t, &calls, func(body string) bool { return false }, nil)
	defer s.Close()
	h, p := srvPort(t, s)
	ctx := context.Background()
	r := Soap(ctx, h, p, "/onvif/device_service", "u", "paused-pw", "<GetDeviceInformation/>")
	if r.Status != 400 || r.Paused {
		t.Fatalf("%+v", r)
	}
	n := calls.Load()
	r = Soap(ctx, h, p, "/onvif/device_service", "u", "paused-pw", "<GetDeviceInformation/>")
	if !r.Paused || r.Status != 401 || r.Body != "NotAuthorized" || calls.Load() != n {
		t.Fatalf("second call must not reach the camera: %+v calls %d->%d", r, n, calls.Load())
	}
	// a different password is a different login and is allowed through
	r = Soap(ctx, h, p, "/onvif/device_service", "u", "other-pw", "<GetDeviceInformation/>")
	if r.Paused {
		t.Fatalf("%+v", r)
	}
}

func TestSoapDigestFallback(t *testing.T) {
	// camera rejects WS-Security but accepts the anonymous call (stand-in for HTTP digest success)
	s := onvifFake(t, nil, func(body string) bool { return !strings.Contains(body, "UsernameToken") },
		map[string]string{"GetDeviceInformation": onvifDevInfo})
	defer s.Close()
	h, p := srvPort(t, s)
	r := Soap(context.Background(), h, p, "/onvif/device_service", "u", "fallback-pw", "<GetDeviceInformation/>")
	if r.Status != 200 || !strings.Contains(r.Body, "Acme") {
		t.Fatalf("%+v", r)
	}
}

func TestClockSkewParse(t *testing.T) {
	if _, ok := parseUTCDateTime("<Year>0</Year>"); ok {
		t.Error("missing time must be ignored")
	}
	tm, ok := parseUTCDateTime("<tt:Time><tt:Hour>1</tt:Hour><tt:Minute>2</tt:Minute><tt:Second>3</tt:Second></tt:Time><tt:Date><tt:Year>2020</tt:Year><tt:Month>1</tt:Month><tt:Day>2</tt:Day></tt:Date>")
	if !ok || !tm.Equal(time.Date(2020, 1, 2, 1, 2, 3, 0, time.UTC)) {
		t.Error(tm)
	}
}

func TestActivateHikvision(t *testing.T) {
	var puts []string
	var state atomic.Value
	state.Store("false")
	status := atomic.Value{}
	status.Store("1")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/SDK/activateStatus":
			fmt.Fprintf(w, "<ActivateStatus><Activated>%s</Activated></ActivateStatus>", state.Load())
		case r.Method == "PUT" && r.URL.Path == "/ISAPI/System/activate":
			b, _ := io.ReadAll(r.Body)
			puts = append(puts, string(b))
			fmt.Fprintf(w, "<ResponseStatus><statusCode>%s</statusCode></ResponseStatus>", status.Load())
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	h, p := srvPort(t, s)
	ctx := context.Background()
	if r := ActivateHikvision(ctx, h, "Ab&cd1234", p); r != "ok" {
		t.Fatal(r)
	}
	if len(puts) != 1 || !strings.Contains(puts[0], "<password>Ab&#38;cd1234</password>") {
		t.Errorf("%v", puts)
	}
	status.Store("4")
	if r := ActivateHikvision(ctx, h, "Abcd1234", p); r != "refused" {
		t.Fatal(r)
	}
	state.Store("true")
	if r := ActivateHikvision(ctx, h, "Abcd1234", p); r != "already" {
		t.Fatal(r)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	_, dp, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	n, _ := strconv.Atoi(dp)
	if r := ActivateHikvision(ctx, "127.0.0.1", "Abcd1234", n); r != "unreachable" {
		t.Fatal(r)
	}
}

func TestStatusCodesOK(t *testing.T) {
	for body, want := range map[string]bool{
		"<statusCode>1</statusCode>": true, "<STATUSCODE>1</STATUSCODE>": true, "<statusCode>4</statusCode>": false,
		"<statusCode>1</statusCode><statusCode>3</statusCode>": false, "no codes": true, "<statusCode>10</statusCode>": false,
	} {
		if statusCodesOK(body) != want {
			t.Errorf("%q", body)
		}
	}
}
