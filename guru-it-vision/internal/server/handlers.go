package server

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"giv/internal/audit"
	"giv/internal/auth"
	"giv/internal/store"
)

func copyTo(w io.Writer, r io.Reader) { _, _ = io.Copy(w, r) }

// ---------------------------------------------------------------- login / password

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	ip := s.clientIP(r)
	body, err := readJSON(r)
	if err != nil {
		return err
	}
	if !auth.Begin(ip) { // locked; otherwise counts this try now so a burst of parallel tries cannot all slip through
		return fail(429, "ใส่รหัสผิดหลายครั้ง กรุณารอ 5 นาที")
	}
	username := truncRunes(strings.ToLower(strings.TrimSpace(field(body, "username"))), 32)
	user := store.FindUser(username)
	hash := ""
	if user != nil {
		hash = store.Str(user, "hash")
	}
	if !auth.Verify(field(body, "password"), hash) || user == nil {
		audit.Log(store.Obj{"type": "login-failed", "user": username, "ip": ip})
		return fail(401, "ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง")
	}
	auth.ClearFails(ip)
	audit.Log(store.Obj{"type": "login", "user": store.Str(user, "username"), "ip": ip})
	send(w, 200, store.Obj{"ok": true}, "Set-Cookie", auth.SessionCookie(user, s.isSecure(r)))
	return nil
}

func (s *Server) changeOwnPassword(w http.ResponseWriter, r *http.Request, me *Principal, who store.Obj) error {
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	if !auth.Verify(field(b, "current"), me.Hash) || me.Hash == "" {
		return fail(400, "รหัสผ่านเดิมไม่ถูกต้อง")
	}
	pw, err := auth.ValidatePassword(field(b, "password"))
	if err != nil {
		return err
	}
	hash, err := auth.Hash(pw)
	if err != nil {
		return err
	}
	if err := store.UpdateUsers(func(l []store.Obj) ([]store.Obj, error) {
		out := make([]store.Obj, len(l))
		for i, u := range l {
			out[i] = u
			if store.Str(u, "username") == me.Username {
				n := cloneObj(u)
				n["hash"] = hash
				n["ver"] = store.Num(u, "ver") + 1
				out[i] = n
			}
		}
		return out, nil
	}); err != nil {
		return err
	}
	audit.Log(merge(store.Obj{"type": "password-change"}, who))
	send(w, 200, store.Obj{"ok": true}, "Set-Cookie", auth.SessionCookie(store.FindUser(me.Username), s.isSecure(r)))
	return nil
}

func cloneObj(o store.Obj) store.Obj {
	n := make(store.Obj, len(o))
	for k, v := range o {
		n[k] = v
	}
	return n
}

func merge(a, b store.Obj) store.Obj {
	n := cloneObj(a)
	for k, v := range b {
		n[k] = v
	}
	return n
}

// ---------------------------------------------------------------- joining a hub (pairing)

const pairAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O/1/I

func newPairCode() string {
	raw := randHex(8) // 8 random bytes worth of hex digits; map each pair of nibbles back to a byte
	out := make([]byte, 8)
	for i := 0; i < 8; i++ {
		v, _ := strconv.ParseUint(raw[i*2:i*2+2], 16, 8)
		out[i] = pairAlphabet[v%32]
	}
	return string(out[:4]) + "-" + string(out[4:])
}

func cleanCode(s string) string {
	var b strings.Builder
	for _, c := range strings.ToUpper(s) {
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			b.WriteRune(c)
		}
	}
	t := b.String()
	if len(t) >= 4 {
		return t[:4] + "-" + t[4:]
	}
	return t
}

var tokenRE = regexp.MustCompile(`^giv_[A-Za-z0-9_-]{20,}$`)

