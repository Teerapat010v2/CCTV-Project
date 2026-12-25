package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"giv/internal/store"
)

func TestNameInCamera(t *testing.T) {
	for _, c := range []struct {
		channel, device string
		channels        int
		want            string
	}{
		{"FRONT_DOORS", "IP CAMERA", 1, "FRONT_DOORS"},
		{"Camera 01", "Lobby", 1, "Lobby"},
		{"Camera 01", "IP CAMERA", 1, ""},
		{"CAM 1", "", 1, ""},
		{"Gate", "Office NVR", 8, "Office NVR"},
	} {
		if got := nameInCamera(store.Obj{"channelName": c.channel, "deviceName": c.device}, c.channels); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}

func TestRecordButton(t *testing.T) {
	store.DataDir = t.TempDir()
	const id = "aabbccdd"
	if err := store.UpdateDevices(func([]store.Obj) ([]store.Obj, error) {
		return []store.Obj{{"id": id, "name": "Gate", "brand": "hikvision", "host": "192.0.2.1", "pass": "secret", "enabled": true, "record": true, "recordQuality": "sub"}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	put := func(role, body string) int {
		r := httptest.NewRequest("PUT", "/api/devices/"+id+"/record", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		if _, err := s.localAPI(w, r, r.URL.Path, r.URL.Query(), &Principal{Username: "a", Role: role, Sites: []string{"*"}}, store.Obj{}); err != nil {
			handleErr(w, err, false)
		}
		return w.Code
	}
	if c := put("viewer", `{"on":false}`); c != 403 || len(s.recordWanted()) != 1 {
		t.Errorf("viewer = %d, recording %v", c, s.recordWanted())
	}
	if c := put("admin", `{}`); c != 400 || len(s.recordWanted()) != 1 {
		t.Errorf("no value = %d, recording %v", c, s.recordWanted())
	}
	if c := put("admin", `{"on":false}`); c != 200 || len(s.recordWanted()) != 0 {
		t.Errorf("off = %d, recording %v", c, s.recordWanted())
	}
	if cams := s.storageStatus()["cameras"].([]store.Obj); len(cams) != 1 || cams[0]["record"] != false || cams[0]["deviceId"] != id {
		t.Errorf("a camera that is not recorded must still be listed: %v", cams)
	}
	if c := put("admin", `{"on":true}`); c != 200 || len(s.recordWanted()) != 1 {
		t.Errorf("on = %d, recording %v", c, s.recordWanted())
	}
	if d := findDevice(id); store.Str(d, "pass") != "secret" || store.Str(d, "recordQuality") != "sub" {
		t.Errorf("the button changed something else: %v", d)
	}
}
