package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type aiRecorder struct {
	mu      sync.Mutex
	ready   chan struct{}
	failed  chan string
	results chan aiResult
	exited  chan struct{}
}

type aiResult struct {
	id   int64
	objs []Object
	err  string
}

func newAIRecorder() (*aiRecorder, aiEvents) {
	r := &aiRecorder{ready: make(chan struct{}, 1), failed: make(chan string, 1), results: make(chan aiResult, 64), exited: make(chan struct{}, 1)}
	return r, aiEvents{
		onReady:  func(*aiClient) { r.ready <- struct{}{} },
		onFailed: func(_ *aiClient, e string) { r.failed <- e },
		onResult: func(_ *aiClient, id int64, o []Object, e string) { r.results <- aiResult{id, o, e} },
		onExit:   func(*aiClient) { r.exited <- struct{}{} },
	}
}

func recv[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func TestAIClientFraming(t *testing.T) {
	rec, ev := newAIRecorder()
	c, err := startAIClient(context.Background(), os.Args[0], nil, []string{"MEDIA_FAKE=ai"}, ev)
	if err != nil {
		t.Fatal(err)
	}
	defer c.kill()
	recv(t, rec.ready, "ready")

	// one request at a time, ids echoed, frame bytes arrive whole (first byte -> score, length -> box[0])
	for i, n := range []int{1, 7, 1000, 416 * 416 * 3, 640 * 640 * 3, 0} {
		frame := make([]byte, n)
		if n > 0 {
			frame[0] = byte(51 * (i%5 + 1)) // 51..255 -> but 255 means error, avoided below
			if frame[0] == 255 {
				frame[0] = 254
			}
		}
		if err := c.send(int64(100+i), frame); err != nil {
			t.Fatal(err)
		}
		r := recv(t, rec.results, "result")
		if r.id != int64(100+i) || r.err != "" || len(r.objs) != 1 {
			t.Fatalf("result %d = %+v", i, r)
		}
		o := r.objs[0]
		if o.Label != "person" || o.Box[0] != float64(n) || o.Box[1] != 1 || o.Box[3] != 3 {
			t.Errorf("object = %+v", o)
		}
		if n > 0 && (o.Score < 0.19 || o.Score > 0.999) {
			t.Errorf("score = %v", o.Score)
		}
	}
	// an error answer keeps the protocol in step
	bad := make([]byte, 10)
	bad[0] = 255
	c.send(7, bad)
	if r := recv(t, rec.results, "error result"); r.id != 7 || r.err != "boom" || len(r.objs) != 0 {
		t.Errorf("error result = %+v", r)
	}
	c.send(8, make([]byte, 10))
	if r := recv(t, rec.results, "next result"); r.id != 8 || r.err != "" {
		t.Errorf("result after error = %+v", r)
	}

	// clean shutdown: closing stdin ends the helper by itself (no kill needed)
	c.stop(time.Minute)
	recv(t, rec.exited, "exit")
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		t.Fatal("done not closed")
	}
	if err := c.send(9, []byte{1}); err == nil {
		t.Error("send after exit must fail")
	}
}

func TestAIClientFailed(t *testing.T) {
	rec, ev := newAIRecorder()
	c, err := startAIClient(context.Background(), os.Args[0], nil, []string{"MEDIA_FAKE=ai-fail"}, ev)
	if err != nil {
		t.Fatal(err)
	}
	if msg := recv(t, rec.failed, "failed"); msg != "no model here" {
		t.Errorf("failed = %q", msg)
	}
	recv(t, rec.exited, "exit")
	<-c.done
}

func TestAIClientKilledWithContext(t *testing.T) {
	rec, ev := newAIRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	c, err := startAIClient(ctx, os.Args[0], nil, []string{"MEDIA_FAKE=ai"}, ev)
	if err != nil {
		t.Fatal(err)
	}
	recv(t, rec.ready, "ready")
	cancel()
	recv(t, rec.exited, "exit after context cancel")
	<-c.done
}

