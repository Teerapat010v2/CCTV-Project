package cam

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"giv/internal/httpx"
	"giv/internal/store"
)

func mkdev(kv ...any) store.Obj {
	o := store.Obj{}
	for i := 0; i < len(kv); i += 2 {
		o[kv[i].(string)] = kv[i+1]
	}
	return o
}

func TestEnc(t *testing.T) {
	if got := enc("a b/ü!~*'()@:"); got != "a%20b%2F%C3%BC!~*'()%40%3A" {
		t.Fatal(got)
	}
}

func TestBrandURLs(t *testing.T) {
	d := mkdev("brand", "hikvision", "host", "10.0.0.5", "port", 554.0, "user", "adm in", "pass", "p@ss:w", "channels", 4.0)
	cases := []struct {
		brand, ch, kind, want string
		c                     int
	}{
		{"hikvision", "", "main", "rtsp://adm%20in:p%40ss%3Aw@10.0.0.5:554/Streaming/Channels/301", 3},
		{"hikvision", "", "sub", "rtsp://adm%20in:p%40ss%3Aw@10.0.0.5:554/Streaming/Channels/302", 3},
		{"dahua", "", "main", "rtsp://adm%20in:p%40ss%3Aw@10.0.0.5:554/cam/realmonitor?channel=2&subtype=0", 2},
		{"dahua", "", "sub", "rtsp://adm%20in:p%40ss%3Aw@10.0.0.5:554/cam/realmonitor?channel=2&subtype=1", 2},
		{"uniview", "", "sub", "rtsp://adm%20in:p%40ss%3Aw@10.0.0.5:554/unicast/c1/s1/live", 1},
		{"reolink", "", "main", "rtsp://adm%20in:p%40ss%3Aw@10.0.0.5:554/h264Preview_07_main", 7},
		{"tplink", "", "sub", "rtsp://adm%20in:p%40ss%3Aw@10.0.0.5:554/stream2", 1},
		{"axis", "", "sub", "rtsp://adm%20in:p%40ss%3Aw@10.0.0.5:554/axis-media/media.amp?resolution=640x360", 1},
		{"onvif", "", "main", "onvif://adm%20in:p%40ss%3Aw@10.0.0.5:554", 1},
	}
	for _, c := range cases {
		d["brand"] = c.brand
		got, err := URL(d, c.c, c.kind)
		if err != nil || got != c.want {
			t.Errorf("%s %s: %q %v", c.brand, c.kind, got, err)
		}
	}
	if _, err := URL(mkdev("brand", "nope"), 1, "main"); err == nil {
		t.Error("unknown brand must fail")
	}
	// auto: main path or "/", sub falls back to main path
	a := mkdev("brand", "auto", "host", "h", "port", 554.0)
	if u, _ := URL(a, 1, "main"); u != "rtsp://h:554/" {
		t.Error(u)
	}
	a["pathMain"] = "/x"
	if u, _ := URL(a, 1, "sub"); u != "rtsp://h:554/x" {
		t.Error(u)
	}
	// custom: {user}/{pass} filled, sub falls back to main
	c := mkdev("brand", "custom", "user", "u s", "pass", "p/w", "urlMain", "rtsp://{user}:{pass}@h/x")
	if u, _ := URL(c, 1, "sub"); u != "rtsp://u%20s:p%2Fw@h/x" {
		t.Error(u)
	}
}

func TestChannelCountAndParts(t *testing.T) {
	if ChannelCount(mkdev("brand", "hikvision", "channels", 8.0)) != 8 ||
		ChannelCount(mkdev("brand", "hikvision", "channels", 0.0)) != 1 ||
		ChannelCount(mkdev("brand", "tplink", "channels", 8.0)) != 1 ||
		ChannelCount(mkdev("brand", "hikvision", "channels", "x")) != 1 {
		t.Error("channel count")
	}
	d := mkdev("brand", "hikvision", "host", "h", "port", 554.0, "user", "u", "pass", "p")
	p := RTSPParts(d)
	if p == nil || p.Base != "rtsp://u:p@h:554" || p.Main != "/Streaming/Channels/101" || p.Sub != "/Streaming/Channels/102" {
		t.Errorf("%+v", p)
	}
	d["brand"] = "auto"
	if p := RTSPParts(d); p.Main != "" || p.Sub != "" {
		t.Errorf("%+v", p)
	}
	for _, b := range []string{"custom", "onvif", "zzz"} {
		d["brand"] = b
		if RTSPParts(d) != nil {
			t.Error(b)
		}
	}
}

