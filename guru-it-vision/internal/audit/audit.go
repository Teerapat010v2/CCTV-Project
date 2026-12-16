// Package audit is the append-only JSON-lines audit log (rotates at ~5 MB, keeps audit.log.1).
package audit

import (
	"bufio"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"giv/internal/store"
)

const maxBytes = 5 * 1024 * 1024

var mu sync.Mutex

func file() string { return filepath.Join(store.DataDir, "audit.log") }

// Log writes one event; t (ISO time) is added first like the Node version.
func Log(event map[string]any) {
	// keep "t" first for readability: encode it by hand, then the rest
	rest, err := json.Marshal(event)
	if err != nil {
		return
	}
	line := `{"t":"` + time.Now().UTC().Format("2006-01-02T15:04:05.000Z") + `"`
	if len(rest) > 2 {
		line += "," + string(rest[1:])
	} else {
		line += "}"
	}
	mu.Lock()
	defer mu.Unlock()
	_ = os.MkdirAll(store.DataDir, 0o700)
	if st, err := os.Stat(file()); err == nil && st.Size() > maxBytes {
		_ = os.Rename(file(), file()+".1")
	}
	f, err := os.OpenFile(file(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		log.Println("[audit] write failed:", err)
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line + "\n")
}

func read(name string) []string {
	f, err := os.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// Tail returns up to limit entries, newest first.
func Tail(limit int) []map[string]any {
	mu.Lock()
	defer mu.Unlock()
	lines := read(file())
	if len(lines) < limit {
		lines = append(read(file()+".1"), lines...)
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	out := make([]map[string]any, 0, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		var m map[string]any
		if json.Unmarshal([]byte(lines[i]), &m) == nil {
			out = append(out, m)
		}
	}
	return out
}
