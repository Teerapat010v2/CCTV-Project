package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"giv/internal/audit"
	"giv/internal/cam"
	"giv/internal/httpx"
	"giv/internal/media"
	"giv/internal/store"
)

// loginInfo is the RTSP login state of a camera. A wrong password is NOT retried automatically: repeated
// failures make many cameras lock their account. It is checked again only after the device is edited.
type loginInfo struct {
	result    string // ok | bad-password | not-found | unreachable | error
	at        time.Time
	codecMain string
	codecSub  string
}

const (
	recheckOK  = 10 * time.Minute
	recheckErr = 2 * time.Minute
)

var rtspSrcRE = regexp.MustCompile(`(?i)^rtsps?:`)

func streamBase(deviceID string, ch int) string { return fmt.Sprintf("cam_%s_%d", deviceID, ch) }

func (s *Server) getLogin(id string) *loginInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loginState[id]
}

func (s *Server) setLogin(id string, l *loginInfo) {
	s.mu.Lock()
	if l == nil {
		delete(s.loginState, id)
	} else {
		s.loginState[id] = l
	}
	s.mu.Unlock()
}

func (s *Server) loginResult(id string) string {
	if l := s.getLogin(id); l != nil {
		return l.result
	}
	return ""
}

// onlineState is true/false, or nil when not checked yet.
func (s *Server) onlineState(id string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.online[id]; ok {
		return v
	}
	return nil
}

var devLocks sync.Map // device id -> *sync.Mutex: one login check per camera at a time (lockout safety)

func devLock(id string) *sync.Mutex {
	m, _ := devLocks.LoadOrStore(id, &sync.Mutex{})
	return m.(*sync.Mutex)
}

func deviceEnabled(d store.Obj) bool { return d["enabled"] != false }

func (s *Server) deviceProblem(d store.Obj) any {
	id := store.Str(d, "id")
	if s.onlineState(id) == false {
		return "offline"
	}
	if l := s.getLogin(id); l != nil && (l.result == "bad-password" || l.result == "not-found") {
		return l.result
	}
	return nil
}

func (s *Server) cameraList() []store.Obj {
	out := []store.Obj{}
	for _, d := range store.Devices() {
		if !deviceEnabled(d) {
			continue
		}
		id := store.Str(d, "id")
		n := cam.ChannelCount(d)
		l := s.getLogin(id)
		var cm, cs string
		if l != nil {
			cm, cs = l.codecMain, l.codecSub
		}
		for c := 1; c <= n; c++ {
			name := store.Str(d, "name")
			if n > 1 {
				name = fmt.Sprintf("%s · CH%d", name, c)
			}
			out = append(out, store.Obj{
				"id": streamBase(id, c), "deviceId": id, "channel": c, "name": name, "site": store.Str(d, "site"),
				"online": s.onlineState(id), "problem": s.deviceProblem(d), "codecMain": cm, "codecSub": cs,
				"record": d["record"] != false,
			})
		}
	}
	return out
}

func (s *Server) cameraName(stream string) string {
	base := stream
	for _, suf := range []string{"_main", "_sub", "_talk"} {
		if strings.HasSuffix(base, suf) {
			base = strings.TrimSuffix(base, suf)
			break
		}
	}
	for _, c := range s.cameraList() {
		if store.Str(c, "id") == base {
			return store.Str(c, "name")
		}
	}
	return stream
}

func (s *Server) publicDevice(d store.Obj) store.Obj {
	out := make(store.Obj, len(d)+3)
	for k, v := range d {
		if k != "pass" {
			out[k] = v
		}
	}
	out["hasPassword"] = store.Str(d, "pass") != ""
	out["online"] = s.onlineState(store.Str(d, "id"))
	out["problem"] = s.deviceProblem(d)
	return out
}

// ---------------------------------------------------------------- what go2rtc / recorder / AI should run

func (s *Server) desiredStreams() map[string][]string {
	out := map[string][]string{}
	for _, d := range store.Devices() {
		if !deviceEnabled(d) || s.loginResult(store.Str(d, "id")) == "bad-password" {
			continue // don't let go2rtc keep retrying a wrong password
		}
		n := cam.ChannelCount(d)
		for c := 1; c <= n; c++ {
			b := streamBase(store.Str(d, "id"), c)
			main, e1 := cam.URL(d, c, "main")
			sub, e2 := cam.URL(d, c, "sub")
			talk, e3 := cam.TalkSources(d, c)
			if e1 != nil || e2 != nil || e3 != nil {
				continue
			}
			out[b+"_main"] = []string{cam.ViewSource(main)}
			out[b+"_sub"] = []string{cam.ViewSource(sub)}
			out[b+"_talk"] = talk
		}
	}
	return out
}

