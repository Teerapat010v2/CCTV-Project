package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"giv/internal/cam"
	"giv/internal/hub"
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
	scoped := p == "/api/cameras" || p == "/api/stream.m3u8" || strings.HasPrefix(p, "/api/hls/") || p == "/api/brands" ||
		strings.HasPrefix(p, "/api/devices") || strings.HasPrefix(p, "/api/recordings") || p == "/api/storage" ||
		strings.HasPrefix(p, "/api/events") || p == "/api/detect/live" || p == "/api/ai" || p == "/api/detect/zone" ||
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
		send(w, 200, s.cameraList())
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

// ---------------------------------------------------------------- AI

func (s *Server) detectLive(w http.ResponseWriter, r *http.Request, camID string) error {
	found := false
	for _, c := range s.cameraList() {
		if store.Str(c, "id") == camID {
			found = true
		}
	}
	if !found {
		return fail(404, "ไม่พบกล้อง")
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	fl, _ := w.(http.Flusher)
	var mu sync.Mutex
	closed := false
	write := func(text string) {
		mu.Lock()
		defer mu.Unlock()
		if closed {
			return
		}
		_, _ = io.WriteString(w, text)
		if fl != nil {
			fl.Flush()
		}
	}
	push := func(msg any) {
		b, _ := json.Marshal(msg)
		write("data: " + string(b) + "\n\n")
	}
	stop, errMsg := media.Watch(camID, camID+"_sub", push)
	if errMsg != "" {
		push(store.Obj{"error": errMsg})
		return nil
	}
	defer func() {
		mu.Lock()
		closed = true
		mu.Unlock()
		stop()
	}()
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case <-s.ctx.Done():
			return nil
		case <-t.C:
			write(": ping\n\n")
		}
	}
}

func (s *Server) detectZone(w http.ResponseWriter, r *http.Request, q url.Values, who store.Obj) error {
	zones := map[string]any{}
	if cur, ok := store.Settings()["aiZones"].(map[string]any); ok {
		for k, v := range cur {
			zones[k] = v
		}
	}
	zoneOf := func(c string) any {
		if z, ok := zones[c]; ok {
			return z
		}
		return nil
	}
	switch r.Method {
	case "GET":
		send(w, 200, store.Obj{"zone": zoneOf(q.Get("cam"))})
		return nil
	case "PUT":
	default:
		return fail(405, "Method Not Allowed")
	}
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	camID := field(b, "cam")
	ok := false
	for _, c := range s.cameraList() {
		if store.Str(c, "id") == camID {
			ok = true
		}
	}
	if !ok {
		return fail(404, "ไม่พบกล้อง")
	}
	if z, has := b["zone"]; has && z == nil {
		delete(zones, camID)
	} else if pts, valid := media.ParseZone(z); valid {
		arr := make([]any, len(pts))
		for i, pt := range pts {
			arr[i] = []any{math.Round(pt[0]*10000) / 10000, math.Round(pt[1]*10000) / 10000}
		}
		zones[camID] = arr
	} else {
		return fail(400, "โซนไม่ถูกต้อง ต้องมี 3 จุดขึ้นไป")
	}
	store.SetSettings(store.Obj{"aiZones": zones})
	media.SetZones(zones)
	s.audit("settings", who, store.Obj{"action": "ai zone " + camID})
	send(w, 200, store.Obj{"zone": zoneOf(camID)})
	return nil
}

func (s *Server) aiAPI(w http.ResponseWriter, r *http.Request, who store.Obj) error {
	switch r.Method {
	case "PUT":
		b, err := readJSON(r)
		if err != nil {
			return err
		}
		if e := media.SetProfile(field(b, "profile")); e != "" {
			return fail(400, e)
		}
		store.SetSettings(store.Obj{"aiProfile": field(b, "profile")})
		s.audit("settings", who, store.Obj{"action": "ai " + jsString(b["profile"])})
		s.syncDetect()
	case "GET":
	default:
		return fail(405, "Method Not Allowed")
	}
	send(w, 200, media.Status())
	return nil
}

func (s *Server) syncDetect() { media.SyncDetect(s.detectWanted()) }

