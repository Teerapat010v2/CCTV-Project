package cam

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"giv/internal/store"
)

// Reads a camera's identity (manufacturer, model, serial, firmware, MAC) and stream settings.
// Called only after an RTSP login with the same username/password has succeeded, so it does not
// add failed-login attempts. Tries, in order: Hikvision ISAPI, Dahua CGI, ONVIF.

// HTTPResult is the answer of Request; Status 0 means no answer at all.
type HTTPResult struct {
	Status  int
	Headers http.Header
	Body    string
}

const (
	httpTimeout = 5 * time.Second
	maxHTTPBody = 512 * 1024
)

var httpClient = &http.Client{
	Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func hostPort(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }

func httpOnce(ctx context.Context, host string, port int, method, path, auth, body string, headers map[string]string) HTTPResult {
	ctx, cancel := context.WithTimeout(ctx, httpTimeout)
	defer cancel()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+hostPort(host, port)+path, rd)
	if err != nil {
		return HTTPResult{}
	}
	if port == 80 {
		req.Host = host
	}
	req.Header["User-Agent"] = []string{""} // Node sends none
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return HTTPResult{}
	}
	defer resp.Body.Close()
	// a body that stalls until the timeout still yields what arrived (status is already known)
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBody))
	return HTTPResult{Status: resp.StatusCode, Headers: resp.Header, Body: string(data)}
}

// Request sends one HTTP request; when the camera answers 401 and a user is given it answers the
// Digest/Basic challenge once (deviceinfo.js request()).
func Request(ctx context.Context, host string, port int, method, path, user, pass, body string, headers map[string]string) HTTPResult {
	r := httpOnce(ctx, host, port, method, path, "", body, headers)
	if r.Status != 401 || user == "" {
		return r
	}
	var raw [][2]string
	for _, v := range r.Headers.Values("Www-Authenticate") {
		raw = append(raw, [2]string{"www-authenticate", v})
	}
	chs := ParseChallenges(raw)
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
		return r
	}
	return httpOnce(ctx, host, port, method, path, AuthHeader(*ch, method, path, user, pass), body, headers)
}

var (
	tagMu    sync.Mutex
	tagCache = map[string]*regexp.Regexp{}
)

