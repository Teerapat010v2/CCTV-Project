package media

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- recorders

// RecWant describes one camera to record: go2rtc stream name and codec ("H265" adds the hvc1 tag).
type RecWant struct {
	Src   string
	Codec string
}

type recJob struct {
	src, codec string
	state      string
	errText    string
	since      int64
	restarts   int
	startedAt  time.Time
	timer      *time.Timer
	stopped    bool
	cancel     context.CancelFunc
	proc       *os.Process
	done       chan struct{} // closed when the current ffmpeg has exited
}

var (
	recMu sync.Mutex
	jobs  = map[string]*recJob{}
)

func nowMs() int64 { return time.Now().UnixMilli() }

func (j *recJob) setState(state, errText string) {
	if j.state != state {
		j.since = nowMs()
	}
	j.state, j.errText = state, errText
}

// lastLineWriter keeps the last line of the child's stderr (at most 200 characters).
type lastLineWriter struct {
	mu   sync.Mutex
	last string
}

func (w *lastLineWriter) Write(p []byte) (int, error) {
	s := strings.TrimSpace(string(p))
	if s != "" {
		if i := strings.LastIndex(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		if r := []rune(s); len(r) > 200 {
			s = string(r[:200])
		}
		w.mu.Lock()
		w.last = s
		w.mu.Unlock()
	}
	return len(p), nil
}

func (w *lastLineWriter) get() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

func recorderArgs(job *recJob, camID string) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-rtsp_transport", "tcp", "-timeout", "15000000",
		"-i", RTSPBase + "/" + job.src,
		"-map", "0:v:0", "-c", "copy",
	}
	if job.codec == "H265" {
		args = append(args, "-tag:v", "hvc1")
	}
	return append(args, "-an",
		"-f", "segment", "-segment_time", strconv.Itoa(SegmentSec), "-segment_atclocktime", "1",
		"-reset_timestamps", "1", "-strftime", "1", "-segment_format", "mp4",
		"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof",
		filepath.Join(camDir(camID), "%Y%m%d-%H%M%S.mp4"))
}

// startJob must be called without recMu held.
func startJob(camID string, job *recJob) {
	recMu.Lock()
	if job.stopped {
		recMu.Unlock()
		return
	}
	recMu.Unlock()

	fail := func(state, msg string) {
		recMu.Lock()
		job.setState(state, msg)
		scheduleRestartLocked(camID, job, 60*time.Second)
		recMu.Unlock()
	}
	if dc := diskCheck(); !dc.OK {
		fail("waiting", dc.Reason)
		return
	}
	if !FFmpegAvailable() {
		fail("waiting", "ยังไม่ได้ติดตั้ง FFmpeg (เปิดตัวติดตั้งอีกครั้ง)")
		return
	}
	if err := os.MkdirAll(camDir(camID), 0o755); err != nil {
		fail("error", err.Error())
		return
	}

	ctx, cancel := context.WithCancel(parentCtx())
	cmd := ffmpegCmd(ctx, true, recorderArgs(job, camID)...)
	cmd.Stdin = nil
	stderr := &lastLineWriter{}
	cmd.Stderr = stderr

	recMu.Lock()
	if job.stopped { // stopped while we were checking the environment
		recMu.Unlock()
		cancel()
		return
	}
	if err := cmd.Start(); err != nil {
		cancel()
		job.setState("error", err.Error())
		scheduleRestartLocked(camID, job, 60*time.Second)
		recMu.Unlock()
		return
	}
	done := make(chan struct{})
	job.cancel, job.proc, job.done = cancel, cmd.Process, done
	job.startedAt = time.Now()
	job.setState("recording", "")
	recMu.Unlock()

	go func() {
		err := cmd.Wait()
		cancel()
		close(done)
		recMu.Lock()
		defer recMu.Unlock()
		if job.done == done {
			job.proc, job.cancel = nil, nil
		}
		if job.stopped {
			return
		}
		job.restarts++
		msg := stderr.get()
		if msg == "" {
			code := -1
			if cmd.ProcessState != nil {
				code = cmd.ProcessState.ExitCode()
			}
			_ = err
			msg = fmt.Sprintf("FFmpeg หยุดทำงาน (code %d)", code)
		}
		job.setState("error", msg)
		// 5 s, 10 s, 20 s ... up to 60 s between retries
		d := 5000 * (1 << uint(min(job.restarts-1, 4)))
		if d > 60000 {
			d = 60000
		}
		scheduleRestartLocked(camID, job, time.Duration(d)*time.Millisecond)
	}()
}

func scheduleRestartLocked(camID string, job *recJob, d time.Duration) {
	if job.timer != nil {
		job.timer.Stop()
	}
	if job.stopped {
		return
	}
	job.timer = time.AfterFunc(d, func() {
		recMu.Lock()
		cur := jobs[camID] == job
		recMu.Unlock()
		if cur {
			startJob(camID, job)
		}
	})
}

// stopJobLocked stops the job and returns the channel closed when its ffmpeg has exited (or nil).
func stopJobLocked(camID string) <-chan struct{} {
	job := jobs[camID]
	if job == nil {
		return nil
	}
	job.stopped = true
	if job.timer != nil {
		job.timer.Stop()
	}
	var done <-chan struct{}
	if job.cancel != nil {
		job.cancel() // SIGTERM (Windows: kill), then kill after the grace period
		done = job.done
	}
	delete(jobs, camID)
	return done
}

// SyncRecorders starts and stops recorders so that exactly the cameras in wanted are recorded
// (camera id -> stream and codec). Changed streams are restarted.
func SyncRecorders(wanted map[string]RecWant) {
	recMu.Lock()
	for camID, j := range jobs {
		w, ok := wanted[camID]
		if !ok || w.Src != j.src || w.Codec != j.codec {
			stopJobLocked(camID)
		}
	}
	var start []*recJob
	var ids []string
	for camID, w := range wanted {
		if _, ok := jobs[camID]; ok {
			continue
		}
		job := &recJob{src: w.Src, codec: w.Codec, state: "starting", since: nowMs()}
		jobs[camID] = job
		start = append(start, job)
		ids = append(ids, camID)
	}
	recMu.Unlock()
	for i, job := range start {
		startJob(ids[i], job)
	}
}

// LastFootage is when the newest file of a camera was last written (zero: no footage).
func LastFootage(camID string) time.Time {
	if files := listFiles(camID); len(files) > 0 {
		if st, err := os.Stat(filepath.Join(camDir(camID), files[len(files)-1])); err == nil {
			return st.ModTime()
		}
	}
	return time.Time{}
}

// Watchdog restarts a recorder that is "running" but has not written for 2 minutes. Call it every 30 s.
func Watchdog() {
	recMu.Lock()
	type item struct {
		id  string
		job *recJob
	}
	var list []item
	for id, job := range jobs {
		if job.proc != nil && time.Since(job.startedAt) >= 120*time.Second {
			list = append(list, item{id, job})
		}
	}
	recMu.Unlock()
	for _, it := range list {
		newest := LastFootage(it.id)
		recMu.Lock()
		if time.Since(newest) > 120*time.Second {
			if it.job.proc != nil {
				_ = it.job.proc.Kill()
			}
		} else if it.job.state == "recording" {
			it.job.restarts = 0
		}
		recMu.Unlock()
	}
}
