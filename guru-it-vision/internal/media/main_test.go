package media

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as fake ffmpeg and fake AI helper: when MEDIA_FAKE is set the process
// behaves like that tool instead of running tests (so tests need neither ffmpeg nor node).
func TestMain(m *testing.M) {
	switch os.Getenv("MEDIA_FAKE") {
	case "ffmpeg", "ffmpeg-exit", "ffmpeg-frames":
		fakeFFmpeg(os.Getenv("MEDIA_FAKE"))
		os.Exit(0)
	case "ai", "ai-fail":
		fakeAI(os.Getenv("MEDIA_FAKE") == "ai-fail")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeFFmpeg(mode string) {
	for _, a := range os.Args[1:] {
		if a == "-version" {
			fmt.Println("ffmpeg version fake")
			return
		}
	}
	last := os.Args[len(os.Args)-1]
	if d := os.Getenv("MEDIA_FAKE_ARGS"); d != "" {
		_ = os.WriteFile(d, []byte(strings.Join(os.Args[1:], "\n")), 0o644)
	}
	switch mode {
	case "ffmpeg-exit":
		fmt.Fprintln(os.Stderr, "boom: connection refused")
		os.Exit(3)
	case "ffmpeg-frames":
		// raw frames of the size in the scale= filter argument (max 20 per second)
		size := 416
		for _, a := range os.Args {
			if i := strings.Index(a, "scale="); i >= 0 {
				if n, err := strconv.Atoi(strings.SplitN(a[i+6:], ":", 2)[0]); err == nil {
					size = n
				}
			}
		}
		frame := make([]byte, size*size*3)
		for i := range frame {
			frame[i] = 50
		}
		frame[0] = 255 // the fake onnxruntime turns this into a confident person
		for {
			if _, err := os.Stdout.Write(frame); err != nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	// recorder: heartbeat file next to the "segments" until killed
	hb := filepath.Join(filepath.Dir(last), "heartbeat")
	for {
		_ = os.WriteFile(hb, []byte(time.Now().String()), 0o644)
		time.Sleep(50 * time.Millisecond)
	}
}

// fakeAI speaks the helper protocol: result objects carry the frame length in box[0] and the
// first byte / 255 as the score. A frame starting with byte 255 gets an error answer.
func fakeAI(fail bool) {
	out := bufio.NewWriter(os.Stdout)
	reply := func(v any) {
		b, _ := json.Marshal(v)
		out.Write(b)
		out.WriteByte('\n')
		out.Flush()
	}
	if fail {
		reply(map[string]any{"type": "failed", "error": "no model here"})
		os.Exit(1)
	}
	reply(map[string]any{"type": "ready"})
	in := bufio.NewReaderSize(os.Stdin, 1<<16)
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return // stdin closed: clean exit
		}
		var h struct {
			ID  int64 `json:"id"`
			Len int   `json:"len"`
		}
		if json.Unmarshal([]byte(line), &h) != nil {
			reply(map[string]any{"type": "result", "id": 0, "objects": []any{}, "error": "bad header"})
			continue
		}
		buf := make([]byte, h.Len)
		if _, err := io.ReadFull(in, buf); err != nil {
			return
		}
		if h.Len > 0 && buf[0] == 255 {
			reply(map[string]any{"type": "result", "id": h.ID, "objects": []any{}, "error": "boom"})
			continue
		}
		var score float64
		if h.Len > 0 {
			score = float64(buf[0]) / 255
		}
		reply(map[string]any{"type": "result", "id": h.ID, "objects": []any{
			map[string]any{"label": "person", "score": score, "box": []float64{float64(h.Len), 1, 2, 3}},
		}})
	}
}

// waitFor polls cond for up to d.
func waitFor(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
