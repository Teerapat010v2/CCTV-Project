package cam

import (
	"context"
	"math"
	"regexp"
	"strings"
	"sync"

	"giv/internal/store"
)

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
