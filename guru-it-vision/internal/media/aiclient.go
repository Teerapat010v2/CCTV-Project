package media

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// Object is one detected object: label, score 0..1 and a box [x1,y1,x2,y2] in pixels of the
// SIZE x SIZE model input (same shape as the Node worker's results).
type Object struct {
	Label string     `json:"label"`
	Score float64    `json:"score"`
	Box   [4]float64 `json:"box"`
}

// aiEvents are the callbacks of an aiClient. They run on the client's reader goroutine.
type aiEvents struct {
	onReady  func(c *aiClient)
	onFailed func(c *aiClient, err string)
	onResult func(c *aiClient, id int64, objs []Object, errMsg string)
	onExit   func(c *aiClient)
}

// aiClient talks to the Node inference helper (ai/helper.js) over stdin/stdout:
//
//	request:  {"id":N,"len":BYTES}\n + BYTES raw frame bytes
//	answers:  {"type":"ready"} | {"type":"failed","error":..} | {"type":"result","id":N,"objects":[..],"error":..}
type aiClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	cancel context.CancelFunc
	ev     aiEvents
	wmu    sync.Mutex
	done   chan struct{} // closed after the process exited and onExit returned
	stderr *lastLineWriter
}

// startAIClient launches bin with args. The child is killed when ctx ends.
func startAIClient(ctx context.Context, bin string, args, env []string, ev aiEvents) (*aiClient, error) {
	cctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Cancel = func() error { return cmd.Process.Kill() }
	cmd.WaitDelay = 2 * time.Second
	c := &aiClient{cmd: cmd, cancel: cancel, ev: ev, done: make(chan struct{}), stderr: &lastLineWriter{}}
	cmd.Stderr = c.stderr
	var err error
	if c.stdin, err = cmd.StdinPipe(); err != nil {
		cancel()
		return nil, err
	}
	if c.stdout, err = cmd.StdoutPipe(); err != nil {
		cancel()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	go c.readLoop()
	return c, nil
}

func (c *aiClient) readLoop() {
	r := bufio.NewReaderSize(c.stdout, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			c.handleLine(line)
		}
		if err != nil {
			break
		}
	}
	_ = c.cmd.Wait()
	c.cancel()
	if c.ev.onExit != nil {
		c.ev.onExit(c)
	}
	close(c.done)
}

func (c *aiClient) handleLine(line []byte) {
	var m struct {
		Type    string   `json:"type"`
		ID      int64    `json:"id"`
		Error   string   `json:"error"`
		Objects []Object `json:"objects"`
	}
	if json.Unmarshal(line, &m) != nil {
		return // stray output
	}
	switch m.Type {
	case "ready":
		if c.ev.onReady != nil {
			c.ev.onReady(c)
		}
	case "failed":
		if c.ev.onFailed != nil {
			c.ev.onFailed(c, m.Error)
		}
	case "result":
		if c.ev.onResult != nil {
			c.ev.onResult(c, m.ID, m.Objects, m.Error)
		}
	}
}

// send writes one request. It blocks while the helper is not reading (backpressure).
func (c *aiClient) send(id int64, frame []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := fmt.Fprintf(c.stdin, "{\"id\":%d,\"len\":%d}\n", id, len(frame)); err != nil {
		return err
	}
	_, err := c.stdin.Write(frame)
	return err
}

// stop asks the helper to finish its running job, release the model and exit (stdin closed). If it
// has not exited after grace it is killed. It does not block; wait on c.done to wait for the exit.
func (c *aiClient) stop(grace time.Duration) {
	go func() {
		c.wmu.Lock() // not in the middle of a request
		_ = c.stdin.Close()
		c.wmu.Unlock()
	}()
	time.AfterFunc(grace, c.kill)
}

// kill terminates the process immediately.
func (c *aiClient) kill() { c.cancel() }

// lookNode finds node: GIV_NODE, the installer's bundled runtime next to the ai dir, then PATH.
func lookNode(aiDir string) (string, bool) {
	if v := os.Getenv("GIV_NODE"); v != "" {
		if _, err := os.Stat(v); err == nil {
			return v, true
		}
	}
	exe := "node"
	if isWindows() {
		exe = "node.exe"
	}
	bundled := []string{
		aiDir + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "runtime" + string(os.PathSeparator) + "node" + string(os.PathSeparator) + "bin" + string(os.PathSeparator) + exe,
		aiDir + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "runtime" + string(os.PathSeparator) + "node" + string(os.PathSeparator) + exe,
	}
	for _, p := range bundled {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	if p, err := exec.LookPath("node"); err == nil {
		return p, true
	}
	return "", false
}

func isWindows() bool { return runtime.GOOS == "windows" }