func TestViewAndTalk(t *testing.T) {
	if ViewSource("rtsp://x/y") != "rtsp://x/y#backchannel=0" || ViewSource("rtsp://x/y#a") != "rtsp://x/y#a" || ViewSource("http://x") != "http://x" {
		t.Error("viewSource")
	}
	hik := mkdev("brand", "hikvision", "host", "h", "port", 554.0, "user", "u", "pass", "p", "channels", 1.0)
	got, _ := TalkSources(hik, 1)
	want := []string{"rtsp://u:p@h:554/Streaming/Channels/102#backchannel=0", "isapi://u:p@h:80/"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
	hik["channels"] = 4.0
	got, _ = TalkSources(hik, 1)
	if len(got) != 1 || got[0] != "rtsp://u:p@h:554/Streaming/Channels/101" {
		t.Errorf("%v", got)
	}
	dh := mkdev("brand", "dahua", "host", "h", "port", 554.0, "channels", 1.0)
	got, _ = TalkSources(dh, 1)
	if got[0] != "rtsp://h:554/cam/realmonitor?channel=1&subtype=0&unicast=true&proto=Onvif" {
		t.Errorf("%v", got)
	}
}

func TestTarget(t *testing.T) {
	if tg := Target(mkdev("brand", "hikvision", "host", "h", "port", 8554.0)); tg == nil || tg.Host != "h" || tg.Port != 8554 {
		t.Errorf("%+v", tg)
	}
	c := mkdev("brand", "custom", "urlMain", "rtsp://{user}:{pass}@cam.local/s")
	if tg := Target(c); tg == nil || tg.Host != "cam.local" || tg.Port != 554 {
		t.Errorf("%+v", tg)
	}
	c["urlMain"] = "rtsps://h/s"
	if tg := Target(c); tg.Port != 322 {
		t.Errorf("%+v", tg)
	}
	c["urlMain"] = "http://h:8080/s"
	if tg := Target(c); tg.Port != 8080 {
		t.Errorf("%+v", tg)
	}
	c["urlMain"] = "::bad"
	if Target(c) != nil {
		t.Error("bad url")
	}
}

func TestList(t *testing.T) {
	l := List()
	if len(l) != 9 || l[0].ID != "auto" || l[len(l)-1].ID != "custom" {
		t.Fatalf("%+v", l)
	}
	b, _ := json.Marshal(l[len(l)-1])
	if string(b) != `{"id":"custom","label":"กำหนด URL เอง (RTSP)","port":null,"multi":false,"custom":true,"auto":false,"portLabel":"พอร์ต RTSP"}` {
		t.Error(string(b))
	}
	if l[7].PortLabel != "พอร์ต ONVIF / HTTP" || *l[7].Port != 80 {
		t.Errorf("%+v", l[7])
	}
}

func wantFail(t *testing.T, err error, msg string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error %q, got nil", msg)
	}
	if httpx.StatusOf(err) != 400 || err.Error() != msg {
		t.Fatalf("got %d %q, want 400 %q", httpx.StatusOf(err), err.Error(), msg)
	}
}

