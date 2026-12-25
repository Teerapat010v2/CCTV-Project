package server

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"giv/internal/cam"
	"giv/internal/store"
)

var (
	devIDPath     = regexp.MustCompile(`^/api/devices/([a-f0-9]{8})(?:/(info|set-codec|camera|record))?$`)
	genericNameRE = regexp.MustCompile(`(?i)^(ip ?camera|ipc|ipdome|cam(era)? ?0*1|channel ?0*1|ช่อง ?0*1|กล้อง ?0*1|nvr|dvr)$`)
	macRE         = regexp.MustCompile(`(?i)^([0-9a-f]{2}[:-]){5}[0-9a-f]{2}$`)
	ipv4RE        = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)
)

func replaceDevice(id string, repl func(store.Obj) store.Obj) {
	_ = store.UpdateDevices(func(l []store.Obj) ([]store.Obj, error) { // re-read: the list may have changed while we waited on a camera
		out := make([]store.Obj, len(l))
		for i, x := range l {
			out[i] = x
			if store.Str(x, "id") == id {
				out[i] = repl(x)
			}
		}
		return out, nil
	})
}

func (s *Server) devicesAPI(w http.ResponseWriter, r *http.Request, p string, who store.Obj) (bool, error) {
	m := r.Method
	switch {
	case p == "/api/devices" && m == "GET":
		out := []store.Obj{}
		for _, d := range store.Devices() {
			out = append(out, s.publicDevice(d))
		}
		send(w, 200, out)
		return true, nil

	case p == "/api/devices" && m == "POST":
		return true, s.deviceAdd(w, r, who)

	case p == "/api/devices/test" && m == "POST":
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		var prev store.Obj
		if id := field(b, "id"); id != "" {
			prev = findDevice(id)
		}
		d, err := cam.Normalize(b, prev)
		if err != nil {
			return true, err
		}
		send(w, 200, s.probeDevice(d))
		return true, nil

	case p == "/api/devices/activate" && m == "POST": // set the first password of a factory-fresh Hikvision camera
		return true, s.activate(w, r, who)

	case p == "/api/devices/set-ip" && m == "POST": // change a Dahua camera's IP into this server's network
		return true, s.setIP(w, r, who)

	case p == "/api/devices/discover" && m == "POST":
		return true, s.discover(w, r)
	}

	mm := devIDPath.FindStringSubmatch(p)
	if mm == nil {
		return false, nil
	}
	id, sub := mm[1], mm[2]
	d := findDevice(id)
	switch {
	case sub == "info" && m == "POST":
		if d == nil {
			return true, fail(404, "ไม่พบอุปกรณ์")
		}
		s.checkDevice(d)
		if l := s.getLogin(id); l == nil || l.result != "ok" {
			if l != nil && l.result == "bad-password" {
				return true, fail(409, "อ่านข้อมูลไม่ได้: รหัสผ่านกล้องไม่ถูกต้อง")
			}
			return true, fail(409, "อ่านข้อมูลไม่ได้: ยังเข้าสู่ระบบกล้องไม่ได้ (กล้องออฟไลน์?)")
		}
		upd := s.refreshInfo(id)
		if upd == nil {
			upd = d
		}
		send(w, 200, s.publicDevice(upd))
		return true, nil

	case sub == "set-codec" && m == "POST":
		if d == nil {
			return true, fail(404, "ไม่พบอุปกรณ์")
		}
		s.checkDevice(d)
		if l := s.getLogin(id); l == nil || l.result != "ok" {
			return true, fail(409, "ตั้งค่าไม่ได้: ยังเข้าสู่ระบบกล้องไม่ได้ (รหัสผ่านผิดหรือกล้องออฟไลน์)")
		}
		done, err := s.cameraAct(d, "h264", nil)
		if err != nil {
			return true, err
		}
		out := cloneObj(done)
		out["device"] = s.publicDevice(s.afterCameraChange(d))
		send(w, 200, out)
		return true, nil

	case sub == "record" && m == "PUT": // the "record all the time" button: nothing else about the camera changes
		if d == nil {
			return true, fail(404, "ไม่พบอุปกรณ์")
		}
		b, err := readJSON(r)
		if err != nil {
			return true, err
		}
		on, ok := b["on"].(bool)
		if !ok {
			return true, fail(400, "ข้อมูลไม่ถูกต้อง")
		}
		replaceDevice(id, func(x store.Obj) store.Obj { n := cloneObj(x); n["record"] = on; return n })
		word := "off"
		if on {
			word = "on"
		}
		s.audit("settings", who, store.Obj{"action": "recording " + word + " " + store.Str(d, "name")})
		s.resync()
		send(w, 200, store.Obj{"ok": true, "record": on})
		return true, nil

	case sub == "camera":
		if d == nil {
			return true, fail(404, "ไม่พบอุปกรณ์")
		}
		if m == "GET" {
			info, err := cam.GetAll(r.Context(), d)
			if err != nil {
				return true, camFail(err)
			}
			send(w, 200, info)
			return true, nil
		}
		if m == "POST" {
			return true, s.cameraPost(w, r, d, who)
		}

	case sub == "":
		if d == nil {
			return true, fail(404, "ไม่พบอุปกรณ์")
		}
		switch m {
		case "PUT":
			return true, s.deviceEdit(w, r, d, who)
		case "DELETE":
			_ = store.UpdateDevices(func(l []store.Obj) ([]store.Obj, error) {
				out := []store.Obj{}
				for _, x := range l {
					if store.Str(x, "id") != id {
						out = append(out, x)
					}
				}
				return out, nil
			})
			s.audit("device-delete", who, store.Obj{"site": Local, "device": d["name"]})
			s.mu.Lock()
			delete(s.online, id)
			delete(s.loginState, id)
			s.mu.Unlock()
			s.resync()
			send(w, 200, store.Obj{"ok": true})
			return true, nil
		}
	}
	return false, nil
}