// Tag returns the trimmed text of the first <name>text</name> element (any namespace prefix,
// case-insensitive), or "".
func Tag(xml, name string) string {
	tagMu.Lock()
	re := tagCache[name]
	if re == nil {
		q := regexp.QuoteMeta(name)
		re = regexp.MustCompile(`(?i)<(?:[\w.-]+:)?` + q + `[^>]*>([^<]*)</(?:[\w.-]+:)?` + q + `>`)
		tagCache[name] = re
	}
	tagMu.Unlock()
	m := re.FindStringSubmatch(xml)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// clean drops "", nil and 0 values, like the Node clean().
func clean(o store.Obj) store.Obj {
	out := store.Obj{}
	for k, v := range o {
		switch x := v.(type) {
		case nil:
			continue
		case string:
			if x == "" {
				continue
			}
		case float64:
			if x == 0 {
				continue
			}
		case store.Obj:
			if x == nil {
				continue
			}
		}
		out[k] = v
	}
	return out
}

// ---------------------------------------------------------------- Hikvision / HiLook / EZVIZ (ISAPI)

func hikStream(ctx context.Context, host string, port int, user, pass string, ch int) store.Obj {
	r := Request(ctx, host, port, "GET", "/ISAPI/Streaming/channels/"+strconv.Itoa(ch), user, pass, "", nil)
	if r.Status != 200 {
		return nil
	}
	w := jsNumberStr(Tag(r.Body, "videoResolutionWidth"))
	h := jsNumberStr(Tag(r.Body, "videoResolutionHeight"))
	fps := jsNumberStr(Tag(r.Body, "maxFrameRate")) / 100
	if fps != fps {
		fps = 0
	}
	kbps := numOr0(Tag(r.Body, "vbrUpperCap"))
	if kbps == 0 {
		kbps = numOr0(Tag(r.Body, "constantBitRate"))
	}
	res := ""
	if w != 0 && h != 0 && w == w && h == h {
		res = numStr(w) + "×" + numStr(h)
	}
	if fps != 0 {
		fps = jsRound(fps*10) / 10
	}
	return clean(store.Obj{
		"resolution":  res,
		"fps":         fps,
		"codec":       strings.Replace(Tag(r.Body, "videoCodecType"), "H.", "H", 1),
		"bitrateKbps": kbps,
		"bitrateMode": Tag(r.Body, "videoQualityControlType"),
		"gop":         numOr0(Tag(r.Body, "GovLength")), // frames between key frames: live view waits up to this long
	})
}

var deviceInfoRE = regexp.MustCompile(`(?i)<DeviceInfo`)

// hikvision returns (info, authFailed). info is nil when the camera is not a Hikvision ISAPI device.
func hikvision(ctx context.Context, host string, port int, user, pass string) (store.Obj, bool) {
	r := Request(ctx, host, port, "GET", "/ISAPI/System/deviceInfo", user, pass, "", nil)
	if r.Status == 401 {
		return nil, true
	}
	if r.Status != 200 || !deviceInfoRE.MatchString(r.Body) {
		return nil, false
	}
	var main, sub store.Obj
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); main = hikStream(ctx, host, port, user, pass, 101) }()
	go func() { defer wg.Done(); sub = hikStream(ctx, host, port, user, pass, 102) }()
	wg.Wait()
	fw := []string{}
	for _, s := range []string{Tag(r.Body, "firmwareVersion"), Tag(r.Body, "firmwareReleasedDate")} {
		if s != "" {
			fw = append(fw, s)
		}
	}
	o := store.Obj{
		"source":       "Hikvision ISAPI",
		"manufacturer": orStr(Tag(r.Body, "manufacturer"), "Hikvision"),
		"model":        Tag(r.Body, "model"),
		"serial":       Tag(r.Body, "serialNumber"),
		"firmware":     strings.Join(fw, " "),
		"mac":          Tag(r.Body, "macAddress"),
		"deviceName":   Tag(r.Body, "deviceName"),
		"deviceType":   Tag(r.Body, "deviceType"),
		"hardware":     Tag(r.Body, "hardwareVersion"),
	}
	if main != nil {
		o["main"] = main
	}
	if sub != nil {
		o["sub"] = sub
	}
	if r := Request(ctx, host, port, "GET", "/ISAPI/System/Video/inputs/channels/1", user, pass, "", nil); r.Status == 200 {
		o["channelName"] = Tag(r.Body, "name") // the name written on the picture
	}
	return clean(o), false
}

// ---------------------------------------------------------------- Dahua / Imou / Amcrest (CGI)

// kv parses "key=value" lines.
func kv(body string) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

// dahuaStream reads one stream ("MainFormat" or "ExtraFormat") of the first channel from getConfig&name=Encode.
func dahuaStream(enc map[string]string, format string) store.Obj {
	v := func(k string) string { return enc["table.Encode[0]."+format+"[0].Video."+k] }
	return clean(store.Obj{
		"resolution":  resText(numOr0(v("Width")), numOr0(v("Height"))),
		"fps":         numOr0(v("FPS")),
		"codec":       strings.Replace(v("Compression"), "H.", "H", 1),
		"bitrateKbps": numOr0(v("BitRate")),
		"bitrateMode": v("BitRateControl"),
		"gop":         numOr0(v("GOP")),
	})
}

func resText(w, h float64) string {
	if w == 0 || h == 0 {
		return ""
	}
	return numStr(w) + "×" + numStr(h)
}

var dahuaSysRE = regexp.MustCompile(`(?i)serialNumber|deviceType`)

