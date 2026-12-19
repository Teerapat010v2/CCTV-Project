package media

import (
	"context"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- state

type track struct {
	label string
	box   [4]float64
	seen  int64
}

type detCam struct {
	src       string
	size      int
	cancel    context.CancelFunc
	tracks    []*track
	grid      [gridN * gridN]byte
	hasGrid   bool
	zoom      *rect     // what the running ffmpeg shows (nil = the whole SD picture)
	run       runHolder // lets SetZones restart ffmpeg
	lastLook  int64
	lastFrame int64
}

type frameItem struct {
	frame []byte
	at    int64
	size  int
	zoom  *rect // the frame shows only this part of the camera picture
}

type detJob struct {
	id      int64
	camID   string
	live    bool
	item    frameItem
	started time.Time
	timer   *time.Timer
}

// pendingQ keeps the latest frame per key in first-insertion order (like a JS Map).
type pendingQ struct {
	keys []string
	m    map[string]frameItem
}

func (q *pendingQ) set(k string, v frameItem) {
	if q.m == nil {
		q.m = map[string]frameItem{}
	}
	if _, ok := q.m[k]; !ok {
		q.keys = append(q.keys, k)
	}
	q.m[k] = v
}

func (q *pendingQ) del(k string) {
	if _, ok := q.m[k]; !ok {
		return
	}
	delete(q.m, k)
	for i, x := range q.keys {
		if x == k {
			q.keys = append(q.keys[:i], q.keys[i+1:]...)
			break
		}
	}
}

func (q *pendingQ) clear() { q.keys, q.m = nil, nil }

// pick returns the next key: someone watching live goes first.
func (q *pendingQ) pick() (string, bool) {
	for _, k := range q.keys {
		if strings.HasPrefix(k, "live:") {
			return k, true
		}
	}
	if len(q.keys) > 0 {
		return q.keys[0], true
	}
	return "", false
}

type detStats struct {
	Frames   int64   `json:"frames"`
	Analysed int64   `json:"analysed"`
	Events   int64   `json:"events"`
	LastMs   int64   `json:"lastMs"`
	AvgMs    float64 `json:"avgMs"`
}

type runHolder struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (h *runHolder) set(c context.CancelFunc) { h.mu.Lock(); h.cancel = c; h.mu.Unlock() }
func (h *runHolder) kill() {
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
	}
	h.mu.Unlock()
}

type liveSession struct {
	src       string
	listeners map[int]func(any)
	nextID    int
	cancel    context.CancelFunc
	run       runHolder
	zoom      *rect
}

var (
	dmu           sync.Mutex
	profile       = "balanced"
	curSize       = profiles["balanced"].Size
	cams          = map[string]*detCam{}
	liveSessions  = map[string]*liveSession{}
	helper        *aiClient
	helperReady   bool
	helperRetryAt time.Time
	failure       string
	busy          *detJob
	pend          pendingQ
	seq           int64
	stats         detStats
	detWG         sync.WaitGroup
	thumbWG       sync.WaitGroup

	// saveThumbFn writes the snapshot of an event (replaceable in tests).
	saveThumbFn = saveThumb
)
