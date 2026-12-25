// Package auth: scrypt password hashes and signed, stateless session cookies (same formats as the Node server,
// so existing passwords and sessions keep working after the switch).
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"giv/internal/httpx"
	"giv/internal/store"
)

const (
	Cookie      = "giv_session"
	ttl         = 7 * 24 * time.Hour
	minPassword = 8
)

var usernameRE = regexp.MustCompile(`^[a-z0-9._-]{3,32}$`)

var b64 = base64.StdEncoding
var b64u = base64.RawURLEncoding

// Hash returns "scrypt$salt$key" (base64), the Node format.
func Hash(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := scryptKey([]byte(pw), salt, 16384, 8, 1, 64)
	if err != nil {
		return "", err
	}
	return "scrypt$" + b64.EncodeToString(salt) + "$" + b64.EncodeToString(key), nil
}

var dummyHash = "scrypt$AAAAAAAAAAAAAAAAAAAAAA==$" + b64.EncodeToString(make([]byte, 64))

// Verify checks pw against a stored hash. An empty/unknown stored hash still costs one scrypt run, so a
// missing user cannot be told apart by timing.
func Verify(pw, stored string) bool {
	s := stored
	if s == "" {
		s = dummyHash
	}
	parts := strings.Split(s, "$")
	if len(parts) < 3 || parts[0] != "scrypt" || parts[1] == "" || parts[2] == "" {
		return false
	}
	salt, err := b64.DecodeString(parts[1])
	if err != nil {
		return false
	}
	want, err := b64.DecodeString(parts[2])
	if err != nil {
		return false
	}
	got, err := scryptKey([]byte(pw), salt, 16384, 8, 1, 64)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1 && stored != ""
}

func sign(data string) string {
	m := hmac.New(sha256.New, []byte(store.Secret()))
	m.Write([]byte(data))
	return b64u.EncodeToString(m.Sum(nil))
}

func intOf(o store.Obj, key string) int { return int(store.Num(o, key)) }

// MakeToken signs a session for user.
func MakeToken(user store.Obj) string {
	body, _ := json.Marshal(map[string]any{"u": store.Str(user, "username"), "v": intOf(user, "ver"), "e": time.Now().Add(ttl).UnixMilli()})
	payload := b64u.EncodeToString(body)
	return payload + "." + sign(payload)
}

// ReadToken returns the user a valid, unexpired token belongs to, else nil.
func ReadToken(token string) store.Obj {
	payload, sig, ok := strings.Cut(token, ".")
	if token == "" || !ok || payload == "" || sig == "" {
		return nil
	}
	if !hmac.Equal([]byte(sig), []byte(sign(payload))) || isRevoked(sig) { // compares bytes: odd cookies cannot cause a panic
		return nil
	}
	raw, err := b64u.DecodeString(payload)
	if err != nil {
		return nil
	}
	var d struct {
		U string  `json:"u"`
		V float64 `json:"v"`
		E float64 `json:"e"`
	}
	if json.Unmarshal(raw, &d) != nil || d.E < float64(time.Now().UnixMilli()) {
		return nil
	}
	user := store.FindUser(d.U)
	if user == nil || float64(intOf(user, "ver")) != d.V { // password changed or user removed
		return nil
	}
	return user
}

// Signed-out sessions: signature -> when we may forget it. Kept in a file so a restart does not bring them back.
var revoked struct {
	sync.Mutex
	dir  string // the data folder the list was read from
	list map[string]int64
}

func loadRevokedLocked() {
	if revoked.list != nil && revoked.dir == store.DataDir {
		return
	}
	revoked.dir, revoked.list = store.DataDir, map[string]int64{}
	if b, err := os.ReadFile(filepath.Join(store.DataDir, "revoked.json")); err == nil {
		_ = json.Unmarshal(b, &revoked.list)
		if revoked.list == nil {
			revoked.list = map[string]int64{}
		}
	}
}

