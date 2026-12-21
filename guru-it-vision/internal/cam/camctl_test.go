package cam

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"giv/internal/store"
)

func TestXMLHelpers(t *testing.T) {
	x := `<a:Configurations token="v0" Profile="Main"><b:W>1</b:W></a:Configurations><a:Configurations token="v1"/>` +
		`<Configuration token="no"/>`
	b := blocks(x, "Configurations")
	if len(b) != 2 || attr(b[0].attrs, "token") != "v0" || attr(b[0].attrs, "Profile") != "Main" || attr(b[1].attrs, "token") != "v1" || b[1].inner != "" {
		t.Errorf("%+v", b)
	}
	if attr(`xtoken="a" token="b"`, "token") != "b" {
		t.Error("attr needs a word boundary")
	}
	if got := rangeOf("<R><Min>1</Min><Max>9</Max></R>", "R"); !reflect.DeepEqual(got, []float64{1, 9}) || rangeOf("", "R") != nil {
		t.Error(got)
	}
	for in, want := range map[string]string{"h.264": "H264", "HEVC": "H265", "mjpeg": "JPEG", "H265": "H265", "jpeg": "JPEG"} {
		if normEnc(in) != want {
			t.Errorf("%s", in)
		}
	}
	if !ipOk("192.168.1.1") || ipOk("1.2.3") || ipOk("1.2.3.256") || ipOk("a.b.c.d") {
		t.Error("ipOk")
	}
	if faultText(`<s:Text xml:lang="en">Bad thing</s:Text>`) != "Bad thing" ||
		faultText(`<s:Subcode> <s:Value>ter:Oops</s:Value></s:Subcode>`) != "ter:Oops" {
		t.Error("faultText")
	}
}

type onvifCam struct {
	srv       *httptest.Server
	mu        sync.Mutex
	bodies    map[string]string // op -> last request body
	wsse      atomic.Int32      // requests carrying a UsernameToken
	user      string
	media2    bool
	ptz       bool
	imaging   bool
	rejectAll bool
}

func newOnvifCam(t *testing.T) *onvifCam {
	c := &onvifCam{bodies: map[string]string{}, user: "admin", imaging: true, ptz: true}
	c.srv = httptest.NewServer(http.HandlerFunc(c.handle))
	t.Cleanup(c.srv.Close)
	return c
}

func (c *onvifCam) device(pw string) store.Obj {
	_, p := srvPort2(c.srv)
	return store.Obj{"brand": "onvif", "host": "127.0.0.1", "port": float64(p), "user": c.user, "pass": pw}
}

func srvPort2(s *httptest.Server) (string, int) {
	var p int
	fmt.Sscanf(s.Listener.Addr().String()[strings.LastIndex(s.Listener.Addr().String(), ":")+1:], "%d", &p)
	return "127.0.0.1", p
}

func op(body string) string {
	i := strings.Index(body, "<s:Body><")
	if i < 0 {
		return ""
	}
	rest := body[i+9:]
	j := strings.IndexAny(rest, " />")
	return rest[:j]
}

