//go:build windows

// GuruView desktop app: shows the GuruView web page in its own window (Microsoft WebView2), not in a browser.
//
//	guruview.exe [url]      default http://localhost:18080
//
// Build: bash tools/build-go.sh (output guruview-windows-amd64.exe). icon.png is a copy of public/icon.png.
// Own module (go.mod) so the server stays standard-library only.
package main

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

//go:embed icon.png
var iconPNG []byte

const defaultURL = "http://localhost:18080"

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	pSendMessage     = user32.NewProc("SendMessageW")
	pCreateIcon      = user32.NewProc("CreateIconFromResourceEx")
	pGetWindowLong   = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLong   = user32.NewProc("SetWindowLongPtrW")
	pSetWindowPos    = user32.NewProc("SetWindowPos")
	pGetWindowRect   = user32.NewProc("GetWindowRect")
	pMonitorFromWnd  = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW = user32.NewProc("GetMonitorInfoW")
	pSetDPIAware     = user32.NewProc("SetProcessDPIAware")
	pWorkArea        = user32.NewProc("SystemParametersInfoW")
)

type rect struct{ left, top, right, bottom int32 }
type monitorInfo struct {
	size    uint32
	monitor rect
	work    rect
	flags   uint32
}

func main() {
	url := defaultURL
	if len(os.Args) > 1 {
		url = os.Args[1]
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		fail("Address must start with http:// or https://: " + url)
	}
	_, _, _ = pSetDPIAware.Call() // real pixels: without this Windows scales the window up and it looks blurry
	width, height := startSize()
	// cookies and saved settings (screen lock, theme, sidebar) live here, per Windows user
	data := filepath.Join(os.Getenv("LOCALAPPDATA"), "GuruView", "WebView2")
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:      data,
		AutoFocus:     true,
		WindowOptions: webview2.WindowOptions{Title: "GuruView", Width: width, Height: height, Center: true},
	})
	if w == nil {
		if openInBrowserApp(url) {
			return
		}
		fail("Microsoft Edge WebView2 Runtime is needed to open GuruView.\nInstall it from https://go.microsoft.com/fwlink/p/?LinkId=2124703 or open " + url + " in a browser.")
	}
	defer w.Destroy()
	hwnd := uintptr(w.Window())
	setIcon(hwnd)
	// the page's full-screen button: make the whole window full screen, not only the page inside it
	_ = w.Bind("givFullscreen", func(on bool) { w.Dispatch(func() { setFullscreen(hwnd, on) }) })
	w.Init(`document.addEventListener('fullscreenchange', function () { window.givFullscreen(!!document.fullscreenElement); });`)
	w.Navigate(url)
	w.Run()
}

// startSize is 85% of the screen's usable area, so it fits on small and scaled screens.
func startSize() (uint, uint) {
	var wa rect
	if ok, _, _ := pWorkArea.Call(0x0030, 0, uintptr(unsafe.Pointer(&wa)), 0); ok == 0 || wa.right <= wa.left {
		return 1280, 760
	}
	return uint(wa.right-wa.left) * 85 / 100, uint(wa.bottom-wa.top) * 85 / 100
}

// openInBrowserApp is the fallback when WebView2 is missing: the same page in an Edge or Chrome app window.
func openInBrowserApp(url string) bool {
	for _, p := range []string{
		os.Getenv("ProgramFiles") + `\Microsoft\Edge\Application\msedge.exe`, os.Getenv("ProgramFiles(x86)") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Google\Chrome\Application\chrome.exe`, os.Getenv("ProgramFiles(x86)") + `\Google\Chrome\Application\chrome.exe`,
	} {
		if _, err := os.Stat(p); err == nil {
			return exec.Command(p, "--app="+url).Start() == nil
		}
	}
	return false
}

func fail(msg string) {
	t, _ := windows.UTF16PtrFromString("GuruView")
	m, _ := windows.UTF16PtrFromString(msg)
	_, _ = windows.MessageBox(0, m, t, windows.MB_OK|windows.MB_ICONERROR)
	os.Exit(1)
}

// setIcon gives the window and taskbar button the GuruView icon (PNG data, Windows Vista and later).
func setIcon(hwnd uintptr) {
	const wmSetIcon, iconSmall, iconBig = 0x80, 0, 1
	for _, e := range []struct{ kind, px uintptr }{{iconBig, 256}, {iconSmall, 32}} {
		h, _, _ := pCreateIcon.Call(uintptr(unsafe.Pointer(&iconPNG[0])), uintptr(len(iconPNG)), 1, 0x00030000, e.px, e.px, 0)
		if h != 0 {
			_, _, _ = pSendMessage.Call(hwnd, wmSetIcon, e.kind, h)
		}
	}
}

var windowedStyle uintptr
var windowedRect rect

// setFullscreen switches the window between normal and covering its whole monitor.
// shortcut: a maximized window comes back as a normal one, not maximized again.
func setFullscreen(hwnd uintptr, on bool) {
	const overlapped, swpFlags = 0x00CF0000, 0x0020 | 0x0004 | 0x0200 // FRAMECHANGED | NOZORDER | NOOWNERZORDER
	idx := ^uintptr(15)                                               // GWL_STYLE (-16) as an unsigned argument
	if on {
		windowedStyle, _, _ = pGetWindowLong.Call(hwnd, idx)
		_, _, _ = pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&windowedRect)))
		mon, _, _ := pMonitorFromWnd.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
		mi := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
		_, _, _ = pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
		_, _, _ = pSetWindowLong.Call(hwnd, idx, windowedStyle&^overlapped)
		_, _, _ = pSetWindowPos.Call(hwnd, 0, uintptr(mi.monitor.left), uintptr(mi.monitor.top),
			uintptr(mi.monitor.right-mi.monitor.left), uintptr(mi.monitor.bottom-mi.monitor.top), swpFlags)
		return
	}
	if windowedStyle == 0 {
		return
	}
	_, _, _ = pSetWindowLong.Call(hwnd, idx, windowedStyle)
	r := windowedRect
	_, _, _ = pSetWindowPos.Call(hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), swpFlags)
}