func dahua(ctx context.Context, host string, port int, user, pass string) (store.Obj, bool) {
	sys := Request(ctx, host, port, "GET", "/cgi-bin/magicBox.cgi?action=getSystemInfo", user, pass, "", nil)
	if sys.Status == 401 {
		return nil, true
	}
	if sys.Status != 200 || !dahuaSysRE.MatchString(sys.Body) {
		return nil, false
	}
	var sw, vendor, name, enc, title HTTPResult
	var wg sync.WaitGroup
	wg.Add(5)
	go func() {
		defer wg.Done()
		enc = Request(ctx, host, port, "GET", "/cgi-bin/configManager.cgi?action=getConfig&name=Encode", user, pass, "", nil)
	}()
	go func() {
		defer wg.Done()
		title = Request(ctx, host, port, "GET", "/cgi-bin/configManager.cgi?action=getConfig&name=ChannelTitle", user, pass, "", nil)
	}()
	go func() {
		defer wg.Done()
		sw = Request(ctx, host, port, "GET", "/cgi-bin/magicBox.cgi?action=getSoftwareVersion", user, pass, "", nil)
	}()
	go func() {
		defer wg.Done()
		vendor = Request(ctx, host, port, "GET", "/cgi-bin/magicBox.cgi?action=getVendor", user, pass, "", nil)
	}()
	go func() {
		defer wg.Done()
		name = Request(ctx, host, port, "GET", "/cgi-bin/magicBox.cgi?action=getMachineName", user, pass, "", nil)
	}()
	wg.Wait()
	s := kv(sys.Body)
	o := store.Obj{
		"source":       "Dahua CGI",
		"manufacturer": orStr(kv(vendor.Body)["vendor"], "Dahua"),
		"model":        s["deviceType"],
		"serial":       s["serialNumber"],
		"firmware":     kv(sw.Body)["version"],
		"deviceName":   kv(name.Body)["name"],
		"channelName":  kv(title.Body)["table.ChannelTitle[0].Name"], // the name written on the picture
		"hardware":     s["hardwareVersion"],
	}
	streams := kv(enc.Body)
	for k, format := range map[string]string{"main": "MainFormat", "sub": "ExtraFormat"} {
		if x := dahuaStream(streams, format); len(x) > 0 {
			o[k] = x
		}
	}
	return clean(o), false
}

// ---------------------------------------------------------------- ONVIF (most other brands)

// Esc escapes <>&'" as numeric character references (for XML text).
func Esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '<', '>', '&', '\'', '"':
			b.WriteString("&#" + strconv.Itoa(int(r)) + ";")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Envelope builds a SOAP envelope with a WS-Security digest login, as ONVIF cameras expect. skew is
// how far the camera's clock is from ours: the login only counts when its timestamp matches.
func Envelope(user, pass, inner string, skew time.Duration) string {
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	return envelopeAt(user, pass, inner, nonce, time.Now().Add(skew))
}

