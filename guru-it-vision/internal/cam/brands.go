// Package cam talks to cameras and NVRs: brand presets and URL building, RTSP login checks,
// identity/stream readers (ISAPI, Dahua CGI, ONVIF), ONVIF control and LAN discovery.
package cam

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"giv/internal/httpx"
	"giv/internal/store"
)

// encodeURIComponent: everything except A-Z a-z 0-9 - _ . ! ~ * ' ( ) is percent-encoded.
func enc(s string) string {
	const hexd = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexd[c>>4])
			b.WriteByte(hexd[c&15])
		}
	}
	return b.String()
}

// tpl renders a device field the way a JS template literal would ("undefined" when missing).
func tpl(d store.Obj, key string) string {
	v, ok := d[key]
	if !ok {
		return "undefined"
	}
	return jsString(v)
}

func pad2(n int) string { return fmt.Sprintf("%02d", n) }

func cred(d store.Obj) string {
	if !truthy(d["user"]) {
		return ""
	}
	pass := ""
	if truthy(d["pass"]) {
		pass = jsString(d["pass"])
	}
	return enc(jsString(d["user"])) + ":" + enc(pass) + "@"
}

func baseURL(d store.Obj, scheme string) string {
	return scheme + "://" + cred(d) + tpl(d, "host") + ":" + tpl(d, "port")
}

func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

type brand struct {
	id        string
	label     string
	port      int // 0 = none
	multi     bool
	custom    bool
	auto      bool
	portLabel string
	main      func(d store.Obj, c int) string
	sub       func(d store.Obj, c int) string
}

func fill(template string, d store.Obj) string {
	s := strings.ReplaceAll(template, "{user}", enc(store.Str(d, "user")))
	return strings.ReplaceAll(s, "{pass}", enc(store.Str(d, "pass")))
}

// brandList keeps the order of the Node BRANDS table (it is the order of the "add device" form).
var brandList = []*brand{
	{id: "auto", label: "ตรวจหาอัตโนมัติ (ทุกยี่ห้อ)", port: 554, auto: true,
		main: func(d store.Obj, c int) string { return baseURL(d, "rtsp") + orStr(store.Str(d, "pathMain"), "/") },
		sub: func(d store.Obj, c int) string {
			return baseURL(d, "rtsp") + orStr(store.Str(d, "pathSub"), orStr(store.Str(d, "pathMain"), "/"))
		}},
	{id: "hikvision", label: "Hikvision / HiLook / HIKMICRO", port: 554, multi: true,
		main: func(d store.Obj, c int) string {
			return fmt.Sprintf("%s/Streaming/Channels/%d01", baseURL(d, "rtsp"), c)
		},
		sub: func(d store.Obj, c int) string {
			return fmt.Sprintf("%s/Streaming/Channels/%d02", baseURL(d, "rtsp"), c)
		}},
	{id: "dahua", label: "Dahua / Imou / Amcrest / Lorex", port: 554, multi: true,
		main: func(d store.Obj, c int) string {
			return fmt.Sprintf("%s/cam/realmonitor?channel=%d&subtype=0", baseURL(d, "rtsp"), c)
		},
		sub: func(d store.Obj, c int) string {
			return fmt.Sprintf("%s/cam/realmonitor?channel=%d&subtype=1", baseURL(d, "rtsp"), c)
		}},
	{id: "uniview", label: "Uniview (UNV)", port: 554, multi: true,
		main: func(d store.Obj, c int) string { return fmt.Sprintf("%s/unicast/c%d/s0/live", baseURL(d, "rtsp"), c) },
		sub:  func(d store.Obj, c int) string { return fmt.Sprintf("%s/unicast/c%d/s1/live", baseURL(d, "rtsp"), c) }},
	{id: "reolink", label: "Reolink", port: 554, multi: true,
		main: func(d store.Obj, c int) string { return baseURL(d, "rtsp") + "/h264Preview_" + pad2(c) + "_main" },
		sub:  func(d store.Obj, c int) string { return baseURL(d, "rtsp") + "/h264Preview_" + pad2(c) + "_sub" }},
	{id: "tplink", label: "TP-Link VIGI / Tapo", port: 554,
		main: func(d store.Obj, c int) string { return baseURL(d, "rtsp") + "/stream1" },
		sub:  func(d store.Obj, c int) string { return baseURL(d, "rtsp") + "/stream2" }},
	{id: "axis", label: "Axis", port: 554,
		main: func(d store.Obj, c int) string { return baseURL(d, "rtsp") + "/axis-media/media.amp" },
		sub: func(d store.Obj, c int) string {
			return baseURL(d, "rtsp") + "/axis-media/media.amp?resolution=640x360"
		}},
	{id: "onvif", label: "ONVIF (ยี่ห้ออื่นที่รองรับ ONVIF)", port: 80, portLabel: "พอร์ต ONVIF / HTTP",
		main: func(d store.Obj, c int) string { return baseURL(d, "onvif") },
		sub:  func(d store.Obj, c int) string { return baseURL(d, "onvif") }},
	{id: "custom", label: "กำหนด URL เอง (RTSP)", custom: true,
		main: func(d store.Obj, c int) string { return fill(tpl(d, "urlMain"), d) },
		sub: func(d store.Obj, c int) string {
			t := d["urlSub"]
			if !truthy(t) {
				t = d["urlMain"]
			}
			return fill(jsString(t), d)
		}},
}