// A customer server presents the one-time code and its own key; the hub adds it as a tunnel site.
func (s *Server) pairSite(w http.ResponseWriter, r *http.Request) error {
	ip := s.clientIP(r)
	s.pairMu.Lock()
	f := s.pairFails[ip]
	s.pairMu.Unlock()
	if f != nil && f.n >= 10 && time.Now().Before(f.until) {
		return fail(429, "ใส่รหัสผิดหลายครั้ง กรุณารอ 5 นาที")
	}
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	code := cleanCode(field(b, "code"))
	token := strings.TrimSpace(field(b, "token"))
	var hit store.Obj
	var site store.Obj
	err = store.UpdatePairs(func(l []store.Obj) ([]store.Obj, error) {
		now := float64(time.Now().UnixMilli())
		var live []store.Obj
		for _, c := range l {
			if store.Num(c, "expires") > now {
				live = append(live, c)
			}
		}
		for _, c := range live {
			if safeEqual(store.Str(c, "code"), code) {
				hit = c
			}
		}
		if hit == nil || !tokenRE.MatchString(token) {
			return l, fail(400, "รหัสเชื่อมต่อไม่ถูกต้องหรือหมดอายุ")
		}
		out := make([]store.Obj, 0, len(live))
		for _, c := range live {
			if store.Str(c, "code") != store.Str(hit, "code") {
				out = append(out, c)
			}
		}
		return out, nil
	})
	s.pairMu.Lock()
	if err != nil {
		n := 0
		if f != nil && time.Now().Before(f.until) {
			n = f.n
		}
		s.pairFails[ip] = &pairFail{n: n + 1, until: time.Now().Add(5 * time.Minute)}
		s.pairMu.Unlock()
		return err
	}
	delete(s.pairFails, ip)
	s.pairMu.Unlock()
	site = store.Obj{"id": randHex(4), "name": store.Str(hit, "name"), "url": "http://tunnel.invalid", "token": token, "tunnel": true}
	if err := store.UpdateSites(func(l []store.Obj) ([]store.Obj, error) {
		out := []store.Obj{}
		for _, x := range l {
			if store.Str(x, "token") != token {
				out = append(out, x)
			}
		}
		return append(out, site), nil
	}); err != nil {
		return err
	}
	audit.Log(store.Obj{"type": "site-add", "user": "pairing", "ip": ip, "site": site["id"], "siteName": site["name"]})
	send(w, 200, store.Obj{"ok": true, "name": site["name"]})
	return nil
}

// ---------------------------------------------------------------- users

func adminCount(l []store.Obj) int {
	n := 0
	for _, u := range l {
		if store.Str(u, "role") == "admin" {
			n++
		}
	}
	return n
}