// nameInCamera is the name someone gave the camera itself, "" when it still has the maker's default.
// A recorder is not named after its first camera.
func nameInCamera(info store.Obj, channels int) string {
	keys := []string{"channelName", "deviceName"}
	if channels > 1 {
		keys = keys[1:]
	}
	for _, k := range keys {
		if n := truncRunes(strings.TrimSpace(field(info, k)), 60); n != "" && !genericNameRE.MatchString(n) && n != field(info, "serial") {
			return n
		}
	}
	return ""
}

func (s *Server) deviceAdd(w http.ResponseWriter, r *http.Request, who store.Obj) error {
	body, err := readJSON(r)
	if err != nil {
		return err
	}
	d, err := cam.Normalize(body, nil)
	if err != nil {
		return err
	}
	if host := store.Str(d, "host"); host != "" {
		for _, x := range store.Devices() {
			if store.Str(x, "host") == host && jsString(x["port"]) == jsString(d["port"]) {
				return fail(409, fmt.Sprintf("มีกล้อง %s อยู่ในระบบแล้ว", host))
			}
		}
	}
	if err := s.requireCamera(d); err != nil { // never save an address that is not a camera
		return err
	}
	s.autoDetect(d)
	_ = store.UpdateDevices(func(l []store.Obj) ([]store.Obj, error) { return append(l, d), nil })
	s.audit("device-add", who, store.Obj{"site": Local, "device": d["name"]})
	s.checkDevice(d)
	s.resync()
	id := store.Str(d, "id")
	withInfo := s.refreshInfo(id)
	// found by a scan and not named by hand: use the name set inside the camera (e.g. "Front Gate") when there is one
	if withInfo != nil && truthy(body["autoName"]) {
		if info, ok := withInfo["info"].(map[string]any); ok {
			name := nameInCamera(info, cam.ChannelCount(d))
			if name != "" {
				withInfo = cloneObj(withInfo)
				withInfo["name"] = name
				replaceDevice(id, func(x store.Obj) store.Obj { n := cloneObj(x); n["name"] = name; return n })
			}
		}
	}
	if withInfo == nil {
		withInfo = d
	}
	send(w, 201, s.publicDevice(withInfo))
	return nil
}