func (c *onvifCam) handle(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	body := string(b)
	name := op(body)
	c.mu.Lock()
	c.bodies[name] = body
	c.mu.Unlock()
	hasTok := strings.Contains(body, "UsernameToken")
	if hasTok {
		c.wsse.Add(1)
	}
	fault := func(code int, sub, text string) {
		w.WriteHeader(code)
		fmt.Fprintf(w, `<s:Envelope><s:Body><s:Fault><s:Code><s:Subcode><s:Value>ter:%s</s:Value></s:Subcode></s:Code><s:Reason><s:Text>%s</s:Text></s:Reason></s:Fault></s:Body></s:Envelope>`, sub, text)
	}
	public := name == "GetServices" || (name == "GetSystemDateAndTime" && !hasTok)
	if !public && (c.rejectAll || !strings.Contains(body, "<Username>"+c.user+"</Username>")) {
		fault(400, "NotAuthorized", "Sender not Authorized")
		return
	}
	_, port := srvPort2(c.srv)
	wrap := func(inner string) { fmt.Fprintf(w, `<s:Envelope><s:Body>%s</s:Body></s:Envelope>`, inner) }
	switch name {
	case "GetServices":
		svc := func(ns, path string) string {
			return fmt.Sprintf(`<tds:Service><tds:Namespace>%s</tds:Namespace><tds:XAddr>http://127.0.0.1:%d%s</tds:XAddr></tds:Service>`, ns, port, path)
		}
		s := svc(nsDev, "/onvif/device_service")
		if c.media2 {
			s += svc(nsM2, "/onvif/media2")
		} else {
			s += svc(nsM1, "/onvif/media")
		}
		if c.imaging {
			s += svc(nsImg, "/onvif/imaging")
		}
		if c.ptz {
			s += svc(nsPTZ, "/onvif/ptz")
		}
		wrap("<tds:GetServicesResponse>" + s + "</tds:GetServicesResponse>")
	case "GetSystemDateAndTime":
		wrap(`<tds:GetSystemDateAndTimeResponse><tds:SystemDateAndTime><tt:UTCDateTime><tt:Time><tt:Hour>1</tt:Hour><tt:Minute>2</tt:Minute><tt:Second>3</tt:Second></tt:Time>` +
			`<tt:Date><tt:Year>2020</tt:Year><tt:Month>1</tt:Month><tt:Day>2</tt:Day></tt:Date></tt:UTCDateTime></tds:SystemDateAndTime></tds:GetSystemDateAndTimeResponse>`)
	case "GetVideoEncoderConfigurations":
		if c.media2 {
			wrap(`<tr2:GetVideoEncoderConfigurationsResponse><tr2:Configurations token="vec0" Profile="Main" GovLength="40"><tt:Name>main</tt:Name><tt:UseCount>1</tt:UseCount><tt:Encoding>H265</tt:Encoding>` +
				`<tt:Resolution><tt:Width>2560</tt:Width><tt:Height>1440</tt:Height></tt:Resolution><tt:RateControl><tt:FrameRateLimit>20</tt:FrameRateLimit><tt:BitrateLimit>6000</tt:BitrateLimit></tt:RateControl><tt:Quality>4</tt:Quality></tr2:Configurations></tr2:GetVideoEncoderConfigurationsResponse>`)
			return
		}
		wrap(`<trt:GetVideoEncoderConfigurationsResponse>` +
			`<trt:Configurations token="vec0"><tt:Name>main</tt:Name><tt:UseCount>1</tt:UseCount><tt:Encoding>H264</tt:Encoding><tt:Resolution><tt:Width>1920</tt:Width><tt:Height>1080</tt:Height></tt:Resolution>` +
			`<tt:Quality>5</tt:Quality><tt:RateControl><tt:FrameRateLimit>25</tt:FrameRateLimit><tt:EncodingInterval>1</tt:EncodingInterval><tt:BitrateLimit>4096</tt:BitrateLimit></tt:RateControl>` +
			`<tt:H264><tt:GovLength>50</tt:GovLength><tt:H264Profile>High</tt:H264Profile></tt:H264></trt:Configurations>` +
			`<trt:Configurations token="vec1"><tt:Name>sub</tt:Name><tt:UseCount>1</tt:UseCount><tt:Encoding>H264</tt:Encoding><tt:Resolution><tt:Width>640</tt:Width><tt:Height>360</tt:Height></tt:Resolution>` +
			`<tt:RateControl><tt:FrameRateLimit>10</tt:FrameRateLimit><tt:BitrateLimit>512</tt:BitrateLimit></tt:RateControl><tt:H264><tt:GovLength>20</tt:GovLength><tt:H264Profile>Main</tt:H264Profile></tt:H264></trt:Configurations>` +
			`</trt:GetVideoEncoderConfigurationsResponse>`)
	case "GetVideoEncoderConfigurationOptions":
		if c.media2 {
			wrap(`<tr2:GetVideoEncoderConfigurationOptionsResponse><tr2:Options Encoding="H265" GovLengthRange="1 100" FrameRatesSupported="30 15 5">` +
				`<tt:ResolutionsAvailable><tt:Width>2560</tt:Width><tt:Height>1440</tt:Height></tt:ResolutionsAvailable><tt:BitrateRange><tt:Min>32</tt:Min><tt:Max>16384</tt:Max></tt:BitrateRange></tr2:Options>` +
				`<tr2:Options Encoding="H264" GovLengthRange="1 50"><tt:ResolutionsAvailable><tt:Width>1920</tt:Width><tt:Height>1080</tt:Height></tt:ResolutionsAvailable></tr2:Options></tr2:GetVideoEncoderConfigurationOptionsResponse>`)
			return
		}
		wrap(`<trt:GetVideoEncoderConfigurationOptionsResponse><trt:Options><tt:H264><tt:ResolutionsAvailable><tt:Width>1920</tt:Width><tt:Height>1080</tt:Height></tt:ResolutionsAvailable>` +
			`<tt:ResolutionsAvailable><tt:Width>1280</tt:Width><tt:Height>720</tt:Height></tt:ResolutionsAvailable><tt:GovLengthRange><tt:Min>1</tt:Min><tt:Max>100</tt:Max></tt:GovLengthRange>` +
			`<tt:FrameRateRange><tt:Min>1</tt:Min><tt:Max>30</tt:Max></tt:FrameRateRange></tt:H264></trt:Options></trt:GetVideoEncoderConfigurationOptionsResponse>`)
	case "GetVideoSources":
		wrap(`<trt:GetVideoSourcesResponse><trt:VideoSources token="src0"><tt:Framerate>25</tt:Framerate></trt:VideoSources></trt:GetVideoSourcesResponse>`)
	case "GetImagingSettings":
		wrap(`<timg:GetImagingSettingsResponse><timg:ImagingSettings><tt:Brightness>50</tt:Brightness><tt:ColorSaturation>40</tt:ColorSaturation><tt:Contrast>60</tt:Contrast>` +
			`<tt:IrCutFilter>AUTO</tt:IrCutFilter><tt:Sharpness>30</tt:Sharpness></timg:ImagingSettings></timg:GetImagingSettingsResponse>`)
	case "GetOptions":
		wrap(`<timg:GetOptionsResponse><timg:ImagingOptions><tt:Brightness><tt:Min>0</tt:Min><tt:Max>100</tt:Max></tt:Brightness><tt:IrCutFilterModes>ON</tt:IrCutFilterModes><tt:IrCutFilterModes>AUTO</tt:IrCutFilterModes></timg:ImagingOptions></timg:GetOptionsResponse>`)
	case "GetNetworkInterfaces":
		wrap(`<tds:GetNetworkInterfacesResponse><tds:NetworkInterfaces token="eth0"><tt:IPv4><tt:Enabled>true</tt:Enabled><tt:Config><tt:Manual><tt:Address>192.168.1.50</tt:Address><tt:PrefixLength>24</tt:PrefixLength></tt:Manual><tt:DHCP>false</tt:DHCP></tt:Config></tt:IPv4></tds:NetworkInterfaces></tds:GetNetworkInterfacesResponse>`)
	case "GetNetworkDefaultGateway":
		wrap(`<tds:GetNetworkDefaultGatewayResponse><tds:NetworkGateway><tt:IPv4Address>192.168.1.1</tt:IPv4Address></tds:NetworkGateway></tds:GetNetworkDefaultGatewayResponse>`)
	case "GetProfiles":
		wrap(`<trt:GetProfilesResponse><trt:Profiles token="prof0" fixed="true"><tt:Name>p</tt:Name></trt:Profiles></trt:GetProfilesResponse>`)
	case "GetUsers":
		wrap(`<tds:GetUsersResponse><tds:User><tt:Username>other</tt:Username><tt:UserLevel>User</tt:UserLevel></tds:User><tds:User><tt:Username>admin</tt:Username><tt:UserLevel>Operator</tt:UserLevel></tds:User></tds:GetUsersResponse>`)
	case "SetVideoEncoderConfiguration", "SetImagingSettings", "SetUser", "ContinuousMove", "Stop", "SystemReboot", "SetSystemDateAndTime", "CreateUsers":
		wrap("<ok/>")
	case "SetNetworkDefaultGateway":
		wrap("<ok/>")
	case "SetNetworkInterfaces":
		wrap(`<tds:SetNetworkInterfacesResponse><tds:RebootNeeded>true</tds:RebootNeeded></tds:SetNetworkInterfacesResponse>`)
	default:
		fault(500, "ActionNotSupported", "unknown op "+name)
	}
}