func (s *Server) hasStream(src string) bool {
	_, ok := s.desiredStreams()[src]
	return ok
}

func (s *Server) go2rtcBase() string { return media.BASE }

// Cameras to record: every enabled channel with recording on (not ones with a wrong password).
func (s *Server) recordWanted() map[string]media.RecWant {
	out := map[string]media.RecWant{}
	for _, d := range store.Devices() {
		if !deviceEnabled(d) || d["record"] == false {
			continue
		}
		id := store.Str(d, "id")
		if s.loginResult(id) == "bad-password" {
			continue
		}
		q := "main"
		if store.Str(d, "recordQuality") == "sub" {
			q = "sub"
		}
		n := cam.ChannelCount(d)
		l := s.getLogin(id)
		for c := 1; c <= n; c++ {
			camID := streamBase(id, c)
			codec := ""
			if n == 1 && l != nil {
				codec = l.codecMain
				if q == "sub" {
					codec = l.codecSub
				}
			}
			out[camID] = media.RecWant{Src: camID + "_" + q, Codec: codec}
		}
	}
	return out
}

// Live SD streams kept connected for instant Live view (single cameras only). Turn off with GIV_KEEP_WARM=0.
func (s *Server) warmWanted() []string {
	if getenv("GIV_KEEP_WARM") == "0" {
		return nil
	}
	var out []string
	for _, d := range store.Devices() {
		if !deviceEnabled(d) || cam.ChannelCount(d) != 1 || s.loginResult(store.Str(d, "id")) == "bad-password" {
			continue
		}
		out = append(out, streamBase(store.Str(d, "id"), 1)+"_sub")
	}
	return out
}

// Cameras the AI watches (SD stream).
func (s *Server) detectWanted() map[string]string {
	out := map[string]string{}
	for _, d := range store.Devices() {
		if !deviceEnabled(d) || d["detect"] == false || s.loginResult(store.Str(d, "id")) == "bad-password" {
			continue
		}
		for c := 1; c <= cam.ChannelCount(d); c++ {
			b := streamBase(store.Str(d, "id"), c)
			out[b] = b + "_sub"
		}
	}
	return out
}

var resyncMu sync.Mutex

// resync pushes the wanted streams to go2rtc, then the AI, recorders and warmers (in the background).
func (s *Server) resync() {
	go func() {
		resyncMu.Lock()
		defer resyncMu.Unlock()
		defer func() {
			if v := recover(); v != nil {
				log.Println("[resync]", v)
			}
		}()
		media.SyncStreams(s.desiredStreams())
		s.syncDetect()
		media.SyncRecorders(s.recordWanted())
		media.SyncWarmer(media.BASE, s.warmWanted())
	}()
}

// ---------------------------------------------------------------- camera checks

