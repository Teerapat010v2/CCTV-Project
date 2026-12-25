package server

// Health alerts: tell the owner when a camera, its recording or a customer's server stops working, and when it
// is back. Also when this program itself was not running (PC off, asleep, no power), which it can only say afterwards.

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"giv/internal/cam"
	"giv/internal/media"
	"giv/internal/store"
)

const (
	healthWait   = 3 * time.Minute  // a shorter problem (camera restart, app update) is not worth a message
	healthRepeat = 30 * time.Minute // a camera that comes and goes is reported at most this often
	recStale     = 2 * time.Minute  // no new footage for this long = not recording
	aliveGapMin  = 10 * time.Minute // this program was away for this long = tell the owner
	alertKeepFor = time.Hour        // how long an urgent message is tried again (the internet may be down too)
)

var alertRetryEvery = 30 * time.Second

// healthItem is one thing that should be working. problem "" = fine; unknown = cannot tell yet, keep what we had.
type healthItem struct {
	key, name string
	kind      string // cam-down, rec-down, site-down: also the type in the audit log
	problem   string
	unknown   bool
	since     time.Time // set by healthChanges
}

type healthSeen struct {
	since, told time.Time
	bad, open   bool // open: the owner was told and has not been told that it is over
}

// healthItems looks at every enabled camera of this server and every connected customer server.
func (s *Server) healthItems() []healthItem {
	var out []healthItem
	want := s.recordWanted()
	for _, d := range store.Devices() {
		if !deviceEnabled(d) {
			continue
		}
		id := store.Str(d, "id")
		it := healthItem{key: "cam:" + id, name: store.Str(d, "name")}
		switch p := s.deviceProblem(d); {
		case s.onlineState(id) == nil:
			it.unknown = true
		case p == "offline":
			it.kind, it.problem = "cam-down", "กล้องหลุดการเชื่อมต่อ"
		case p == "bad-password":
			it.kind, it.problem = "cam-down", "รหัสผ่านกล้องไม่ถูกต้อง"
		default:
			for c := 1; c <= cam.ChannelCount(d); c++ {
				base := streamBase(id, c)
				if _, ok := want[base]; !ok || time.Since(media.LastFootage(base)) < recStale {
					continue
				}
				it.kind, it.problem = "rec-down", "ไม่ได้บันทึกภาพ"
				break
			}
		}
		out = append(out, it)
	}
	for _, st := range store.Sites() {
		sum := s.siteSummary(st)
		it := healthItem{key: "site:" + store.Str(st, "id"), name: store.Str(st, "name"), unknown: sum["online"] == nil}
		if sum["online"] == false {
			it.kind, it.problem = "site-down", "เครื่องของพื้นที่นี้ออฟไลน์"
		}
		out = append(out, it)
	}
	return out
}

// healthChanges compares what is wrong now with before and returns what the owner should hear.
func healthChanges(seen map[string]*healthSeen, items []healthItem, now time.Time) (down, up []healthItem) {
	present := map[string]bool{}
	for _, it := range items {
		present[it.key] = true
		h := seen[it.key]
		if h == nil {
			h = &healthSeen{}
			seen[it.key] = h
		}
		switch {
		case it.unknown:
		case it.problem == "":
			if h.open {
				it.since = h.since
				up = append(up, it)
			}
			h.bad, h.open = false, false
		case !h.bad:
			h.bad, h.since = true, now
		case !h.open && now.Sub(h.since) >= healthWait && (h.told.IsZero() || now.Sub(h.told) >= healthRepeat):
			h.open, h.told, it.since = true, now, h.since
			down = append(down, it)
		}
	}
	for k := range seen { // deleted or switched off: nothing to say about it any more
		if !present[k] {
			delete(seen, k)
		}
	}
	return down, up
}

// checkHealth runs every 30 seconds, never twice at the same time.
func (s *Server) checkHealth() {
	if from, to, ok := aliveGap(time.Now()); ok && len(store.Devices()) > 0 {
		span := from.Format("02/01/2006 15:04") + " – " + to.Format("02/01/2006 15:04")
		s.audit("gap", store.Obj{"user": "GuruView"}, store.Obj{"target": span})
		s.healthAlert("⚠️ เครื่องบันทึกหยุดทำงาน\n" + span + "\nช่วงนี้ไม่มีภาพย้อนหลัง โปรดตั้งเครื่องไม่ให้ปิดหรือพักเอง")
	}
	down, up := healthChanges(s.health, s.healthItems(), time.Now())
	list := func(head string, items []healthItem) {
		if len(items) == 0 {
			return
		}
		for _, it := range items {
			kind, what := it.kind, it.problem+" ตั้งแต่ "
			if kind == "" {
				kind, what = "back", "ขัดข้องตั้งแต่ "
			}
			s.audit(kind, store.Obj{"user": "GuruView"}, store.Obj{"target": it.name})
			head += "\n• " + it.name + ": " + what + it.since.Format("02/01 15:04") // the message itself may arrive late
		}
		s.healthAlert(head)
	}
	list("⚠️ พบปัญหา", down)
	list("✅ กลับมาใช้งานได้แล้ว", up)
}

func (s *Server) healthAlert(text string) {
	if loadNotify().health {
		go deliver(s.ctx, text, "", true)
	}
}

// aliveGap notes that the program is running and reports how long it was not, if that was long.
func aliveGap(now time.Time) (from, to time.Time, gap bool) {
	f := filepath.Join(store.DataDir, "last-alive")
	b, err := os.ReadFile(f)
	if werr := os.WriteFile(f, []byte(strconv.FormatInt(now.UnixMilli(), 10)), 0o600); werr != nil {
		return from, now, false
	}
	ms, perr := strconv.ParseInt(string(b), 10, 64)
	if err != nil || perr != nil {
		return from, now, false
	}
	from = time.UnixMilli(ms)
	return from, now, now.UnixMilli()-ms > aliveGapMin.Milliseconds()
}

// deliver sends a message to every channel that is set up. An urgent one is tried again until it arrives:
// a fire or a dead camera must not be lost to a short internet outage.
func deliver(ctx context.Context, text, photo string, urgent bool) {
	c := loadNotify()
	giveUp := time.Now().Add(alertKeepFor)
	for c.telegramOn() || c.lineOn() {
		for ch, err := range sendAlert(ctx, c, text, photo) {
			if err != nil {
				log.Printf("[notify] %s failed: %v", ch, err)
			}
			var he *notifyHTTPError
			refused := errors.As(err, &he) && he.code/100 == 4 && he.code != 429 // wrong token or chat: trying again does not help
			if err == nil || refused {
				if ch == "telegram" {
					c.telegramToken = ""
				} else {
					c.lineToken = ""
				}
			}
		}
		if !urgent || time.Now().After(giveUp) {
			return
		}
		if c.telegramOn() || c.lineOn() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(alertRetryEvery):
			}
		}
	}
}