func TestAIClientStopKillsAfterGrace(t *testing.T) {
	// a helper that ignores stdin closing: killed after the grace period
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	rec, ev := newAIRecorder()
	c, err := startAIClient(context.Background(), "sleep", []string{"30"}, nil, ev)
	if err != nil {
		t.Skip("no sleep binary")
	}
	c.stop(200 * time.Millisecond)
	recv(t, rec.exited, "kill after grace")
}

func TestAIClientStartError(t *testing.T) {
	_, ev := newAIRecorder()
	if _, err := startAIClient(context.Background(), "definitely-not-a-binary-xyz", nil, nil, ev); err == nil {
		t.Fatal("expected an error")
	}
}

// ---------------------------------------------------------------- Node helper (ai/helper.js)

const fakeORT = `
'use strict';
const fs = require('node:fs');
const path = require('node:path');
class Tensor { constructor(type, data, dims) { this.type = type; this.data = data; this.dims = dims; } }
module.exports = {
  Tensor,
  InferenceSession: {
    async create(model, opts) {
      if (!fs.existsSync(model)) throw new Error('model missing: ' + model);
      return {
        inputNames: ['images'], outputNames: ['output'],
        async run(feeds) {
          const t = feeds.images;
          const size = t.dims[2];
          const rows = (size/8)**2 + (size/16)**2 + (size/32)**2;
          const px = size * size;
          const data = new Float32Array(rows * 85);
          // row 0: a person box [-16,-36,24,44] whose score tells which channel planes were fed
          data[0] = 0.5; data[1] = 0.5; data[2] = Math.log(5); data[3] = Math.log(10); data[4] = 0.9;
          data[5] = t.data[0] / 255;            // blue plane, first pixel
          // a duplicate box (suppressed by NMS) and a class we do not keep (tv = 62)
          data[85 + 0] = 0.5; data[85 + 1] = 0.5; data[85 + 2] = Math.log(5); data[85 + 3] = Math.log(10); data[85 + 4] = 0.9; data[85 + 5] = 0.6;
          data[170 + 4] = 0.9; data[170 + 5 + 62] = 0.9;
          // second object: a car in the stride-16 grid, cell 0 (row index (size/8)^2)
          const r2 = (size / 8) ** 2 * 85;
          data[r2] = 0.5; data[r2 + 1] = 0.5; data[r2 + 2] = Math.log(2); data[r2 + 3] = Math.log(2); data[r2 + 4] = 0.8; data[r2 + 5 + 2] = 0.9;
          if (t.data.length !== 3 * px || t.data[px + 0] !== t.data[0] * 0 + t.data[px + 0]) throw new Error('bad tensor');
          return { output: { data } };
        },
        async release() { fs.writeFileSync(path.join(__dirname, '..', '..', 'released.txt'), 'yes'); },
      };
    },
  },
};
`

func nodeAvailable(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	return p
}

func helperScript(t *testing.T) string {
	t.Helper()
	p, _ := filepath.Abs(filepath.Join("..", "..", "ai", "helper.js"))
	if _, err := os.Stat(p); err != nil {
		t.Skip("ai/helper.js not found")
	}
	return p
}

