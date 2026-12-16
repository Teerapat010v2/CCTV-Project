package server

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"giv/internal/store"
)

var (
	siteIDRE     = regexp.MustCompile(`^[a-f0-9]{8}$`)
	pairCodePath = regexp.MustCompile(`^/api/pair-codes/([A-Z0-9-]{9})$`)
	sitePathRE   = regexp.MustCompile(`^/api/sites/([a-f0-9]{8})$`)
)

func normalizeSite(input, prev store.Obj) (store.Obj, error) {
	name := truncRunes(strings.TrimSpace(field(input, "name")), 60)
	if name == "" {
		return nil, fail(400, "กรุณาใส่ชื่อพื้นที่")
	}
	if prev != nil && prev["tunnel"] == true {
		n := cloneObj(prev)
		n["name"] = name
		return n, nil
	}
	u, err := url.Parse(strings.TrimSpace(field(input, "url")))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fail(400, "URL ไม่ถูกต้อง เช่น http://10.77.0.2:18080")
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, fail(400, "URL ต้องขึ้นต้นด้วย http:// หรือ https://")
	}
	token := strings.TrimSpace(field(input, "token"))
	if token == "" && prev != nil {
		token = store.Str(prev, "token")
	}
	if !tokenRE.MatchString(token) {
		return nil, fail(400, "กุญแจเชื่อมต่อไม่ถูกต้อง (ขึ้นต้นด้วย giv_)")
	}
	id := randHex(4)
	if prev != nil {
		id = store.Str(prev, "id")
	}
	return store.Obj{"id": id, "name": name, "url": u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), "token": token}, nil
}

func (s *Server) adminAPI(w http.ResponseWriter, r *http.Request, p string, q url.Values, me *Principal, who store.Obj) error {
	m := r.Method
	switch {
	// ---- hub: one-time codes for customers to join
	case p == "/api/pair-codes" && m == "GET":
		out := []store.Obj{}
		now := float64(time.Now().UnixMilli())
		for _, c := range store.Pairs() {
			if store.Num(c, "expires") > now {
				out = append(out, c)
			}
		}
		send(w, 200, out)
		return nil
	case p == "/api/pair-codes" && m == "POST":
		b, err := readJSON(r)
		if err != nil {
			return err
		}
		name := truncRunes(strings.TrimSpace(field(b, "name")), 60)
		if name == "" {
			return fail(400, "กรุณาใส่ชื่อพื้นที่")
		}
		now := time.Now()
		c := store.Obj{"code": newPairCode(), "name": name, "expires": float64(now.Add(7 * 24 * time.Hour).UnixMilli())}
		_ = store.UpdatePairs(func(l []store.Obj) ([]store.Obj, error) {
			out := []store.Obj{}
			for _, x := range l {
				if store.Num(x, "expires") > float64(now.UnixMilli()) {
					out = append(out, x)
				}
			}
			return append(out, c), nil
		})
		s.audit("site-add", who, store.Obj{"siteName": name})
		send(w, 201, c)
		return nil
	case pairCodePath.MatchString(p) && m == "DELETE":
		code := pairCodePath.FindStringSubmatch(p)[1]
		_ = store.UpdatePairs(func(l []store.Obj) ([]store.Obj, error) {
			out := []store.Obj{}
			for _, c := range l {
				if store.Str(c, "code") != code {
					out = append(out, c)
				}
			}
			return out, nil
		})
		send(w, 200, store.Obj{"ok": true})
		return nil

	case p == "/api/settings" && m == "PUT":
		return s.settingsPut(w, r, who)

	// This server's key for a central hub.
	case p == "/api/hub-token" && m == "GET":
		var t any
		if tok := store.HubToken(); tok != "" {
			t = tok
		}
		send(w, 200, store.Obj{"token": t})
		return nil
	case p == "/api/hub-token" && m == "POST":
		t := store.NewHubToken()
		s.audit("hub-token-new", who, nil)
		send(w, 200, store.Obj{"token": t})
		return nil

	case p == "/api/audit" && m == "GET":
		limit := queryInt(q, "limit", 300)
		if limit > 1000 {
			limit = 1000
		}
		if limit < 1 {
			limit = 1
		}
		send(w, 200, auditTail(limit))
		return nil
	}

	if handled, err := s.hubAdminAPI(w, r, p, m, me, who); handled {
		return err
	}
	if handled, err := s.sitesAPI(w, r, p, m, who); handled {
		return err
	}
	if handled, err := s.usersAPI(w, r, p, me, who); handled {
		return err
	}
	return fail(404, "ไม่พบ")
}

