package media

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Object detection for every camera that has it switched on (port of server/detect.js).
//   - One light ffmpeg per camera decodes only the key frames of the SD stream (little CPU).
//   - The AI runs only when the picture changed (motion), one frame at a time.
//   - An object that stays in place (a parked car) makes one event, not one per frame.
//
// Inference runs in a Node helper process (ai/helper.js, onnxruntime-node); everything else is Go.

// ---------------------------------------------------------------- configuration

type profileDef struct {
	File string
	Size int
}

// Four speed/accuracy levels, all YOLOX (Apache-2.0, trained on the public COCO dataset).
var (
	profileOrder = []string{"fast", "balanced", "accurate", "best"}
	profiles     = map[string]profileDef{
		"fast":     {"yolox_nano.onnx", 416},
		"balanced": {"yolox_tiny.onnx", 416},
		"accurate": {"yolox_s.onnx", 640},
		"best":     {"yolox_m.onnx", 640},
	}
)

func envNum(k string, def float64) float64 {
	if v, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(k)), 64); err == nil && v != 0 && !math.IsNaN(v) {
		return v
	}
	return def
}

func defaultAIDir() string {
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), "ai")
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	d, _ := filepath.Abs("ai")
	return d
}

var (
	// AIDir is GIV_AI_DIR (models and node_modules/onnxruntime-node live here), or <exe dir>/ai, or ./ai.
	AIDir    = envOr("GIV_AI_DIR", defaultAIDir())
	minConf  = envNum("GIV_AI_MIN_CONF", 0.5)  // below this the AI is guessing
	maxArea  = envNum("GIV_AI_MAX_AREA", 0.35) // a box covering more of the picture than this is a mistake
	maxLive  = int(envNum("GIV_AI_LIVE_MAX", 2))
	liveFPS  = envNum("GIV_AI_LIVE_FPS", 10)
	aiThread = int(envNum("GIV_AI_THREADS", 2))
	aiScore  = envNum("GIV_AI_SCORE", 0.45)
)

const (
	minGapMs   = 1000  // at most one frame per second per camera
	forceMs    = 60000 // look at least once a minute even without motion
	forgetMs   = 90000 // an object unseen this long counts as new when it returns
	jobTimeout = 60 * time.Second
	gridN      = 52
)