func (c *onvifCam) body(op string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bodies[op]
}

func TestGetAllMedia1(t *testing.T) {
	c := newOnvifCam(t)
	d := c.device("getall-pw-1")
	all, err := GetAll(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if all.StreamsError != "" || len(all.Streams) != 2 || all.Media2 || !all.PTZ {
		t.Fatalf("%+v", all)
	}
	s := all.Streams[0]
	if s.Token != "vec0" || s.Encoding != "H264" || s.Width != 1920 || s.Height != 1080 || s.FPS != 25 || s.Bitrate != 4096 || s.GOP != 50 || s.Profile != "High" || s.Quality != "5" || s.UseCount != 1 {
		t.Errorf("%+v", s)
	}
	if len(s.Options) != 1 || s.Options[0].Encoding != "H264" || !reflect.DeepEqual(s.Options[0].Resolutions, [][2]float64{{1920, 1080}, {1280, 720}}) ||
		!reflect.DeepEqual(s.Options[0].FPS, []float64{1, 30}) || !reflect.DeepEqual(s.Options[0].GOP, []float64{1, 100}) || s.Options[0].Bitrate != nil {
		t.Errorf("%+v", s.Options)
	}
	if all.Image == nil || all.Image.Values["Brightness"] != 50.0 || all.Image.IrCut != "AUTO" || !reflect.DeepEqual(all.Image.IrCutModes, []string{"ON", "AUTO"}) ||
		!reflect.DeepEqual(all.Image.Ranges["Brightness"], []float64{0, 100}) {
		t.Errorf("%+v", all.Image)
	}
	if all.Time == nil || all.Time.CameraUTC != "2020-01-02T01:02:03.000Z" {
		t.Errorf("%+v", all.Time)
	}
	if all.Network == nil || *all.Network != (NetworkInfo{Token: "eth0", DHCP: false, IP: "192.168.1.50", Prefix: 24, Gateway: "192.168.1.1"}) {
		t.Errorf("%+v", all.Network)
	}
	// JSON field names the web UI reads
	b, _ := json.Marshal(all)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"streams", "streamsError", "image", "imageError", "time", "network", "ptz", "media2"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing json key %s", k)
		}
	}
	st := m["streams"].([]any)[0].(map[string]any)
	for _, k := range []string{"token", "name", "useCount", "encoding", "width", "height", "fps", "bitrate", "gop", "profile", "quality", "options"} {
		if _, ok := st[k]; !ok {
			t.Errorf("missing stream key %s", k)
		}
	}
}

