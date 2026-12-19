// Package media records, indexes and analyses camera streams: ffmpeg segment recorders, detection
// events, the go2rtc stream list, the live-stream warmer and the AI detector.
//
// NVR-style continuous recording (port of server/recorder.js):
//   - One ffmpeg per camera channel copies the stream (no re-encoding) into 5-minute MP4 files:
//     <RecDir>/<camera>/<YYYYMMDD-HHMMSS>.mp4 (UTC start time).
//   - ffmpeg reads from go2rtc's local RTSP re-stream, so no camera password is in a process list.
//   - Crashed or stalled recorders restart; old footage is deleted after the retention period and
//     the oldest footage is overwritten when the disk is nearly full.
package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Configuration (environment, like the Node version). Tests may overwrite these variables.
var (
	// RecDir is GIV_REC_DIR, or ./recordings.
	RecDir = envOr("GIV_REC_DIR", func() string { d, _ := filepath.Abs("recordings"); return d }())
	// FFMPEG is GIV_FFMPEG, or "ffmpeg" (looked up in PATH).
	FFMPEG = envOr("GIV_FFMPEG", "ffmpeg")
	// RTSPBase is GIV_RTSP_URL (go2rtc's RTSP re-stream), without trailing slashes.
	RTSPBase = strings.TrimRight(envOr("GIV_RTSP_URL", "rtsp://127.0.0.1:18554"), "/")
	// AllowRootDisk is GIV_REC_ALLOW_ROOT_DISK=1: allow recording on the operating system's disk.
	AllowRootDisk = os.Getenv("GIV_REC_ALLOW_ROOT_DISK") == "1"
)

const (
	// SegmentSec is the length of one recorded file.
	SegmentSec = 300
	// DefaultReserveBytes is the minimum free space kept by CleanupRecordings (10 GiB).
	DefaultReserveBytes int64 = 10 << 30
)

var (
	fileRE = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})-(\d{2})(\d{2})(\d{2})\.mp4$`)
	// CamRE matches valid camera channel ids (guards every file path built from a camera id).
	CamRE = regexp.MustCompile(`^cam_[a-f0-9]{8}_\d{1,2}$`)
)

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// ---------------------------------------------------------------- shared process helpers

var (
	rootMu  sync.Mutex
	rootCtx = context.Background()
)

// SetContext sets the parent context of every ffmpeg / helper child started afterwards. When it
// ends, the children are killed. Call it once at start-up (default: context.Background()).
func SetContext(ctx context.Context) {
	rootMu.Lock()
	rootCtx = ctx
	rootMu.Unlock()
}

func parentCtx() context.Context {
	rootMu.Lock()
	defer rootMu.Unlock()
	return rootCtx
}

// ffmpegCmd builds an ffmpeg command bound to ctx. On cancel it sends SIGTERM first when graceful
// (Linux/macOS; Windows has no SIGTERM and is killed), then kills after a grace period.
func ffmpegCmd(ctx context.Context, graceful bool, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, FFMPEG, args...)
	cmd.Env = append(os.Environ(), "TZ=UTC")
	if graceful && runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 4 * time.Second
	} else {
		cmd.Cancel = func() error { return cmd.Process.Kill() }
		cmd.WaitDelay = 2 * time.Second
	}
	return cmd
}

var (
	ffmpegMu  sync.Mutex
	ffmpegOK  *bool
	ffmpegFor string
)

// FFmpegAvailable runs `ffmpeg -version` once (cached) and reports whether it works.
func FFmpegAvailable() bool {
	ffmpegMu.Lock()
	defer ffmpegMu.Unlock()
	if ffmpegOK == nil || ffmpegFor != FFMPEG {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ok := exec.CommandContext(ctx, FFMPEG, "-version").Run() == nil
		ffmpegOK, ffmpegFor = &ok, FFMPEG
	}
	return *ffmpegOK
}

func resetFFmpegCache() {
	ffmpegMu.Lock()
	ffmpegOK = nil
	ffmpegMu.Unlock()
}

// ---------------------------------------------------------------- environment checks

// DiskCheck is the answer of diskCheck: may we record here?
type DiskCheck struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

// onSystemDisk: is dir on the disk the operating system lives on?
func onSystemDisk(dir string) bool {
	if runtime.GOOS == "windows" {
		abs, _ := filepath.Abs(dir)
		sys := envOr("SystemDrive", "C:")
		return strings.EqualFold(filepath.VolumeName(abs), filepath.VolumeName(sys+`\`))
	}
	same, _ := onSameDeviceAsRoot(dir)
	return same
}

func diskCheck() DiskCheck {
	if err := os.MkdirAll(RecDir, 0o755); err != nil || !writable(RecDir) {
		return DiskCheck{Reason: fmt.Sprintf("เขียนโฟลเดอร์บันทึก %s ไม่ได้", RecDir)}
	}
	if !AllowRootDisk && onSystemDisk(RecDir) {
		return DiskCheck{Reason: "ยังไม่ได้ต่อฮาร์ดดิสก์สำหรับบันทึก (โฟลเดอร์บันทึกอยู่บนดิสก์ระบบ) — ระบบจะไม่บันทึกเพื่อป้องกันดิสก์ระบบเต็ม"}
	}
	return DiskCheck{OK: true}
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".giv-w-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// DiskSpaceInfo is the size of the recording disk in bytes.
type DiskSpaceInfo struct {
	Total int64 `json:"total"`
	Free  int64 `json:"free"`
}

// diskSpaceFn is replaceable in tests.
var diskSpaceFn = func() DiskSpaceInfo {
	t, f, err := statDisk(RecDir)
	if err != nil {
		return DiskSpaceInfo{}
	}
	return DiskSpaceInfo{Total: int64(t), Free: int64(f)}
}

// DiskSpace returns total and free bytes of the recording disk ({0,0} if unknown).
func DiskSpace() DiskSpaceInfo { return diskSpaceFn() }