func (s *Server) eventsList(w http.ResponseWriter, q url.Values) error {
	from, to := parseJSDate(q.Get("from")), parseJSDate(q.Get("to"))
	if from == 0 || to == 0 || to <= from || to-from > 8*86400000 {
		return fail(400, "ช่วงเวลาไม่ถูกต้อง")
	}
	var labels []string
	for _, l := range strings.Split(q.Get("labels"), ",") {
		if l != "" {
			labels = append(labels, l)
		}
	}
	all := s.cameraList()
	names := map[string]string{}
	ids := make([]string, 0, len(all))
	for _, c := range all {
		names[store.Str(c, "id")] = store.Str(c, "name")
		ids = append(ids, store.Str(c, "id"))
	}
	if c := q.Get("cam"); c != "" {
		ids = []string{c}
	}
	list := media.SearchEvents(ids, from, to, labels, 0)
	if list == nil {
		list = []store.Obj{}
	}
	for _, e := range list {
		c := store.Str(e, "cam")
		if n := names[c]; n != "" {
			e["camera"] = n
		} else {
			e["camera"] = c
		}
	}
	send(w, 200, store.Obj{"events": list, "ai": media.Status()})
	return nil
}

// ---------------------------------------------------------------- recordings and storage

var rangeRE = regexp.MustCompile(`^bytes=(\d*)-(\d*)$`)

func serveFileRange(w http.ResponseWriter, r *http.Request, file, contentType string) {
	f, err := os.Open(file)
	if err != nil {
		send(w, 404, store.Obj{"error": "ไม่พบไฟล์"})
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		send(w, 404, store.Obj{"error": "ไม่พบไฟล์"})
		return
	}
	size := st.Size()
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Accept-Ranges", "bytes")
	h.Set("Cache-Control", "no-store")
	m := rangeRE.FindStringSubmatch(r.Header.Get("Range"))
	if m == nil || (m[1] == "" && m[2] == "") {
		h.Set("Content-Length", strconv.FormatInt(size, 10))
		w.WriteHeader(200)
		if r.Method != http.MethodHead {
			copyTo(w, f)
		}
		return
	}
	var start, end int64
	if m[1] == "" {
		n, _ := strconv.ParseInt(m[2], 10, 64)
		start = size - n
	} else {
		start, _ = strconv.ParseInt(m[1], 10, 64)
	}
	end = size - 1
	if m[1] != "" && m[2] != "" {
		end, _ = strconv.ParseInt(m[2], 10, 64)
	}
	if start < 0 {
		start = 0
	}
	if end > size-1 {
		end = size - 1
	}
	if start > end {
		h.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
		w.WriteHeader(416)
		return
	}
	h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
	h.Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.WriteHeader(206)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = f.Seek(start, io.SeekStart)
	copyTo(w, io.LimitReader(f, end-start+1))
}

func (s *Server) camLabel(id string) string {
	for _, c := range s.cameraList() {
		if store.Str(c, "id") == id {
			return store.Str(c, "name")
		}
	}
	return id
}

func (s *Server) recordingsAPI(w http.ResponseWriter, r *http.Request, p string, q url.Values, me *Principal, who store.Obj) error {
	m := r.Method
	switch {
	case p == "/api/recordings" && m == "GET":
		camID := q.Get("cam")
		from, to := parseJSDate(q.Get("from")), parseJSDate(q.Get("to"))
		if !media.CamRE.MatchString(camID) || from == 0 || to == 0 || to <= from || to-from > 2*86400000 {
			return fail(400, "ช่วงเวลาไม่ถูกต้อง")
		}
		if !me.Hub {
			s.audit("playback", who, store.Obj{"site": Local, "camera": s.camLabel(camID), "from": q.Get("from")})
		}
		send(w, 200, store.Obj{"segments": media.Segments(camID, from, to), "segmentSeconds": media.SegmentSec})
		return nil

	case p == "/api/recordings/file" && m == "GET":
		file := media.FilePath(q.Get("cam"), q.Get("name"))
		if file == "" {
			return fail(400, "ไฟล์ไม่ถูกต้อง")
		}
		serveFileRange(w, r, file, "video/mp4")
		return nil

	case p == "/api/recordings/export" && m == "GET":
		return s.exportClip(w, r, q, who)

	case p == "/api/storage":
		if !me.Admin() {
			return fail(403, "เฉพาะผู้ดูแลระบบ")
		}
		if m == "PUT" {
			b, err := readJSON(r)
			if err != nil {
				return err
			}
			days, reserve := jsNumber(b["retentionDays"]), jsNumber(b["reserveGB"])
			if math.IsNaN(days) || days != math.Trunc(days) || days < 1 || days > 365 {
				return fail(400, "จำนวนวันต้องเป็น 1–365")
			}
			if math.IsNaN(reserve) || math.IsInf(reserve, 0) || reserve < 1 || reserve > 1000 {
				return fail(400, "พื้นที่สำรองต้องเป็น 1–1000 GB")
			}
			store.SetSettings(store.Obj{"retentionDays": days, "reserveGB": reserve})
			s.audit("settings", who, store.Obj{"action": fmt.Sprintf("retention %d days", int(days))})
			s.runCleanup()
		} else if m != "GET" {
			return fail(405, "Method Not Allowed")
		}
		send(w, 200, s.storageStatus())
		return nil
	}
	return fail(404, "ไม่พบ")
}

