package cam

import (
	"context"
	"math"
	"strings"

	"giv/internal/store"
)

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
