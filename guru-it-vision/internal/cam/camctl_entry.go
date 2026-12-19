package cam

import (
	"context"
	"strings"
	"sync"

	"giv/internal/store"
)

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