func isRevoked(sig string) bool {
	revoked.Lock()
	defer revoked.Unlock()
	loadRevokedLocked()
	_, ok := revoked.list[sig]
	return ok
}

// Revoke ends one session: its cookie no longer works, even in a copy. Other devices stay signed in.
func Revoke(token string) {
	if ReadToken(token) == nil {
		return // not a session: nothing to remember
	}
	_, sig, _ := strings.Cut(token, ".")
	revoked.Lock()
	defer revoked.Unlock()
	loadRevokedLocked()
	now := time.Now()
	for k, t := range revoked.list {
		if t < now.UnixMilli() {
			delete(revoked.list, k)
		}
	}
	revoked.list[sig] = now.Add(ttl).UnixMilli()
	b, _ := json.Marshal(revoked.list)
	if err := os.WriteFile(filepath.Join(store.DataDir, "revoked.json"), b, 0o600); err != nil {
		log.Println("[auth] sign-out not saved:", err)
	}
}

// UserFromRequest reads the session cookie.
func UserFromRequest(r *http.Request) store.Obj {
	c, err := r.Cookie(Cookie)
	if err != nil {
		return nil
	}
	return ReadToken(c.Value)
}

// SessionCookie is the Set-Cookie value that logs user in.
func SessionCookie(user store.Obj, secure bool) string {
	s := fmt.Sprintf("%s=%s; Path=/; HttpOnly; SameSite=Strict; Max-Age=%d", Cookie, MakeToken(user), int(ttl.Seconds()))
	if secure {
		s += "; Secure"
	}
	return s
}

// ClearCookie is the Set-Cookie value that logs out.
func ClearCookie() string {
	return Cookie + "=; Path=/; HttpOnly; SameSite=Strict; Max-Age=0"
}

// ---- per-IP lockout: 5 failed logins -> 5 minute wait.
type fail struct {
	n     int
	until time.Time
}

var (
	failMu sync.Mutex
	fails  = map[string]*fail{}
)

func IsLocked(ip string) bool {
	failMu.Lock()
	defer failMu.Unlock()
	f := fails[ip]
	return f != nil && f.until.After(time.Now())
}

func RecordFail(ip string) {
	failMu.Lock()
	defer failMu.Unlock()
	f := fails[ip]
	if f == nil {
		f = &fail{}
		fails[ip] = f
	}
	f.n++
	if f.n >= 5 {
		f.until = time.Now().Add(5 * time.Minute)
		f.n = 0
	}
}

func ClearFails(ip string) {
	failMu.Lock()
	delete(fails, ip)
	failMu.Unlock()
}

// ValidateUsername lower-cases and checks a user name.
func ValidateUsername(name string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if !usernameRE.MatchString(n) {
		return "", httpx.Fail(400, "ชื่อผู้ใช้ต้องเป็น a-z, 0-9, . _ - ยาว 3–32 ตัว")
	}
	return n, nil
}

// ValidatePassword enforces length (JavaScript counts UTF-16 units; for the BMP this equals runes).
func ValidatePassword(pw string) (string, error) {
	n := utf8.RuneCountInString(pw)
	if n < minPassword {
		return "", httpx.Fail(400, fmt.Sprintf("รหัสผ่านต้องยาวอย่างน้อย %d ตัว", minPassword))
	}
	if n > 200 {
		return "", httpx.Fail(400, "รหัสผ่านยาวเกินไป")
	}
	return pw, nil
}

// Begin is the login gate: false when ip is locked, otherwise it counts one failure up front and returns true.
// The caller calls ClearFails on success. Check-and-count is one step so parallel tries cannot all slip through.
func Begin(ip string) bool {
	failMu.Lock()
	defer failMu.Unlock()
	f := fails[ip]
	if f != nil && f.until.After(time.Now()) {
		return false
	}
	if f == nil {
		f = &fail{}
		fails[ip] = f
	}
	f.n++
	if f.n >= 5 {
		f.until = time.Now().Add(5 * time.Minute)
		f.n = 0
	}
	return true
}