func (s *Server) sitesAPI(w http.ResponseWriter, r *http.Request, p, m string, who store.Obj) (bool, error) {
	switch {
	case p == "/api/sites/admin" && m == "GET":
		out := []store.Obj{}
		for _, st := range store.Sites() {
			x := s.siteSummary(st)
			x["url"] = st["url"]
			x["tunnel"] = st["tunnel"] == true
			x["hasToken"] = store.Str(st, "token") != ""
			out = append(out, x)
		}
		send(w, 200, out)
		return true, nil
	case p == "/api/sites/test" && m == "POST":
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		var prev store.Obj
		if id := field(b, "id"); siteIDRE.MatchString(id) {
			for _, st := range store.Sites() {
				if store.Str(st, "id") == id {
					prev = st
				}
			}
		}
		site, err := normalizeSite(b, prev)
		if err != nil {
			return true, err
		}
		send(w, 200, s.testSite(site))
		return true, nil
	case p == "/api/sites" && m == "POST":
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		site, err := normalizeSite(b, nil)
		if err != nil {
			return true, err
		}
		_ = store.UpdateSites(func(l []store.Obj) ([]store.Obj, error) { return append(l, site), nil })
		s.audit("site-add", who, store.Obj{"site": site["id"], "siteName": site["name"]})
		go s.checkSite(site)
		send(w, 201, s.siteSummary(site))
		return true, nil
	}
	mm := sitePathRE.FindStringSubmatch(p)
	if mm == nil {
		return false, nil
	}
	var prev store.Obj
	for _, st := range store.Sites() {
		if store.Str(st, "id") == mm[1] {
			prev = st
		}
	}
	if prev == nil {
		return true, fail(404, "ไม่พบพื้นที่")
	}
	switch m {
	case "PUT":
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		site, err := normalizeSite(b, prev)
		if err != nil {
			return true, err
		}
		_ = store.UpdateSites(func(l []store.Obj) ([]store.Obj, error) {
			out := make([]store.Obj, len(l))
			for i, x := range l {
				out[i] = x
				if store.Str(x, "id") == store.Str(site, "id") {
					out[i] = site
				}
			}
			return out, nil
		})
		s.audit("site-edit", who, store.Obj{"site": site["id"], "siteName": site["name"]})
		go s.checkSite(site)
		send(w, 200, s.siteSummary(site))
		return true, nil
	case "DELETE":
		id := store.Str(prev, "id")
		_ = store.UpdateSites(func(l []store.Obj) ([]store.Obj, error) {
			out := []store.Obj{}
			for _, x := range l {
				if store.Str(x, "id") != id {
					out = append(out, x)
				}
			}
			return out, nil
		})
		s.mu.Lock()
		delete(s.siteOnline, id)
		s.mu.Unlock()
		_ = store.UpdateUsers(func(l []store.Obj) ([]store.Obj, error) {
			out := make([]store.Obj, len(l))
			for i, u := range l {
				out[i] = u
				if arr, ok := u["sites"].([]any); ok {
					n := cloneObj(u)
					keep := []any{}
					for _, x := range arr {
						if x != id {
							keep = append(keep, x)
						}
					}
					n["sites"] = keep
					out[i] = n
				}
			}
			return out, nil
		})
		s.audit("site-delete", who, store.Obj{"site": id, "siteName": prev["name"]})
		send(w, 200, store.Obj{"ok": true})
		return true, nil
	}
	return false, nil
}
