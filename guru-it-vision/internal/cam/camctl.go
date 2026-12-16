package cam

import (
	"context"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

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

// ---------------------------------------------------------------- video streams

// Stream is one video encoder configuration of the camera.
type Stream struct {
	Token    string         `json:"token"`
	Name     string         `json:"name"`
	UseCount float64        `json:"useCount"`
	Encoding string         `json:"encoding"`
	Width    float64        `json:"width"`
	Height   float64        `json:"height"`
	FPS      float64        `json:"fps"`
	Bitrate  float64        `json:"bitrate"`
	GOP      float64        `json:"gop"`
	Profile  string         `json:"profile"`
	Quality  string         `json:"quality"`
	Options  []StreamOption `json:"options"`
}

// StreamOption is what the camera allows for one stream and encoding. FPS, Bitrate and GOP are
// [min, max] or nil (JSON null).
type StreamOption struct {
	Encoding    string       `json:"encoding"`
	Resolutions [][2]float64 `json:"resolutions"`
	FPS         []float64    `json:"fps"`
	Bitrate     []float64    `json:"bitrate"`
	GOP         []float64    `json:"gop"`
}

func mediaSvc(sv map[string]where) (where, string) {
	if w, ok := sv[nsM2]; ok {
		return w, nsM2
	}
	return sv[nsM1], nsM1
}

func readStreams(ctx context.Context, d store.Obj, sv map[string]where) ([]Stream, error) {
	w, ns := mediaSvc(sv)
	v2 := ns == nsM2
	body, err := rpc(ctx, d, w, `<GetVideoEncoderConfigurations xmlns="`+ns+`"/>`, false)
	if err != nil {
		return nil, err
	}
	out := []Stream{}
	for _, b := range blocks(body, "Configurations") {
		s := Stream{
			Token:    attr(b.attrs, "token"),
			Name:     Tag(b.inner, "Name"),
			UseCount: num(b.inner, "UseCount"),
			Encoding: normEnc(Tag(b.inner, "Encoding")),
			Width:    num(b.inner, "Width"), Height: num(b.inner, "Height"),
			FPS: num(b.inner, "FrameRateLimit"), Bitrate: num(b.inner, "BitrateLimit"),
			Quality: Tag(b.inner, "Quality"),
		}
		if s.UseCount == 0 {
			s.UseCount = 1
		}
		if v2 {
			s.GOP = numOr0(attr(b.attrs, "GovLength"))
			s.Profile = attr(b.attrs, "Profile")
		} else {
			s.GOP = num(b.inner, "GovLength")
			s.Profile = Tag(b.inner, "H264Profile")
		}
		if s.Token != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

func resolutions(x string) [][2]float64 {
	out := [][2]float64{}
	for _, b := range blocks(x, "ResolutionsAvailable") {
		out = append(out, [2]float64{num(b.inner, "Width"), num(b.inner, "Height")})
	}
	return out
}

func numList(s string) []float64 {
	var out []float64
	for _, f := range strings.Fields(s) {
		if n := numOr0(f); n != 0 {
			out = append(out, n)
		}
	}
	return out
}

// streamOptions asks what the camera allows for one stream.
func streamOptions(ctx context.Context, d store.Obj, sv map[string]where, token string) ([]StreamOption, error) {
	w, ns := mediaSvc(sv)
	body, err := rpc(ctx, d, w,
		`<GetVideoEncoderConfigurationOptions xmlns="`+ns+`"><ConfigurationToken>`+Esc(token)+`</ConfigurationToken></GetVideoEncoderConfigurationOptions>`, false)
	if err != nil {
		return nil, err
	}
	out := []StreamOption{}
	if ns == nsM2 {
		for _, b := range blocks(body, "Options") {
			o := StreamOption{Encoding: normEnc(attr(b.attrs, "Encoding")), Resolutions: resolutions(b.inner), Bitrate: rangeOf(b.inner, "BitrateRange")}
			if fps := numList(attr(b.attrs, "FrameRatesSupported")); len(fps) > 0 {
				lo, hi := fps[0], fps[0]
				for _, f := range fps {
					lo, hi = math.Min(lo, f), math.Max(hi, f)
				}
				o.FPS = []float64{lo, hi}
			}
			if gop := numList(attr(b.attrs, "GovLengthRange")); len(gop) > 0 {
				o.GOP = []float64{gop[0], gop[len(gop)-1]}
			}
			out = append(out, o)
		}
		return out, nil
	}
	if h := blocks(body, "H264"); len(h) > 0 {
		out = append(out, StreamOption{Encoding: "H264", Resolutions: resolutions(h[0].inner),
			FPS: rangeOf(h[0].inner, "FrameRateRange"), GOP: rangeOf(h[0].inner, "GovLengthRange")})
	}
	return out, nil
}

const multicast = `<tt:Multicast><tt:Address><tt:Type>IPv4</tt:Type><tt:IPv4Address>0.0.0.0</tt:IPv4Address></tt:Address>` +
	`<tt:Port>0</tt:Port><tt:TTL>1</tt:TTL><tt:AutoStart>false</tt:AutoStart></tt:Multicast>`

func orNum(f, def float64) float64 {
	if f == 0 {
		return def
	}
	return f
}

// setStream changes some of encoding / width / height / fps / bitrate / gop of one stream, keeping the rest.
func setStream(ctx context.Context, d store.Obj, sv map[string]where, token string, ch store.Obj) error {
	streams, err := readStreams(ctx, d, sv)
	if err != nil {
		return err
	}
	var cur *Stream
	for i := range streams {
		if streams[i].Token == token {
			cur = &streams[i]
			break
		}
	}
	if cur == nil {
		return camErr("ไม่พบสตรีมนี้ในกล้อง")
	}
	s := *cur
	for _, k := range []string{"encoding", "width", "height", "fps", "bitrate", "gop"} {
		v := ch[k]
		if v == nil || v == "" {
			continue
		}
		if k == "encoding" {
			s.Encoding = normEnc(jsString(v))
			continue
		}
		n := jsRound(jsNumber(v))
		if !(n > 0) {
			return camErr("ค่า " + k + " ไม่ถูกต้อง")
		}
		switch k {
		case "width":
			s.Width = n
		case "height":
			s.Height = n
		case "fps":
			s.FPS = n
		case "bitrate":
			s.Bitrate = n
		case "gop":
			s.GOP = n
		}
	}
	if s.Encoding != "H264" && s.Encoding != "H265" && s.Encoding != "JPEG" {
		return camErr("รูปแบบภาพไม่รองรับ")
	}
	name := `<tt:Name>` + Esc(orStr(cur.Name, token)) + `</tt:Name><tt:UseCount>` + numStr(cur.UseCount) + `</tt:UseCount><tt:Encoding>` + s.Encoding + `</tt:Encoding>` +
		`<tt:Resolution><tt:Width>` + numStr(s.Width) + `</tt:Width><tt:Height>` + numStr(s.Height) + `</tt:Height></tt:Resolution>`
	quality := orStr(cur.Quality, "5")
	if w, ok := sv[nsM2]; ok {
		profile := "Main"
		if s.Encoding == cur.Encoding && cur.Profile != "" {
			profile = cur.Profile
		}
		_, err := rpc(ctx, d, w, `<SetVideoEncoderConfiguration xmlns="`+nsM2+`" xmlns:tt="`+nsTT+`">`+
			`<Configuration token="`+Esc(token)+`" GovLength="`+numStr(orNum(s.GOP, 50))+`" Profile="`+Esc(profile)+`">`+name+
			`<tt:RateControl ConstantBitRate="false"><tt:FrameRateLimit>`+numStr(s.FPS)+`</tt:FrameRateLimit><tt:BitrateLimit>`+numStr(s.Bitrate)+`</tt:BitrateLimit></tt:RateControl>`+
			multicast+`<tt:Quality>`+quality+`</tt:Quality></Configuration></SetVideoEncoderConfiguration>`, false)
		return err
	}
	if s.Encoding == "H265" {
		return camErr("กล้องรุ่นนี้ตั้งเป็น H.265 ผ่าน ONVIF ไม่ได้")
	}
	h264 := ""
	if s.Encoding == "H264" {
		h264 = `<tt:H264><tt:GovLength>` + numStr(orNum(s.GOP, 50)) + `</tt:GovLength><tt:H264Profile>` + Esc(orStr(cur.Profile, "Main")) + `</tt:H264Profile></tt:H264>`
	}
	_, err = rpc(ctx, d, sv[nsM1], `<SetVideoEncoderConfiguration xmlns="`+nsM1+`" xmlns:tt="`+nsTT+`"><Configuration token="`+Esc(token)+`">`+name+
		`<tt:Quality>`+quality+`</tt:Quality><tt:RateControl><tt:FrameRateLimit>`+numStr(s.FPS)+`</tt:FrameRateLimit><tt:EncodingInterval>1</tt:EncodingInterval>`+
		`<tt:BitrateLimit>`+numStr(s.Bitrate)+`</tt:BitrateLimit></tt:RateControl>`+h264+
		multicast+`<tt:SessionTimeout>PT60S</tt:SessionTimeout></Configuration><ForcePersistence>true</ForcePersistence></SetVideoEncoderConfiguration>`, false)
	return err
}

// setH264 switches every stream that uses H.265 to H.264 (browsers cannot play H.265).
func setH264(ctx context.Context, d store.Obj, sv map[string]where) (store.Obj, error) {
	streams, err := readStreams(ctx, d, sv)
	if err != nil {
		return nil, err
	}
	changed := 0
	for _, s := range streams {
		if s.Encoding == "H265" {
			if err := setStream(ctx, d, sv, s.Token, store.Obj{"encoding": "H264"}); err != nil {
				return nil, err
			}
			changed++
		}
	}
	return store.Obj{"changed": float64(changed), "already": float64(len(streams) - changed)}, nil
}

// ---------------------------------------------------------------- image settings

var imgKeys = []string{"Brightness", "ColorSaturation", "Contrast", "Sharpness"}

// ImageInfo is the camera's image settings with their allowed ranges.
type ImageInfo struct {
	Values     map[string]any       `json:"values"`
	Ranges     map[string][]float64 `json:"ranges"`
	IrCut      string               `json:"irCut"`
	IrCutModes []string             `json:"irCutModes"`
}

func sourceToken(ctx context.Context, d store.Obj, sv map[string]where) (string, error) {
	if w, ok := sv[nsM1]; ok {
		b, _ := rpc(ctx, d, w, `<GetVideoSources xmlns="`+nsM1+`"/>`, false)
		if t := blocks(b, "VideoSources"); len(t) > 0 && attr(t[0].attrs, "token") != "" {
			return attr(t[0].attrs, "token"), nil
		}
	}
	if w, ok := sv[nsM2]; ok {
		b, err := rpc(ctx, d, w, `<GetVideoSourceConfigurations xmlns="`+nsM2+`"/>`, false)
		if err != nil {
			return "", err
		}
		if t := Tag(b, "SourceToken"); t != "" {
			return t, nil
		}
	}
	return "", camErr("ไม่พบแหล่งภาพของกล้อง")
}

func readImage(ctx context.Context, d store.Obj, sv map[string]where) (*ImageInfo, error) {
	w, ok := sv[nsImg]
	if !ok {
		return nil, nil
	}
	t, err := sourceToken(ctx, d, sv)
	if err != nil {
		return nil, err
	}
	tok := Esc(t)
	var cur, opt string
	var curErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		cur, curErr = rpc(ctx, d, w, `<GetImagingSettings xmlns="`+nsImg+`"><VideoSourceToken>`+tok+`</VideoSourceToken></GetImagingSettings>`, false)
	}()
	go func() {
		defer wg.Done()
		opt, _ = rpc(ctx, d, w, `<GetOptions xmlns="`+nsImg+`"><VideoSourceToken>`+tok+`</VideoSourceToken></GetOptions>`, false)
	}()
	wg.Wait()
	if curErr != nil {
		return nil, curErr
	}
	out := &ImageInfo{Values: map[string]any{}, Ranges: map[string][]float64{}, IrCut: Tag(cur, "IrCutFilter"), IrCutModes: []string{}}
	for _, m := range cachedRE("ircut", `<(?:\w+:)?IrCutFilterModes>([^<]+)<`).FindAllStringSubmatch(opt, -1) {
		out.IrCutModes = append(out.IrCutModes, m[1])
	}
	for _, k := range imgKeys {
		if v := Tag(cur, k); v != "" {
			if f := jsNumberStr(v); f == f {
				out.Values[k] = f
			} else {
				out.Values[k] = nil
			}
		}
		if r := rangeOf(opt, k); r != nil {
			out.Ranges[k] = r
		}
	}
	return out, nil
}

var irCutRE = regexp.MustCompile(`^(ON|OFF|AUTO)$`)

func setImage(ctx context.Context, d store.Obj, sv map[string]where, ch store.Obj) error {
	w, ok := sv[nsImg]
	if !ok {
		return camErr("กล้องไม่มีบริการปรับภาพผ่าน ONVIF")
	}
	t, err := sourceToken(ctx, d, sv)
	if err != nil {
		return err
	}
	tok := Esc(t)
	// elements must follow the schema order
	var parts []string
	for _, k := range []string{"Brightness", "ColorSaturation", "Contrast", "IrCutFilter", "Sharpness"} {
		v := ch[k]
		if v == nil || v == "" {
			continue
		}
		var s string
		if k == "IrCutFilter" {
			s = jsString(v)
			if !irCutRE.MatchString(s) {
				return camErr("ค่า " + k + " ไม่ถูกต้อง")
			}
		} else {
			f := jsNumber(v)
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return camErr("ค่า " + k + " ไม่ถูกต้อง")
			}
			s = numStr(f)
		}
		parts = append(parts, "<tt:"+k+">"+s+"</tt:"+k+">")
	}
	if len(parts) == 0 {
		return nil
	}
	_, err = rpc(ctx, d, w, `<SetImagingSettings xmlns="`+nsImg+`" xmlns:tt="`+nsTT+`"><VideoSourceToken>`+tok+`</VideoSourceToken>`+
		`<ImagingSettings>`+strings.Join(parts, "")+`</ImagingSettings><ForcePersistence>true</ForcePersistence></SetImagingSettings>`, false)
	return err
}

// ---------------------------------------------------------------- clock, reboot, PTZ

var devSvcPath = where{Path: "/onvif/device_service"}

// TimeInfo is the camera clock and how far it is from ours.
type TimeInfo struct {
	CameraUTC string  `json:"cameraUtc"`
	DriftSec  float64 `json:"driftSec"`
}

func readTime(ctx context.Context, d store.Obj) (*TimeInfo, error) {
	b, err := rpc(ctx, d, devSvcPath, `<GetSystemDateAndTime xmlns="`+nsDev+`"/>`, true)
	if err != nil {
		return nil, err
	}
	u := blocks(b, "UTCDateTime")
	if len(u) == 0 {
		return nil, nil
	}
	n := func(k string) int { return int(num(u[0].inner, k)) }
	t := time.Date(n("Year"), time.Month(n("Month")), n("Day"), n("Hour"), n("Minute"), n("Second"), 0, time.UTC)
	return &TimeInfo{CameraUTC: isoMillis(t), DriftSec: jsRound(float64(time.Until(t).Milliseconds()) / 1000)}, nil
}

func setTime(ctx context.Context, d store.Obj) error {
	n := time.Now().UTC()
	p := func(k string, v int) string { return "<tt:" + k + ">" + strconv.Itoa(v) + "</tt:" + k + ">" }
	_, err := rpc(ctx, d, devSvcPath, `<SetSystemDateAndTime xmlns="`+nsDev+`" xmlns:tt="`+nsTT+`"><DateTimeType>Manual</DateTimeType>`+
		`<DaylightSavings>false</DaylightSavings><TimeZone><tt:TZ>ICT-7</tt:TZ></TimeZone><UTCDateTime>`+
		`<tt:Time>`+p("Hour", n.Hour())+p("Minute", n.Minute())+p("Second", n.Second())+`</tt:Time>`+
		`<tt:Date>`+p("Year", n.Year())+p("Month", int(n.Month()))+p("Day", n.Day())+`</tt:Date></UTCDateTime></SetSystemDateAndTime>`, false)
	return err
}

func reboot(ctx context.Context, d store.Obj) error {
	_, err := rpc(ctx, d, devSvcPath, `<SystemReboot xmlns="`+nsDev+`"/>`, false)
	return err
}

var ptzDir = map[string][3]float64{
	"left": {-0.5, 0, 0}, "right": {0.5, 0, 0}, "up": {0, 0.5, 0}, "down": {0, -0.5, 0}, "in": {0, 0, 0.5}, "out": {0, 0, -0.5},
}

func ptz(ctx context.Context, d store.Obj, sv map[string]where, dir string) error {
	w, ok := sv[nsPTZ]
	if !ok {
		return camErr("กล้องรุ่นนี้ไม่มี PTZ (หมุน/ซูม)")
	}
	media, ok1 := sv[nsM1]
	ns := nsM1
	if !ok1 {
		media, ns = sv[nsM2], nsM2
	}
	body, err := rpc(ctx, d, media, `<GetProfiles xmlns="`+ns+`"/>`, false)
	if err != nil {
		return err
	}
	token := ""
	if pr := blocks(body, "Profiles"); len(pr) > 0 {
		token = attr(pr[0].attrs, "token")
	}
	if token == "" {
		return camErr("ไม่พบโปรไฟล์ของกล้อง")
	}
	if dir == "stop" {
		_, err := rpc(ctx, d, w, `<Stop xmlns="`+nsPTZ+`"><ProfileToken>`+Esc(token)+`</ProfileToken><PanTilt>true</PanTilt><Zoom>true</Zoom></Stop>`, false)
		return err
	}
	v, ok := ptzDir[dir]
	if !ok {
		return camErr("คำสั่ง PTZ ไม่ถูกต้อง")
	}
	_, err = rpc(ctx, d, w, `<ContinuousMove xmlns="`+nsPTZ+`" xmlns:tt="`+nsTT+`"><ProfileToken>`+Esc(token)+`</ProfileToken>`+
		`<Velocity><tt:PanTilt x="`+numStr(v[0])+`" y="`+numStr(v[1])+`"/><tt:Zoom x="`+numStr(v[2])+`"/></Velocity></ContinuousMove>`, false)
	return err
}

// ---------------------------------------------------------------- network address and password

func devSvc(sv map[string]where) where {
	if w, ok := sv[nsDev]; ok {
		return w
	}
	return devSvcPath
}

var ipRE = regexp.MustCompile(`^(\d{1,3})(\.\d{1,3}){3}$`)

func ipOk(s string) bool {
	if !ipRE.MatchString(s) {
		return false
	}
	for _, p := range strings.Split(s, ".") {
		if n, _ := strconv.Atoi(p); n > 255 {
			return false
		}
	}
	return true
}

// NetworkInfo is the camera's first network interface.
type NetworkInfo struct {
	Token   string  `json:"token"`
	DHCP    bool    `json:"dhcp"`
	IP      string  `json:"ip"`
	Prefix  float64 `json:"prefix"`
	Gateway string  `json:"gateway"`
}

var dhcpRE = regexp.MustCompile(`(?i)<(?:\w+:)?DHCP>\s*true`)

func readNetwork(ctx context.Context, d store.Obj, sv map[string]where) (*NetworkInfo, error) {
	b, err := rpc(ctx, d, devSvc(sv), `<GetNetworkInterfaces xmlns="`+nsDev+`"/>`, false)
	if err != nil {
		return nil, err
	}
	ifc := blocks(b, "NetworkInterfaces")
	if len(ifc) == 0 || attr(ifc[0].attrs, "token") == "" {
		return nil, nil
	}
	first := func(xml, name string) string {
		if bl := blocks(xml, name); len(bl) > 0 {
			return bl[0].inner
		}
		return ""
	}
	v4 := first(ifc[0].inner, "IPv4")
	manual := first(v4, "Manual")
	dhcpAddr := first(v4, "FromDHCP")
	gw, _ := rpc(ctx, d, devSvc(sv), `<GetNetworkDefaultGateway xmlns="`+nsDev+`"/>`, false)
	return &NetworkInfo{
		Token: attr(ifc[0].attrs, "token"), DHCP: dhcpRE.MatchString(v4),
		IP:      orStr(Tag(manual, "Address"), Tag(dhcpAddr, "Address")),
		Prefix:  orNum(num(manual, "PrefixLength"), orNum(num(dhcpAddr, "PrefixLength"), 24)),
		Gateway: Tag(gw, "IPv4Address"),
	}, nil
}

var rebootNeededRE = regexp.MustCompile(`(?i)<(?:\w+:)?RebootNeeded>\s*true`)

// setNetwork gives the camera a fixed IP. The camera usually drops the connection while it switches,
// so a lost answer after the command counts as done; the caller then checks the new address.
func setNetwork(ctx context.Context, d store.Obj, sv map[string]where, c store.Obj) error {
	ip, gateway := "", ""
	if v := c["ip"]; truthy(v) {
		ip = strings.TrimSpace(jsString(v))
	}
	if v := c["gateway"]; truthy(v) {
		gateway = strings.TrimSpace(jsString(v))
	}
	prefix := jsRound(jsNumber(c["prefix"]))
	if !ipOk(ip) || !ipOk(gateway) {
		return camErr("IP หรือ Gateway ไม่ถูกต้อง")
	}
	if !(prefix >= 8 && prefix <= 30) {
		return camErr("ขนาดวง (prefix) ไม่ถูกต้อง")
	}
	cur, err := readNetwork(ctx, d, sv)
	if err != nil {
		return err
	}
	if cur == nil {
		return camErr("อ่านการตั้งค่าเครือข่ายของกล้องไม่ได้")
	}
	if _, err := rpc(ctx, d, devSvc(sv), `<SetNetworkDefaultGateway xmlns="`+nsDev+`"><IPv4Address>`+gateway+`</IPv4Address></SetNetworkDefaultGateway>`, false); err != nil {
		return err
	}
	r, err := rpc(ctx, d, devSvc(sv), `<SetNetworkInterfaces xmlns="`+nsDev+`" xmlns:tt="`+nsTT+`"><InterfaceToken>`+Esc(cur.Token)+`</InterfaceToken>`+
		`<NetworkInterface><tt:Enabled>true</tt:Enabled><tt:IPv4><tt:Enabled>true</tt:Enabled><tt:Manual><tt:Address>`+ip+`</tt:Address>`+
		`<tt:PrefixLength>`+numStr(prefix)+`</tt:PrefixLength></tt:Manual><tt:DHCP>false</tt:DHCP></tt:IPv4></NetworkInterface></SetNetworkInterfaces>`, false)
	if err != nil {
		if strings.Contains(err.Error(), "ติดต่อกล้องไม่ได้") {
			return nil
		}
		return err
	}
	if rebootNeededRE.MatchString(r) {
		_ = reboot(ctx, d)
	}
	return nil
}

// setPassword changes the password of the login this server uses (d.user).
func setPassword(ctx context.Context, d store.Obj, sv map[string]where, pw string) error {
	if !PasswordOK(pw) {
		return camErr("รหัสผ่านต้องยาว 8–16 ตัว มีตัวอักษรและตัวเลข (ห้ามเว้นวรรค)")
	}
	users, _ := rpc(ctx, d, devSvc(sv), `<GetUsers xmlns="`+nsDev+`"/>`, false)
	level := ""
	for _, u := range blocks(users, "User") {
		if Tag(u.inner, "Username") == store.Str(d, "user") {
			level = Tag(u.inner, "UserLevel")
			break
		}
	}
	level = orStr(level, "Administrator")
	_, err := rpc(ctx, d, devSvc(sv), `<SetUser xmlns="`+nsDev+`" xmlns:tt="`+nsTT+`"><User><tt:Username>`+Esc(store.Str(d, "user"))+`</tt:Username>`+
		`<tt:Password>`+Esc(pw)+`</tt:Password><tt:UserLevel>`+Esc(level)+`</tt:UserLevel></User></SetUser>`, false)
	return err
}

// CreateFirstUser tries to create the first admin of a camera with no users over ONVIF without a
// login (most brands refuse; they need their own activation tool). True when the camera accepted.
func CreateFirstUser(ctx context.Context, host, password string) bool {
	_, err := rpc(ctx, store.Obj{"host": host, "user": "", "pass": ""}, devSvcPath,
		`<CreateUsers xmlns="`+nsDev+`" xmlns:tt="`+nsTT+`"><User><tt:Username>admin</tt:Username><tt:Password>`+Esc(password)+`</tt:Password><tt:UserLevel>Administrator</tt:UserLevel></User></CreateUsers>`, false)
	return err == nil
}

// ---------------------------------------------------------------- entry points

// AllInfo is everything the camera settings page shows. A part the camera lacks or refuses is
// null (nil) plus an error text.
type AllInfo struct {
	Streams      []Stream     `json:"streams"`
	StreamsError string       `json:"streamsError"`
	Image        *ImageInfo   `json:"image"`
	ImageError   string       `json:"imageError"`
	Time         *TimeInfo    `json:"time"`
	Network      *NetworkInfo `json:"network"`
	PTZ          bool         `json:"ptz"`
	Media2       bool         `json:"media2"`
}

// GetAll reads streams, image, clock, network and PTZ availability (camctl.getAll). An error means
// the service list could not be read at all (the API layer answers 502 with its text).
func GetAll(ctx context.Context, d store.Obj) (*AllInfo, error) {
	sv, err := services(ctx, d)
	if err != nil {
		return nil, err
	}
	_, hasM2 := sv[nsM2]
	_, hasPTZ := sv[nsPTZ]
	out := &AllInfo{PTZ: hasPTZ, Media2: hasM2}
	// One login first: if the camera refuses it, stop here instead of sending a burst of wrong logins.
	list, serr := readStreams(ctx, d, sv)
	if serr == nil {
		var wg sync.WaitGroup
		for i := range list {
			wg.Add(1)
			go func(s *Stream) {
				defer wg.Done()
				opts, err := streamOptions(ctx, d, sv, s.Token)
				if err != nil || opts == nil {
					opts = []StreamOption{}
				}
				s.Options = opts
			}(&list[i])
		}
		wg.Wait()
		out.Streams = list
	} else {
		out.StreamsError = serr.Error()
		out.Streams = []Stream{}
	}
	out.Time, _ = readTime(ctx, d)
	if serr != nil && (strings.Contains(out.StreamsError, "ล็อกอิน") || strings.Contains(out.StreamsError, "รหัสผ่าน")) {
		return out, nil
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		var e error
		out.Image, e = readImage(ctx, d, sv)
		if e != nil {
			out.Image = nil
			out.ImageError = e.Error()
		}
	}()
	go func() {
		defer wg.Done()
		var e error
		out.Network, e = readNetwork(ctx, d, sv)
		if e != nil {
			out.Network = nil
		}
	}()
	wg.Wait()
	return out, nil
}

// Act runs one control action: stream | image | time | reboot | ptz | h264 | network | password.
// Only "h264" returns a value ({changed, already}). Errors are *CamError (HTTP 502 for the API layer).
func Act(ctx context.Context, d store.Obj, action string, b store.Obj) (store.Obj, error) {
	sv, err := services(ctx, d)
	if err != nil {
		return nil, err
	}
	str := func(k string) string {
		if truthy(b[k]) {
			return jsString(b[k])
		}
		return ""
	}
	switch action {
	case "stream":
		return nil, setStream(ctx, d, sv, str("token"), b)
	case "h264":
		return setH264(ctx, d, sv)
	case "image":
		return nil, setImage(ctx, d, sv, b)
	case "time":
		return nil, setTime(ctx, d)
	case "reboot":
		return nil, reboot(ctx, d)
	case "ptz":
		return nil, ptz(ctx, d, sv, str("dir"))
	case "network":
		return nil, setNetwork(ctx, d, sv, b)
	case "password":
		return nil, setPassword(ctx, d, sv, str("password"))
	}
	return nil, camErr("คำสั่งไม่ถูกต้อง")
}

// defaultPort is the HTTP port of the camera's ONVIF/web service: 80, except for "onvif" devices
// whose saved port is the ONVIF/HTTP port (the Node code always used 80 here; deliberate fix).
func defaultPort(d store.Obj) int {
	if store.Str(d, "brand") == "onvif" {
		if p := store.Num(d, "port"); p >= 1 && p <= 65535 && p == float64(int(p)) {
			return int(p)
		}
	}
	return 80
}