func tcpCheck(ctx context.Context, host string, port int, timeout time.Duration) bool {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func (s *Server) checkLogin(d store.Obj) {
	id := store.Str(d, "id")
	l := devLock(id)
	l.Lock()
	defer l.Unlock()
	src, err := cam.URL(d, 1, "main")
	if err != nil || !rtspSrcRE.MatchString(src) {
		return
	}
	prev := s.getLogin(id)
	age := time.Duration(1<<62 - 1)
	if prev != nil {
		age = time.Since(prev.at)
	}
	if prev != nil && (prev.result == "bad-password" || prev.result == "not-found") {
		return
	}
	if prev != nil && prev.result == "ok" && age < recheckOK {
		return
	}
	if prev != nil && age < recheckErr {
		return
	}
	r := cam.RTSPCheck(s.ctx, src)
	st := &loginInfo{result: r.Result, at: time.Now(), codecMain: r.Codec, codecSub: r.Codec}
	if sub, err := cam.URL(d, 1, "sub"); err == nil && r.Result == "ok" && sub != src {
		if sr := cam.RTSPCheck(s.ctx, sub); sr.Result == "ok" {
			st.codecSub = sr.Codec
		}
	}
	s.setLogin(id, st)
	if prev == nil || prev.result != r.Result {
		s.resync() // a bad-password camera is left out of go2rtc
	}
}

func findDevice(id string) store.Obj {
	for _, d := range store.Devices() {
		if store.Str(d, "id") == id {
			return d
		}
	}
	return nil
}

// refreshInfo reads model/serial/firmware/stream settings from the camera and keeps them on the device record.
// It runs only after an RTSP login with the same credentials worked, to avoid failed-login lockouts.
func (s *Server) refreshInfo(id string) store.Obj {
	d := findDevice(id)
	if d == nil || store.Str(d, "host") == "" {
		return nil
	}
	login := s.getLogin(id)
	if login == nil || login.result != "ok" {
		return nil
	}
	info := cam.ReadInfo(s.ctx, d, store.Str(d, "pathMain"))
	var merged store.Obj
	_ = store.UpdateDevices(func(l []store.Obj) ([]store.Obj, error) { // the device may have changed meanwhile
		out := make([]store.Obj, len(l))
		for i, x := range l {
			out[i] = x
			if store.Str(x, "id") == id {
				n := cloneObj(x)
				ni := store.Obj{}
				if old, ok := x["info"].(map[string]any); ok {
					for k, v := range old {
						ni[k] = v
					}
				}
				for k, v := range info {
					ni[k] = v
				}
				ni["codecMain"], ni["codecSub"] = login.codecMain, login.codecSub
				ni["fetchedAt"] = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
				n["info"] = ni
				merged = n
				out[i] = n
			}
		}
		return out, nil
	})
	return merged
}

// autoDetect: for "auto" devices without a known path yet, find it now (one login attempt per path at most,
// stopping at the first wrong-password answer).
func (s *Server) autoDetect(d store.Obj) *cam.DetectResult {
	if store.Str(d, "brand") != "auto" || store.Str(d, "pathMain") != "" {
		return nil
	}
	parts := cam.RTSPParts(d)
	if parts == nil {
		return nil
	}
	id := store.Str(d, "id")
	l := devLock(id)
	l.Lock()
	defer l.Unlock()
	r := cam.RTSPDetect(s.ctx, parts.Base, "", "")
	switch r.Result {
	case "ok":
		d["pathMain"], d["pathSub"] = r.PathMain, r.PathSub
		s.setLogin(id, &loginInfo{result: "ok", at: time.Now(), codecMain: r.CodecMain, codecSub: r.CodecSub})
	case "bad-password", "not-found":
		s.setLogin(id, &loginInfo{result: r.Result, at: time.Now()})
	}
	return &r
}

func (s *Server) checkDevice(d store.Obj) {
	id := store.Str(d, "id")
	t := cam.Target(d)
	up := false
	if t != nil {
		up = tcpCheck(s.ctx, t.Host, t.Port, 3*time.Second)
	}
	s.mu.Lock()
	s.online[id] = up
	s.mu.Unlock()
	if up && deviceEnabled(d) {
		s.checkLogin(d)
	}
	// cameras added before details were collected get them once, automatically
	if s.loginResult(id) == "ok" {
		info, ok := d["info"].(map[string]any)
		stale := !ok || store.Str(info, "fetchedAt") == ""
		if !stale && info["main"] == nil { // read by a version that did not know this brand's resolution: ask once per run
			_, asked := s.infoAsked.LoadOrStore(id, true)
			stale = !asked
		}
		if stale {
			s.refreshInfo(id)
		}
	}
}

// probeDevice: is there really a camera behind this device? A reachable port, then a real RTSP login. For single
// cameras, if the brand's own stream path is not found, other brands' paths are tried and the one that works suggested.
func (s *Server) probeDevice(d store.Obj) store.Obj {
	t := cam.Target(d)
	reachable := t != nil && tcpCheck(s.ctx, t.Host, t.Port, 3*time.Second)
	login := "skipped"
	var fix any
	codecMain, codecSub := "", ""
	parts := cam.RTSPParts(d)
	if reachable && parts != nil && store.Num(d, "channels") == 1 {
		pm, ps := parts.Main, parts.Sub
		if store.Str(d, "brand") == "auto" {
			pm, ps = store.Str(d, "pathMain"), store.Str(d, "pathSub")
		}
		r := cam.RTSPDetect(s.ctx, parts.Base, pm, ps)
		login = r.Result
		if r.Result == "ok" {
			codecMain, codecSub = r.CodecMain, r.CodecSub
			brandPathOK := store.Str(d, "brand") != "auto" && r.PathMain == parts.Main
			if !brandPathOK {
				fix = store.Obj{"brand": "auto", "pathMain": r.PathMain, "pathSub": r.PathSub, "label": r.Label}
			}
		}
	} else if reachable {
		if src, err := cam.URL(d, 1, "main"); err == nil && rtspSrcRE.MatchString(src) {
			r := cam.RTSPCheck(s.ctx, src)
			login, codecMain = r.Result, r.Codec
		}
	}
	out := store.Obj{"reachable": reachable, "login": login, "fix": fix, "codecMain": codecMain, "codecSub": codecSub, "host": nil, "port": nil}
	if t != nil {
		out["host"], out["port"] = t.Host, t.Port
	}
	return out
}

// requireCamera refuses to save an address that is not a camera: it could not record or show anything.
func (s *Server) requireCamera(d store.Obj) error {
	pr := s.probeDevice(d)
	where := fmt.Sprintf("%s:%v", pr["host"], pr["port"])
	if pr["reachable"] != true {
		return fail(422, fmt.Sprintf("เชื่อมต่อ %s ไม่ได้ — IP นี้อาจไม่ใช่กล้อง หรือกล้องปิดอยู่ (ยังไม่บันทึก)", where))
	}
	switch pr["login"] {
	case "bad-password":
		return fail(422, "ชื่อผู้ใช้หรือรหัสผ่านกล้องไม่ถูกต้อง")
	case "not-found", "error", "unreachable":
		return fail(422, fmt.Sprintf("%s ตอบกลับแต่ไม่ใช่กล้อง (หาช่องภาพ RTSP ไม่เจอ) จึงไม่บันทึก", where))
	}
	return nil
}

// cameraAct runs a camera-control action with the camera's saved login; errors become HTTP 502.
func (s *Server) cameraAct(d store.Obj, action string, body store.Obj) (store.Obj, error) {
	out, err := cam.Act(s.ctx, d, action, body)
	if err != nil {
		return nil, camFail(err)
	}
	return out, nil
}

func camFail(err error) error {
	var he *httpx.Error
	if errors.As(err, &he) {
		return err
	}
	return fail(502, err.Error())
}

// afterCameraChange: after a stream change the camera restarts its encoder. Wait, recheck the login, restart the
// stream and re-read the camera information.
func (s *Server) afterCameraChange(d store.Obj) store.Obj {
	sleepCtx(s.ctx, 2500*time.Millisecond)
	s.checkDevice(d)
	s.resync()
	if x := s.refreshInfo(store.Str(d, "id")); x != nil {
		return x
	}
	return d
}

// changeCameraIp moves a camera to a new fixed IP, then follows it: the saved address is updated once the camera
// answers at the new address.
func (s *Server) changeCameraIp(d, b store.Obj, who store.Obj) (store.Obj, error) {
	ip := strings.TrimSpace(field(b, "ip"))
	if _, ok := cam.InLocalRange(ip); !ok {
		return nil, fail(400, "IP ใหม่ต้องอยู่ในวงเดียวกับเซิร์ฟเวอร์ ("+localRangeList()+")")
	}
	if ip == store.Str(d, "host") {
		return nil, fail(400, "กล้องใช้ IP นี้อยู่แล้ว")
	}
	for _, x := range store.Devices() {
		if store.Str(x, "id") != store.Str(d, "id") && store.Str(x, "host") == ip {
			return nil, fail(409, "มีอุปกรณ์อื่นในระบบใช้ IP นี้แล้ว")
		}
	}
	if tcpCheck(s.ctx, ip, 80, 3*time.Second) || tcpCheck(s.ctx, ip, 554, 3*time.Second) {
		return nil, fail(409, "มีเครื่องอื่นในเครือข่ายใช้ IP นี้อยู่ — เลือก IP อื่น")
	}
	if _, err := s.cameraAct(d, "network", b); err != nil {
		return nil, err
	}
	port := int(store.Num(d, "port"))
	if port == 0 {
		port = 554
	}
	up := false
	for i := 0; i < 20 && !up; i++ { // up to ~60 s for the camera to come back
		sleepCtx(s.ctx, 3*time.Second)
		up = tcpCheck(s.ctx, ip, port, 3*time.Second) || tcpCheck(s.ctx, ip, 80, 3*time.Second)
	}
	res := "no answer"
	if up {
		res = "ok"
	}
	audit.Log(merge(store.Obj{"type": "settings", "action": fmt.Sprintf("camera ip %s -> %s %s", store.Str(d, "host"), ip, res)}, who))
	if !up {
		return nil, fail(502, "สั่งเปลี่ยน IP แล้ว แต่กล้องยังไม่ตอบที่ "+ip+" — รอสักครู่แล้วลองสแกนหากล้องใหม่")
	}
	moved := cloneObj(d)
	moved["host"] = ip
	_ = store.UpdateDevices(func(l []store.Obj) ([]store.Obj, error) {
		out := make([]store.Obj, len(l))
		for i, x := range l {
			out[i] = x
			if store.Str(x, "id") == store.Str(d, "id") {
				out[i] = moved
			}
		}
		return out, nil
	})
	s.checkDevice(moved)
	s.resync()
	return store.Obj{"ok": true, "ip": ip}, nil
}

func localRangeList() string {
	var cs []string
	for _, r := range cam.LocalRanges() {
		cs = append(cs, r.CIDR)
	}
	return strings.Join(cs, ", ")
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