func (s *Server) deviceEdit(w http.ResponseWriter, r *http.Request, prev store.Obj, who store.Obj) error {
	body, err := readJSON(r)
	if err != nil {
		return err
	}
	if strings.TrimSpace(field(body, "name")) == "" { // left empty: the name in the camera, or its address
		info, _ := prev["info"].(map[string]any)
		for _, n := range []string{nameInCamera(info, cam.ChannelCount(prev)), field(body, "host"), store.Str(prev, "name")} {
			if n != "" {
				body["name"] = n
				break
			}
		}
	}
	d, err := cam.Normalize(body, prev)
	if err != nil {
		return err
	}
	if jsString(d["host"]) != jsString(prev["host"]) || jsString(d["port"]) != jsString(prev["port"]) {
		if err := s.requireCamera(d); err != nil { // moved to another address
			return err
		}
	}
	if prev["info"] != nil && jsString(prev["host"]) == jsString(d["host"]) {
		d["info"] = prev["info"]
	}
	id := store.Str(d, "id")
	s.setLogin(id, nil) // edited: check the (maybe new) password again
	s.autoDetect(d)
	replaceDevice(id, func(store.Obj) store.Obj { return d })
	s.audit("device-edit", who, store.Obj{"site": Local, "device": d["name"]})
	s.checkDevice(d)
	s.resync()
	withInfo := s.refreshInfo(id)
	if withInfo == nil {
		withInfo = d
	}
	send(w, 200, s.publicDevice(withInfo))
	return nil
}

func (s *Server) cameraPost(w http.ResponseWriter, r *http.Request, d store.Obj, who store.Obj) error {
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	act := field(b, "action")
	if act == "network" {
		res, err := s.changeCameraIp(d, b, who)
		if err != nil {
			return err
		}
		send(w, 200, res)
		return nil
	}
	if _, err := s.cameraAct(d, act, b); err != nil {
		return err
	}
	id := store.Str(d, "id")
	if act == "password" {
		pass := jsString(b["password"])
		replaceDevice(id, func(x store.Obj) store.Obj { n := cloneObj(x); n["pass"] = pass; return n }) // keep the saved login in step
		name := store.Str(d, "name")
		if name == "" {
			name = id
		}
		s.audit("settings", who, store.Obj{"action": "camera password changed " + name})
		nd := cloneObj(d)
		nd["pass"] = pass
		s.checkDevice(nd)
		s.resync()
	}
	if act == "stream" { // a stream change restarts the encoder; reboot and PTZ do not need a refresh
		send(w, 200, store.Obj{"ok": true, "device": s.publicDevice(s.afterCameraChange(d))})
		return nil
	}
	send(w, 200, store.Obj{"ok": true})
	return nil
}

func (s *Server) activate(w http.ResponseWriter, r *http.Request, who store.Obj) error {
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	ip, pw := strings.TrimSpace(field(b, "ip")), field(b, "password")
	if _, ok := cam.InLocalRange(ip); !ok {
		return fail(400, "เซิร์ฟเวอร์เข้าถึง IP นี้ไม่ได้ (กล้องต้องอยู่วงเดียวกับเซิร์ฟเวอร์) — ใช้โปรแกรม SADP ของ Hikvision ตั้งรหัสแทน")
	}
	if !cam.PasswordOK(pw) {
		return fail(400, "รหัสผ่านต้องยาว 8–16 ตัว มีตัวอักษรและตัวเลข (ห้ามเว้นวรรค)")
	}
	res := cam.ActivateHikvision(r.Context(), ip, pw, 0)
	s.audit("settings", who, store.Obj{"action": fmt.Sprintf("camera activate %s %s", ip, res)})
	if res == "already" {
		return fail(409, "กล้องนี้ตั้งรหัสผ่านไปแล้ว — ถ้าลืมรหัสต้องรีเซ็ตที่ตัวกล้อง")
	}
	if res != "ok" && !cam.CreateFirstUser(r.Context(), ip, pw) {
		if res == "unreachable" {
			return fail(502, "ติดต่อกล้องที่ IP นี้ไม่ได้")
		}
		return fail(502, "กล้องรุ่นนี้ไม่ยอมให้ตั้งรหัสแรกจากภายนอก — ใช้โปรแกรมตั้งรหัสของยี่ห้อ (Hikvision: SADP, Dahua: ConfigTool, UNV: EZTools) หรือหน้าเว็บของกล้อง แล้วค่อยเพิ่มกล้องที่นี่")
	}
	send(w, 200, store.Obj{"ok": true})
	return nil
}

