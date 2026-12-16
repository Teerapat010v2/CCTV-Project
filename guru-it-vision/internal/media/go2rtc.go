package media

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Keeps go2rtc's stream list in step with our devices through go2rtc's local HTTP API
// (port of server/go2rtc.js).

// BASE is GIV_GO2RTC_URL, or http://127.0.0.1:11984 (no trailing slash). Tests may overwrite it.
var BASE = strings.TrimRight(envOr("GIV_GO2RTC_URL", "http://127.0.0.1:11984"), "/")

const streamPrefix = "cam_"

var (
	g2Mu    sync.Mutex // serialises syncs
	applied = map[string]string{}
	g2HTTP  = &http.Client{}
)

// encodeURIComponent mirrors JavaScript (space = %20, so it is safe inside a query string).
func encodeURIComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func g2Call(method, path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, BASE+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := g2HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		if len(body) > 120 {
			body = body[:120]
		}
		short := path
		if i := strings.Index(short, "&src="); i >= 0 {
			short = short[:i]
		}
		return nil, fmt.Errorf("%s %s -> %d %s", method, short, res.StatusCode, body)
	}
	return body, nil
}

func listStreams() (map[string]any, error) {
	b, err := g2Call("GET", "/api/streams")
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// Alive reports whether go2rtc answers its stream list.
func Alive() bool {
	_, err := listStreams()
	return err == nil
}

func srcQuery(src []string) string {
	var sb strings.Builder
	for _, s := range src {
		sb.WriteString("&src=" + encodeURIComponent(s))
	}
	return sb.String()
}

func doSync(desired map[string][]string) {
	existing, err := listStreams()
	if err != nil {
		log.Printf("[go2rtc] sync failed: %v", err)
		return
	}
	for name := range existing {
		if _, ok := desired[name]; strings.HasPrefix(name, streamPrefix) && !ok {
			if _, err := g2Call("DELETE", "/api/streams?src="+encodeURIComponent(name)); err != nil {
				log.Printf("[go2rtc] %v", err)
			}
			delete(applied, name)
		}
	}
	for name, src := range desired {
		q := srcQuery(src)
		_, have := existing[name]
		if have && applied[name] == q {
			continue
		}
		err := func() error {
			if have {
				if _, err := g2Call("DELETE", "/api/streams?src="+encodeURIComponent(name)); err != nil {
					return err
				}
			}
			_, err := g2Call("PUT", "/api/streams?name="+encodeURIComponent(name)+q)
			return err
		}()
		if err == nil {
			applied[name] = q
			continue
		}
		// go2rtc may create the stream but fail to persist its config; accept it if it now exists.
		if now, e2 := listStreams(); e2 == nil {
			if _, ok := now[name]; ok {
				applied[name] = q
				continue
			}
		}
		log.Printf("[go2rtc] %v", err)
	}
}

// SyncStreams makes go2rtc's "cam_*" streams equal to desired (stream name -> one or several
// sources). Calls are serialised; it returns when the sync is done. Errors are logged, not returned.
func SyncStreams(desired map[string][]string) {
	g2Mu.Lock()
	defer g2Mu.Unlock()
	doSync(desired)
}
