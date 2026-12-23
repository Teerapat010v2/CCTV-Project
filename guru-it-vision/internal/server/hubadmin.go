package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"giv/internal/audit"
	"giv/internal/hub"
	"giv/internal/store"
)

func auditTail(limit int) []map[string]any { return audit.Tail(limit) }

// hubAdminAPI: joining a hub, the all-sites overview, software update (admin).
func (s *Server) hubAdminAPI(w http.ResponseWriter, r *http.Request, p, m string, me *Principal, who store.Obj) (bool, error) {
	switch {
	case p == "/api/connect" && m == "GET":
		out := store.Obj{"hub": "", "name": ""}
		if h, ok := store.Settings()["hub"].(map[string]any); ok {
			out["hub"], out["name"] = store.Str(h, "url"), store.Str(h, "name")
		}
		addTunnelStatus(out)
		out["view"] = hubView()
		send(w, 200, out)
		return true, nil

	case p == "/api/connect/view" && m == "PUT": // the customer decides whether its own people may watch through the hub
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		on := b["allow"] == true
		store.SetSettings(store.Obj{"hubView": on})
		s.audit("settings", who, store.Obj{"action": map[bool]string{true: "hub-view-on", false: "hub-view-off"}[on]})
		send(w, 200, store.Obj{"view": on})
		return true, nil

	case p == "/api/connect" && m == "POST":
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		base, name, token, err := PairHub(r.Context(), field(b, "hub"), b["code"])
		if err != nil {
			return true, err
		}
		hub.Connect(s, base, token)
		s.audit("settings", who, store.Obj{"action": "hub-connect"})
		out := store.Obj{"hub": base, "name": name}
		addTunnelStatus(out)
		send(w, 200, out)
		return true, nil

	case p == "/api/connect" && m == "DELETE":
		store.SetSettings(store.Obj{"hub": nil})
		hub.Disconnect()
		s.audit("settings", who, store.Obj{"action": "hub-disconnect"})
		send(w, 200, store.Obj{"ok": true})
		return true, nil

	case p == "/api/overview" && m == "GET":
		send(w, 200, s.overview(r.Context()))
		return true, nil

	case p == "/api/update" && m == "GET":
		send(w, 200, withAuto(hub.UpdateStatus()))
		return true, nil
	case p == "/api/update/check" && m == "POST":
		send(w, 200, withAuto(hub.Check()))
		return true, nil
	case p == "/api/update/apply" && m == "POST":
		if _, err := hub.Apply(); err != nil {
			return true, fail(400, err.Error())
		}
		s.audit("settings", who, store.Obj{"action": "update"})
		send(w, 200, withAuto(hub.UpdateStatus()))
		return true, nil
	}
	return false, nil
}

func addTunnelStatus(out store.Obj) {
	st := hub.TunnelStatus()
	out["url"], out["connected"], out["error"], out["since"] = st.URL, st.Connected, st.Error, st.Since
}