func TestGetAllMedia2(t *testing.T) {
	c := newOnvifCam(t)
	c.media2 = true
	all, err := GetAll(context.Background(), c.device("getall-pw-2"))
	if err != nil {
		t.Fatal(err)
	}
	if !all.Media2 || len(all.Streams) != 1 {
		t.Fatalf("%+v", all)
	}
	s := all.Streams[0]
	if s.Encoding != "H265" || s.GOP != 40 || s.Profile != "Main" || s.FPS != 20 || s.Bitrate != 6000 {
		t.Errorf("%+v", s)
	}
	if len(s.Options) != 2 || !reflect.DeepEqual(s.Options[0].FPS, []float64{5, 30}) || !reflect.DeepEqual(s.Options[0].GOP, []float64{1, 100}) || !reflect.DeepEqual(s.Options[0].Bitrate, []float64{32, 16384}) || s.Options[1].FPS != nil {
		t.Errorf("%+v", s.Options)
	}
}

func TestGetAllStopsAfterRefusedLogin(t *testing.T) {
	c := newOnvifCam(t)
	c.rejectAll = true
	all, err := GetAll(context.Background(), c.device("refused-pw-3"))
	if err != nil {
		t.Fatal(err)
	}
	if all.StreamsError != "กล้องไม่ยอมรับชื่อผู้ใช้/รหัสผ่านทาง ONVIF — เช็กว่าเปิด ONVIF ในกล้อง และรหัสผ่านถูกต้อง" || len(all.Streams) != 0 || all.Image != nil || all.Network != nil {
		t.Fatalf("%+v", all)
	}
	// one WS-Security attempt; the anonymous digest fallback carries no token; nothing else is sent
	if n := c.wsse.Load(); n != 1 {
		t.Errorf("wrong password sent %d times", n)
	}
	// a second call is paused: no login reaches the camera at all
	_, err = Act(context.Background(), c.device("refused-pw-3"), "reboot", nil)
	if err == nil || !strings.HasPrefix(err.Error(), "หยุดลองล็อกอินกล้องนี้ชั่วคราว 5 นาที") {
		t.Fatalf("%v", err)
	}
	if n := c.wsse.Load(); n != 1 {
		t.Errorf("paused call reached the camera: %d", n)
	}
}