func envelopeAt(user, pass, inner string, nonce []byte, now time.Time) string {
	header := ""
	if user != "" {
		created := isoMillis(now)
		sum := sha1.Sum(append(append([]byte{}, nonce...), []byte(created+pass)...))
		digest := base64.StdEncoding.EncodeToString(sum[:])
		header = `<s:Header><Security s:mustUnderstand="1" xmlns="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd">` +
			`<UsernameToken><Username>` + Esc(user) + `</Username>` +
			`<Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">` + digest + `</Password>` +
			`<Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(nonce) + `</Nonce>` +
			`<Created xmlns="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd">` + created + `</Created>` +
			`</UsernameToken></Security></s:Header>`
	}
	return `<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope">` + header + `<s:Body>` + inner + `</s:Body></s:Envelope>`
}

var soapHeaders = map[string]string{"content-type": "application/soap+xml; charset=utf-8"}

type skewEntry struct {
	d  time.Duration
	at time.Time
}

var (
	skewMu sync.Mutex
	skews  = map[string]skewEntry{}
)

var utcDateTimeRE = regexp.MustCompile(`<(?:\w+:)?UTCDateTime\b[^>]*>([\s\S]*?)</(?:\w+:)?UTCDateTime>`)

// clockSkew is the camera clock minus ours, read without logging in (the time call is public).
// Cached 10 minutes.
func clockSkew(ctx context.Context, host string, port int) time.Duration {
	skewMu.Lock()
	hit, ok := skews[host]
	skewMu.Unlock()
	if ok && time.Since(hit.at) < 10*time.Minute {
		return hit.d
	}
	var d time.Duration
	r := Request(ctx, host, port, "POST", "/onvif/device_service", "", "",
		Envelope("", "", `<GetSystemDateAndTime xmlns="http://www.onvif.org/ver10/device/wsdl"/>`, 0), soapHeaders)
	if u := utcDateTimeRE.FindStringSubmatch(r.Body); u != nil {
		if t, ok := parseUTCDateTime(u[1]); ok {
			d = time.Until(t)
		}
	}
	if ctx.Err() == nil {
		skewMu.Lock()
		skews[host] = skewEntry{d, time.Now()}
		skewMu.Unlock()
	}
	return d
}

// parseUTCDateTime reads <Year>,<Month>,... children. Years before 2000 are treated as "no time"
// (Node turned a missing Year into a bogus 1900-ish date and a huge skew).
func parseUTCDateTime(inner string) (time.Time, bool) {
	n := func(k string) int { return int(numOr0(Tag(inner, k))) }
	if n("Year") < 2000 {
		return time.Time{}, false
	}
	return time.Date(n("Year"), time.Month(n("Month")), n("Day"), n("Hour"), n("Minute"), n("Second"), 0, time.UTC), true
}

// After a camera refuses a login, stop trying that login for a while: cameras lock the account after
// a few wrong attempts (UNV: 3 minutes, longer each time), and one wrong password can cost several.
var (
	refusedMu sync.Mutex
	refused   = map[string]time.Time{}
)

const pauseFor = 5 * time.Minute

// SoapResult is the answer of Soap. Paused means the call was not sent at all.
type SoapResult struct {
	Status  int
	Headers http.Header
	Body    string
	Paused  bool
}

var notAuthorizedRE = regexp.MustCompile(`(?i)NotAuthorized`)

// Soap calls an ONVIF SOAP operation with a WS-Security login. After the camera refused the login it
// is not sent again for 5 minutes (Paused), so a wrong password cannot lock the camera account.
func Soap(ctx context.Context, host string, port int, path, user, pass, inner string) SoapResult {
	key := host + "|" + user + "|" + pass
	if user != "" {
		refusedMu.Lock()
		t, ok := refused[key]
		refusedMu.Unlock()
		if ok && time.Since(t) < pauseFor {
			return SoapResult{Status: 401, Headers: http.Header{}, Body: "NotAuthorized", Paused: true}
		}
	}
	var skew time.Duration
	if user != "" {
		skew = clockSkew(ctx, host, port)
	}
	r := Request(ctx, host, port, "POST", path, user, pass, Envelope(user, pass, inner, skew), soapHeaders)
	// Some cameras (UNV) refuse the WS-Security login but accept HTTP Digest: try that before giving up.
	if user != "" && (r.Status == 400 || r.Status == 401) && notAuthorizedRE.MatchString(r.Body) {
		dg := Request(ctx, host, port, "POST", path, user, pass, Envelope("", "", inner, 0), soapHeaders)
		if dg.Status == 200 {
			return SoapResult{Status: dg.Status, Headers: dg.Headers, Body: dg.Body}
		}
		refusedMu.Lock()
		refused[key] = time.Now()
		refusedMu.Unlock()
	}
	return SoapResult{Status: r.Status, Headers: r.Headers, Body: r.Body}
}

var devInfoRespRE = regexp.MustCompile(`(?i)GetDeviceInformationResponse`)

func onvifInfo(ctx context.Context, host string, port int, user, pass string) store.Obj {
	r := Soap(ctx, host, port, "/onvif/device_service", user, pass, `<GetDeviceInformation xmlns="http://www.onvif.org/ver10/device/wsdl"/>`)
	if r.Status != 200 || !devInfoRespRE.MatchString(r.Body) {
		return nil
	}
	return clean(store.Obj{
		"source":       "ONVIF",
		"manufacturer": Tag(r.Body, "Manufacturer"),
		"model":        Tag(r.Body, "Model"),
		"serial":       Tag(r.Body, "SerialNumber"),
		"firmware":     Tag(r.Body, "FirmwareVersion"),
		"hardware":     Tag(r.Body, "HardwareId"),
	})
}

// onvifStreams reads the largest and smallest picture the camera sends, as "main" and "sub".
func onvifStreams(ctx context.Context, d store.Obj) store.Obj {
	out := store.Obj{}
	sv, err := services(ctx, d)
	if err != nil {
		return out
	}
	list, err := readStreams(ctx, d, sv)
	if err != nil || len(list) == 0 {
		return out
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Width*list[i].Height > list[j].Width*list[j].Height })
	info := func(s Stream) store.Obj {
		return clean(store.Obj{"resolution": resText(s.Width, s.Height), "fps": s.FPS, "codec": s.Encoding, "bitrateKbps": s.Bitrate, "gop": s.GOP})
	}
	out["main"] = info(list[0])
	if len(list) > 1 {
		out["sub"] = info(list[len(list)-1])
	}
	return out
}

