package media

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
)

// ---------------------------------------------------------------- zones

var (
	zmu   sync.RWMutex
	zones = map[string][][2]float64{}
)

// ParseZone converts a decoded-JSON polygon (any shape of nested numbers) to points.
func ParseZone(z any) ([][2]float64, bool) {
	if z == nil {
		return nil, false
	}
	b, err := json.Marshal(z)
	if err != nil {
		return nil, false
	}
	var raw [][]*float64
	if json.Unmarshal(b, &raw) != nil || len(raw) < 3 || len(raw) > 24 {
		return nil, false
	}
	out := make([][2]float64, 0, len(raw))
	for _, p := range raw {
		if len(p) != 2 || p[0] == nil || p[1] == nil {
			return nil, false
		}
		for _, v := range p {
			if math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 || *v > 1 {
				return nil, false
			}
		}
		out = append(out, [2]float64{*p[0], *p[1]})
	}
	return out, true
}

// ValidZone: 3..24 points, each [x, y] with 0 <= x, y <= 1.
func ValidZone(z any) bool { _, ok := ParseZone(z); return ok }

// SetZones replaces the detection zones (camera id -> polygon); invalid ones are ignored.
func SetZones(obj map[string]any) {
	nz := map[string][][2]float64{}
	for id, z := range obj {
		if p, ok := ParseZone(z); ok {
			nz[id] = p
		}
	}
	zmu.Lock()
	zones = nz
	zmu.Unlock()
	// whatever is zoomed differently now restarts its ffmpeg (which reads the zone again)
	dmu.Lock()
	defer dmu.Unlock()
	for id, cam := range cams {
		if z := zoomOf(id, cam.src); !sameRect(z, cam.zoom) {
			cam.tracks, cam.hasGrid = nil, false
			cam.run.kill()
		}
	}
	for id, s := range liveSessions {
		if !sameRect(zoomOf(id, s.src), s.zoom) {
			s.run.kill()
		}
	}
}

func sameRect(a, b *rect) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// rect is a part of the picture as fractions of the whole picture.
type rect struct{ x, y, w, h float64 }

// zoomOf: a camera with a detection zone is analysed zoomed in on that zone, taken from its main
// (full resolution) stream; small or odd-angle objects are not found in the 640 px SD picture.
// The zone's bounding box plus a margin, at least a quarter of the picture each way. nil = no zoom
// (no zone, a zone covering most of the picture, or a stream without a main/SD pair).
func zoomOf(camID, src string) *rect {
	if !strings.HasSuffix(src, "_sub") {
		return nil
	}
	zmu.RLock()
	poly := zones[camID]
	zmu.RUnlock()
	if poly == nil {
		return nil
	}
	x0, y0, x1, y1 := 1.0, 1.0, 0.0, 0.0
	for _, p := range poly {
		x0, y0, x1, y1 = math.Min(x0, p[0]), math.Min(y0, p[1]), math.Max(x1, p[0]), math.Max(y1, p[1])
	}
	grow := func(lo, hi float64) (float64, float64) { // margin, then the minimum size, kept inside 0..1
		lo, hi = lo-0.04, hi+0.04
		if hi-lo < 0.25 {
			mid := (lo + hi) / 2
			lo, hi = mid-0.125, mid+0.125
		}
		if lo < 0 {
			lo, hi = 0, math.Min(1, hi-lo)
		}
		if hi > 1 {
			lo, hi = math.Max(0, lo-(hi-1)), 1
		}
		return lo, hi
	}
	x0, x1 = grow(x0, x1)
	y0, y1 = grow(y0, y1)
	if (x1-x0)*(y1-y0) > 0.6 {
		return nil
	}
	return &rect{x0, y0, x1 - x0, y1 - y0}
}

// filter is the ffmpeg crop for this part of the picture ("" for nil).
func (r *rect) filter() string {
	if r == nil {
		return ""
	}
	return fmt.Sprintf("crop=iw*%.4f:ih*%.4f:iw*%.4f:ih*%.4f,", r.w, r.h, r.x, r.y)
}

// source is the stream to read: the main stream when zoomed in, else src.
func (r *rect) source(src string) string {
	if r == nil {
		return src
	}
	return strings.TrimSuffix(src, "_sub") + "_main"
}

// pointInPolygon is the ray-casting test.
func pointInPolygon(poly [][2]float64, x, y float64) bool {
	c := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if (yi > y) != (yj > y) && x < ((xj-xi)*(y-yi))/(yj-yi)+xi {
			c = !c
		}
	}
	return c
}

// Keep drops detections that are almost certainly wrong, and anything outside the camera's zone.
// Boxes are in pixels of a w x h picture; the point that must lie in the zone is the object's feet.
func Keep(camID string, objects []Object, w, h int) []Object {
	return keepIn(camID, objects, w, h, nil)
}

// keepIn is Keep for a picture that shows only the part zoom of the camera's full picture.
func keepIn(camID string, objects []Object, w, h int, zoom *rect) []Object {
	zmu.RLock()
	poly := zones[camID]
	zmu.RUnlock()
	out := []Object{}
	for _, o := range objects {
		x1, y1, x2, y2 := o.Box[0], o.Box[1], o.Box[2], o.Box[3]
		if o.Score < minConf {
			continue
		}
		if ((x2-x1)*(y2-y1))/float64(w*h) > maxArea {
			continue
		}
		if poly != nil {
			px, py := (x1+x2)/2/float64(w), math.Min(1, y2/float64(h))
			if zoom != nil {
				px, py = zoom.x+px*zoom.w, zoom.y+py*zoom.h
			}
			if !pointInPolygon(poly, px, py) {
				continue
			}
		}
		out = append(out, o)
	}
	return out
}
