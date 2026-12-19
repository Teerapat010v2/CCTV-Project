package media

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------- availability

func modelPath() string {
	if v := os.Getenv("GIV_AI_MODEL"); v != "" {
		return v
	}
	return filepath.Join(AIDir, profiles[profile].File)
}

func profileInstalled(name string) bool {
	_, err := os.Stat(filepath.Join(AIDir, profiles[name].File))
	return err == nil
}

type aiPaths struct{ node, script, model string }

func findHelperScript() string {
	cands := []string{os.Getenv("GIV_AI_HELPER"), filepath.Join(AIDir, "helper.js")}
	if exe, err := os.Executable(); err == nil {
		cands = append(cands, filepath.Join(filepath.Dir(exe), "ai", "helper.js"))
	}
	if wd, err := os.Getwd(); err == nil {
		cands = append(cands, filepath.Join(wd, "ai", "helper.js"))
	}
	for _, c := range cands {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// aiLocate checks everything the AI needs: node, ai/helper.js, onnxruntime-node and the model.
func aiLocate() (aiPaths, bool) {
	node, ok := lookNode(AIDir)
	if !ok {
		return aiPaths{}, false
	}
	script := findHelperScript()
	if script == "" {
		return aiPaths{}, false
	}
	if st, err := os.Stat(filepath.Join(AIDir, "node_modules", "onnxruntime-node")); err != nil || !st.IsDir() {
		return aiPaths{}, false
	}
	model := modelPath()
	if _, err := os.Stat(model); err != nil {
		return aiPaths{}, false
	}
	return aiPaths{node, script, model}, true
}

func aiAvailable() bool { _, ok := aiLocate(); return ok }

// ---------------------------------------------------------------- helper process

func startHelperLocked() {
	if helper != nil || failure != "" || time.Now().Before(helperRetryAt) {
		return
	}
	p, ok := aiLocate()
	if !ok {
		return
	}
	args := []string{p.script, "--model", p.model, "--size", strconv.Itoa(curSize),
		"--threads", strconv.Itoa(aiThread), "--min-score", strconv.FormatFloat(aiScore, 'g', -1, 64), "--ai-dir", AIDir}
	c, err := startAIClient(parentCtx(), p.node, args, nil, aiEvents{
		onReady: onHelperReady, onFailed: onHelperFailed, onResult: onHelperResult, onExit: onHelperExit,
	})
	if err != nil {
		helperRetryAt = time.Now().Add(5 * time.Second)
		log.Printf("[detect] cannot start the AI helper: %v", err)
		return
	}
	helper, helperReady = c, false
}

func onHelperReady(c *aiClient) {
	dmu.Lock()
	defer dmu.Unlock()
	if helper != c {
		return
	}
	helperReady = true
	nextLocked()
}

func onHelperFailed(c *aiClient, msg string) {
	dmu.Lock()
	defer dmu.Unlock()
	if helper != c {
		return
	}
	failure = msg
	log.Printf("[detect] %s", msg)
}

func onHelperExit(c *aiClient) {
	dmu.Lock()
	defer dmu.Unlock()
	if helper != c {
		return
	}
	helper, helperReady = nil, false
	if busy != nil {
		if busy.timer != nil {
			busy.timer.Stop()
		}
		busy = nil
	}
	if failure == "" {
		if m := c.stderr.get(); m != "" {
			log.Printf("[detect] AI helper stopped: %s", m)
		}
		helperRetryAt = time.Now().Add(5 * time.Second)
	}
}

// stopHelperLocked detaches the helper and asks it to finish its job and release the model.
func stopHelperLocked() <-chan struct{} {
	if helper == nil {
		return nil
	}
	c := helper
	helper, helperReady = nil, false
	if busy != nil && busy.timer != nil {
		busy.timer.Stop()
	}
	busy = nil
	c.stop(10 * time.Second)
	return c.done
}

func nextLocked() {
	if !helperReady || busy != nil || helper == nil {
		return
	}
	var key string
	var item frameItem
	for {
		k, ok := pend.pick()
		if !ok {
			return
		}
		it := pend.m[k]
		pend.del(k)
		if it.size != curSize { // a frame from before a profile switch
			continue
		}
		key, item = k, it
		break
	}
	seq++
	job := &detJob{id: seq, camID: strings.TrimPrefix(key, "live:"), live: strings.HasPrefix(key, "live:"), item: item, started: time.Now()}
	busy = job
	stats.Analysed++
	h := helper
	job.timer = time.AfterFunc(jobTimeout, func() {
		dmu.Lock()
		stuck := busy == job && helper == h
		dmu.Unlock()
		if stuck {
			log.Printf("[detect] the AI helper did not answer, restarting it")
			h.kill()
		}
	})
	go func() {
		if err := h.send(job.id, item.frame); err != nil {
			h.kill()
		}
	}()
}

func onHelperResult(c *aiClient, id int64, objs []Object, errMsg string) {
	dmu.Lock()
	if helper != c {
		dmu.Unlock()
		return
	}
	job := busy
	busy = nil
	if job != nil && job.timer != nil {
		job.timer.Stop()
	}
	var listeners []func(any)
	if job != nil && job.id == id {
		stats.LastMs = time.Since(job.started).Milliseconds()
		if stats.AvgMs != 0 {
			stats.AvgMs = stats.AvgMs*0.8 + float64(stats.LastMs)*0.2
		} else {
			stats.AvgMs = float64(stats.LastMs)
		}
		if job.live {
			if s := liveSessions[job.camID]; s != nil {
				for _, fn := range s.listeners {
					listeners = append(listeners, fn)
				}
			}
		}
	} else {
		job = nil
	}
	nextLocked()
	dmu.Unlock()
	if errMsg != "" {
		log.Printf("[detect] inference error: %s", errMsg)
	}
	if job == nil {
		return
	}
	if job.live {
		publish(listeners, job.camID, objs, job.item.frame, job.item.size, job.item.zoom)
	} else {
		handle(job.camID, job.item.frame, objs, job.item.at, job.item.size, job.item.zoom)
	}
}
