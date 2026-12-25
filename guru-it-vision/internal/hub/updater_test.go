package hub

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1.0.1", "1.0.0", true}, {"1.0.0", "1.0.1", false}, {"1.0.0", "1.0.0", false},
		{"1.10.0", "1.9.9", true}, {"2.0.0", "1.99.99", true}, {"0.1.0", "0.0.9", true},
		{"1.0", "1.0.0", false}, {"1.0.1", "1.0", true}, {"x", "0.0.1", false},
	}
	for _, c := range cases {
		if Newer(c.a, c.b) != c.want {
			t.Errorf("Newer(%q,%q) != %v", c.a, c.b, c.want)
		}
	}
}

func TestEmbeddedKey(t *testing.T) {
	k, err := ParsePublicKeyPEM([]byte(publicKeyPEM))
	if err != nil || len(k) != ed25519.PublicKeySize {
		t.Fatal(err)
	}
}

func TestReleaseFile(t *testing.T) {
	u := &Updater{ReleaseDir: "/rel"}
	for _, n := range []string{"latest.json", "giv-linux-amd64-1.0.0.tar.gz", "a_b-c.d"} {
		if p, ok := u.ReleaseFile(n); !ok || filepath.Base(p) != n {
			t.Errorf("%s rejected", n)
		}
	}
	for _, n := range []string{"", "../x", "..", ".hidden", "a/b", "a\\b", "x/../y", "a b", "a\x00b", "é.tar.gz"} {
		if _, ok := u.ReleaseFile(n); ok {
			t.Errorf("%q accepted", n)
		}
	}
}

type env struct {
	u    *Updater
	srv  *httptest.Server
	priv ed25519.PrivateKey
	rel  string
	exe  string
	exit chan int
	hits int32
}

func newEnv(t *testing.T, curVersion string) *env {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old := PublicKey
	PublicKey = pub
	t.Cleanup(func() { PublicKey = old })
	tmp := t.TempDir()
	e := &env{priv: priv, rel: filepath.Join(tmp, "rel"), exe: filepath.Join(tmp, "giv"), exit: make(chan int, 1)}
	os.WriteFile(e.exe, []byte("OLD-BINARY"), 0o755)
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&e.hits, 1)
		name := strings.TrimPrefix(r.URL.Path, "/")
		f, ok := (&Updater{ReleaseDir: e.rel}).ReleaseFile(name)
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, f)
	}))
	t.Cleanup(e.srv.Close)
	e.u = &Updater{
		Version: curVersion, Dir: filepath.Join(tmp, "update"), ReleaseDir: e.rel, SourceFn: func() string { return e.srv.URL + "/" },
		GOOS: "linux", GOARCH: "amd64", ExePath: e.exe, SelfUpdate: true, ExitDelay: time.Millisecond,
		Exit: func(c int) { e.exit <- c }, state: "idle",
		Probe: func(string, string) error { return nil },
	}
	return e
}

func (e *env) release(t *testing.T, version string) *Manifest {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "newbin")
	os.WriteFile(bin, []byte("NEW-BINARY-"+version), 0o755)
	m, err := BuildRelease(bin, version, "notes", "linux", "amd64", e.priv, e.rel)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func (e *env) exeContent() string { b, _ := os.ReadFile(e.exe); return string(b) }