func TestActStream(t *testing.T) {
	c := newOnvifCam(t)
	d := c.device("act-pw-1")
	_, err := Act(context.Background(), d, "stream", store.Obj{"token": "vec0", "width": 1280.0, "height": "720", "fps": 15.4, "bitrate": 2048.0})
	if err != nil {
		t.Fatal(err)
	}
	x := c.body("SetVideoEncoderConfiguration")
	for _, want := range []string{`<Configuration token="vec0">`, `<tt:Encoding>H264</tt:Encoding>`, `<tt:Width>1280</tt:Width><tt:Height>720</tt:Height>`,
		`<tt:FrameRateLimit>15</tt:FrameRateLimit>`, `<tt:BitrateLimit>2048</tt:BitrateLimit>`, `<tt:GovLength>50</tt:GovLength><tt:H264Profile>High</tt:H264Profile>`,
		`<tt:Quality>5</tt:Quality>`, `<ForcePersistence>true</ForcePersistence>`} {
		if !strings.Contains(x, want) {
			t.Errorf("missing %s in %s", want, x)
		}
	}
	_, err = Act(context.Background(), d, "stream", store.Obj{"token": "nope"})
	if err == nil || err.Error() != "ไม่พบสตรีมนี้ในกล้อง" {
		t.Error(err)
	}
	_, err = Act(context.Background(), d, "stream", store.Obj{"token": "vec0", "width": -5.0})
	if err == nil || err.Error() != "ค่า width ไม่ถูกต้อง" {
		t.Error(err)
	}
	_, err = Act(context.Background(), d, "stream", store.Obj{"token": "vec0", "encoding": "VP9"})
	if err == nil || err.Error() != "รูปแบบภาพไม่รองรับ" {
		t.Error(err)
	}
	_, err = Act(context.Background(), d, "stream", store.Obj{"token": "vec0", "encoding": "h.265"})
	if err == nil || err.Error() != "กล้องรุ่นนี้ตั้งเป็น H.265 ผ่าน ONVIF ไม่ได้" {
		t.Error(err)
	}
}

func TestActH264Media2(t *testing.T) {
	c := newOnvifCam(t)
	c.media2 = true
	res, err := Act(context.Background(), c.device("act-pw-2"), "h264", nil)
	if err != nil || res["changed"] != 1.0 || res["already"] != 0.0 {
		t.Fatalf("%v %v", res, err)
	}
	x := c.body("SetVideoEncoderConfiguration")
	if !strings.Contains(x, `<tt:Encoding>H264</tt:Encoding>`) || !strings.Contains(x, `GovLength="40" Profile="Main"`) || !strings.Contains(x, `<tt:Quality>4</tt:Quality>`) {
		t.Error(x)
	}
}

