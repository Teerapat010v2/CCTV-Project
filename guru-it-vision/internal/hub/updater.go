package hub

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"debug/buildinfo"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"giv/internal/store"
)

//go:embed update-public.pem
var publicKeyPEM string

// Version is the running version; set it at build time (-ldflags "-X giv/internal/hub.Version=1.2.3").
var Version = "0.1.0"

// DefaultUpdateURL is the update server built into this copy, so customers type nothing
// (-ldflags "-X giv/internal/hub.DefaultUpdateURL=https://hub.example.com/updates"). Settings and GIV_UPDATE_URL win over it.
var DefaultUpdateURL = ""

// pickSource returns the first non-blank of the admin's setting, the environment and the built-in address.
func pickSource(setting, env, builtin string) string {
	for _, s := range []string{setting, env, builtin} {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// PublicKey is the Ed25519 key every update must be signed with. It defaults to the embedded
// update-public.pem; tests replace it.
var PublicKey ed25519.PublicKey

// ExitCodeRestart is the process exit status used after a successful update. Run the service with
// Restart=always (systemd) / recovery actions on any exit (Windows) so it comes back on the new binary.
const ExitCodeRestart = 3

// MaxUpdateBytes caps a downloaded package.
const MaxUpdateBytes = 300 * 1024 * 1024

func init() {
	if k, err := ParsePublicKeyPEM([]byte(publicKeyPEM)); err == nil {
		PublicKey = k
	}
}

// ParsePublicKeyPEM reads an Ed25519 SPKI public key in PEM form.
func ParsePublicKeyPEM(b []byte) (ed25519.PublicKey, error) {
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, errors.New("no PEM block")
	}
	k, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		return nil, err
	}
	pk, ok := k.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("not an Ed25519 key")
	}
	return pk, nil
}

// ParsePrivateKeyPEM reads an Ed25519 PKCS#8 private key in PEM form (release-keys/update-private.pem).
func ParsePrivateKeyPEM(b []byte) (ed25519.PrivateKey, error) {
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, errors.New("no PEM block")
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, err
	}
	sk, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("not an Ed25519 key")
	}
	return sk, nil
}

// Newer reports whether version a is newer than b (missing or non-numeric parts count as 0).
func Newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, y := part(pa, i), part(pb, i)
		if x != y {
			return x > y
		}
	}
	return false
}