func brandOf(id string) *brand {
	for _, b := range brandList {
		if b.id == id {
			return b
		}
	}
	return nil
}

// BrandInfo is one entry of GET /api/brands.
type BrandInfo struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Port      *int   `json:"port"`
	Multi     bool   `json:"multi"`
	Custom    bool   `json:"custom"`
	Auto      bool   `json:"auto"`
	PortLabel string `json:"portLabel"`
}

// List is brands.list(): the brand presets for the "add device" form.
func List() []BrandInfo {
	out := make([]BrandInfo, 0, len(brandList))
	for _, b := range brandList {
		bi := BrandInfo{ID: b.id, Label: b.label, Multi: b.multi, Custom: b.custom, Auto: b.auto, PortLabel: orStr(b.portLabel, "พอร์ต RTSP")}
		if b.port != 0 {
			p := b.port
			bi.Port = &p
		}
		out = append(out, bi)
	}
	return out
}

// Parts is the RTSP base ("rtsp://user:pass@host:port") and the brand's own channel-1 paths.
type Parts struct {
	Base string
	Main string
	Sub  string
}

// RTSPParts is brands.rtspParts; nil for custom/onvif/unknown brands.
func RTSPParts(d store.Obj) *Parts {
	brandID := store.Str(d, "brand")
	b := brandOf(brandID)
	if b == nil || b.custom || brandID == "onvif" {
		return nil
	}
	root := baseURL(d, "rtsp")
	strip := func(u string) string {
		if strings.HasPrefix(u, root) {
			return u[len(root):]
		}
		return ""
	}
	p := &Parts{Base: root}
	if !b.auto {
		p.Main = strip(b.main(d, 1))
		p.Sub = strip(b.sub(d, 1))
	}
	return p
}

// ChannelCount is brands.channelCount.
func ChannelCount(d store.Obj) int {
	b := brandOf(store.Str(d, "brand"))
	if b != nil && b.multi {
		n := int(toInt32(jsNumber(d["channels"])))
		if n < 1 {
			n = 1
		}
		return n
	}
	return 1
}

// URL is brands.url: the source URL of one channel; kind is "main" or "sub".
func URL(d store.Obj, channel int, kind string) (string, error) {
	brandID := store.Str(d, "brand")
	b := brandOf(brandID)
	if b == nil {
		return "", fmt.Errorf("unknown brand %s", tpl(d, "brand"))
	}
	if kind == "sub" {
		return b.sub(d, channel), nil
	}
	return b.main(d, channel), nil
}

var rtspsRE = regexp.MustCompile(`(?i)^rtsps?:`)

// ViewSource appends #backchannel=0 so viewing never opens a camera's speaker channel.
func ViewSource(src string) string {
	if rtspsRE.MatchString(src) && !strings.Contains(src, "#") {
		return src + "#backchannel=0"
	}
	return src
}

// TalkSources returns the go2rtc source(s) used to speak through a 2-way camera.
func TalkSources(d store.Obj, channel int) ([]string, error) {
	main, err := URL(d, channel, "main")
	if err != nil {
		return nil, err
	}
	if strings.Contains(main, "/Streaming/Channels/") && ChannelCount(d) == 1 && truthy(d["host"]) {
		sub, _ := URL(d, channel, "sub")
		return []string{ViewSource(sub), "isapi://" + cred(d) + tpl(d, "host") + ":80/"}, nil
	}
	if strings.Contains(main, "/cam/realmonitor") {
		return []string{main + "&unicast=true&proto=Onvif"}, nil
	}
	return []string{main}, nil
}

// HostPort is the address used for the reachability (online) check.
type HostPort struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// Target is brands.target; nil when a custom URL cannot be parsed.
func Target(d store.Obj) *HostPort {
	b := brandOf(store.Str(d, "brand"))
	if b == nil || !b.custom {
		return &HostPort{Host: store.Str(d, "host"), Port: int(jsNumber(d["port"]))}
	}
	raw := tpl(d, "urlMain")
	raw = strings.Replace(raw, "{user}", "u", 1)
	raw = strings.Replace(raw, "{pass}", "p", 1)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return nil
	}
	def := map[string]int{"rtsp": 554, "rtsps": 322, "http": 80, "https": 443}[strings.ToLower(u.Scheme)]
	if def == 0 {
		def = 554
	}
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		port = def
	}
	return &HostPort{Host: u.Hostname(), Port: port}
}

// ---- validation of user input -----------------------------------------

var (
	hostRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)
	urlRE  = regexp.MustCompile("(?i)^(rtsp|rtsps|http|https|onvif)://[^\\s\\p{Z}\\x{FEFF}\"'<>\\\\]+$")
	pathRE = regexp.MustCompile("^/[^\\s\\p{Z}\\x{FEFF}\"'<>\\\\]{0,199}$")
)

