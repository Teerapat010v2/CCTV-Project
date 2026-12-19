package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"path/filepath"
	"time"
)

// ---------------------------------------------------------------- frames, motion, tracks

func isGrey(frame []byte, size, x, y int) bool {
	d := int(frame[(y*size+x)*3+1]) - 114
	return d >= -3 && d <= 3
}

// contentSize: the picture sits top-left in the square AI input; the rest is flat grey. Returns its size.
func contentSize(frame []byte, size int) (int, int) {
	if len(frame) < size*size*3 {
		return size, size
	}
	quarter := float64(size) / 4
	w, h := size, size
	for float64(w) > quarter {
		flat := true
		for i := 0; i < size; i += 4 {
			if !isGrey(frame, size, w-1, i) {
				flat = false
				break
			}
		}
		if !flat {
			break
		}
		w--
	}
	for float64(h) > quarter {
		flat := true
		for i := 0; i < size; i += 4 {
			if !isGrey(frame, size, i, h-1) {
				flat = false
				break
			}
		}
		if !flat {
			break
		}
		h--
	}
	return w, h
}

// changed is the cheap motion test on a coarse grid of the green channel. The first frame counts as motion.
func (c *detCam) changed(frame []byte, size int) bool {
	var grid [gridN * gridN]byte
	for y := 0; y < gridN; y++ {
		for x := 0; x < gridN; x++ {
			sy := int(math.Floor((float64(y) + 0.5) * float64(size) / gridN))
			sx := int(math.Floor((float64(x) + 0.5) * float64(size) / gridN))
			grid[y*gridN+x] = frame[(sy*size+sx)*3+1]
		}
	}
	prev, had := c.grid, c.hasGrid
	c.grid, c.hasGrid = grid, true
	if !had {
		return true
	}
	n := 0
	for i := range grid {
		d := int(grid[i]) - int(prev[i])
		if d < 0 {
			d = -d
		}
		if d > 22 {
			n++
		}
	}
	return n > 8
}

func onFrame(camID string, cam *detCam, frame []byte, size int) {
	dmu.Lock()
	defer dmu.Unlock()
	if cams[camID] != cam {
		return
	}
	now := nowMs()
	stats.Frames++
	cam.lastFrame = now
	if now-cam.lastLook < minGapMs {
		return
	}
	moved := cam.changed(frame, size)
	if !moved && now-cam.lastLook < forceMs {
		for _, t := range cam.tracks {
			t.seen = now // nothing moved: what was there is still there
		}
		return
	}
	cam.lastLook = now
	startHelperLocked()
	pend.set(camID, frameItem{frame: frame, at: now, size: size, zoom: cam.zoom})
	nextLocked()
}

func overlap(a, b [4]float64) float64 {
	w := math.Max(0, math.Min(a[2], b[2])-math.Max(a[0], b[0]))
	h := math.Max(0, math.Min(a[3], b[3])-math.Max(a[1], b[1]))
	d := (a[2]-a[0])*(a[3]-a[1]) + (b[2]-b[0])*(b[3]-b[1]) - w*h
	if d == 0 {
		d = 1
	}
	return (w * h) / d
}

func jsRound(x float64) float64 { return math.Floor(x + 0.5) }

// OnEvent, when set (before detection starts), is called after every stored event.
var OnEvent func(camID string, ev Event)

// handle matches the found objects against the camera's tracks and writes an event (and a
// snapshot) when something new appeared.
func handle(camID string, frame []byte, found []Object, at int64, size int, zoom *rect) {
	dmu.Lock()
	cam := cams[camID]
	if cam == nil {
		dmu.Unlock()
		return
	}
	cw, ch := contentSize(frame, size)
	objects := keepIn(camID, found, cw, ch, zoom)
	kept := cam.tracks[:0]
	for _, t := range cam.tracks {
		if at-t.seen < forgetMs {
			kept = append(kept, t)
		}
	}
	cam.tracks = kept
	var fresh []Object
	used := map[*track]bool{}
	for _, o := range objects {
		// same kind near the same place (or moved a little since the last look) = same object
		var match *track
		for _, k := range cam.tracks {
			if !used[k] && k.label == o.Label && (overlap(k.box, o.Box) > 0.3 || at-k.seen < 5000) {
				match = k
				break
			}
		}
		if match != nil {
			match.box, match.seen = o.Box, at
			used[match] = true
			continue
		}
		t := &track{label: o.Label, box: o.Box, seen: at}
		cam.tracks = append(cam.tracks, t)
		used[t] = true
		fresh = append(fresh, o)
	}
	dmu.Unlock()
	if len(fresh) == 0 {
		return
	}
	counts := map[string]int{}
	for _, o := range objects {
		counts[o.Label]++
	}
	var labels []string
	seen := map[string]bool{}
	best := 0.0
	for _, o := range fresh {
		if !seen[o.Label] {
			seen[o.Label] = true
			labels = append(labels, o.Label)
		}
		best = math.Max(best, o.Score)
	}
	ev := Event{T: at, Labels: labels, Counts: counts, Score: int(jsRound(best * 100)), Thumb: fmt.Sprintf("%d.jpg", at)}
	for i, o := range objects {
		if i >= 12 {
			break
		}
		var b [4]float64
		for k, v := range o.Box {
			b[k] = jsRound(v/float64(size)*1000) / 1000
		}
		ev.Boxes = append(ev.Boxes, EventBox{L: o.Label, B: b})
	}
	if err := AddEvent(camID, ev); err != nil {
		log.Printf("[detect] cannot save event: %v", err)
		return
	}
	dmu.Lock()
	stats.Events++
	dmu.Unlock()
	saveThumbFn(camID, frame, ev.Thumb, size)
	if f := OnEvent; f != nil {
		f(camID, ev)
	}
}

func saveThumb(camID string, frame []byte, name string, size int) {
	thumbWG.Add(1)
	go func() {
		defer thumbWG.Done()
		ctx, cancel := context.WithTimeout(parentCtx(), 30*time.Second)
		defer cancel()
		cmd := ffmpegCmd(ctx, false, "-hide_banner", "-loglevel", "error", "-f", "rawvideo", "-pix_fmt", "bgr24",
			"-s", fmt.Sprintf("%dx%d", size, size), "-i", "pipe:0", "-frames:v", "1", "-q:v", "6", "-y",
			filepath.Join(EventCamDir(camID), name))
		cmd.Stdin = bytes.NewReader(frame)
		_ = cmd.Run()
	}()
}

// frameLoop runs ffmpeg (args from build, which also returns the picture size) and calls onFrame
// for every full raw BGR frame, restarting after retry whenever ffmpeg ends, until ctx ends.
func frameLoop(ctx context.Context, retry time.Duration, h *runHolder, build func() ([]string, int), onFrame func(frame []byte, size int)) {
	defer detWG.Done()
	for ctx.Err() == nil {
		args, size := build()
		runCtx, cancel := context.WithCancel(ctx)
		if h != nil {
			h.set(cancel)
		}
		cmd := ffmpegCmd(runCtx, false, args...)
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			for runCtx.Err() == nil {
				frame := make([]byte, size*size*3)
				if _, err := io.ReadFull(out, frame); err != nil {
					break
				}
				if runCtx.Err() != nil {
					break
				}
				onFrame(frame, size)
			}
			cancel()
			_ = cmd.Wait()
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
	}
}

func sizeNow() int { dmu.Lock(); defer dmu.Unlock(); return curSize }

func padFilter(size int) string {
	return fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:0:0:color=0x727272", size, size, size, size)
}
