package media

import (
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ---------------------------------------------------------------- status

// CamUsage is the footage of one camera on disk. Oldest/Newest are file start times (null if none).
type CamUsage struct {
	Bytes  int64  `json:"bytes"`
	Files  int    `json:"files"`
	Oldest *int64 `json:"oldest"`
	Newest *int64 `json:"newest"`
}

// RecorderInfo is the state of one running recorder.
type RecorderInfo struct {
	State string `json:"state"`
	Error string `json:"error"`
	Since int64  `json:"since"`
}

// RecStatus is the answer of RecorderStatus (same JSON as recorder.status() in Node).
type RecStatus struct {
	Dir            string                  `json:"dir"`
	FFmpeg         bool                    `json:"ffmpeg"`
	Disk           DiskCheck               `json:"disk"`
	Total          int64                   `json:"total"`
	Free           int64                   `json:"free"`
	RecordingBytes int64                   `json:"recordingBytes"`
	SegmentSeconds int                     `json:"segmentSeconds"`
	Recorders      map[string]RecorderInfo `json:"recorders"`
	Usage          map[string]CamUsage     `json:"usage"`
}

var (
	usageMu    sync.Mutex
	usageAt    time.Time
	usageCache map[string]CamUsage
)

func usage() map[string]CamUsage {
	usageMu.Lock()
	defer usageMu.Unlock()
	if usageCache != nil && time.Since(usageAt) < 60*time.Second {
		return usageCache
	}
	data := map[string]CamUsage{}
	for _, cam := range allCamDirs() {
		files := listFiles(cam)
		var bytes int64
		for _, n := range files {
			if st, err := os.Stat(filepath.Join(camDir(cam), n)); err == nil {
				bytes += st.Size()
			}
		}
		u := CamUsage{Bytes: bytes, Files: len(files)}
		if len(files) > 0 {
			o, _ := parseStart(files[0])
			n, _ := parseStart(files[len(files)-1])
			u.Oldest, u.Newest = &o, &n
		}
		data[cam] = u
	}
	usageCache, usageAt = data, time.Now()
	return data
}

// RecorderStatus describes the recording disk, the recorders and the footage per camera.
func RecorderStatus() RecStatus {
	disk := diskCheck()
	space := diskSpaceFn()
	use := usage()
	var rec int64
	for _, u := range use {
		rec += u.Bytes
	}
	cams := map[string]RecorderInfo{}
	recMu.Lock()
	for id, j := range jobs {
		cams[id] = RecorderInfo{State: j.state, Error: j.errText, Since: j.since}
	}
	recMu.Unlock()
	return RecStatus{
		Dir: RecDir, FFmpeg: FFmpegAvailable(), Disk: disk, Total: space.Total, Free: space.Free,
		RecordingBytes: rec, SegmentSeconds: SegmentSec, Recorders: cams, Usage: use,
	}
}

// StopRecorders stops every recorder and waits (up to 6 s) for the ffmpeg processes to exit.
func StopRecorders() {
	recMu.Lock()
	var waits []<-chan struct{}
	for id := range jobs {
		if d := stopJobLocked(id); d != nil {
			waits = append(waits, d)
		}
	}
	recMu.Unlock()
	waitAll(waits, 6*time.Second)
}

func waitAll(chans []<-chan struct{}, limit time.Duration) {
	deadline := time.After(limit)
	for _, c := range chans {
		select {
		case <-c:
		case <-deadline:
			log.Printf("[media] child process did not exit in time")
			return
		}
	}
}
