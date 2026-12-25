package media

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"giv/internal/store"
)

func testJPEG(v uint8) []byte {
	img := image.NewGray(image.Rect(0, 0, 128, 72))
	for i := range img.Pix {
		img.Pix[i] = v
	}
	img.SetGray(0, 0, color.Gray{Y: v})
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, nil)
	return b.Bytes()
}

func TestIncidentLook(t *testing.T) {
	old := incConfirmWait
	incConfirmWait = 0
	inc.Lock()
	inc.labels = map[string]bool{"fire": true, "crash": true}
	inc.Unlock()
	t.Cleanup(func() { incConfirmWait = old; SetIncident(false, nil) })

	c := &incCam{seen: map[string]time.Time{}}
	shade, asked := uint8(0), 0
	run := func(answers ...string) string {
		t.Helper()
		shade += 40 // a changed picture
		asked = 0
		label, _, _, err := c.look(context.Background(), func() ([]byte, error) { return testJPEG(shade), nil },
			func([]byte) (string, float64, error) { asked++; return answers[asked-1], 0.9, nil })
		if err != nil {
			t.Fatal(err)
		}
		return label
	}
	if l := run("normal"); l != "" || asked != 1 {
		t.Fatalf("normal: %q after %d", l, asked)
	}
	shade -= 40 // same picture again: the model is not asked
	if l := run(); l != "" || asked != 0 {
		t.Fatalf("unchanged picture: %q after %d", l, asked)
	}
	if l := run("fire", "normal"); l != "" {
		t.Fatalf("one single answer must not alarm: %q", l)
	}
	if l := run("smoke"); l != "" || asked != 1 {
		t.Fatalf("not chosen: %q after %d", l, asked)
	}
	if l := run("fire", "fire"); l != "fire" {
		t.Fatalf("confirmed fire: %q", l)
	}
	if l := run("fire"); l != "" || asked != 1 {
		t.Fatalf("the same fire alarmed twice: %q after %d", l, asked)
	}
	if l := run("crash", "crash"); l != "crash" {
		t.Fatalf("a crash during a fire: %q", l)
	}

	inc.Lock()
	inc.labels = map[string]bool{"fire": true, "smoke": true}
	inc.Unlock()
	c = &incCam{seen: map[string]time.Time{}}
	if l := run("smoke", "smoke"); l != "smoke" {
		t.Fatalf("smoke: %q", l)
	}
	if l := run("fire", "fire"); l != "fire" {
		t.Fatalf("flames after smoke must alarm: %q", l)
	}
	if l := run("smoke"); l != "" || asked != 1 {
		t.Fatalf("smoke of a reported fire alarmed: %q after %d", l, asked)
	}
}

func TestIncidentInstall(t *testing.T) {
	oldFiles, oldDir := incFiles, store.DataDir
	t.Cleanup(func() { incFiles, store.DataDir = oldFiles, oldDir })
	store.DataDir = t.TempDir()

	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	for _, n := range []string{"llama-server.exe", "ggml.dll", "llama-cli.exe", "../evil.dll"} {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(n))
	}
	zw.Close()
	data := map[string][]byte{"/r.zip": z.Bytes(), "/m": bytes.Repeat([]byte("model"), 1000), "/v": []byte("vision")}
	ranges := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			ranges++
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data[r.URL.Path]))
	}))
	defer srv.Close()
	mk := func(name, path string) incFile {
		sum := sha256.Sum256(data[path])
		return incFile{name, srv.URL + path, hex.EncodeToString(sum[:]), int64(len(data[path]))}
	}
	incFiles = []incFile{mk("r.zip", "/r.zip"), mk("m.gguf", "/m"), mk("v.gguf", "/v")}

	// half of the model is already there: it must continue, not start over
	_ = os.MkdirAll(incidentDir(), 0o700)
	_ = os.WriteFile(incidentPath(incModel)+".part", data["/m"][:2000], 0o600)
	if err := installIncident(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !incidentInstalled() || ranges != 1 {
		t.Fatalf("installed=%v ranges=%d", incidentInstalled(), ranges)
	}
	if got, _ := os.ReadFile(incidentPath(incModel)); !bytes.Equal(got, data["/m"]) {
		t.Fatal("the continued file is wrong")
	}
	if _, err := os.Stat(filepath.Join(incidentBin(), "llama-cli.exe")); err == nil {
		t.Fatal("unpacked a tool that is not needed")
	}
	if _, err := os.Stat(filepath.Join(incidentDir(), "evil.dll")); err == nil {
		t.Fatal("a file escaped the folder")
	}

	// a changed file is refused and removed
	_ = os.Remove(incidentPath(incVision))
	data["/v"] = []byte("vIsion")
	if err := installIncident(context.Background()); !errors.Is(err, errBadDownload) {
		t.Fatalf("changed file: %v", err)
	}
	if _, err := os.Stat(incidentPath(incVision) + ".part"); err == nil || incidentInstalled() {
		t.Fatal("the bad file was kept")
	}
}
