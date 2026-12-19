package media

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"
)

// ---------------------------------------------------------------- live boxes
// While someone has AI mode open, decode that camera at a few frames per second and push every
// result to the viewers. Limited to a few cameras at once to protect the CPU.

// LiveObject is one box pushed to live viewers: label, score in percent, box as fractions of the picture.
type LiveObject struct {
	L string     `json:"l"`
	S int        `json:"s"`
	B [4]float64 `json:"b"`
}

// LiveMessage is what Watch's push callback receives ({"objects":[...]}).
type LiveMessage struct {
	Objects []LiveObject `json:"objects"`
}

// publish sends boxes as fractions of the picture itself, so they fit whichever stream is on screen.
func publish(listeners []func(any), camID string, objects []Object, frame []byte, size int, zoom *rect) {
	if len(listeners) == 0 {
		return
	}
	w, h := contentSize(frame, size)
	objects = keepIn(camID, objects, w, h, zoom)
	msg := LiveMessage{Objects: []LiveObject{}}
	for _, o := range objects {
		var b [4]float64
		for i, v := range o.Box {
			d := float64(w)
			if i%2 == 1 {
				d = float64(h)
			}
			f := math.Min(1, v/d)
			if zoom != nil { // fractions of the zoomed picture -> of the whole picture
				if i%2 == 0 {
					f = zoom.x + f*zoom.w
				} else {
					f = zoom.y + f*zoom.h
				}
			}
			b[i] = jsRound(f*10000) / 10000
		}
		msg.Objects = append(msg.Objects, LiveObject{L: o.Label, S: int(jsRound(o.Score * 100)), B: b})
	}
	for _, fn := range listeners {
		fn(msg)
	}
}

func startLive(camID string, s *liveSession) {
	ctx, cancel := context.WithCancel(parentCtx())
	s.cancel = cancel
	detWG.Add(1)
	go frameLoop(ctx, 3*time.Second, &s.run, func() ([]string, int) {
		size := sizeNow()
		z := zoomOf(camID, s.src)
		dmu.Lock()
		s.zoom = z
		dmu.Unlock()
		return []string{
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-rtsp_transport", "tcp", "-timeout", "15000000", "-fflags", "nobuffer", "-flags", "low_delay",
			"-i", RTSPBase + "/" + z.source(s.src), "-an",
			"-vf", fmt.Sprintf("fps=%s,", strconv.FormatFloat(liveFPS, 'g', -1, 64)) + z.filter() + padFilter(size),
			"-pix_fmt", "bgr24", "-f", "rawvideo", "pipe:1",
		}, size
	}, func(frame []byte, size int) {
		dmu.Lock()
		defer dmu.Unlock()
		if liveSessions[camID] != s {
			return
		}
		startHelperLocked()
		// only the newest frame waits for the AI, so boxes never fall further behind
		pend.set("live:"+camID, frameItem{frame: frame, at: nowMs(), size: size, zoom: s.zoom})
		nextLocked()
	})
}

func stopLiveLocked(camID string) {
	s := liveSessions[camID]
	if s == nil {
		return
	}
	delete(liveSessions, camID)
	pend.del("live:" + camID)
	if s.cancel != nil {
		s.cancel()
	}
}

// Watch starts (or joins) live detection for one camera: push receives a LiveMessage for every
// analysed frame. It returns a stop function (idempotent) and "" on success, or a nil stop and the
// Thai reason why live detection cannot start.
func Watch(camID, src string, push func(any)) (stop func(), errMsg string) {
	if !aiAvailable() {
		return nil, "เซิร์ฟเวอร์นี้ยังไม่ได้ติดตั้งส่วน AI (รัน install.sh อีกครั้ง)"
	}
	if !FFmpegAvailable() {
		return nil, "ยังไม่ได้ติดตั้ง FFmpeg"
	}
	dmu.Lock()
	defer dmu.Unlock()
	if failure != "" {
		return nil, "AI ทำงานไม่ได้: " + failure
	}
	s := liveSessions[camID]
	if s == nil {
		if len(liveSessions) >= maxLive {
			return nil, fmt.Sprintf("เปิด AI สดพร้อมกันได้ %d กล้อง ปิดกล้องอื่นก่อน", maxLive)
		}
		s = &liveSession{src: src, listeners: map[int]func(any){}}
		liveSessions[camID] = s
		startLive(camID, s)
	}
	s.nextID++
	id := s.nextID
	s.listeners[id] = push
	var once sync.Once
	return func() {
		once.Do(func() {
			dmu.Lock()
			defer dmu.Unlock()
			delete(s.listeners, id)
			if len(s.listeners) == 0 && liveSessions[camID] == s {
				stopLiveLocked(camID)
			}
		})
	}, ""
}
