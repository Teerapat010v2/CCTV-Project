package server

import (
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"giv/internal/cam"
	"giv/internal/media"
	"giv/internal/store"
)

type deps struct{ checking atomic.Bool }

func (s *Server) initDeps() {}

func getenv(k string) string { return os.Getenv(k) }

var camStreamRE = regexp.MustCompile(`^cam_[a-f0-9]{8}_\d{1,2}_(main|sub|talk)$`)

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	}
	return true
}

// parseJSDate mirrors the dates the UI sends to Date.parse (ISO strings); 0 means invalid.
func parseJSDate(v string) int64 {
	v = strings.TrimSpace(v)
	for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.000Z07:00", "2006-01-02T15:04Z07:00"} {
		if t, err := time.Parse(l, v); err == nil {
			return t.UnixMilli()
		}
	}
	if t, err := time.Parse("2006-01-02", v); err == nil { // date only: UTC
		return t.UnixMilli()
	}
	for _, l := range []string{"2006-01-02T15:04:05.000", "2006-01-02T15:04:05", "2006-01-02T15:04"} { // no zone: local time
		if t, err := time.ParseInLocation(l, v, time.Local); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func jsNumber(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case bool:
		if x {
			return 1
		}
		return 0
	case nil:
		return 0
	case string:
		t := strings.TrimSpace(x)
		if t == "" {
			return 0
		}
		f, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return math.NaN()
		}
		return f
	}
	return math.NaN()
}

// ---------------------------------------------------------------- local (this server's cameras) API

func (s *Server) localAPI(w http.ResponseWriter, r *http.Request, p string, q url.Values, me *Principal, who store.Obj) (bool, error) {
	m := r.Method
	if me.Hub && !hubMay(m, p) {
		return true, fail(403, "เจ้าของเครื่องนี้ยังไม่เปิดให้ดูภาพผ่านเซิร์ฟเวอร์กลาง (ตั้งค่า > เชื่อมต่อบริการ)")
	}
	scoped := p == "/api/cameras" || p == "/api/stream.m3u8" || strings.HasPrefix(p, "/api/hls/") || p == "/api/brands" ||
		strings.HasPrefix(p, "/api/devices") || strings.HasPrefix(p, "/api/recordings") || p == "/api/storage" ||
		strings.HasPrefix(p, "/api/events") || p == "/api/detect/live" || p == "/api/ai" || p == "/api/ai/incident" || p == "/api/detect/zone" ||
		strings.HasPrefix(p, "/api/notify")
	if scoped {
		if !siteAllowed(me, Local) {
			return true, fail(403, "ไม่มีสิทธิ์ดูพื้นที่นี้")
		}
		if !siteActionAllowed(m, p, me.Role) {
			return true, fail(403, "เฉพาะผู้ดูแลระบบ")
		}
	}
	switch {
	case p == "/api/cameras" && m == "GET":
		list := s.cameraList()
		if me.Hub && !hubView() {
			list = hubCameraView(list)
		}
		send(w, 200, list)
		return true, nil
	case p == "/api/health" && m == "GET":
		send(w, 200, store.Obj{"ok": true, "streamEngine": media.Alive(), "version": Version})
		return true, nil
	case p == "/api/stream.m3u8" && m == "GET":
		if !s.hasStream(q.Get("src")) {
			return true, fail(404, "ไม่พบกล้อง")
		}
		return true, s.proxyLocalStream(w, r, r.URL.RequestURI())
	case strings.HasPrefix(p, "/api/hls/") && m == "GET":
		return true, s.proxyLocalStream(w, r, r.URL.RequestURI())
	case (p == "/go2rtc/video-stream.js" || p == "/go2rtc/video-rtc.js") && m == "GET":
		t := strings.TrimPrefix(p, "/go2rtc")
		if r.URL.RawQuery != "" {
			t += "?" + r.URL.RawQuery
		}
		return true, s.proxyLocalStream(w, r, t)
	case p == "/api/detect/live" && m == "GET":
		return true, s.detectLive(w, r, q.Get("cam"))
	case p == "/api/detect/zone":
		return true, s.detectZone(w, r, q, who)
	case p == "/api/ai":
		return true, s.aiAPI(w, r, who)
	case p == "/api/ai/incident":
		return true, s.incidentAPI(w, r, who)
	case strings.HasPrefix(p, "/api/notify"):
		return true, s.notifyAPI(w, r, p, who)
	case p == "/api/events" && m == "GET":
		return true, s.eventsList(w, q)
	case p == "/api/events/thumb" && m == "GET":
		file := media.ThumbPath(q.Get("cam"), q.Get("name"))
		if file == "" {
			return true, fail(400, "ไฟล์ไม่ถูกต้อง")
		}
		serveFileRange(w, r, file, "image/jpeg")
		return true, nil
	case strings.HasPrefix(p, "/api/recordings") || p == "/api/storage":
		return true, s.recordingsAPI(w, r, p, q, me, who)
	case p == "/api/brands" && m == "GET":
		send(w, 200, cam.List())
		return true, nil
	case p == "/api/devices" || strings.HasPrefix(p, "/api/devices/"):
		return s.devicesAPI(w, r, p, who)
	}
	return false, nil
}

var localTransport = &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 8, IdleConnTimeout: 30 * time.Second}

func (s *Server) proxyLocalStream(w http.ResponseWriter, r *http.Request, target string) error {
	req, err := http.NewRequestWithContext(r.Context(), "GET", media.BASE+target, nil)
	if err != nil {
		return fail(502, "เชื่อมต่อระบบสตรีมไม่ได้")
	}
	acc := r.Header.Get("Accept")
	if acc == "" {
		acc = "*/*"
	}
	req.Header.Set("Accept", acc)
	resp, err := localTransport.RoundTrip(req)
	if err != nil {
		return fail(502, "เชื่อมต่อระบบสตรีมไม่ได้")
	}
	defer resp.Body.Close()
	h := w.Header()
	for _, k := range []string{"Content-Type", "Content-Length", "Cache-Control"} {
		if v := resp.Header.Get(k); v != "" {
			h.Set(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	flushCopy(w, resp.Body)
	return nil
}