func part(p []string, i int) int64 {
	if i >= len(p) {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

var (
	versionRE = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	nameRE    = regexp.MustCompile(`^[\w.-]+$`)
)

// Manifest is latest-<os>-<arch>.json.
type Manifest struct {
	Version   string `json:"version"`
	File      string `json:"file"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Signature string `json:"signature"`
	Notes     string `json:"notes"`
	Date      string `json:"date"`
}

// ManifestName is the manifest file name of a platform.
func ManifestName(goos, goarch string) string { return fmt.Sprintf("latest-%s-%s.json", goos, goarch) }

// PackageName is the package file name of a platform (and optional version, "" for none).
func PackageName(goos, goarch, version string) string {
	if version == "" {
		return fmt.Sprintf("giv-%s-%s.tar.gz", goos, goarch)
	}
	return fmt.Sprintf("giv-%s-%s-%s.tar.gz", goos, goarch, version)
}

func exeName(goos string) string {
	if goos == "windows" {
		return "giv.exe"
	}
	return "giv"
}

// Latest is the "latest" part of the status JSON.
type Latest struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Date    string `json:"date"`
	Size    int64  `json:"size"`
}

// Result is what the installer leaves in update/result.json.
type Result struct {
	OK      bool   `json:"ok"`
	Version string `json:"version,omitempty"`
	From    string `json:"from,omitempty"`
	Error   string `json:"error,omitempty"`
	At      string `json:"at"`
}

// Status is the JSON served at GET /api/update (same keys as the Node version).
type Status struct {
	Current    string  `json:"current"`
	State      string  `json:"state"`
	Error      string  `json:"error"`
	CheckedAt  int64   `json:"checkedAt"`
	Latest     *Latest `json:"latest"`
	Source     string  `json:"source"`
	CanApply   bool    `json:"canApply"`
	LastResult *Result `json:"lastResult"`
}

// Updater finds, downloads, verifies and installs signed releases of this binary.
type Updater struct {
	Version    string                          // running version (default Version)
	Dir        string                          // update work dir (default <data>/update)
	ReleaseDir string                          // releases this server publishes (default <data>/releases)
	SourceFn   func() string                   // update source URL (default settings.updateUrl / GIV_UPDATE_URL)
	GOOS       string                          // platform the packages are for (default runtime.GOOS)
	GOARCH     string                          // (default runtime.GOARCH)
	ExePath    string                          // binary to replace (default os.Executable)
	SelfUpdate bool                            // also enabled by GIV_SELF_UPDATE=1
	HTTP       *http.Client                    // default: no overall timeout, per-request contexts
	Exit       func(code int)                  // called after a successful install (default os.Exit)
	ExitDelay  time.Duration                   // grace so the HTTP reply gets out (default 1.5 s)
	Now        func() time.Time                // clock (tests)
	Probe      func(exe, version string) error // tries the new program before the swap (default: run "giv version")

	mu        sync.Mutex
	state     string
	latest    *Latest
	manifest  *Manifest
	errMsg    string
	checkedAt time.Time
	noPackage bool // the last Apply could not download the package
}

// NewUpdater makes an Updater with production defaults.
func NewUpdater() *Updater {
	return &Updater{state: "idle"}
}

// DefaultUpdater is the process-wide Updater.
var DefaultUpdater = NewUpdater()

func (u *Updater) version() string {
	if u.Version != "" {
		return u.Version
	}
	return Version
}
func (u *Updater) dir() string {
	if u.Dir != "" {
		return u.Dir
	}
	return filepath.Join(store.DataDir, "update")
}
func (u *Updater) releaseDir() string {
	if u.ReleaseDir != "" {
		return u.ReleaseDir
	}
	return filepath.Join(store.DataDir, "releases")
}
func (u *Updater) goos() string {
	if u.GOOS != "" {
		return u.GOOS
	}
	return runtime.GOOS
}
func (u *Updater) goarch() string {
	if u.GOARCH != "" {
		return u.GOARCH
	}
	return runtime.GOARCH
}
func (u *Updater) source() string {
	var s string
	if u.SourceFn != nil {
		s = u.SourceFn()
	} else {
		s = pickSource(store.Str(store.Settings(), "updateUrl"), os.Getenv("GIV_UPDATE_URL"), DefaultUpdateURL)
	}
	return strings.TrimRight(strings.TrimSpace(s), "/")
}
func (u *Updater) client() *http.Client {
	if u.HTTP != nil {
		return u.HTTP
	}
	return http.DefaultClient
}

// CanApply: self-update was enabled by the installer and a public key is embedded.
func (u *Updater) CanApply() bool {
	return (u.SelfUpdate || os.Getenv("GIV_SELF_UPDATE") == "1") && len(PublicKey) == ed25519.PublicKeySize
}

func (u *Updater) get(url string, long bool) ([]byte, error) {
	limit := 15 * time.Second
	max := int64(1 << 20)
	if long {
		limit, max = 10*time.Minute, MaxUpdateBytes
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "GuruITVision-updater")
	res, err := u.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, fmt.Errorf("เซิร์ฟเวอร์อัปเดตตอบกลับ %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		if long {
			return nil, errors.New("ไฟล์อัปเดตใหญ่ผิดปกติ")
		}
		return nil, errors.New("ข้อมูลอัปเดตไม่ถูกต้อง")
	}
	return b, nil
}

func (u *Updater) fileRE() *regexp.Regexp {
	return regexp.MustCompile(fmt.Sprintf(`^giv-%s-%s(-\d+\.\d+\.\d+)?\.tar\.gz$`, regexp.QuoteMeta(u.goos()), regexp.QuoteMeta(u.goarch())))
}

func (u *Updater) busy() bool {
	return u.state == "checking" || u.state == "downloading" || u.state == "installing"
}

// Check downloads the manifest for this platform and updates the state (available / current / error).
func (u *Updater) Check() Status {
	base := u.source()
	u.mu.Lock()
	if u.busy() {
		u.mu.Unlock()
		return u.Status()
	}
	if base == "" {
		u.state, u.errMsg = "error", "ยังไม่ได้ตั้งที่อยู่เซิร์ฟเวอร์อัปเดต"
		u.mu.Unlock()
		return u.Status()
	}
	u.state, u.errMsg = "checking", ""
	u.mu.Unlock()

	m, err := u.fetchManifest(base)
	u.mu.Lock()
	if err != nil {
		u.state, u.errMsg = "error", "เช็กอัปเดตไม่สำเร็จ: "+err.Error()
	} else {
		notes := m.Notes
		if r := []rune(notes); len(r) > 2000 {
			notes = string(r[:2000])
		}
		u.latest = &Latest{Version: m.Version, Notes: notes, Date: m.Date, Size: m.Size}
		u.manifest = m
		if Newer(m.Version, u.version()) {
			u.state = "available"
		} else {
			u.state = "current"
		}
	}
	u.checkedAt = u.now()
	u.mu.Unlock()
	return u.Status()
}

func (u *Updater) now() time.Time {
	if u.Now != nil {
		return u.Now()
	}
	return time.Now()
}

func (u *Updater) fetchManifest(base string) (*Manifest, error) {
	b, err := u.get(base+"/"+ManifestName(u.goos(), u.goarch()), false)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if json.Unmarshal(b, &m) != nil || !versionRE.MatchString(m.Version) || !u.fileRE().MatchString(m.File) || m.SHA256 == "" || m.Signature == "" {
		return nil, errors.New("ข้อมูลอัปเดตไม่ถูกต้อง")
	}
	return &m, nil
}

// verifySig checks sig (base64) over the exact bytes with the public key.
func verifySig(b []byte, sig string) error {
	s, err := base64.StdEncoding.DecodeString(sig)
	if err != nil || len(PublicKey) != ed25519.PublicKeySize || !ed25519.Verify(PublicKey, b, s) {
		return errors.New("ลายเซ็นไม่ถูกต้อง")
	}
	return nil
}

// Apply downloads the announced package, verifies checksum and signature, installs it over the
// running binary and (after ExitDelay) exits so the service manager restarts the new version.
func (u *Updater) Apply() (Status, error) {
	if !u.CanApply() {
		return u.Status(), errors.New("เครื่องนี้ไม่ได้ติดตั้งด้วยตัวติดตั้ง จึงอัปเดตอัตโนมัติไม่ได้")
	}
	u.mu.Lock()
	if u.state != "available" || u.latest == nil || u.manifest == nil {
		u.mu.Unlock()
		return u.Status(), errors.New("ไม่มีอัปเดตใหม่ให้ติดตั้ง")
	}
	m := *u.manifest
	u.state, u.errMsg = "downloading", ""
	u.mu.Unlock()

	fail := func(prefix string, err error) (Status, error) {
		u.mu.Lock()
		u.state, u.errMsg = "error", prefix+err.Error()
		u.mu.Unlock()
		return u.Status(), nil
	}
	b, err := u.get(u.source()+"/"+m.File, true)
	u.mu.Lock()
	u.noPackage = err != nil
	u.mu.Unlock()
	if err != nil {
		return fail("อัปเดตไม่สำเร็จ: ", err)
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != m.SHA256 {
		return fail("อัปเดตไม่สำเร็จ: ", errors.New("ไฟล์อัปเดตเสียหาย (checksum ไม่ตรง)"))
	}
	if verifySig(b, m.Signature) != nil {
		return fail("อัปเดตไม่สำเร็จ: ", errors.New("ลายเซ็นไม่ถูกต้อง ไฟล์นี้ไม่ได้มาจากผู้พัฒนา"))
	}
	dir := u.dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail("อัปเดตไม่สำเร็จ: ", err)
	}
	_ = os.Remove(filepath.Join(dir, "result.json"))
	if err := os.WriteFile(filepath.Join(dir, m.File), b, 0o644); err != nil {
		return fail("อัปเดตไม่สำเร็จ: ", err)
	}
	pj, _ := json.Marshal(map[string]string{"file": m.File, "version": m.Version, "signature": m.Signature, "sha256": m.SHA256})
	if err := os.WriteFile(filepath.Join(dir, "pending.json"), pj, 0o644); err != nil {
		return fail("อัปเดตไม่สำเร็จ: ", err)
	}
	u.mu.Lock()
	u.state = "installing"
	u.mu.Unlock()

	if res := u.applyPending(); !res.OK {
		u.mu.Lock()
		u.state, u.errMsg = "error", "ติดตั้งไม่สำเร็จ: "+res.Error
		u.mu.Unlock()
		return u.Status(), nil
	}
	delay := u.ExitDelay
	if delay == 0 {
		delay = 1500 * time.Millisecond
	}
	exit := u.Exit
	if exit == nil {
		exit = os.Exit
	}
	time.AfterFunc(delay, func() { exit(ExitCodeRestart) })
	return u.Status(), nil
}

func (u *Updater) finish(r Result) Result {
	r.At = u.now().UTC().Format("2006-01-02T15:04:05.000Z")
	dir := u.dir()
	if b, err := json.Marshal(r); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "result.json"), b, 0o644)
	}
	_ = os.Remove(filepath.Join(dir, "pending.json"))
	return r
}

// applyPending is the port of apply-update.js: re-read the package from disk, verify the signature
// again (what is verified is what is extracted), check version and downgrade, replace the binary.
func (u *Updater) applyPending() Result {
	dir := u.dir()
	pb, err := os.ReadFile(filepath.Join(dir, "pending.json"))
	if err != nil {
		return Result{OK: false, Error: "pending.json อ่านไม่ได้"}
	}
	var info struct{ File, Version, Signature string }
	if json.Unmarshal(pb, &info) != nil {
		return u.finish(Result{OK: false, Error: "pending.json อ่านไม่ได้"})
	}
	bad := func(msg string) Result { return u.finish(Result{OK: false, Error: msg}) }
	if !u.fileRE().MatchString(info.File) || !versionRE.MatchString(info.Version) {
		return bad("ข้อมูลแพ็กเกจไม่ถูกต้อง")
	}
	bytesPkg, err := os.ReadFile(filepath.Join(dir, info.File))
	if err != nil {
		return bad(err.Error())
	}
	if verifySig(bytesPkg, info.Signature) != nil {
		return bad("ลายเซ็นไม่ถูกต้อง")
	}
	bin, ver, err := extractPackage(bytesPkg, exeName(u.goos()))
	if err != nil {
		return bad(err.Error())
	}
	cur := u.version()
	if ver != info.Version {
		return bad("เวอร์ชันในแพ็กเกจไม่ตรงกับที่ประกาศ")
	}
	if !Newer(ver, cur) {
		return bad(fmt.Sprintf("เวอร์ชัน %s ไม่ใหม่กว่าที่ใช้อยู่ (%s)", ver, cur))
	}
	if otherPlatform(bin, u.goos(), u.goarch()) {
		return bad("แพ็กเกจนี้สร้างสำหรับเครื่องคนละแบบ")
	}
	exe, err := u.exePath()
	if err != nil {
		return bad(err.Error())
	}
	probe := u.Probe
	if probe == nil {
		probe = probeVersion
	}
	windows := u.goos() == "windows"
	backup := exe + ".prev"
	if windows {
		backup = exe + ".old"
	}
	if err := u.saveTrial(trial{Version: ver, From: cur, Backup: backup}); err != nil {
		return bad(err.Error())
	}
	if err := replaceExe(exe, bin, windows, func(tmp string) error { return probe(tmp, ver) }); err != nil {
		_ = os.Remove(u.trialFile())
		return bad(err.Error())
	}
	return u.finish(Result{OK: true, Version: ver, From: cur})
}

// extractPackage reads the binary and VERSION out of a release tarball; nothing is written to disk.
// otherPlatform reports a Go program built for a different OS or processor than this one.
func otherPlatform(bin []byte, goos, goarch string) bool {
	info, err := buildinfo.Read(bytes.NewReader(bin))
	if err != nil {
		return false // nothing to compare; signature and version were already checked
	}
	for _, s := range info.Settings {
		if (s.Key == "GOOS" && s.Value != goos) || (s.Key == "GOARCH" && s.Value != goarch) {
			return true
		}
	}
	return false
}

func extractPackage(pkg []byte, binName string) (bin []byte, version string, err error) {
	bad := errors.New("แพ็กเกจไม่ถูกต้อง")
	zr, e := gzip.NewReader(bytes.NewReader(pkg))
	if e != nil {
		return nil, "", bad
	}
	tr := tar.NewReader(zr)
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, "", bad
		}
		name := path.Clean(strings.ReplaceAll(h.Name, "\\", "/"))
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return nil, "", bad
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA {
			continue
		}
		switch name {
		case binName:
			if bin, e = io.ReadAll(io.LimitReader(tr, MaxUpdateBytes+1)); e != nil || len(bin) > MaxUpdateBytes {
				return nil, "", bad
			}
		case "VERSION":
			v, e := io.ReadAll(io.LimitReader(tr, 64))
			if e != nil {
				return nil, "", bad
			}
			version = strings.TrimSpace(string(v))
		}
	}
	if len(bin) == 0 || version == "" {
		return nil, "", errors.New("แพ็กเกจไม่ครบ")
	}
	return bin, version, nil
}

// replaceExe atomically swaps the binary: write next to it, then rename. Windows cannot rename over
// a running exe, so the old one is moved aside to <exe>.old first (restored if the swap fails);
// elsewhere the old one is kept as <exe>.prev via a hard link when possible.
// check gets the new file before anything is swapped; an error leaves the old program in place.
func replaceExe(exe string, bin []byte, windows bool, check func(tmp string) error) error {
	mode := os.FileMode(0o755)
	if st, err := os.Stat(exe); err == nil {
		mode = st.Mode().Perm() | 0o111
	}
	tmp := exe + ".new"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err = f.Write(bin); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = check(tmp)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if windows {
		old := exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			os.Remove(tmp)
			return err
		}
		if err := os.Rename(tmp, exe); err != nil {
			_ = os.Rename(old, exe)
			os.Remove(tmp)
			return err
		}
		return nil
	}
	_ = os.Remove(exe + ".prev")
	_ = os.Link(exe, exe+".prev")
	if err := os.Rename(tmp, exe); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// AutoApply checks, and installs a newer release without anyone clicking. Each version is tried once: a release
// that fails to install, or does not change the running version, must not restart the server again and again.
// A program that does not stay up is replaced by the previous one, see trial.go.
func (u *Updater) AutoApply() {
	st := u.Check()
	if !st.CanApply || st.State != "available" || st.Latest == nil {
		return
	}
	mark := filepath.Join(u.dir(), "auto-tried")
	if b, err := os.ReadFile(mark); err == nil && string(b) == st.Latest.Version {
		return
	}
	if err := os.MkdirAll(u.dir(), 0o755); err != nil {
		return
	}
	// written before installing: if it cannot be recorded, do not install
	if err := os.WriteFile(mark, []byte(st.Latest.Version), 0o644); err != nil {
		return
	}
	_, _ = u.Apply()
	u.mu.Lock()
	retry := u.noPackage
	u.mu.Unlock()
	if retry { // the network, not the release: try again at the next check
		_ = os.Remove(mark)
	}
}

// Status is the JSON for GET /api/update.
func (u *Updater) Status() Status {
	res := u.readResult()
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state == "installing" && res != nil {
		if _, err := os.Stat(filepath.Join(u.dir(), "pending.json")); err != nil && !res.OK {
			u.state, u.errMsg = "error", "ติดตั้งไม่สำเร็จ: "+res.Error
		}
	}
	st := Status{
		Current: u.version(), State: u.state, Error: u.errMsg, Latest: u.latest,
		Source: u.source(), CanApply: u.CanApply(), LastResult: res,
	}
	if st.State == "" {
		st.State = "idle"
	}
	if !u.checkedAt.IsZero() {
		st.CheckedAt = u.checkedAt.UnixMilli()
	}
	if u.latest != nil {
		l := *u.latest
		st.Latest = &l
	}
	return st
}

func (u *Updater) readResult() *Result {
	b, err := os.ReadFile(filepath.Join(u.dir(), "result.json"))
	if err != nil {
		return nil
	}
	var r Result
	if json.Unmarshal(b, &r) != nil {
		return nil
	}
	return &r
}

// ReleaseFile validates a name from /updates/<name> and returns the file in the release dir.
func (u *Updater) ReleaseFile(name string) (string, bool) {
	if !nameRE.MatchString(name) || strings.HasPrefix(name, ".") {
		return "", false
	}
	return filepath.Join(u.releaseDir(), name), true
}

// BuildRelease packs the binary at binPath for goos/goarch into outDir as giv-<os>-<arch>-<version>.tar.gz
// (entries: giv[.exe], VERSION), signs the exact bytes and writes latest-<os>-<arch>.json.
func BuildRelease(binPath, version, notes, goos, goarch string, priv ed25519.PrivateKey, outDir string) (*Manifest, error) {
	if !versionRE.MatchString(version) {
		return nil, errors.New("bad version")
	}
	bin, err := os.ReadFile(binPath)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range []struct {
		n string
		b []byte
		m int64
	}{{exeName(goos), bin, 0o755}, {"VERSION", []byte(version + "\n"), 0o644}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.n, Mode: f.m, Size: int64(len(f.b)), Typeflag: tar.TypeReg}); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.b); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	sum := sha256.Sum256(b)
	m := &Manifest{
		Version: version, File: PackageName(goos, goarch, version), SHA256: hex.EncodeToString(sum[:]),
		Size: int64(len(b)), Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, b)),
		Notes: notes, Date: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(outDir, m.File), b, 0o644); err != nil {
		return nil, err
	}
	mj, _ := json.MarshalIndent(m, "", "  ")
	return m, os.WriteFile(filepath.Join(outDir, ManifestName(goos, goarch)), append(mj, '\n'), 0o644)
}

// Package-level helpers on DefaultUpdater.

// Check is DefaultUpdater.Check.
func Check() Status { return DefaultUpdater.Check() }

// Apply is DefaultUpdater.Apply.
func Apply() (Status, error) { return DefaultUpdater.Apply() }

// AutoApply is DefaultUpdater.AutoApply.
func AutoApply() { DefaultUpdater.AutoApply() }

// UpdateStatus is DefaultUpdater.Status.
func UpdateStatus() Status { return DefaultUpdater.Status() }

// ReleaseFile is DefaultUpdater.ReleaseFile.
func ReleaseFile(name string) (string, bool) { return DefaultUpdater.ReleaseFile(name) }