func (s *Server) discover(w http.ResponseWriter, r *http.Request) error {
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	cidr := ""
	if truthy(b["cidr"]) {
		cidr = field(b, "cidr")
	}
	found, err := cam.Discover(r.Context(), cidr)
	if err != nil {
		return camFail(err)
	}
	added := map[string]bool{}
	for _, d := range store.Devices() {
		if h := store.Str(d, "host"); h != "" {
			added[h] = true
		}
	}
	ranges := []string{}
	if cidr != "" {
		ranges = append(ranges, cidr)
	} else {
		for _, lr := range cam.LocalRanges() {
			ranges = append(ranges, lr.CIDR)
		}
	}
	devs := make([]store.Obj, 0, len(found))
	for _, x := range found {
		n := cloneObj(x)
		n["added"] = added[store.Str(x, "ip")]
		devs = append(devs, n)
	}
	send(w, 200, store.Obj{"ranges": ranges, "devices": devs})
	return nil
}

func (s *Server) setIP(w http.ResponseWriter, r *http.Request, who store.Obj) error {
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	mac, ip, gateway := strings.TrimSpace(field(b, "mac")), strings.TrimSpace(field(b, "ip")), strings.TrimSpace(field(b, "gateway"))
	if !macRE.MatchString(mac) {
		return fail(400, "MAC ของกล้องไม่ถูกต้อง")
	}
	if !truthy(b["password"]) {
		return fail(400, "กรุณาใส่รหัสผ่านกล้อง")
	}
	rng, ok := cam.InLocalRange(ip)
	if !ok {
		return fail(400, "IP ใหม่ต้องอยู่ในวงเดียวกับเซิร์ฟเวอร์ ("+localRangeList()+")")
	}
	if !ipv4RE.MatchString(gateway) {
		return fail(400, "Gateway ไม่ถูกต้อง")
	}
	bits, _ := strconv.Atoi(strings.SplitN(rng.CIDR, "/", 2)[1])
	var maskv uint32
	if bits > 0 {
		maskv = uint32(0xffffffff) << (32 - uint(bits))
	}
	mask := fmt.Sprintf("%d.%d.%d.%d", maskv>>24&255, maskv>>16&255, maskv>>8&255, maskv&255)
	user := "admin"
	if truthy(b["user"]) {
		user = field(b, "user")
	}
	done := cam.DHIPSetIP(r.Context(), cam.SetIPParams{MAC: strings.ReplaceAll(mac, "-", ":"), IP: ip, Mask: mask, Gateway: gateway, User: user, Password: field(b, "password")})
	res := "failed"
	if done {
		res = "ok"
	}
	s.audit("settings", who, store.Obj{"action": fmt.Sprintf("camera ip %s -> %s %s", mac, ip, res)})
	if !done {
		return fail(502, "กล้องไม่เปลี่ยน IP — เช็กรหัสผ่าน (ถ้ากล้องยังไม่ตั้งรหัสผ่านครั้งแรกให้ตั้งก่อน) หรือเปลี่ยนด้วย ConfigTool ของ Dahua")
	}
	send(w, 200, store.Obj{"ok": true, "ip": ip})
	return nil
}
