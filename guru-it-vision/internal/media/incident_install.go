package media

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"giv/internal/store"
)

// Everything the incident watch downloads, pinned by size and SHA-256.
type incFile struct {
	name, url, sha string
	size           int64
}

const (
	incRunner = iota
	incModel
	incVision
)

var incFiles = []incFile{
	{"llama-b13683.zip", "https://github.com/ggml-org/llama.cpp/releases/download/b13683/llama-b13683-bin-win-vulkan-x64.zip",
		"1ead5466700663b7229ec90b5634e68352a88eb206726462352778610ce95f3a", 31161518},
	{"Qwen3.5-2B-Q4_K_M.gguf", "https://huggingface.co/unsloth/Qwen3.5-2B-GGUF/resolve/f6d5376be1edb4d416d56da11e5397a961aca8ae/Qwen3.5-2B-Q4_K_M.gguf",
		"aaf42c8b7c3cab2bf3d69c355048d4a0ee9973d48f16c731c0520ee914699223", 1280835840},
	{"Qwen3.5-2B-mmproj-F16.gguf", "https://huggingface.co/unsloth/Qwen3.5-2B-GGUF/resolve/f6d5376be1edb4d416d56da11e5397a961aca8ae/mmproj-F16.gguf",
		"7035e9cb8d7c6a9681d07eef9a364783e86ea4cd73faab2eabb4f43a101830c7", 668227264},
}

var errBadDownload = errors.New("ไฟล์ที่ดาวน์โหลดไม่ตรงกับต้นฉบับ จึงลบทิ้งแล้ว")

func incidentDir() string       { return filepath.Join(store.DataDir, "incident") }
func incidentPath(i int) string { return filepath.Join(incidentDir(), incFiles[i].name) }
func incidentBin() string       { return strings.TrimSuffix(incidentPath(incRunner), ".zip") }
func hasSize(p string, n int64) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() == n
}

func incidentBytes() (n int64) {
	for _, f := range incFiles {
		n += f.size
	}
	return n
}

func incidentInstalled() bool {
	_, err := os.Stat(filepath.Join(incidentBin(), "llama-server.exe"))
	return err == nil && hasSize(incidentPath(incModel), incFiles[incModel].size) && hasSize(incidentPath(incVision), incFiles[incVision].size)
}

// installIncident downloads what is missing (a broken download continues where it stopped) and
// unpacks the runner. A file gets its final name only after its checksum matched.
func installIncident(ctx context.Context) error {
	if err := os.MkdirAll(incidentDir(), 0o700); err != nil {
		return err
	}
	inc.Lock()
	inc.got = 0
	inc.Unlock()
	left := incidentBytes()
	for i, f := range incFiles {
		if hasSize(incidentPath(i), f.size) {
			left -= f.size
		} else if st, err := os.Stat(incidentPath(i) + ".part"); err == nil {
			left -= st.Size()
		}
	}
	if _, free, err := statDisk(incidentDir()); err == nil && free < uint64(left)+1<<30 { // keep 1 GB for the system
		return fmt.Errorf("พื้นที่ในไดรฟ์ของระบบไม่พอ ต้องว่างอย่างน้อย %d GB", left>>30+2)
	}
	for i, f := range incFiles {
		if err := fetchIncident(ctx, f, incidentPath(i)); err != nil {
			return err
		}
	}
	return unpackRunner(incidentPath(incRunner), incidentBin())
}

func addGot(n int64) {
	inc.Lock()
	inc.got += n
	inc.Unlock()
}

func fetchIncident(ctx context.Context, f incFile, dst string) error {
	if hasSize(dst, f.size) {
		addGot(f.size)
		return nil
	}
	part := dst + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	have, err := out.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if have < f.size {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", f.url, nil)
		if err != nil {
			return err
		}
		if have > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		}
		stall := time.AfterFunc(time.Minute, cancel)
		defer stall.Stop()
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return errors.New("ดาวน์โหลดไม่สำเร็จ ตรวจสอบอินเทอร์เน็ต ระบบจะลองใหม่เอง")
		}
		defer res.Body.Close()
		if res.StatusCode == 200 && have > 0 { // the server does not continue: start over
			if err := out.Truncate(0); err != nil {
				return err
			}
			if have, err = out.Seek(0, io.SeekStart); err != nil {
				return err
			}
		} else if res.StatusCode/100 != 2 {
			return fmt.Errorf("ดาวน์โหลดไม่สำเร็จ (HTTP %d) ระบบจะลองใหม่เอง", res.StatusCode)
		}
		if res.ContentLength >= 0 && res.ContentLength != f.size-have { // a login page of the network, not the file
			return errors.New("ดาวน์โหลดไม่สำเร็จ เครือข่ายส่งไฟล์อื่นมาแทน ระบบจะลองใหม่เอง")
		}
		addGot(have)
		body := io.LimitReader(res.Body, f.size-have)
		buf := make([]byte, 1<<20)
		for {
			n, rerr := body.Read(buf)
			if n > 0 {
				stall.Reset(time.Minute)
				if _, err := out.Write(buf[:n]); err != nil {
					return err
				}
				have += int64(n)
				addGot(int64(n))
			}
			if rerr != nil {
				break
			}
		}
		if have < f.size {
			return errors.New("การดาวน์โหลดขาดช่วง ระบบจะโหลดต่อจากเดิมเอง")
		}
	} else {
		addGot(f.size)
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, out); err != nil {
		return err
	}
	out.Close()
	if hex.EncodeToString(h.Sum(nil)) != f.sha {
		_ = os.Remove(part)
		return errBadDownload
	}
	return os.Rename(part, dst)
}

// unpackRunner extracts the server program and its libraries (not the other tools in the package).
func unpackRunner(src, dst string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	tmp := dst + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	for _, e := range z.File {
		name := filepath.Base(filepath.FromSlash(e.Name)) // never outside tmp
		if name != "llama-server.exe" && !strings.HasSuffix(name, ".dll") && !strings.HasPrefix(name, "LICENSE") {
			continue
		}
		if err := unzipTo(e, filepath.Join(tmp, name)); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func unzipTo(e *zip.File, dst string) error {
	r, err := e.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return err
}
