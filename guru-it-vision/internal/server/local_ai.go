package server

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"giv/internal/cam"
	"giv/internal/media"
	"giv/internal/store"
)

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
			if licenseExpired() {
				return nil
			}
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

func (s *Server) syncDetect() {
	media.SyncDetect(s.detectWanted())
	media.SyncIncident(s.incidentWanted())
}

// incidentWanted leaves out cameras that do not answer: each one would hold up the look at the next for seconds.
func (s *Server) incidentWanted() map[string]string {
	out := s.detectWanted()
	for _, d := range store.Devices() {
		if id := store.Str(d, "id"); s.onlineState(id) == false {
			for c := 1; c <= cam.ChannelCount(d); c++ {
				delete(out, streamBase(id, c))
			}
		}
	}
	return out
}

// startIncident applies the saved incident settings: {"on":true,"labels":"fire,smoke"}.
func startIncident() {
	c, _ := store.Settings()["incident"].(map[string]any)
	media.SetIncident(c["on"] == true && media.IncidentSupported(), strings.Split(store.Str(c, "labels"), ","))
}

func (s *Server) incidentAPI(w http.ResponseWriter, r *http.Request, who store.Obj) error {
	switch r.Method {
	case "PUT":
		b, err := readJSON(r)
		if err != nil {
			return err
		}
		var labels []string
		asked, _ := b["labels"].([]any)
		for _, l := range media.IncidentLabels {
			if slices.Contains(asked, any(l)) {
				labels = append(labels, l)
			}
		}
		on := b["on"] == true
		if on && !media.IncidentSupported() {
			return fail(400, "ใช้ได้เฉพาะ Windows 64 บิต")
		}
		if on && !media.FFmpegAvailable() {
			return fail(400, "ยังไม่ได้ติดตั้ง FFmpeg")
		}
		if on && len(labels) == 0 {
			return fail(400, "เลือกเหตุที่ต้องการให้แจ้งอย่างน้อย 1 อย่าง")
		}
		store.SetSettings(store.Obj{"incident": map[string]any{"on": on, "labels": strings.Join(labels, ",")}})
		s.audit("settings", who, store.Obj{"action": "ai incident " + map[bool]string{true: "on", false: "off"}[on]})
		media.SyncIncident(s.incidentWanted())
		startIncident()
	case "GET":
	default:
		return fail(405, "Method Not Allowed")
	}
	send(w, 200, media.Incident())
	return nil
}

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
