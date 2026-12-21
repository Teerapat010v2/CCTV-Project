package cam

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"giv/internal/store"
)

// Controls a camera over ONVIF so it can be set up from the web page instead of the camera's own
// site: stream settings (codec, resolution, fps, bitrate, I-frame interval), image settings
// (brightness, contrast, saturation, sharpness, day/night), clock, reboot and PTZ.
// ONVIF Media2 is used when the camera has it (the only way to see and set H.265), else Media1.

const (
	nsDev = "http://www.onvif.org/ver10/device/wsdl"
	nsM1  = "http://www.onvif.org/ver10/media/wsdl"
	nsM2  = "http://www.onvif.org/ver20/media/wsdl"
	nsImg = "http://www.onvif.org/ver20/imaging/wsdl"
	nsPTZ = "http://www.onvif.org/ver20/ptz/wsdl"
	nsTT  = "http://www.onvif.org/ver10/schema"
)

// CamError is a readable (Thai) error from camera control; the API layer answers it with HTTP 502.
type CamError struct{ Msg string }

func (e *CamError) Error() string { return e.Msg }

func camErr(msg string) *CamError { return &CamError{Msg: msg} }

var subcodeRE = regexp.MustCompile(`Subcode>\s*<[^>]*Value>([^<]+)`)

func faultText(b string) string {
	if t := Tag(b, "Text"); t != "" {
		return t
	}
	if m := subcodeRE.FindStringSubmatch(b); m != nil && m[1] != "" {
		return m[1]
	}
	return Tag(b, "Value")
}

// where is the address of one ONVIF service. Empty Host/Port fall back to the device's / 80.
type where struct {
	Host string
	Port int
	Path string
}

var faultRE = regexp.MustCompile(`(?i)Fault>`)

// rpc calls one ONVIF operation; turns login and SOAP faults into readable errors.
func rpc(ctx context.Context, d store.Obj, w where, inner string, anon bool) (string, error) {
	host := w.Host
	if host == "" {
		host = store.Str(d, "host")
	}
	port := w.Port
	if port == 0 {
		port = defaultPort(d)
	}
	user, pass := store.Str(d, "user"), store.Str(d, "pass")
	if anon {
		user, pass = "", ""
	}
	r := Soap(ctx, host, port, w.Path, user, pass, inner)
	if r.Paused {
		return "", camErr("หยุดลองล็อกอินกล้องนี้ชั่วคราว 5 นาที เพื่อไม่ให้กล้องล็อกบัญชี (กล้องปฏิเสธรหัสผ่านไปแล้ว) — เช็กรหัสผ่านที่ใส่ในระบบ ถ้ากล้องขึ้นว่าบัญชีถูกล็อก ให้รอ 3–5 นาที")
	}
	if r.Status == 401 || notAuthorizedRE.MatchString(r.Body) {
		return "", camErr("กล้องไม่ยอมรับชื่อผู้ใช้/รหัสผ่านทาง ONVIF — เช็กว่าเปิด ONVIF ในกล้อง และรหัสผ่านถูกต้อง")
	}
	if r.Status == 0 {
		return "", camErr("ติดต่อกล้องไม่ได้")
	}
	if r.Status == 404 {
		return "", camErr("กล้องไม่ตอบทางตำแหน่ง ONVIF (HTTP 404) — ส่วนใหญ่เพราะยังไม่ได้เปิด ONVIF ที่กล้อง เปิดหน้าเว็บของกล้อง แล้วเปิดใช้งาน ONVIF และสร้างผู้ใช้ ONVIF (Hikvision: Configuration > Network > Advanced Settings > Integration Protocol ชื่อเมนูต่างกันตามรุ่น) จากนั้นลองใหม่")
	}
	if r.Status != 200 || faultRE.MatchString(r.Body) {
		t := faultText(r.Body)
		if t == "" {
			t = "HTTP " + strconv.Itoa(r.Status)
		}
		return "", camErr("กล้องปฏิเสธคำสั่ง: " + t)
	}
	return r.Body, nil
}

var (
	reMu    sync.Mutex
	reCache = map[string]*regexp.Regexp{}
)

func cachedRE(key, pat string) *regexp.Regexp {
	reMu.Lock()
	defer reMu.Unlock()
	re := reCache[key]
	if re == nil {
		re = regexp.MustCompile(pat)
		reCache[key] = re
	}
	return re
}

// attr returns the value of attribute n in an attribute string, or "".
func attr(s, n string) string {
	m := cachedRE("a:"+n, `\b`+regexp.QuoteMeta(n)+`="([^"]*)"`).FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

type block struct{ attrs, inner string }

// blocks lists the elements named name (any namespace prefix).
func blocks(xml, name string) []block {
	q := regexp.QuoteMeta(name)
	re := cachedRE("b:"+name, `<(?:\w+:)?`+q+`\b([^>]*?)(?:/>|>([\s\S]*?)</(?:\w+:)?`+q+`>)`)
	var out []block
	for _, m := range re.FindAllStringSubmatch(xml, -1) {
		out = append(out, block{m[1], m[2]})
	}
	return out
}

func num(xml, name string) float64 { return numOr0(Tag(xml, name)) }

func rangeOf(xml, name string) []float64 {
	b := blocks(xml, name)
	if len(b) == 0 {
		return nil
	}
	return []float64{num(b[0].inner, "Min"), num(b[0].inner, "Max")}
}

func normEnc(e string) string {
	u := strings.Replace(strings.ToUpper(e), ".", "", 1)
	switch u {
	case "HEVC":
		return "H265"
	case "MJPEG":
		return "JPEG"
	}
	return u
}

// services lists the ONVIF services the camera offers, with their paths.
func services(ctx context.Context, d store.Obj) (map[string]where, error) {
	body, err := rpc(ctx, d, where{Path: "/onvif/device_service"},
		`<GetServices xmlns="`+nsDev+`"><IncludeCapability>false</IncludeCapability></GetServices>`, true)
	if err != nil {
		return nil, err
	}
	out := map[string]where{}
	re := cachedRE("svc", `<(?:\w+:)?Namespace>([^<]+)</(?:\w+:)?Namespace>\s*<(?:\w+:)?XAddr>([^<]+)<`)
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		u, err := url.Parse(m[2])
		if err != nil || u.Host == "" {
			continue
		}
		p, _ := strconv.Atoi(u.Port())
		if p == 0 {
			p = 80
		}
		out[m[1]] = where{Host: store.Str(d, "host"), Port: p, Path: u.EscapedPath()}
	}
	// shortcut: very old cameras list no services; guess the usual media path.
	_, h1 := out[nsM1]
	_, h2 := out[nsM2]
	if !h1 && !h2 {
		out[nsM1] = where{Host: store.Str(d, "host"), Port: defaultPort(d), Path: "/onvif/media_service"}
	}
	return out, nil
}