// overview: every site's health in one call (this server and each remote site), asked in parallel.
func (s *Server) overview(ctx context.Context) []store.Obj {
	token := store.HubToken()
	if token == "" {
		token = store.NewHubToken()
	}
	self := store.Obj{"id": Local, "name": store.Settings()["siteName"], "url": fmt.Sprintf("http://127.0.0.1:%d", s.cfg.Port), "token": token, "local": true}
	all := append([]store.Obj{self}, store.Sites()...)
	rows := make([]store.Obj, len(all))
	var wg sync.WaitGroup
	for i, st := range all {
		wg.Add(1)
		go func(i int, st store.Obj) {
			defer wg.Done()
			id := store.Str(st, "id")
			row := store.Obj{"id": id, "name": st["name"], "local": st["local"] == true, "tunnel": st["tunnel"] == true, "online": false}
			if st["tunnel"] == true && hub.IdleCount(id) == 0 {
				row["lastSeen"] = hub.SeenAt(id)
				rows[i] = row
				return
			}
			var res [3]any
			var wg2 sync.WaitGroup
			for k, path := range []string{"/api/health", "/api/cameras", "/api/storage"} {
				wg2.Add(1)
				go func(k int, path string) {
					defer wg2.Done()
					code, body, err := siteFetch(ctx, st, path, 6*time.Second)
					if err == nil && code >= 200 && code < 300 {
						var v any
						if json.Unmarshal(body, &v) == nil {
							res[k] = v
						}
					}
				}(k, path)
			}
			wg2.Wait()
			h, _ := res[0].(map[string]any)
			if h == nil {
				rows[i] = row
				return
			}
			cams, _ := res[1].([]any)
			var on, prob int
			down := []string{}
			for _, c := range cams {
				if o, ok := c.(map[string]any); ok {
					if o["online"] == true {
						on++
					}
					bad := o["online"] == false
					if v := o["problem"]; v != nil && v != "" && v != false {
						prob++
						bad = true
					}
					if bad {
						down = append(down, store.Str(o, "name"))
					}
				}
			}
			row["camerasDown"] = down
			row["online"], row["version"], row["streamEngine"] = true, h["version"], h["streamEngine"] == true
			row["cameras"], row["camerasOnline"], row["camerasProblem"] = len(cams), on, prob
			row["disk"], row["retentionDays"] = nil, nil
			if sto, _ := res[2].(map[string]any); sto != nil {
				if store.Num(sto, "total") != 0 {
					row["disk"] = store.Obj{"free": sto["free"], "total": sto["total"]}
				}
				row["retentionDays"] = sto["retentionDays"]
			}
			rows[i] = row
		}(i, st)
	}
	wg.Wait()
	return rows
}

// PairHub registers this server with a central server using a pairing code and saves the link in the settings
// (the running service connects from the settings at start; the API calls hub.Connect right after).
func PairHub(ctx context.Context, hubURL string, code any) (base, name, token string, err error) {
	u, perr := url.Parse(strings.TrimSpace(hubURL))
	if perr != nil || u.Scheme == "" || u.Host == "" {
		return "", "", "", fail(400, "ที่อยู่เซิร์ฟเวอร์กลางไม่ถูกต้อง เช่น https://cctv.example.com")
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return "", "", "", fail(400, "ที่อยู่เซิร์ฟเวอร์กลางต้องขึ้นต้นด้วย http:// หรือ https://")
	}
	base = u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/")
	token = store.HubToken()
	if token == "" {
		token = store.NewHubToken()
	}
	payload, _ := json.Marshal(map[string]any{"code": code, "token": token})
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", base+"/api/pair", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := directTransport.RoundTrip(req)
	if err != nil {
		return "", "", "", fail(502, "เชื่อมต่อเซิร์ฟเวอร์กลางไม่ได้ — เช็กที่อยู่และอินเทอร์เน็ต")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var j map[string]any
	_ = json.Unmarshal(raw, &j)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := store.Str(j, "error")
		if msg == "" {
			msg = "รหัสเชื่อมต่อไม่ถูกต้องหรือหมดอายุ"
		}
		return "", "", "", fail(400, msg)
	}
	name = store.Str(j, "name")
	patch := store.Obj{"hub": store.Obj{"url": base, "name": name}}
	// Updates come from the hub unless this copy has its own source (built in, settings or GIV_UPDATE_URL).
	if hub.DefaultUpdateURL == "" && store.Str(store.Settings(), "updateUrl") == "" && getenv("GIV_UPDATE_URL") == "" {
		patch["updateUrl"] = base + "/updates"
	}
	store.SetSettings(patch)
	return base, name, token, nil
}

// withAuto adds the "update by itself" setting to the update status the settings page draws.
func withAuto(st hub.Status) any {
	return struct {
		hub.Status
		Auto bool `json:"auto"`
	}{st, store.Settings()["autoUpdate"] != false}
}