func normalizeUserSites(input any) []any {
	arr, ok := input.([]any)
	if !ok {
		return []any{}
	}
	known := map[string]bool{Local: true}
	for _, st := range store.Sites() {
		known[store.Str(st, "id")] = true
	}
	for _, x := range arr {
		if jsString(x) == "*" {
			return []any{"*"}
		}
	}
	seen := map[string]bool{}
	out := []any{}
	for _, x := range arr {
		id := jsString(x)
		if known[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func publicUser(u store.Obj) store.Obj {
	sites := u["sites"]
	if store.Str(u, "role") == "admin" {
		sites = []any{"*"}
	} else if sites == nil {
		sites = []any{}
	}
	return store.Obj{"username": u["username"], "role": u["role"], "sites": sites}
}

var userPathRE = regexp.MustCompile(`^/api/users/([a-z0-9._-]{3,32})$`)

func (s *Server) usersAPI(w http.ResponseWriter, r *http.Request, p string, me *Principal, who store.Obj) (bool, error) {
	m := r.Method
	if p == "/api/users" && m == "GET" {
		out := []store.Obj{}
		for _, u := range store.Users() {
			out = append(out, publicUser(u))
		}
		send(w, 200, out)
		return true, nil
	}
	if p == "/api/users" && m == "POST" {
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		username, err := auth.ValidateUsername(field(b, "username"))
		if err != nil {
			return true, err
		}
		if store.FindUser(username) != nil {
			return true, fail(409, "มีชื่อผู้ใช้นี้แล้ว")
		}
		role := "viewer"
		if b["role"] == "admin" {
			role = "admin"
		}
		pw, err := auth.ValidatePassword(field(b, "password"))
		if err != nil {
			return true, err
		}
		hash, err := auth.Hash(pw)
		if err != nil {
			return true, err
		}
		user := store.Obj{"username": username, "role": role, "sites": normalizeUserSites(b["sites"]), "hash": hash, "ver": float64(0)}
		err = store.UpdateUsers(func(l []store.Obj) ([]store.Obj, error) {
			for _, u := range l { // a parallel request may have added it while hashing
				if store.Str(u, "username") == username {
					return l, fail(409, "มีชื่อผู้ใช้นี้แล้ว")
				}
			}
			return append(l, user), nil
		})
		if err != nil {
			return true, err
		}
		s.audit("user-add", who, store.Obj{"target": username, "role": role})
		send(w, 201, publicUser(user))
		return true, nil
	}
	mm := userPathRE.FindStringSubmatch(p)
	if mm == nil {
		return false, nil
	}
	target := store.FindUser(mm[1])
	if target == nil {
		return true, fail(404, "ไม่พบผู้ใช้")
	}
	switch m {
	case "PUT":
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		newHash := ""
		if field(b, "password") != "" {
			pw, err := auth.ValidatePassword(field(b, "password"))
			if err != nil {
				return true, err
			}
			if newHash, err = auth.Hash(pw); err != nil {
				return true, err
			}
		}
		var next store.Obj
		err = store.UpdateUsers(func(l []store.Obj) ([]store.Obj, error) { // re-read after the slow hash
			idx := -1
			for i, u := range l {
				if store.Str(u, "username") == mm[1] {
					idx = i
				}
			}
			if idx < 0 {
				return l, fail(404, "ไม่พบผู้ใช้")
			}
			next = cloneObj(l[idx])
			if f := field(b, "role"); f != "" {
				next["role"] = "viewer"
				if b["role"] == "admin" {
					next["role"] = "admin"
				}
			}
			if v, ok := b["sites"]; ok {
				next["sites"] = normalizeUserSites(v)
			}
			if newHash != "" {
				next["hash"] = newHash
				next["ver"] = store.Num(next, "ver") + 1
			}
			out := make([]store.Obj, len(l))
			copy(out, l)
			out[idx] = next
			if adminCount(out) < 1 {
				return l, fail(400, "ต้องมีผู้ดูแลระบบอย่างน้อย 1 คน")
			}
			return out, nil
		})
		if err != nil {
			return true, err
		}
		s.audit("user-edit", who, store.Obj{"target": next["username"], "role": next["role"]})
		send(w, 200, publicUser(next))
		return true, nil
	case "DELETE":
		if mm[1] == me.Username {
			return true, fail(400, "ลบบัญชีของตัวเองไม่ได้")
		}
		err := store.UpdateUsers(func(l []store.Obj) ([]store.Obj, error) {
			out := []store.Obj{}
			for _, u := range l {
				if store.Str(u, "username") != mm[1] {
					out = append(out, u)
				}
			}
			if adminCount(out) < 1 {
				return l, fail(400, "ต้องมีผู้ดูแลระบบอย่างน้อย 1 คน")
			}
			return out, nil
		})
		if err != nil {
			return true, err
		}
		s.audit("user-delete", who, store.Obj{"target": mm[1]})
		send(w, 200, store.Obj{"ok": true})
		return true, nil
	}
	return false, nil
}

// ---------------------------------------------------------------- settings

var updateURLRE = regexp.MustCompile(`^https?://[^\s]+$`)

func (s *Server) settingsPut(w http.ResponseWriter, r *http.Request, who store.Obj) error {
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	patch := store.Obj{}
	if v, ok := b["updateUrl"]; ok {
		u := strings.TrimRight(strings.TrimSpace(jsString(v)), "/")
		if u != "" && !updateURLRE.MatchString(u) {
			return fail(400, "ที่อยู่เซิร์ฟเวอร์อัปเดตต้องขึ้นต้นด้วย http:// หรือ https://")
		}
		patch["updateUrl"] = truncRunes(u, 200)
	}
	if v, ok := b["autoUpdate"]; ok {
		patch["autoUpdate"] = v == true
	}
	if v, ok := b["appName"]; ok {
		n := truncRunes(strings.TrimSpace(jsString(v)), 40)
		if n == "" {
			return fail(400, "กรุณาใส่ชื่อระบบ")
		}
		patch["appName"] = n
	}
	if v, ok := b["siteName"]; ok {
		n := truncRunes(strings.TrimSpace(jsString(v)), 60)
		if n == "" {
			return fail(400, "กรุณาใส่ชื่อพื้นที่ของเซิร์ฟเวอร์นี้")
		}
		patch["siteName"] = n
	}
	store.SetSettings(patch)
	s.audit("settings", who, nil)
	st := store.Settings()
	send(w, 200, store.Obj{"appName": st["appName"], "siteName": st["siteName"], "updateUrl": store.Str(st, "updateUrl")})
	return nil
}

func queryInt(q url.Values, key string, def int) int {
	f, err := strconv.ParseFloat(q.Get(key), 64)
	if err != nil || f == 0 {
		return def
	}
	return int(f)
}
