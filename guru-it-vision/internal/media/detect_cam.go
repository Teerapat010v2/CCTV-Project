package media

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"time"
)

// ---------------------------------------------------------------- per-camera key-frame watcher

func startCam(camID string, cam *detCam) {
	ctx, cancel := context.WithCancel(parentCtx())
	cam.cancel = cancel
	detWG.Add(1)
	go frameLoop(ctx, 15*time.Second, &cam.run, func() ([]string, int) {
		z := zoomOf(camID, cam.src)
		dmu.Lock()
		cam.zoom = z
		dmu.Unlock()
		return []string{
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-rtsp_transport", "tcp", "-timeout", "15000000", "-skip_frame", "nokey",
			"-i", RTSPBase + "/" + z.source(cam.src), "-an",
			"-vf", z.filter() + padFilter(cam.size),
			"-fps_mode", "passthrough", "-pix_fmt", "bgr24", "-f", "rawvideo", "pipe:1",
		}, cam.size
	}, func(frame []byte, size int) { onFrame(camID, cam, frame, size) })
}

func stopCamLocked(camID string) {
	cam := cams[camID]
	if cam == nil {
		return
	}
	delete(cams, camID)
	pend.del(camID)
	if cam.cancel != nil {
		cam.cancel()
	}
}

// SyncDetect starts and stops the per-camera detectors: wanted maps camera id -> go2rtc stream
// name of its SD stream. Does nothing (stops all) when the AI or ffmpeg is not installed.
func SyncDetect(wanted map[string]string) {
	if !aiAvailable() || !FFmpegAvailable() {
		wanted = map[string]string{}
	}
	dmu.Lock()
	defer dmu.Unlock()
	for id, cam := range cams {
		if src, ok := wanted[id]; !ok || src != cam.src {
			stopCamLocked(id)
		}
	}
	for id, src := range wanted {
		if _, ok := cams[id]; ok {
			continue
		}
		cam := &detCam{src: src, size: curSize}
		cams[id] = cam
		startCam(id, cam)
	}
}

// SetProfile switches the model level (fast, balanced, accurate, best). It returns "" when done,
// otherwise the Thai reason it could not switch. Callers should SyncDetect afterwards.
func SetProfile(name string) string {
	p, ok := profiles[name]
	if !ok {
		return "ไม่รู้จักระดับนี้"
	}
	if !profileInstalled(name) {
		return "ยังไม่ได้ติดตั้งโมเดลระดับนี้ — รันตัวติดตั้งอีกครั้งเพื่อดาวน์โหลด"
	}
	dmu.Lock()
	defer dmu.Unlock()
	if name == profile {
		return ""
	}
	profile = name
	curSize = p.Size
	failure = ""
	for id := range cams {
		stopCamLocked(id)
	}
	pend.clear()
	stopHelperLocked() // finishes its current job first
	stats.AvgMs = 0
	// live viewers: ffmpeg restarts by itself (see frameLoop) with the new picture size
	for _, s := range liveSessions {
		s.run.kill()
	}
	return ""
}

// profilesInstalled marshals {"fast":bool,...} in the fixed order fast, balanced, accurate, best.
type profilesInstalled map[string]bool

func (p profilesInstalled) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range profileOrder {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%q:%t", k, p[k])
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// DetectStatus is the answer of /api/ai (same JSON as detect.status() in Node).
type DetectStatus struct {
	Profile   string            `json:"profile"`
	Size      int               `json:"size"`
	Profiles  profilesInstalled `json:"profiles"`
	Installed bool              `json:"installed"`
	FFmpeg    bool              `json:"ffmpeg"`
	Error     string            `json:"error"`
	Cameras   int               `json:"cameras"`
	Running   int               `json:"running"`
	Frames    int64             `json:"frames"`
	Analysed  int64             `json:"analysed"`
	Events    int64             `json:"events"`
	LastMs    int64             `json:"lastMs"`
	AvgMs     int64             `json:"avgMs"`
}

// Status describes the AI: profile, which models are installed, cameras watched and counters.
func Status() DetectStatus {
	installed := map[string]bool{}
	for _, k := range profileOrder {
		installed[k] = profileInstalled(k)
	}
	avail, ff := aiAvailable(), FFmpegAvailable()
	dmu.Lock()
	defer dmu.Unlock()
	running := 0
	now := nowMs()
	for _, c := range cams {
		if c.lastFrame != 0 && now-c.lastFrame < 90000 {
			running++
		}
	}
	return DetectStatus{
		Profile: profile, Size: curSize, Profiles: installed, Installed: avail, FFmpeg: ff, Error: failure,
		Cameras: len(cams), Running: running, Frames: stats.Frames, Analysed: stats.Analysed, Events: stats.Events,
		LastMs: stats.LastMs, AvgMs: int64(jsRound(stats.AvgMs)),
	}
}

// StopDetect stops every detector, live session and the AI helper (it finishes its job and
// releases the model), and waits for the child processes to exit.
func StopDetect() {
	dmu.Lock()
	for id := range cams {
		stopCamLocked(id)
	}
	for id := range liveSessions {
		stopLiveLocked(id)
	}
	pend.clear()
	done := stopHelperLocked()
	dmu.Unlock()
	finished := make(chan struct{})
	go func() {
		detWG.Wait()
		thumbWG.Wait()
		if done != nil {
			<-done
		}
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(12 * time.Second):
		log.Printf("[detect] stop timed out")
	}
}
