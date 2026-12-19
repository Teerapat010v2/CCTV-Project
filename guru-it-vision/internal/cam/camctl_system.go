package cam

import (
	"context"
	"strconv"
	"time"

	"giv/internal/store"
)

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
