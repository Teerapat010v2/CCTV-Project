package media

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"giv/internal/store"
)

// Detection events: one JSON line per event in <data>/events/<camera>/<YYYYMMDD>.jsonl (UTC day),
// with a small snapshot next to it (<time>.jpg). Port of server/events.js; same on-disk layout.

var thumbRE = regexp.MustCompile(`^\d{13}\.jpg$`)

var evMu sync.Mutex

func eventsDir() string { return filepath.Join(store.DataDir, "events") }

// EventCamDir is the folder of one camera's events and snapshots.
func EventCamDir(cam string) string { return filepath.Join(eventsDir(), cam) }

// EventBox is one detected object box, as fractions of the picture (0..1).
type EventBox struct {
	L string     `json:"l"`
	B [4]float64 `json:"b"`
}

// Event is one detection event as the detector writes it.
type Event struct {
	T      int64          `json:"t"`
	Labels []string       `json:"labels"`
	Counts map[string]int `json:"counts"`
	Score  int            `json:"score"`
	Boxes  []EventBox     `json:"boxes"`
	Thumb  string         `json:"thumb"`
}

func dayKey(ms int64) string { return time.UnixMilli(ms).UTC().Format("20060102") }

// AddEvent appends the event to the camera's file of the event's UTC day.
func AddEvent(cam string, ev Event) error {
	if !CamRE.MatchString(cam) {
		return os.ErrInvalid
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	evMu.Lock()
	defer evMu.Unlock()
	if err := os.MkdirAll(EventCamDir(cam), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(EventCamDir(cam), dayKey(ev.T)+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// ThumbPath returns the snapshot path, or "" when cam or name are not valid.
func ThumbPath(cam, name string) string {
	if !CamRE.MatchString(cam) || !thumbRE.MatchString(name) {
		return ""
	}
	return filepath.Join(EventCamDir(cam), name)
}

// SearchEvents returns the events of the given cameras in [from, to) (UTC ms) that have one of
// labels (any label if labels is empty), newest first, at most limit (default 500). Every event is
// the stored JSON object plus "cam".
func SearchEvents(cams []string, from, to int64, labels []string, limit int) []store.Obj {
	if limit <= 0 {
		limit = 500
	}
	days := []string{}
	seen := map[string]bool{}
	for t := from; t < to+86400000; t += 86400000 {
		d := t
		if to < d {
			d = to
		}
		k := dayKey(d)
		if !seen[k] {
			seen[k] = true
			days = append(days, k)
		}
	}
	out := []store.Obj{}
	for _, cam := range cams {
		if !CamRE.MatchString(cam) {
			continue
		}
		for _, day := range days {
			text, err := os.ReadFile(filepath.Join(EventCamDir(cam), day+".jsonl"))
			if err != nil {
				continue
			}
			for _, line := range bytes.Split(text, []byte("\n")) {
				if len(line) == 0 {
					continue
				}
				var e store.Obj
				if json.Unmarshal(line, &e) != nil || e == nil {
					continue
				}
				t, ok := e["t"].(float64)
				if !ok || t < float64(from) || t >= float64(to) {
					continue
				}
				if len(labels) > 0 && !hasAny(e["labels"], labels) {
					continue
				}
				e["cam"] = cam
				out = append(out, e)
			}
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a]["t"].(float64) > out[b]["t"].(float64) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func hasAny(v any, labels []string) bool {
	arr, _ := v.([]any)
	for _, x := range arr {
		s, _ := x.(string)
		for _, l := range labels {
			if s == l {
				return true
			}
		}
	}
	return false
}

// DefaultMaxThumbs is the snapshot limit per camera used by CleanupEvents callers.
const DefaultMaxThumbs = 5000

// CleanupEvents removes event files and snapshots older than retentionDays and the oldest
// snapshots beyond maxThumbsPerCam (use DefaultMaxThumbs).
func CleanupEvents(retentionDays float64, maxThumbsPerCam int) {
	cutoff := nowMs() - int64(retentionDays*86400000)
	cutoffDay := dayKey(cutoff)
	ents, err := os.ReadDir(eventsDir())
	if err != nil {
		return
	}
	for _, ce := range ents {
		cam := ce.Name()
		if !CamRE.MatchString(cam) {
			continue
		}
		files, err := os.ReadDir(EventCamDir(cam))
		if err != nil {
			continue
		}
		names := make([]string, 0, len(files))
		for _, f := range files {
			names = append(names, f.Name())
		}
		sort.Strings(names)
		var thumbs []string
		for _, n := range names {
			if thumbRE.MatchString(n) {
				thumbs = append(thumbs, n)
			}
		}
		tooMany := map[string]bool{}
		if k := len(thumbs) - maxThumbsPerCam; k > 0 {
			for _, n := range thumbs[:k] {
				tooMany[n] = true
			}
		}
		for _, n := range names {
			var old bool
			if thumbRE.MatchString(n) {
				ms, _ := parseInt(n[:13])
				old = ms < cutoff || tooMany[n]
			} else {
				old = strings.HasSuffix(n, ".jsonl") && len(n) >= 8 && n[:8] < cutoffDay
			}
			if old {
				_ = os.Remove(filepath.Join(EventCamDir(cam), n))
			}
		}
	}
}

func parseInt(s string) (int64, bool) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, true
}