func (s *Server) storageStatus() store.Obj {
	st := media.RecorderStatus()
	raw, _ := json.Marshal(st)
	out := store.Obj{}
	_ = json.Unmarshal(raw, &out)
	set := store.Settings()
	out["retentionDays"], out["reserveGB"] = set["retentionDays"], set["reserveGB"]
	names := map[string]string{}
	for _, c := range s.cameraList() {
		names[store.Str(c, "id")] = store.Str(c, "name")
	}
	var ids, more []string
	seen := map[string]bool{}
	for id := range st.Recorders {
		ids = append(ids, id)
		seen[id] = true
	}
	for id := range st.Usage {
		if !seen[id] {
			more = append(more, id)
		}
	}
	sort.Strings(ids)
	sort.Strings(more)
	cams := []store.Obj{}
	for _, id := range append(ids, more...) {
		name := names[id]
		if name == "" {
			name = id + " (ลบแล้ว)"
		}
		e := store.Obj{"id": id, "name": name}
		if rec, ok := st.Recorders[id]; ok {
			e["state"], e["error"], e["since"] = rec.State, rec.Error, rec.Since
		} else {
			e["state"] = "off"
		}
		if u, ok := st.Usage[id]; ok {
			e["bytes"], e["files"], e["oldest"], e["newest"] = u.Bytes, u.Files, u.Oldest, u.Newest
		}
		cams = append(cams, e)
	}
	out["cameras"] = cams
	return out
}

// exportClip streams one MP4 cut from the recorded segments: an FFmpeg concat list with in/out points, then a
// stream copy (no re-encoding).
func (s *Server) exportClip(w http.ResponseWriter, r *http.Request, q url.Values, who store.Obj) error {
	camID := q.Get("cam")
	from, to := parseJSDate(q.Get("from")), parseJSDate(q.Get("to"))
	if !media.CamRE.MatchString(camID) || from == 0 || to == 0 || to <= from {
		return fail(400, "ช่วงเวลาไม่ถูกต้อง")
	}
	if to-from > 2*3600000 {
		return fail(400, "ตัดคลิปได้ครั้งละไม่เกิน 2 ชั่วโมง")
	}
	if !media.FFmpegAvailable() {
		return fail(503, "ยังไม่ได้ติดตั้ง FFmpeg")
	}
	segs := media.Segments(camID, from, to)
	if len(segs) == 0 {
		return fail(404, "ไม่มีภาพบันทึกในช่วงเวลานี้")
	}
	lines := []string{"ffconcat version 1.0"}
	for _, sg := range segs {
		lines = append(lines, "file '"+strings.ReplaceAll(media.FilePath(camID, sg.Name), "'", `'\''`)+"'")
		if sg.Start < from {
			lines = append(lines, fmt.Sprintf("inpoint %.3f", float64(from-sg.Start)/1000))
		}
		if sg.End > to {
			lines = append(lines, fmt.Sprintf("outpoint %.3f", float64(to-sg.Start)/1000))
		}
	}
	rnd := make([]byte, 6)
	_, _ = rand.Read(rnd)
	list := filepath.Join(os.TempDir(), "giv-export-"+hex.EncodeToString(rnd)+".txt")
	if err := os.WriteFile(list, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	defer os.Remove(list)
	stamp := strings.NewReplacer("-", "", ":", "").Replace(time.UnixMilli(from).UTC().Format("2006-01-02T15:04:05"))
	s.audit("export", who, store.Obj{"site": Local, "camera": s.camLabel(camID), "from": q.Get("from"), "to": q.Get("to")})
	h := w.Header()
	h.Set("Content-Type", "video/mp4")
	h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_%sZ.mp4"`, camID, stamp))
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	cmd := exec.CommandContext(r.Context(), media.FFMPEG, "-hide_banner", "-loglevel", "error", "-nostdin", "-f", "concat", "-safe", "0", "-i", list,
		"-c", "copy", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1")
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		panic(http.ErrAbortHandler) // headers are out: drop the connection so the download shows as failed
	}
	flushCopy(w, out)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return nil
}

// ---------------------------------------------------------------- background jobs

func (s *Server) runCleanup() {
	set := store.Settings()
	days := jsNumber(set["retentionDays"])
	if days == 0 || math.IsNaN(days) {
		days = 30
	}
	reserve := jsNumber(set["reserveGB"])
	if reserve == 0 || math.IsNaN(reserve) {
		reserve = 10
	}
	func() {
		defer func() { recover() }()
		media.CleanupEvents(days, media.DefaultMaxThumbs)
	}()
	func() {
		defer func() { recover() }()
		media.CleanupRecordings(days, int64(reserve*1024*1024*1024))
	}()
}

func (s *Server) checkAll() {
	if !s.checking.CompareAndSwap(false, true) {
		return // the last round is still running (a camera may be slow)
	}
	defer s.checking.Store(false)
	var wg sync.WaitGroup
	for _, d := range store.Devices() {
		wg.Add(1)
		go func(d store.Obj) {
			defer wg.Done()
			defer func() { recover() }()
			s.checkDevice(d)
		}(d)
	}
	for _, st := range store.Sites() {
		wg.Add(1)
		go func(st store.Obj) {
			defer wg.Done()
			s.checkSite(st)
		}(st)
	}
	wg.Wait()
}

func (s *Server) every(d time.Duration, f func()) {
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-t.C:
				func() {
					defer func() { recover() }()
					f()
				}()
			}
		}
	}()
}

