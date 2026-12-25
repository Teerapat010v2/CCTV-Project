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
	"time"

	"giv/internal/media"
	"giv/internal/store"
)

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
	known := map[string]store.Obj{}
	for _, c := range s.cameraList() {
		known[store.Str(c, "id")] = c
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
			seen[id] = true
		}
	}
	for id := range known { // not recorded so far: listed too, so recording can be turned on there
		if !seen[id] {
			more = append(more, id)
		}
	}
	sort.Strings(ids)
	sort.Strings(more)
	cams := []store.Obj{}
	for _, id := range append(ids, more...) {
		e := store.Obj{"id": id, "name": id + " (ลบแล้ว)"}
		if c := known[id]; c != nil {
			e["name"], e["deviceId"], e["record"] = c["name"], c["deviceId"], c["record"]
		}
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