func TestUpdateHappyPath(t *testing.T) {
	e := newEnv(t, "0.1.0")
	if st := e.u.Status(); st.State != "idle" || st.CanApply != true || st.Latest != nil {
		t.Fatalf("%+v", st)
	}
	e.release(t, "0.2.0")
	st := e.u.Check()
	if st.State != "available" || st.Latest == nil || st.Latest.Version != "0.2.0" || st.Latest.Notes != "notes" || st.CheckedAt == 0 {
		t.Fatalf("%+v", st)
	}
	st, err := e.u.Apply()
	if err != nil || st.State != "installing" {
		t.Fatalf("%+v %v", st, err)
	}
	if e.exeContent() != "NEW-BINARY-0.2.0" {
		t.Fatalf("exe %q", e.exeContent())
	}
	if _, err := os.Stat(e.exe + ".prev"); err != nil {
		t.Error("no .prev backup")
	}
	if st.LastResult == nil || !st.LastResult.OK || st.LastResult.From != "0.1.0" {
		t.Fatalf("%+v", st.LastResult)
	}
	select {
	case c := <-e.exit:
		if c != ExitCodeRestart {
			t.Fatal(c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no exit")
	}
}

func TestUpdateCurrentAndDowngrade(t *testing.T) {
	e := newEnv(t, "0.3.0")
	e.release(t, "0.2.0")
	if st := e.u.Check(); st.State != "current" {
		t.Fatalf("%+v", st)
	}
	if _, err := e.u.Apply(); err == nil {
		t.Fatal("apply without update must fail")
	}
	// forced downgrade past the check: installer refuses (second line of defence)
	e.u.mu.Lock()
	e.u.state = "available"
	e.u.mu.Unlock()
	st, _ := e.u.Apply()
	if st.State != "error" || !strings.Contains(st.Error, "ไม่ใหม่กว่า") || e.exeContent() != "OLD-BINARY" {
		t.Fatalf("%+v exe=%q", st, e.exeContent())
	}
	if st.LastResult == nil || st.LastResult.OK {
		t.Fatalf("%+v", st.LastResult)
	}
}

func TestUpdateRejections(t *testing.T) {
	t.Run("bad checksum", func(t *testing.T) {
		e := newEnv(t, "0.1.0")
		m := e.release(t, "0.2.0")
		m.SHA256 = strings.Repeat("0", 64)
		writeManifest(t, e, m)
		e.u.Check()
		st, _ := e.u.Apply()
		if st.State != "error" || !strings.Contains(st.Error, "checksum") || e.exeContent() != "OLD-BINARY" {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("tampered package", func(t *testing.T) {
		e := newEnv(t, "0.1.0")
		m := e.release(t, "0.2.0")
		p := filepath.Join(e.rel, m.File)
		b, _ := os.ReadFile(p)
		b[len(b)/2] ^= 0xff
		os.WriteFile(p, b, 0o644) // sha in manifest now also wrong
		e.u.Check()
		if st, _ := e.u.Apply(); st.State != "error" || e.exeContent() != "OLD-BINARY" {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("tampered package with matching checksum", func(t *testing.T) {
		e := newEnv(t, "0.1.0")
		m := e.release(t, "0.2.0")
		p := filepath.Join(e.rel, m.File)
		b, _ := os.ReadFile(p)
		b = append(b, 0) // still valid gzip, signature no longer matches
		os.WriteFile(p, b, 0o644)
		m.SHA256 = sum(b)
		writeManifest(t, e, m)
		e.u.Check()
		st, _ := e.u.Apply()
		if st.State != "error" || !strings.Contains(st.Error, "ลายเซ็น") || e.exeContent() != "OLD-BINARY" {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("wrong key", func(t *testing.T) {
		e := newEnv(t, "0.1.0")
		e.release(t, "0.2.0")
		other, _, _ := ed25519.GenerateKey(rand.Reader)
		PublicKey = other
		e.u.Check()
		st, _ := e.u.Apply()
		if st.State != "error" || !strings.Contains(st.Error, "ลายเซ็น") || e.exeContent() != "OLD-BINARY" {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("version lie: old signed package announced as new", func(t *testing.T) {
		e := newEnv(t, "0.5.0")
		m := e.release(t, "0.2.0") // genuinely signed, but old
		m.Version = "0.9.0"
		writeManifest(t, e, m)
		e.u.Check()
		st, _ := e.u.Apply()
		if st.State != "error" || !strings.Contains(st.Error, "เวอร์ชันในแพ็กเกจไม่ตรง") || e.exeContent() != "OLD-BINARY" {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("bad manifest", func(t *testing.T) {
		e := newEnv(t, "0.1.0")
		m := e.release(t, "0.2.0")
		for _, f := range []string{"../evil.tar.gz", "guru-it-vision-0.2.0.tar.gz", "giv-windows-amd64.tar.gz", "x/giv-linux-amd64.tar.gz"} {
			mm := *m
			mm.File = f
			writeManifest(t, e, &mm)
			if st := e.u.Check(); st.State != "error" || st.Error != "เช็กอัปเดตไม่สำเร็จ: ข้อมูลอัปเดตไม่ถูกต้อง" {
				t.Fatalf("%s: %+v", f, st)
			}
		}
	})
	t.Run("no source / http error", func(t *testing.T) {
		e := newEnv(t, "0.1.0")
		e.u.SourceFn = func() string { return "" }
		if st := e.u.Check(); st.Error != "ยังไม่ได้ตั้งที่อยู่เซิร์ฟเวอร์อัปเดต" {
			t.Fatalf("%+v", st)
		}
		e.u.SourceFn = func() string { return e.srv.URL }
		if st := e.u.Check(); !strings.Contains(st.Error, "ตอบกลับ 404") { // no manifest published
			t.Fatalf("%+v", st)
		}
	})
	t.Run("cannot apply", func(t *testing.T) {
		e := newEnv(t, "0.1.0")
		e.u.SelfUpdate = false
		t.Setenv("GIV_SELF_UPDATE", "")
		if _, err := e.u.Apply(); err == nil || e.u.CanApply() {
			t.Fatal("should refuse")
		}
	})
}

func TestExtractPathTraversal(t *testing.T) {
	for _, bad := range []string{"../giv", "/etc/giv", "a/../../giv"} {
		if _, _, err := extractPackage(tarGz(map[string]string{bad: "x", "giv": "bin", "VERSION": "1.0.0"}), "giv"); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, _, err := extractPackage([]byte("not gzip"), "giv"); err == nil {
		t.Fatal("garbage accepted")
	}
	if _, _, err := extractPackage(tarGz(map[string]string{"giv": "bin"}), "giv"); err == nil {
		t.Fatal("missing VERSION accepted")
	}
	bin, v, err := extractPackage(tarGz(map[string]string{"./giv": "bin", "VERSION": "1.0.0\n", "extra/x": "y"}), "giv")
	if err != nil || string(bin) != "bin" || v != "1.0.0" {
		t.Fatal(err, string(bin), v)
	}
}

func TestReplaceExeWindowsStrategy(t *testing.T) {
	d := t.TempDir()
	exe := filepath.Join(d, "giv.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	if err := replaceExe(exe, []byte("new"), true, func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Fatal(string(b))
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old" {
		t.Fatal("old not kept")
	}
	if _, err := os.Stat(exe + ".new"); err == nil {
		t.Fatal("tmp left")
	}
}

func sum(b []byte) string {
	h := sha256Sum(b)
	return h
}

func writeManifest(t *testing.T, e *env, m *Manifest) {
	t.Helper()
	b, _ := jsonMarshal(m)
	if err := os.WriteFile(filepath.Join(e.rel, ManifestName("linux", "amd64")), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPickSource(t *testing.T) {
	for _, c := range []struct{ set, env, built, want string }{
		{"a", "b", "c", "a"}, {"  ", "b", "c", "b"}, {"", "", "c", "c"}, {"", "", "", ""},
	} {
		if got := pickSource(c.set, c.env, c.built); got != c.want {
			t.Errorf("pickSource(%q,%q,%q) = %q, want %q", c.set, c.env, c.built, got, c.want)
		}
	}
}

func TestAutoApply(t *testing.T) {
	e := newEnv(t, "0.1.0")
	e.release(t, "0.2.0")
	e.u.AutoApply()
	if e.exeContent() != "NEW-BINARY-0.2.0" {
		t.Fatalf("not installed: %q", e.exeContent())
	}
	<-e.exit
	// the program still says 0.1.0 (a release that did not take): the same version is not installed again
	os.WriteFile(e.exe, []byte("OLD-BINARY"), 0o755)
	e.u.state = "idle"
	e.u.AutoApply()
	if e.exeContent() != "OLD-BINARY" {
		t.Fatal("same version installed twice: restart loop")
	}
}

func TestOtherPlatformAndRetry(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	bin, err := os.ReadFile(self)
	if err != nil {
		t.Skip(err)
	}
	if otherPlatform(bin, runtime.GOOS, runtime.GOARCH) || !otherPlatform(bin, "plan9", runtime.GOARCH) {
		t.Error("platform of a real program not read")
	}
	if otherPlatform([]byte("not a program"), "linux", "amd64") {
		t.Error("unreadable content must be left to the other checks")
	}
}