// text is the Node text(): stringify, drop control chars, trim, cut to max characters.
func text(v any, max int) string {
	s := ""
	if v != nil {
		s = jsString(v)
	}
	s = strings.Map(func(r rune) rune {
		if r < 0x20 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

func bad(msg string) error { return httpx.Fail(400, msg) }

func isInteger(f float64) bool { return f == float64(int64(f)) && f > -1e15 && f < 1e15 }

// PasswordOK reports whether pw is a valid camera password: 8-16 printable ASCII characters
// (no space) with at least one letter and one digit.
func PasswordOK(pw string) bool {
	if len(pw) < 8 || len(pw) > 16 {
		return false
	}
	letter, digit := false, false
	for i := 0; i < len(pw); i++ {
		c := pw[i]
		if c < 0x21 || c > 0x7e {
			return false
		}
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			letter = true
		}
		if c >= '0' && c <= '9' {
			digit = true
		}
	}
	return letter && digit
}

// Normalize validates and cleans a device submitted by the user (brands.normalize). prev may be nil.
// Errors are *httpx.Error with status 400 and the Thai message of the Node code.
func Normalize(input store.Obj, prev store.Obj) (store.Obj, error) {
	brandID := ""
	if truthy(input["brand"]) {
		brandID = jsString(input["brand"])
	}
	b := brandOf(brandID)
	if b == nil {
		return nil, bad("กรุณาเลือกยี่ห้อ")
	}
	name := text(input["name"], 60)
	if name == "" {
		return nil, bad("กรุณาใส่ชื่ออุปกรณ์")
	}

	id := store.Str(prev, "id")
	if id == "" {
		var rb [4]byte
		_, _ = rand.Read(rb[:])
		id = hex.EncodeToString(rb[:])
	}
	pass := store.Str(prev, "pass")
	if p, ok := input["pass"]; ok && p != nil && p != "" {
		pass = jsString(p)
		if r := []rune(pass); len(r) > 128 {
			pass = string(r[:128])
		}
	}
	d := store.Obj{
		"id":            id,
		"name":          name,
		"site":          orStr(text(input["site"], 60), "ทั่วไป"),
		"brand":         brandID,
		"enabled":       input["enabled"] != false,
		"record":        input["record"] != false,
		"detect":        input["detect"] != false,
		"recordQuality": "main",
		"user":          text(input["user"], 64),
		"pass":          pass,
	}
	if input["recordQuality"] == "sub" {
		d["recordQuality"] = "sub"
	}

	if b.custom {
		main := text(input["urlMain"], 500)
		sub := text(input["urlSub"], 500)
		if !urlRE.MatchString(main) {
			return nil, bad("URL หลักต้องขึ้นต้นด้วย rtsp:// (หรือ rtsps://, http://, onvif://)")
		}
		if sub != "" && !urlRE.MatchString(sub) {
			return nil, bad("URL ย่อยไม่ถูกต้อง")
		}
		d["urlMain"] = main
		d["urlSub"] = sub
		d["channels"] = float64(1)
		return d, nil
	}

	host := text(input["host"], 253)
	if len(host) < 1 || len(host) > 253 || !hostRE.MatchString(host) {
		return nil, bad("IP หรือชื่อโฮสต์ไม่ถูกต้อง")
	}
	portSrc := input["port"]
	if !truthy(portSrc) {
		portSrc = nil
		if b.port != 0 {
			portSrc = float64(b.port)
		}
	}
	port := jsNumber(portSrc)
	if portSrc == nil {
		port = nan()
	}
	if !isInteger(port) || port < 1 || port > 65535 {
		return nil, bad("พอร์ตต้องเป็นตัวเลข 1–65535")
	}
	chSrc := input["channels"]
	if !truthy(chSrc) {
		chSrc = float64(1)
	}
	ch := jsNumber(chSrc)
	if b.multi && (!isInteger(ch) || ch < 1 || ch > 64) {
		return nil, bad("จำนวนช่องต้องเป็น 1–64")
	}
	d["host"] = host
	d["port"] = port
	if b.multi {
		d["channels"] = ch
	} else {
		d["channels"] = float64(1)
	}
	if b.auto {
		pm := text(input["pathMain"], 200)
		ps := text(input["pathSub"], 200)
		ok := func(p string) bool { return p == "" || pathRE.MatchString(p) }
		if !ok(pm) || !ok(ps) {
			return nil, bad("รูปแบบ path ของสตรีมไม่ถูกต้อง")
		}
		// Keep the path found earlier when the form doesn't send one (and host/port didn't change).
		same := prev != nil && store.Str(prev, "brand") == "auto" && prev["host"] == host && prev["port"] == port
		d["pathMain"] = pm
		d["pathSub"] = ps
		if same {
			d["pathMain"] = orStr(pm, store.Str(prev, "pathMain"))
			d["pathSub"] = orStr(ps, store.Str(prev, "pathSub"))
		}
	}
	return d, nil
}
