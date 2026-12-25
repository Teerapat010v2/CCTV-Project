package hub

// Rollback: a freshly installed version is on trial until it has run for a while. If it keeps stopping before
// that, the previous program is put back. The service manager does the restarting.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const trialStarts = 3

type trial struct {
	Version string `json:"version"`
	From    string `json:"from"`
	Backup  string `json:"backup"`
	Starts  int    `json:"starts"`
}

func (u *Updater) trialFile() string { return filepath.Join(u.dir(), "trial.json") }

func (u *Updater) saveTrial(t trial) error {
	b, _ := json.Marshal(t)
	return os.WriteFile(u.trialFile(), b, 0o644)
}

func (u *Updater) exePath() (string, error) {
	if u.ExePath != "" {
		return u.ExePath, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}

// probeVersion starts a downloaded program once ("giv version") before it replaces the running one.
func probeVersion(exe, version string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "version").Output()
	if err != nil {
		return fmt.Errorf("รุ่นใหม่เปิดไม่ขึ้นบนเครื่องนี้ จึงยังใช้รุ่นเดิมต่อ (%v)", err)
	}
	if !strings.Contains(" "+strings.Join(strings.Fields(string(out)), " ")+" ", " "+version+" ") {
		return fmt.Errorf("รุ่นใหม่ตอบเลขรุ่นไม่ตรง จึงยังใช้รุ่นเดิมต่อ")
	}
	return nil
}

// StartTrial is the first thing the program does. It returns true when it has put the previous version back:
// the caller must then exit with ExitCodeRestart.
func (u *Updater) StartTrial() bool {
	exe, err := u.exePath()
	if err != nil {
		return false
	}
	var t trial
	b, err := os.ReadFile(u.trialFile())
	if err != nil || json.Unmarshal(b, &t) != nil || t.Version != u.version() {
		u.cleanUp() // no update waiting, or another version was installed by hand since
		return false
	}
	if t.Starts++; t.Starts <= trialStarts {
		if err := u.saveTrial(t); err != nil {
			log.Println("[update] trial not saved:", err)
		}
		return false
	}
	_ = os.Remove(u.trialFile())
	bad := exe + ".bad"
	_ = os.Remove(bad)
	if err := os.Rename(exe, bad); err != nil {
		log.Println("[update] rollback failed:", err)
		return false
	}
	if err := os.Rename(t.Backup, exe); err != nil {
		_ = os.Rename(bad, exe)
		log.Println("[update] rollback failed:", err)
		return false
	}
	_ = os.WriteFile(filepath.Join(u.dir(), "auto-tried"), []byte(t.Version), 0o644) // not installed again by itself
	u.finish(Result{OK: false, Version: t.Version, From: t.From,
		Error: fmt.Sprintf("รุ่น %s เปิดไม่ขึ้น ระบบย้อนกลับมาใช้รุ่น %s ให้แล้ว", t.Version, t.From)})
	log.Printf("[update] version %s did not stay up; back to %s", t.Version, t.From)
	return true
}

// EndTrial accepts the running version and removes what an update left behind (best effort).
func (u *Updater) EndTrial() {
	var t trial
	if b, err := os.ReadFile(u.trialFile()); err == nil && json.Unmarshal(b, &t) == nil && t.Version != u.version() {
		return // a newer version was installed a moment ago and starts next: its backup is still needed
	}
	u.cleanUp()
}

func (u *Updater) cleanUp() {
	_ = os.Remove(u.trialFile())
	if exe, err := u.exePath(); err == nil {
		_ = os.Remove(exe + ".old") // Windows keeps the previous program here
		_ = os.Remove(exe + ".bad")
	}
}
