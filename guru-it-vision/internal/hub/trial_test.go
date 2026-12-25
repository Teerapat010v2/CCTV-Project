package hub

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBadUpdateRollsBack(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		e := newEnv(t, "0.1.0")
		e.u.GOOS = goos
		bin := filepath.Join(t.TempDir(), "newbin")
		os.WriteFile(bin, []byte("NEW"), 0o755)
		if _, err := BuildRelease(bin, "0.2.0", "", goos, "amd64", e.priv, e.rel); err != nil {
			t.Fatal(err)
		}
		e.u.Check()
		if st, err := e.u.Apply(); err != nil || st.State != "installing" {
			t.Fatalf("%s: %+v %v", goos, st, err)
		}
		<-e.exit
		e.u.EndTrial() // the old program, in its last second: must not touch the backup of the new one
		e.u.Version = "0.2.0"
		for i := 1; i <= trialStarts; i++ {
			if e.u.StartTrial() || e.exeContent() != "NEW" {
				t.Fatalf("%s: rolled back too early (start %d)", goos, i)
			}
		}
		if !e.u.StartTrial() || e.exeContent() != "OLD-BINARY" {
			t.Fatalf("%s: not rolled back: %q", goos, e.exeContent())
		}
		e.u.Version, e.u.state = "0.1.0", "idle"
		if e.u.StartTrial() {
			t.Fatalf("%s: rolled back twice", goos)
		}
		if r := e.u.Status().LastResult; r == nil || r.OK || r.From != "0.1.0" || !strings.Contains(r.Error, "0.2.0") {
			t.Fatalf("%s: result %+v", goos, r)
		}
		e.u.AutoApply()
		if e.exeContent() != "OLD-BINARY" {
			t.Fatalf("%s: the bad version was installed again", goos)
		}
	}
}

func TestGoodUpdateIsKept(t *testing.T) {
	e := newEnv(t, "0.1.0")
	e.release(t, "0.2.0")
	e.u.Check()
	e.u.Apply()
	<-e.exit
	e.u.Version = "0.2.0"
	e.u.StartTrial()
	e.u.EndTrial()
	for i := 0; i < trialStarts+2; i++ {
		if e.u.StartTrial() {
			t.Fatal("an accepted version was rolled back")
		}
	}
}

func TestProgramThatDoesNotStartIsNotInstalled(t *testing.T) {
	e := newEnv(t, "0.1.0")
	e.release(t, "0.2.0")
	e.u.Probe = func(string, string) error { return errors.New("does not start") }
	e.u.Check()
	if st, _ := e.u.Apply(); st.State != "error" || e.exeContent() != "OLD-BINARY" {
		t.Fatalf("%+v %q", st, e.exeContent())
	}
	if _, err := os.Stat(e.u.trialFile()); err == nil {
		t.Fatal("trial left behind")
	}
}
