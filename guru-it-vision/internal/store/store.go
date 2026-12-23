// Package store is the tiny JSON-file store, byte-compatible with the Node version's data directory
// (users.json, devices.json, settings.json, sites.json, pairing.json, hub-token, secret.key).
// Records are generic maps so fields this code does not know about survive a round trip.
package store

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Obj is one JSON object.
type Obj = map[string]any

// DataDir is GIV_DATA_DIR, or ./data.
var DataDir = func() string {
	if d := os.Getenv("GIV_DATA_DIR"); d != "" {
		return d
	}
	d, _ := filepath.Abs("data")
	return d
}()

var DefaultSettings = Obj{
	"appName":       envOr("GIV_APP_NAME", "GuruView"),
	"siteName":      "เซิร์ฟเวอร์นี้",
	"retentionDays": float64(30),
	"reserveGB":     float64(10),
	"hub":           nil,
	"updateUrl":     "",
	"autoUpdate":    true, // install newer releases without asking (at start and around 03:00)
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

type entry struct {
	val     any
	mtime   time.Time
	checked time.Time
}

var (
	mu    sync.Mutex
	cache = map[string]*entry{}
)

func path(name string) string { return filepath.Join(DataDir, name) }

func mtimeOf(name string) time.Time {
	st, err := os.Stat(path(name))
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// load returns the decoded file, re-reading it when another process (the CLI) changed it.
func load(name string, def any) any {
	mu.Lock()
	defer mu.Unlock()
	e := cache[name]
	if e != nil && time.Since(e.checked) > time.Second {
		e.checked = time.Now()
		if !mtimeOf(name).Equal(e.mtime) {
			e = nil
		}
	}
	if e == nil {
		var v any
		b, err := os.ReadFile(path(name))
		switch {
		case err == nil:
			if jerr := json.Unmarshal(b, &v); jerr != nil {
				panic("store: " + name + ": " + jerr.Error())
			}
		case errors.Is(err, fs.ErrNotExist):
			v = def
		default:
			panic("store: " + err.Error())
		}
		e = &entry{val: v, mtime: mtimeOf(name), checked: time.Now()}
		cache[name] = e
	}
	return e.val
}

func save(name string, v any) {
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(DataDir, 0o700); err != nil {
		panic("store: " + err.Error())
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic("store: " + err.Error())
	}
	tmp := path(name) + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		panic("store: " + err.Error())
	}
	if err := os.Rename(tmp, path(name)); err != nil {
		panic("store: " + err.Error())
	}
	cache[name] = &entry{val: v, mtime: mtimeOf(name), checked: time.Now()}
}

func list(name string) []Obj {
	v, _ := load(name, []any{}).([]any)
	out := make([]Obj, 0, len(v))
	for _, x := range v {
		if o, ok := x.(Obj); ok {
			out = append(out, o)
		}
	}
	return out
}

func setList(name string, l []Obj) {
	arr := make([]any, len(l))
	for i, o := range l {
		arr[i] = o
	}
	save(name, arr)
}

// Users, Devices, Sites and Pairs return copies of the slices (the maps inside are shared: copy before editing).
func Users() []Obj   { return list("users.json") }
func Devices() []Obj { return list("devices.json") }
func Sites() []Obj   { return list("sites.json") }
func Pairs() []Obj   { return list("pairing.json") }

func SetUsers(l []Obj)   { setList("users.json", l) }
func SetDevices(l []Obj) { setList("devices.json", l) }
func SetSites(l []Obj)   { setList("sites.json", l) }
func SetPairs(l []Obj)   { setList("pairing.json", l) }

// FindUser returns the user record or nil.
func FindUser(username string) Obj {
	for _, u := range Users() {
		if s, _ := u["username"].(string); s == username {
			return u
		}
	}
	return nil
}

// Settings returns the saved settings over the defaults.
func Settings() Obj {
	out := Obj{}
	for k, v := range DefaultSettings {
		out[k] = v
	}
	saved, _ := load("settings.json", Obj{}).(Obj)
	for k, v := range saved {
		out[k] = v
	}
	if out["appName"] == "Guru IT Vision" { // the old default name, saved by the settings form: show the new one
		out["appName"] = DefaultSettings["appName"]
	}
	return out
}

var (
	tx         sync.Mutex // one read-modify-write on a list at a time
	settingsMu sync.Mutex
)

// UpdateUsers, UpdateDevices, UpdateSites and UpdatePairs run f on the current list and save what it returns,
// with no other update in between (the Node server got this for free from being single-threaded).
// f must not call another Update*; return an error to save nothing.
func UpdateUsers(f func([]Obj) ([]Obj, error)) error   { return update(Users, SetUsers, f) }
func UpdateDevices(f func([]Obj) ([]Obj, error)) error { return update(Devices, SetDevices, f) }
func UpdateSites(f func([]Obj) ([]Obj, error)) error   { return update(Sites, SetSites, f) }
func UpdatePairs(f func([]Obj) ([]Obj, error)) error   { return update(Pairs, SetPairs, f) }

func update(get func() []Obj, set func([]Obj), f func([]Obj) ([]Obj, error)) error {
	tx.Lock()
	defer tx.Unlock()
	out, err := f(get())
	if err != nil {
		return err
	}
	set(out)
	return nil
}

// SetSettings merges patch into the saved settings.
func SetSettings(patch Obj) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	cur := Obj{}
	saved, _ := load("settings.json", Obj{}).(Obj)
	for k, v := range saved {
		cur[k] = v
	}
	for k, v := range patch {
		cur[k] = v
	}
	save("settings.json", cur)
}

// Str returns o[key] as a string ("" if missing or not a string).
func Str(o Obj, key string) string { s, _ := o[key].(string); return s }

// Num returns o[key] as a float64 (0 if missing).
func Num(o Obj, key string) float64 { n, _ := o[key].(float64); return n }

// HubToken is the key a central hub uses to call this server ("" until generated).
func HubToken() string {
	b, err := os.ReadFile(path("hub-token"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// NewHubToken makes and saves a fresh hub key.
func NewHubToken() string {
	_ = os.MkdirAll(DataDir, 0o700)
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	t := "giv_" + base64.RawURLEncoding.EncodeToString(raw)
	_ = os.WriteFile(path("hub-token"), []byte(t+"\n"), 0o600)
	return t
}

var (
	secretOnce sync.Once
	secretVal  string
)

// Secret is the key that signs session cookies.
func Secret() string {
	secretOnce.Do(func() {
		if b, err := os.ReadFile(path("secret.key")); err == nil {
			secretVal = strings.TrimSpace(string(b))
			return
		}
		_ = os.MkdirAll(DataDir, 0o700)
		raw := make([]byte, 32)
		_, _ = rand.Read(raw)
		secretVal = hex.EncodeToString(raw)
		_ = os.WriteFile(path("secret.key"), []byte(secretVal+"\n"), 0o600)
	})
	return secretVal
}