func TestNormalize(t *testing.T) {
	_, err := Normalize(mkdev("name", "x"), nil)
	wantFail(t, err, "กรุณาเลือกยี่ห้อ")
	_, err = Normalize(mkdev("brand", "nope", "name", "x"), nil)
	wantFail(t, err, "กรุณาเลือกยี่ห้อ")
	_, err = Normalize(mkdev("brand", "dahua", "name", " \x01 "), nil)
	wantFail(t, err, "กรุณาใส่ชื่ออุปกรณ์")
	_, err = Normalize(mkdev("brand", "dahua", "name", "n", "host", "bad host!"), nil)
	wantFail(t, err, "IP หรือชื่อโฮสต์ไม่ถูกต้อง")
	_, err = Normalize(mkdev("brand", "dahua", "name", "n", "host", "-a.com"), nil)
	wantFail(t, err, "IP หรือชื่อโฮสต์ไม่ถูกต้อง")
	_, err = Normalize(mkdev("brand", "dahua", "name", "n", "host", "h", "port", 70000.0), nil)
	wantFail(t, err, "พอร์ตต้องเป็นตัวเลข 1–65535")
	_, err = Normalize(mkdev("brand", "dahua", "name", "n", "host", "h", "port", 1.5), nil)
	wantFail(t, err, "พอร์ตต้องเป็นตัวเลข 1–65535")
	_, err = Normalize(mkdev("brand", "dahua", "name", "n", "host", "h", "channels", 65.0), nil)
	wantFail(t, err, "จำนวนช่องต้องเป็น 1–64")
	_, err = Normalize(mkdev("brand", "custom", "name", "n", "urlMain", "ftp://x"), nil)
	wantFail(t, err, "URL หลักต้องขึ้นต้นด้วย rtsp:// (หรือ rtsps://, http://, onvif://)")
	_, err = Normalize(mkdev("brand", "custom", "name", "n", "urlMain", "rtsp://x", "urlSub", "x y"), nil)
	wantFail(t, err, "URL ย่อยไม่ถูกต้อง")
	_, err = Normalize(mkdev("brand", "auto", "name", "n", "host", "h", "pathMain", "nopath"), nil)
	wantFail(t, err, "รูปแบบ path ของสตรีมไม่ถูกต้อง")

	// happy path, defaults
	d, err := Normalize(mkdev("brand", "hikvision", "name", " Cam 1 ", "host", "192.168.1.9", "user", "admin", "pass", "secret", "channels", "8"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if d["name"] != "Cam 1" || d["site"] != "ทั่วไป" || d["port"] != 554.0 || d["channels"] != 8.0 || d["enabled"] != true ||
		d["record"] != true || d["detect"] != true || d["recordQuality"] != "main" || d["pass"] != "secret" || len(store.Str(d, "id")) != 8 {
		t.Errorf("%v", d)
	}
	// non-multi brand forces one channel; flags honoured
	d, _ = Normalize(mkdev("brand", "tplink", "name", "n", "host", "h", "channels", 9.0, "enabled", false, "record", false, "detect", false, "recordQuality", "sub"), nil)
	if d["channels"] != 1.0 || d["enabled"] != false || d["record"] != false || d["detect"] != false || d["recordQuality"] != "sub" {
		t.Errorf("%v", d)
	}
	// edit: id and password kept
	prev := mkdev("id", "deadbeef", "pass", "old", "brand", "auto", "host", "h", "port", 554.0, "pathMain", "/a", "pathSub", "/b")
	d, _ = Normalize(mkdev("brand", "auto", "name", "n", "host", "h", "pass", ""), prev)
	if d["id"] != "deadbeef" || d["pass"] != "old" || d["pathMain"] != "/a" || d["pathSub"] != "/b" {
		t.Errorf("%v", d)
	}
	// host changed: found path is dropped
	d, _ = Normalize(mkdev("brand", "auto", "name", "n", "host", "h2", "pass", "new"), prev)
	if d["pathMain"] != "" || d["pass"] != "new" {
		t.Errorf("%v", d)
	}
	// custom
	d, _ = Normalize(mkdev("brand", "custom", "name", "n", "urlMain", "rtsp://{user}@h/x"), nil)
	if d["urlMain"] != "rtsp://{user}@h/x" || d["urlSub"] != "" || d["channels"] != 1.0 || d["host"] != nil {
		t.Errorf("%v", d)
	}
	// long fields cut
	d, _ = Normalize(mkdev("brand", "tplink", "name", strings.Repeat("ก", 100), "host", "h", "pass", strings.Repeat("x", 200)), nil)
	if len([]rune(store.Str(d, "name"))) != 60 || len(store.Str(d, "pass")) != 128 {
		t.Error("length caps")
	}
}

func TestPasswordOK(t *testing.T) {
	for pw, want := range map[string]bool{"abcd1234": true, "abcdefgh": false, "12345678": false, "abc 1234": false, "abcdefg1": true,
		"abcdefghijklmno1": true, "abcdefghijklmnop1": false, "abc123": false, "pässword1": false} {
		if PasswordOK(pw) != want {
			t.Errorf("%q", pw)
		}
	}
}