func TestNodeHelperWithFakeOnnxRuntime(t *testing.T) {
	node, script := nodeAvailable(t), helperScript(t)
	aiDir := t.TempDir()
	mod := filepath.Join(aiDir, "node_modules", "onnxruntime-node")
	os.MkdirAll(mod, 0o755)
	os.WriteFile(filepath.Join(mod, "index.js"), []byte(fakeORT), 0o644)
	model := filepath.Join(aiDir, "m.onnx")
	os.WriteFile(model, []byte("x"), 0o644)

	rec, ev := newAIRecorder()
	c, err := startAIClient(context.Background(), node, []string{script, "--model", model, "--size", "416", "--threads", "1", "--min-score", "0.45", "--ai-dir", aiDir}, nil, ev)
	if err != nil {
		t.Fatal(err)
	}
	defer c.kill()
	recv(t, rec.ready, "node helper ready")

	frame := make([]byte, 416*416*3)
	frame[0] = 255 // first pixel blue = 255 -> person score 0.9
	// several requests back to back from a goroutine: each waits for its answer, like detect.go does
	for id := int64(1); id <= 3; id++ {
		if err := c.send(id, frame); err != nil {
			t.Fatal(err)
		}
		r := recv(t, rec.results, "node result")
		if r.id != id || r.err != "" {
			t.Fatalf("result = %+v", r)
		}
		if len(r.objs) != 2 {
			t.Fatalf("objects = %+v (want person + car, duplicates and unkept classes dropped)", r.objs)
		}
		p, car := r.objs[0], r.objs[1]
		if p.Label != "person" || car.Label != "car" || p.Score < 0.89 || p.Score > 0.91 {
			t.Fatalf("objects = %+v", r.objs)
		}
		// row 0 is cell (0,0) of stride 8: cx=(0.5)*8=4 cy=4 w=5*8=40 h=10*8=80
		want := [4]float64{-16, -36, 24, 44}
		for i := range want {
			if d := p.Box[i] - want[i]; d > 0.001 || d < -0.001 {
				t.Fatalf("person box = %v", p.Box)
			}
		}
	}
	// a frame of the wrong length is answered with an error, the helper keeps going
	if err := c.send(50, make([]byte, 100)); err != nil {
		t.Fatal(err)
	}
	if r := recv(t, rec.results, "error result"); r.id != 50 || !strings.Contains(r.err, "expected") {
		t.Errorf("wrong-size result = %+v", r)
	}
	frame[0] = 0
	c.send(51, frame)
	if r := recv(t, rec.results, "result"); r.id != 51 || r.err != "" || len(r.objs) == 0 || r.objs[0].Score > 0.8 { // the first-pixel person lost its score
		t.Errorf("after error = %+v", r)
	}
	// big requests do not deadlock (1.2 MB frames, 640 model size mismatch -> error answers)
	big := make([]byte, 640*640*3)
	c.send(52, big)
	if r := recv(t, rec.results, "big result"); r.id != 52 || r.err == "" {
		t.Errorf("big = %+v", r)
	}
	// closing stdin releases the session and exits on its own
	c.stop(time.Minute)
	recv(t, rec.exited, "exit")
	if _, err := os.Stat(filepath.Join(aiDir, "node_modules", "..", "released.txt")); err != nil {
		// fakeORT writes next to ../.. of onnxruntime-node/index.js = aiDir/node_modules/.. = aiDir
		t.Errorf("session was not released before exit: %v", err)
	}
}

func TestNodeHelperFailsCleanly(t *testing.T) {
	node, script := nodeAvailable(t), helperScript(t)
	aiDir := t.TempDir() // no onnxruntime-node here
	rec, ev := newAIRecorder()
	c, err := startAIClient(context.Background(), node, []string{script, "--model", filepath.Join(aiDir, "none.onnx"), "--size", "416", "--ai-dir", aiDir}, nil, ev)
	if err != nil {
		t.Fatal(err)
	}
	msg := recv(t, rec.failed, "failed")
	if msg == "" {
		t.Error("failed without a message")
	}
	recv(t, rec.exited, "exit")
	<-c.done
}

func TestNodeHelperRealOnnxSmoke(t *testing.T) {
	node, script := nodeAvailable(t), helperScript(t)
	aiDir := AIDir
	if _, err := os.Stat(filepath.Join(aiDir, "node_modules", "onnxruntime-node")); err != nil {
		t.Skip("onnxruntime-node is not installed")
	}
	model := filepath.Join(aiDir, "yolox_tiny.onnx")
	if _, err := os.Stat(model); err != nil {
		t.Skip("model not installed")
	}
	rec, ev := newAIRecorder()
	c, err := startAIClient(context.Background(), node, []string{script, "--model", model, "--size", "416", "--ai-dir", aiDir}, nil, ev)
	if err != nil {
		t.Fatal(err)
	}
	defer c.kill()
	select {
	case <-rec.ready:
	case m := <-rec.failed:
		t.Fatalf("helper failed: %s", m)
	case <-time.After(60 * time.Second):
		t.Fatal("timeout")
	}
	grey := make([]byte, 416*416*3)
	for i := range grey {
		grey[i] = 114
	}
	c.send(1, grey)
	if r := recv(t, rec.results, "result"); r.err != "" {
		t.Errorf("inference error: %s", r.err)
	}
	c.stop(10 * time.Second)
	recv(t, rec.exited, "exit")
}