// ReadOptions are the ports/hint of ReadInfoWith; zero ports mean 80 (or the saved port of an "onvif" device).
type ReadOptions struct {
	HTTPPort  int
	ONVIFPort int
	Hint      string
}

var dahuaHintRE = regexp.MustCompile(`(?i)dahua|imou|amcrest`)

// ReadInfo reads the identity of device d (deviceinfo.read with default ports). The result may be
// empty when nothing answered. A 401 on the web login stops everything (no lockout risk).
func ReadInfo(ctx context.Context, d store.Obj, hint string) store.Obj {
	return ReadInfoWith(ctx, d, ReadOptions{Hint: hint})
}

// ReadInfoWith is ReadInfo with explicit ports.
func ReadInfoWith(ctx context.Context, d store.Obj, o ReadOptions) store.Obj {
	if o.HTTPPort == 0 {
		o.HTTPPort = defaultPort(d)
	}
	if o.ONVIFPort == 0 {
		o.ONVIFPort = defaultPort(d)
	}
	user, pass, host := store.Str(d, "user"), store.Str(d, "pass"), store.Str(d, "host")
	if host == "" {
		return store.Obj{}
	}
	type probe func(context.Context, string, int, string, string) (store.Obj, bool)
	order := []probe{hikvision, dahua}
	if store.Str(d, "brand") == "dahua" || dahuaHintRE.MatchString(o.Hint) {
		order = []probe{dahua, hikvision}
	}
	for _, fn := range order {
		r, authFailed := fn(ctx, host, o.HTTPPort, user, pass)
		if authFailed {
			return store.Obj{} // web password differs from RTSP: stop, don't risk a lockout
		}
		if r != nil {
			r["fetchedAt"] = isoMillis(time.Now())
			return r
		}
	}
	if r := onvifInfo(ctx, host, o.ONVIFPort, user, pass); r != nil {
		r["fetchedAt"] = isoMillis(time.Now())
		if ChannelCount(d) == 1 { // a recorder's streams belong to different cameras
			for k, v := range onvifStreams(ctx, store.Obj{"brand": "onvif", "host": host, "port": float64(o.ONVIFPort), "user": user, "pass": pass}) {
				r[k] = v
			}
		}
		return r
	}
	return store.Obj{}
}

var activatedRE = regexp.MustCompile(`(?i)<Activated>\s*true`)

// ActivateHikvision sets the first password of a factory-fresh Hikvision/HiLook camera (it has none
// until "activated"). Returns "ok", "already", "unreachable" or "refused". port 0 means 80.
func ActivateHikvision(ctx context.Context, host, password string, port int) string {
	if port == 0 {
		port = 80
	}
	st := Request(ctx, host, port, "GET", "/SDK/activateStatus", "", "", "", nil)
	if st.Status == 0 {
		return "unreachable"
	}
	if activatedRE.MatchString(st.Body) {
		return "already"
	}
	body := `<?xml version="1.0" encoding="UTF-8"?><ActivateInfo version="2.0" xmlns="http://www.isapi.org/ver20/XMLSchema">` +
		`<password>` + Esc(password) + `</password></ActivateInfo>`
	for _, path := range []string{"/ISAPI/System/activate", "/SDK/activate"} {
		r := Request(ctx, host, port, "PUT", path, "", "", body, map[string]string{"content-type": "application/xml"})
		if r.Status == 200 && statusCodesOK(r.Body) {
			return "ok"
		}
	}
	return "refused"
}

// statusCodesOK is !/<statusCode>(?!1<)/i : every <statusCode> must be followed by "1<".
func statusCodesOK(body string) bool {
	low := strings.ToLower(body)
	const tag = "<statuscode>"
	for i := 0; ; {
		j := strings.Index(low[i:], tag)
		if j < 0 {
			return true
		}
		rest := body[i+j+len(tag):]
		if !strings.HasPrefix(rest, "1<") {
			return false
		}
		i += j + len(tag)
	}
}
