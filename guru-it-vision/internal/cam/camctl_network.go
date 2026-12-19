package cam

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"giv/internal/store"
)

// ---------------------------------------------------------------- network address and password

func devSvc(sv map[string]where) where {
	if w, ok := sv[nsDev]; ok {
		return w
	}
	return devSvcPath
}

var ipRE = regexp.MustCompile(`^(\d{1,3})(\.\d{1,3}){3}$`)

func ipOk(s string) bool {
	if !ipRE.MatchString(s) {
		return false
	}
	for _, p := range strings.Split(s, ".") {
		if n, _ := strconv.Atoi(p); n > 255 {
			return false
		}
	}
	return true
}

// NetworkInfo is the camera's first network interface.
type NetworkInfo struct {
	Token   string  `json:"token"`
	DHCP    bool    `json:"dhcp"`
	IP      string  `json:"ip"`
	Prefix  float64 `json:"prefix"`
	Gateway string  `json:"gateway"`
}

var dhcpRE = regexp.MustCompile(`(?i)<(?:\w+:)?DHCP>\s*true`)

func readNetwork(ctx context.Context, d store.Obj, sv map[string]where) (*NetworkInfo, error) {
	b, err := rpc(ctx, d, devSvc(sv), `<GetNetworkInterfaces xmlns="`+nsDev+`"/>`, false)
	if err != nil {
		return nil, err
	}
	ifc := blocks(b, "NetworkInterfaces")
	if len(ifc) == 0 || attr(ifc[0].attrs, "token") == "" {
		return nil, nil
	}
	first := func(xml, name string) string {
		if bl := blocks(xml, name); len(bl) > 0 {
			return bl[0].inner
		}
		return ""
	}
	v4 := first(ifc[0].inner, "IPv4")
	manual := first(v4, "Manual")
	dhcpAddr := first(v4, "FromDHCP")
	gw, _ := rpc(ctx, d, devSvc(sv), `<GetNetworkDefaultGateway xmlns="`+nsDev+`"/>`, false)
	return &NetworkInfo{
		Token: attr(ifc[0].attrs, "token"), DHCP: dhcpRE.MatchString(v4),
		IP:      orStr(Tag(manual, "Address"), Tag(dhcpAddr, "Address")),
		Prefix:  orNum(num(manual, "PrefixLength"), orNum(num(dhcpAddr, "PrefixLength"), 24)),
		Gateway: Tag(gw, "IPv4Address"),
	}, nil
}

var rebootNeededRE = regexp.MustCompile(`(?i)<(?:\w+:)?RebootNeeded>\s*true`)

// setNetwork gives the camera a fixed IP. The camera usually drops the connection while it switches,
// so a lost answer after the command counts as done; the caller then checks the new address.
func setNetwork(ctx context.Context, d store.Obj, sv map[string]where, c store.Obj) error {
	ip, gateway := "", ""
	if v := c["ip"]; truthy(v) {
		ip = strings.TrimSpace(jsString(v))
	}
	if v := c["gateway"]; truthy(v) {
		gateway = strings.TrimSpace(jsString(v))
	}
	prefix := jsRound(jsNumber(c["prefix"]))
	if !ipOk(ip) || !ipOk(gateway) {
		return camErr("IP หรือ Gateway ไม่ถูกต้อง")
	}
	if !(prefix >= 8 && prefix <= 30) {
		return camErr("ขนาดวง (prefix) ไม่ถูกต้อง")
	}
	cur, err := readNetwork(ctx, d, sv)
	if err != nil {
		return err
	}
	if cur == nil {
		return camErr("อ่านการตั้งค่าเครือข่ายของกล้องไม่ได้")
	}
	if _, err := rpc(ctx, d, devSvc(sv), `<SetNetworkDefaultGateway xmlns="`+nsDev+`"><IPv4Address>`+gateway+`</IPv4Address></SetNetworkDefaultGateway>`, false); err != nil {
		return err
	}
	r, err := rpc(ctx, d, devSvc(sv), `<SetNetworkInterfaces xmlns="`+nsDev+`" xmlns:tt="`+nsTT+`"><InterfaceToken>`+Esc(cur.Token)+`</InterfaceToken>`+
		`<NetworkInterface><tt:Enabled>true</tt:Enabled><tt:IPv4><tt:Enabled>true</tt:Enabled><tt:Manual><tt:Address>`+ip+`</tt:Address>`+
		`<tt:PrefixLength>`+numStr(prefix)+`</tt:PrefixLength></tt:Manual><tt:DHCP>false</tt:DHCP></tt:IPv4></NetworkInterface></SetNetworkInterfaces>`, false)
	if err != nil {
		if strings.Contains(err.Error(), "ติดต่อกล้องไม่ได้") {
			return nil
		}
		return err
	}
	if rebootNeededRE.MatchString(r) {
		_ = reboot(ctx, d)
	}
	return nil
}

// setPassword changes the password of the login this server uses (d.user).
func setPassword(ctx context.Context, d store.Obj, sv map[string]where, pw string) error {
	if !PasswordOK(pw) {
		return camErr("รหัสผ่านต้องยาว 8–16 ตัว มีตัวอักษรและตัวเลข (ห้ามเว้นวรรค)")
	}
	users, _ := rpc(ctx, d, devSvc(sv), `<GetUsers xmlns="`+nsDev+`"/>`, false)
	level := ""
	for _, u := range blocks(users, "User") {
		if Tag(u.inner, "Username") == store.Str(d, "user") {
			level = Tag(u.inner, "UserLevel")
			break
		}
	}
	level = orStr(level, "Administrator")
	_, err := rpc(ctx, d, devSvc(sv), `<SetUser xmlns="`+nsDev+`" xmlns:tt="`+nsTT+`"><User><tt:Username>`+Esc(store.Str(d, "user"))+`</tt:Username>`+
		`<tt:Password>`+Esc(pw)+`</tt:Password><tt:UserLevel>`+Esc(level)+`</tt:UserLevel></User></SetUser>`, false)
	return err
}

// CreateFirstUser tries to create the first admin of a camera with no users over ONVIF without a
// login (most brands refuse; they need their own activation tool). True when the camera accepted.
func CreateFirstUser(ctx context.Context, host, password string) bool {
	_, err := rpc(ctx, store.Obj{"host": host, "user": "", "pass": ""}, devSvcPath,
		`<CreateUsers xmlns="`+nsDev+`" xmlns:tt="`+nsTT+`"><User><tt:Username>admin</tt:Username><tt:Password>`+Esc(password)+`</tt:Password><tt:UserLevel>Administrator</tt:UserLevel></User></CreateUsers>`, false)
	return err == nil
}