func TestActImagePTZTimeNetworkPassword(t *testing.T) {
	c := newOnvifCam(t)
	d := c.device("act-pw-3")
	ctx := context.Background()
	if _, err := Act(ctx, d, "image", store.Obj{"Sharpness": 10.0, "Brightness": "70", "IrCutFilter": "ON"}); err != nil {
		t.Fatal(err)
	}
	x := c.body("SetImagingSettings")
	if !strings.Contains(x, `<VideoSourceToken>src0</VideoSourceToken><ImagingSettings><tt:Brightness>70</tt:Brightness><tt:IrCutFilter>ON</tt:IrCutFilter><tt:Sharpness>10</tt:Sharpness></ImagingSettings>`) {
		t.Error(x)
	}
	if _, err := Act(ctx, d, "image", store.Obj{"IrCutFilter": "MAYBE"}); err == nil || err.Error() != "ค่า IrCutFilter ไม่ถูกต้อง" {
		t.Error(err)
	}
	if _, err := Act(ctx, d, "ptz", store.Obj{"dir": "left"}); err != nil {
		t.Fatal(err)
	}
	if x := c.body("ContinuousMove"); !strings.Contains(x, `<tt:PanTilt x="-0.5" y="0"/><tt:Zoom x="0"/>`) || !strings.Contains(x, "<ProfileToken>prof0</ProfileToken>") {
		t.Error(x)
	}
	if _, err := Act(ctx, d, "ptz", store.Obj{"dir": "stop"}); err != nil || c.body("Stop") == "" {
		t.Error(err)
	}
	if _, err := Act(ctx, d, "ptz", store.Obj{"dir": "spin"}); err == nil || err.Error() != "คำสั่ง PTZ ไม่ถูกต้อง" {
		t.Error(err)
	}
	if _, err := Act(ctx, d, "time", nil); err != nil || !strings.Contains(c.body("SetSystemDateAndTime"), "<tt:TZ>ICT-7</tt:TZ>") {
		t.Error(err)
	}
	if _, err := Act(ctx, d, "reboot", nil); err != nil || c.body("SystemReboot") == "" {
		t.Error(err)
	}
	// network
	for _, bad := range []store.Obj{{"ip": "1.2.3", "gateway": "1.2.3.1", "prefix": 24.0}, {"ip": "1.2.3.4", "gateway": "x", "prefix": 24.0}} {
		if _, err := Act(ctx, d, "network", bad); err == nil || err.Error() != "IP หรือ Gateway ไม่ถูกต้อง" {
			t.Error(err)
		}
	}
	if _, err := Act(ctx, d, "network", store.Obj{"ip": "10.0.0.9", "gateway": "10.0.0.1", "prefix": 31.0}); err == nil || err.Error() != "ขนาดวง (prefix) ไม่ถูกต้อง" {
		t.Error(err)
	}
	if _, err := Act(ctx, d, "network", store.Obj{"ip": " 10.0.0.9 ", "gateway": "10.0.0.1", "prefix": "24"}); err != nil {
		t.Fatal(err)
	}
	if x := c.body("SetNetworkInterfaces"); !strings.Contains(x, "<InterfaceToken>eth0</InterfaceToken>") || !strings.Contains(x, "<tt:Address>10.0.0.9</tt:Address><tt:PrefixLength>24</tt:PrefixLength>") {
		t.Error(x)
	}
	if c.body("SystemReboot") == "" {
		t.Error("RebootNeeded must trigger a reboot")
	}
	// password
	if _, err := Act(ctx, d, "password", store.Obj{"password": "short"}); err == nil || err.Error() != "รหัสผ่านต้องยาว 8–16 ตัว มีตัวอักษรและตัวเลข (ห้ามเว้นวรรค)" {
		t.Error(err)
	}
	if _, err := Act(ctx, d, "password", store.Obj{"password": "New<Pass>12"}); err != nil {
		t.Fatal(err)
	}
	if x := c.body("SetUser"); !strings.Contains(x, "<tt:Username>admin</tt:Username><tt:Password>New&#60;Pass&#62;12</tt:Password><tt:UserLevel>Operator</tt:UserLevel>") {
		t.Error(x)
	}
	if _, err := Act(ctx, d, "bogus", nil); err == nil || err.Error() != "คำสั่งไม่ถูกต้อง" {
		t.Error(err)
	}
}

func TestActNoPTZNoImaging(t *testing.T) {
	c := newOnvifCam(t)
	c.ptz, c.imaging = false, false
	d := c.device("act-pw-4")
	if _, err := Act(context.Background(), d, "ptz", store.Obj{"dir": "up"}); err == nil || err.Error() != "กล้องรุ่นนี้ไม่มี PTZ (หมุน/ซูม)" {
		t.Error(err)
	}
	if _, err := Act(context.Background(), d, "image", store.Obj{"Brightness": 1.0}); err == nil || err.Error() != "กล้องไม่มีบริการปรับภาพผ่าน ONVIF" {
		t.Error(err)
	}
	all, _ := GetAll(context.Background(), d)
	if all.Image != nil || all.ImageError != "" || all.PTZ {
		t.Errorf("%+v", all)
	}
}

// A camera with ONVIF switched off answers 404: the error must say how to turn it on.
func TestOnvifOffGivesHowToEnable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	_, p := srvPort2(srv)
	_, err := GetAll(context.Background(), store.Obj{"brand": "onvif", "host": "127.0.0.1", "port": float64(p), "user": "u", "pass": "p"})
	if err == nil || !strings.Contains(err.Error(), "เปิดใช้งาน ONVIF") || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
}

func TestUnreachableCamera(t *testing.T) {
	_, err := GetAll(context.Background(), store.Obj{"brand": "onvif", "host": "127.0.0.1", "port": 1.0, "user": "u", "pass": "p"})
	if err == nil || err.Error() != "ติดต่อกล้องไม่ได้" {
		t.Fatal(err)
	}
}