func (s *Server) after(d time.Duration, f func()) {
	go func() {
		select {
		case <-s.ctx.Done():
		case <-time.After(d):
			func() {
				defer func() { recover() }()
				f()
			}()
		}
	}()
}

func (s *Server) startBackground() {
	media.SetContext(s.ctx)
	set := store.Settings()
	if h, ok := set["hub"].(map[string]any); ok && store.Str(h, "url") != "" && store.HubToken() != "" {
		hub.Connect(s, store.Str(h, "url"), store.HubToken())
	}
	media.OnEvent = s.notifyEvent
	if z, ok := set["aiZones"].(map[string]any); ok {
		media.SetZones(z)
	}
	if p := store.Str(set, "aiProfile"); p != "" {
		media.SetProfile(p) // ignored if that model is not installed
	}
	go s.checkAll()
	s.resync()
	autoCheck := func() {
		if store.Str(store.Settings(), "updateUrl") != "" || getenv("GIV_UPDATE_URL") != "" {
			hub.Check()
		}
	}
	s.after(time.Minute, autoCheck) // look for new versions once a day (only when an update server is set)
	s.every(24*time.Hour, autoCheck)
	s.every(30*time.Second, s.checkAll)
	s.every(time.Minute, s.resync) // re-adds streams if go2rtc restarted
	s.every(30*time.Second, media.Watchdog)
	s.every(10*time.Minute, s.runCleanup)
	s.after(20*time.Second, s.runCleanup)
}

func (s *Server) stopAll() {
	var wg sync.WaitGroup
	for _, f := range []func(){media.StopRecorders, media.StopWarmer, media.StopDetect, hub.Stop} {
		wg.Add(1)
		go func(f func()) { defer wg.Done(); f() }(f)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
	}
}

func (s *Server) serveUpdate(w http.ResponseWriter, r *http.Request, name string) {
	f, ok := hub.ReleaseFile(name)
	if !ok {
		send(w, 404, store.Obj{"error": "Not Found"})
		return
	}
	st, err := os.Stat(f)
	if err != nil || !st.Mode().IsRegular() {
		send(w, 404, store.Obj{"error": "Not Found"})
		return
	}
	ct := "application/gzip"
	if strings.HasSuffix(f, ".json") {
		ct = "application/json"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	h.Set("Cache-Control", "no-cache")
	w.WriteHeader(200)
	if r.Method == http.MethodHead {
		return
	}
	fh, err := os.Open(f)
	if err != nil {
		return
	}
	defer fh.Close()
	copyTo(w, fh)
}
