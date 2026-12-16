package cam

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"giv/internal/httpx"
	"giv/internal/store"
)

// Find cameras/NVRs on the local network, three ways at once:
//   1. ONVIF WS-Discovery (most brands, when ONVIF is enabled)
//   2. Hikvision SADP (Hikvision/HiLook answer even with ONVIF off; also reports "not activated")
//   3. Dahua DHIP and a quick TCP scan of the server's own subnet(s) for RTSP port 554 (any brand)
// Then a brand is guessed from what answered.

const (
	mcastWSD = "239.255.255.250"
	mcastDH  = "239.255.255.251"
	udpWait  = 2500 * time.Millisecond
)

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// lanAddresses lists the server's non-loopback IPv4 addresses.
func lanAddresses() []net.IP {
	var out []net.IP
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if ip4 := ipn.IP.To4(); ip4 != nil && !ip4.IsLoopback() {
					out = append(out, ip4)
				}
			}
		}
	}
	return out
}

func listenUDP(ctx context.Context, port int) (*net.UDPConn, error) {
	lc := net.ListenConfig{Control: reuseControl}
	pc, err := lc.ListenPacket(ctx, "udp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return nil, err
	}
	return pc.(*net.UDPConn), nil
}

// sendEachInterface sends msg to group:port out of each LAN interface in turn (multicast leaves
// through one interface at a time).
func sendEachInterface(c *net.UDPConn, msg []byte, group string, port int) {
	dst := &net.UDPAddr{IP: net.ParseIP(group), Port: port}
	addrs := lanAddresses()
	if len(addrs) == 0 {
		_, _ = c.WriteToUDP(msg, dst)
		return
	}
	for _, a := range addrs {
		if setMulticastIF(c, a) == nil { // interface may have gone away
			_, _ = c.WriteToUDP(msg, dst)
		}
	}
}

// udpSession binds bindPort, runs probe now and again after 400 ms, and feeds every datagram that
// arrives within timeout to onMsg (called from one goroutine only).
func udpSession(ctx context.Context, bindPort int, timeout time.Duration, setup, probe func(*net.UDPConn), onMsg func(buf []byte, from net.IP)) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c, err := listenUDP(ctx, bindPort)
	if err != nil {
		return
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if setup != nil {
		setup(c)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		probe(c)
		select {
		case <-time.After(400 * time.Millisecond):
			probe(c)
		case <-ctx.Done():
		}
	}()
	buf := make([]byte, 65535)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			// Windows reports ICMP "port unreachable" from earlier sends as a read error: keep reading.
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				break
			}
			continue
		}
		onMsg(append([]byte(nil), buf[:n]...), from.IP)
	}
	wg.Wait()
}

func joinAll(c *net.UDPConn, group string) {
	for _, a := range lanAddresses() {
		_ = joinGroup(c, net.ParseIP(group), a) // best effort
	}
}

// ---------------------------------------------------------------- ONVIF WS-Discovery

type onvifHit struct {
	IP        string
	Name      string
	Model     string
	OnvifPort int
}

func wsdProbe() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>` +
		`<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" ` +
		`xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">` +
		`<e:Header><w:MessageID>uuid:` + newUUID() + `</w:MessageID><w:To e:mustUnderstand="true">urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>` +
		`<w:Action e:mustUnderstand="true">http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header>` +
		`<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body></e:Envelope>`)
}

// parseWSD reads a WS-Discovery ProbeMatch sent from ip.
func parseWSD(xml, ip string) onvifHit {
	var scopes []string
	for _, s := range strings.Fields(Tag(xml, "Scopes")) {
		if u, err := url.PathUnescape(s); err == nil {
			s = u
		}
		scopes = append(scopes, s)
	}
	scope := func(key string) string {
		sep := "/" + key + "/"
		for _, s := range scopes {
			if strings.Contains(s, sep) {
				if p := strings.Split(s, sep); len(p) > 1 {
					return p[1]
				}
				return ""
			}
		}
		return ""
	}
	addrs := strings.Fields(Tag(xml, "XAddrs"))
	xaddr := ""
	for _, a := range addrs {
		if strings.Contains(a, ip) {
			xaddr = a
			break
		}
	}
	if xaddr == "" && len(addrs) > 0 {
		xaddr = addrs[0]
	}
	port := 80
	if u, err := url.Parse(xaddr); err == nil {
		if p, _ := strconv.Atoi(u.Port()); p != 0 {
			port = p
		}
	}
	return onvifHit{IP: ip, Name: scope("name"), Model: scope("hardware"), OnvifPort: port}
}

func onvifDiscovery(ctx context.Context, timeout time.Duration) map[string]onvifHit {
	found := map[string]onvifHit{}
	msg := wsdProbe()
	udpSession(ctx, 0, timeout, nil, func(c *net.UDPConn) { sendEachInterface(c, msg, mcastWSD, 3702) },
		func(buf []byte, from net.IP) {
			found[from.String()] = parseWSD(string(buf), from.String())
		})
	return found
}

// ---------------------------------------------------------------- Hikvision SADP

type sadpHit struct {
	IP        string
	Model     string
	HTTPPort  int
	Activated bool
	Channels  int
	Serial    string
	MAC       string
	Firmware  string
}

var (
	probeMatchRE = regexp.MustCompile(`(?i)<ProbeMatch`)
	falseRE      = regexp.MustCompile(`(?i)false`)
)

func parseSADP(xml string) (sadpHit, bool) {
	if !probeMatchRE.MatchString(xml) {
		return sadpHit{}, false
	}
	ip := Tag(xml, "IPv4Address")
	if !isIPv4(ip) {
		return sadpHit{}, false
	}
	act := Tag(xml, "Activated")
	if act == "" {
		act = "true"
	}
	ch := int(numOr0(Tag(xml, "DigitalChannelNum")))
	if ch == 0 {
		ch = int(numOr0(Tag(xml, "AnalogChannelNum")))
	}
	httpPort := int(numOr0(Tag(xml, "HttpPort")))
	if httpPort == 0 {
		httpPort = 80
	}
	return sadpHit{
		IP: ip, Model: orStr(Tag(xml, "DeviceDescription"), Tag(xml, "DeviceType")), HTTPPort: httpPort,
		Activated: !falseRE.MatchString(act), Channels: ch,
		Serial: Tag(xml, "DeviceSN"), MAC: Tag(xml, "MAC"), Firmware: Tag(xml, "SoftwareVersion"),
	}, true
}

func sadpDiscovery(ctx context.Context, timeout time.Duration) map[string]sadpHit {
	found := map[string]sadpHit{}
	msg := []byte(`<?xml version="1.0" encoding="utf-8"?><Probe><Uuid>` + strings.ToUpper(newUUID()) + `</Uuid><Types>inquiry</Types></Probe>`)
	// SADP answers go to the multicast group on port 37020, so we must listen there.
	udpSession(ctx, 37020, timeout, func(c *net.UDPConn) { joinAll(c, mcastWSD) },
		func(c *net.UDPConn) { sendEachInterface(c, msg, mcastWSD, 37020) },
		func(buf []byte, from net.IP) {
			if h, ok := parseSADP(string(buf)); ok {
				found[h.IP] = h
			}
		})
	return found
}

// ---------------------------------------------------------------- Dahua DHIP (UDP 37810)

// Dahua/Imou/Amcrest cameras answer this even when their IP is on another subnet
// (e.g. the factory default 192.168.1.108).

type dhipHit struct {
	IP, Model, Serial, MAC, Firmware, Vendor, Mask, Gateway string
}

// jsonCompact is JSON.stringify: compact and without HTML escaping.
func jsonCompact(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// dhipPacket is the 32-byte DHIP header followed by the JSON body.
func dhipPacket(obj any, id uint32) []byte {
	body := jsonCompact(obj)
	head := make([]byte, 32)
	binary.LittleEndian.PutUint32(head[0:], 0x20)
	copy(head[4:], "DHIP")
	binary.LittleEndian.PutUint32(head[12:], id)
	binary.LittleEndian.PutUint32(head[16:], uint32(len(body)))
	binary.LittleEndian.PutUint32(head[24:], uint32(len(body)))
	return append(head, body...)
}

type dhSearch struct {
	Method string         `json:"method"`
	Params dhSearchParams `json:"params"`
}
type dhSearchParams struct {
	Mac string `json:"mac"`
	Uni int    `json:"uni"`
}

func dhipSearchPacket() []byte {
	body := jsonCompact(dhSearch{"DHDiscover.search", dhSearchParams{"", 1}})
	head := make([]byte, 32)
	binary.LittleEndian.PutUint32(head[0:], 0x20)
	copy(head[4:], "DHIP")
	binary.LittleEndian.PutUint32(head[8:], 0)  // session
	binary.LittleEndian.PutUint32(head[12:], 2) // request id
	binary.LittleEndian.PutUint32(head[16:], uint32(len(body)))
	binary.LittleEndian.PutUint32(head[24:], uint32(len(body)))
	return append(head, body...)
}

func objStr(o map[string]any, k string) string {
	s, _ := o[k].(string)
	return s
}

func parseDHIP(buf []byte) (dhipHit, bool) {
	i := bytes.IndexByte(buf, '{')
	if i < 0 {
		return dhipHit{}, false
	}
	var j struct {
		Params struct {
			DeviceInfo map[string]any `json:"deviceInfo"`
		} `json:"params"`
	}
	if err := json.Unmarshal(bytes.TrimRight(buf[i:], "\x00"), &j); err != nil {
		return dhipHit{}, false
	}
	info := j.Params.DeviceInfo
	if info == nil {
		return dhipHit{}, false
	}
	v4, _ := info["IPv4Address"].(map[string]any)
	ip := objStr(v4, "IPAddress")
	if !isIPv4(ip) {
		return dhipHit{}, false
	}
	return dhipHit{
		IP: ip, Model: objStr(info, "DeviceType"), Serial: objStr(info, "SerialNo"), MAC: objStr(info, "Mac"),
		Firmware: objStr(info, "Version"), Vendor: objStr(info, "Vendor"),
		Mask: objStr(v4, "SubnetMask"), Gateway: objStr(v4, "DefaultGateway"),
	}, true
}

// sendDH sends msg to the Dahua multicast group out of each LAN interface and to the broadcast address.
func sendDH(c *net.UDPConn, msg []byte) {
	sendEachInterface(c, msg, mcastDH, 37810)
	_, _ = c.WriteToUDP(msg, &net.UDPAddr{IP: net.IPv4bcast, Port: 37810})
}

func dhipDiscovery(ctx context.Context, timeout time.Duration) map[string]dhipHit {
	found := map[string]dhipHit{}
	msg := dhipSearchPacket()
	udpSession(ctx, 37810, timeout, func(c *net.UDPConn) { joinAll(c, mcastDH) },
		func(c *net.UDPConn) { sendDH(c, msg) },
		func(buf []byte, from net.IP) {
			if h, ok := parseDHIP(buf); ok {
				found[h.IP] = h
			}
		})
	return found
}

// SetIPParams are the arguments of DHIPSetIP.
type SetIPParams struct {
	MAC      string
	IP       string
	Mask     string
	Gateway  string
	User     string
	Password string
}

type dhNet struct {
	IPAddress      string `json:"IPAddress"`
	SubnetMask     string `json:"SubnetMask"`
	DefaultGateway string `json:"DefaultGateway"`
	DhcpEnable     bool   `json:"DhcpEnable"`
}
type dhNetDNS struct {
	dhNet
	DNSServers []string `json:"DnsServers"`
}
type dhSetParams[N any] struct {
	Mac      string `json:"mac"`
	Uni      int    `json:"uni"`
	UserName string `json:"userName"`
	Password string `json:"password"`
	Network  N      `json:"Network"`
}
type dhSetReq[P any] struct {
	Method string `json:"method"`
	Params P      `json:"params"`
}

// dhipSetVariants are the payload layouts that exist across firmware generations, tried in turn.
func dhipSetVariants(p SetIPParams) []any {
	n := dhNet{p.IP, p.Mask, p.Gateway, false}
	return []any{
		dhSetReq[dhSetParams[dhNet]]{"DHDiscover.setConfig", dhSetParams[dhNet]{p.MAC, 1, p.User, p.Password, n}},
		dhSetReq[dhSetParams[map[string]dhNet]]{"DHDiscover.setConfig", dhSetParams[map[string]dhNet]{p.MAC, 1, p.User, p.Password, map[string]dhNet{"eth0": n}}},
		dhSetReq[dhSetParams[dhNetDNS]]{"DHDiscover.setConfig", dhSetParams[dhNetDNS]{p.MAC, 1, p.User, p.Password, dhNetDNS{n, []string{p.Gateway}}}},
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// DHIPSetIP changes a Dahua camera's IP over the same UDP protocol ConfigTool uses. It works while
// the camera is on another subnet. The camera's reply is unreliable, so success is checked by
// finding the camera again at its new address. Several payload layouts exist across firmware
// generations, so each is tried in turn.
func DHIPSetIP(ctx context.Context, p SetIPParams) bool {
	sock, err := listenUDP(ctx, 37810)
	if err != nil {
		return false
	}
	defer sock.Close()
	for n, params := range dhipSetVariants(p) {
		msg := dhipPacket(params, uint32(10+n))
		sendDH(sock, msg)
		if !sleepCtx(ctx, udpWait) {
			return false
		}
		seen := dhipDiscovery(ctx, udpWait)
		if h, ok := seen[p.IP]; ok && h.MAC != "" && strings.EqualFold(h.MAC, p.MAC) {
			return true
		}
	}
	return false
}

// DahuaInfo is what DahuaHTTP learned from the web interface fingerprint.
type DahuaInfo struct {
	Serial string
}

var (
	dahuaRealmRE  = regexp.MustCompile(`(?i)realm="Login to ([^"]*)"`)
	dahuaServerRE = regexp.MustCompile(`(?i)DVRDVS-Webs|Dahua`)
	websRE        = regexp.MustCompile(`Webs`)
	digestRE      = regexp.MustCompile(`(?i)digest`)
)

// DahuaHTTP fingerprints the Dahua web interface: the login challenge names the serial
// ("Login to 4K0123..."), and the server banner is "DVRDVS-Webs" / "Webs". Finds
// Dahua/Imou/Amcrest/Lorex even with RTSP and DHIP blocked. nil when it is not a Dahua.
// port 0 means 80; timeout 0 means 1.5 s.
func DahuaHTTP(ctx context.Context, ip string, port int, timeout time.Duration) *DahuaInfo {
	if port == 0 {
		port = 80
	}
	if timeout == 0 {
		timeout = 1500 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, timeout+500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+hostPort(ip, port)+"/cgi-bin/magicBox.cgi?action=getSystemInfo", nil)
	if err != nil {
		return nil
	}
	req.Header["User-Agent"] = []string{""}
	cl := &http.Client{
		Timeout:       timeout,
		Transport:     &http.Transport{DisableKeepAlives: true, DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	auth := strings.Join(resp.Header.Values("Www-Authenticate"), ", ")
	server := resp.Header.Get("Server")
	m := dahuaRealmRE.FindStringSubmatch(auth)
	if m != nil || dahuaServerRE.MatchString(server) || (websRE.MatchString(server) && digestRE.MatchString(auth)) {
		if m != nil {
			return &DahuaInfo{Serial: m[1]}
		}
		return &DahuaInfo{}
	}
	return nil
}

// ---------------------------------------------------------------- TCP scan

func tcpOpen(ctx context.Context, host string, port int, timeout time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", hostPort(host, port))
	if err != nil {
		return false
	}
	c.Close()
	return true
}

const tcpWait = 700 * time.Millisecond

// pool runs fn over items with at most size in flight; results keep item order.
func pool[T, R any](items []T, size int, fn func(T) R) []R {
	out := make([]R, len(items))
	var wg sync.WaitGroup
	var mu sync.Mutex
	next := 0
	n := size
	if len(items) < n {
		n = len(items)
	}
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				i := next
				next++
				mu.Unlock()
				if i >= len(items) {
					return
				}
				out[i] = fn(items[i])
			}
		}()
	}
	wg.Wait()
	return out
}

func ipToInt(ip string) uint32 {
	var n uint32
	for _, p := range strings.Split(ip, ".") {
		v, _ := strconv.Atoi(p)
		n = n<<8 + uint32(v)
	}
	return n
}

func intToIP(n uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", n>>24, (n>>16)&255, (n>>8)&255, n&255)
}

var (
	privateRE = regexp.MustCompile(`^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)`)
	cidrRE    = regexp.MustCompile(`^(\d{1,3}(?:\.\d{1,3}){3})/(\d{1,2})$`)
)

func isPrivate(ip string) bool { return privateRE.MatchString(ip) }

// HostsOf lists the hosts of a CIDR range (network and broadcast addresses left out). Only private
// ranges between /22 and /30 are allowed (at most 1022 hosts); anything else returns nil.
func HostsOf(cidr string) []string {
	m := cidrRE.FindStringSubmatch(strings.TrimSpace(cidr))
	if m == nil || !isIPv4(m[1]) || !isPrivate(m[1]) {
		return nil
	}
	bits, _ := strconv.Atoi(m[2])
	if bits < 22 || bits > 30 {
		return nil
	}
	mask := ^uint32(0) << (32 - bits)
	base := ipToInt(m[1]) & mask
	size := uint32(1) << (32 - bits)
	out := make([]string, 0, size)
	for n := uint32(1); n < size-1; n++ {
		out = append(out, intToIP(base+n))
	}
	return out
}

// LocalRange is one of the server's own subnets.
type LocalRange struct {
	CIDR string `json:"cidr"`
	Self string `json:"self"`
}

// LocalRanges lists the server's own private subnets (each narrowed to at most a /24 around the
// server's address).
func LocalRanges() []LocalRange {
	var out []LocalRange
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil {
				continue
			}
			ip := ipn.IP.To4().String()
			if !isPrivate(ip) {
				continue
			}
			ones, _ := ipn.Mask.Size()
			bits := ones
			if bits < 24 {
				bits = 24
			}
			mask := ^uint32(0) << (32 - bits)
			out = append(out, LocalRange{CIDR: intToIP(ipToInt(ip)&mask) + "/" + strconv.Itoa(bits), Self: ip})
		}
	}
	return out
}

// InLocalRange reports whether ip is a host of one of the server's own subnets, and which.
func InLocalRange(ip string) (LocalRange, bool) {
	for _, r := range LocalRanges() {
		for _, h := range HostsOf(r.CIDR) {
			if h == ip {
				return r, true
			}
		}
	}
	return LocalRange{}, false
}

// ---------------------------------------------------------------- brand guess

var brandWords = []struct {
	brand string
	re    *regexp.Regexp
}{
	{"hikvision", regexp.MustCompile(`(?i)hikvision|hik|hilook|hikmicro|^ds-|^ipc-`)},
	{"dahua", regexp.MustCompile(`(?i)dahua|imou|amcrest|lorex|^dh-|^ipc-hfw|^ipc-hdw`)},
	{"uniview", regexp.MustCompile(`(?i)uniview|unv|^ipc\d`)},
	{"reolink", regexp.MustCompile(`(?i)reolink|^rlc-|^rln`)},
	{"tplink", regexp.MustCompile(`(?i)tp-?link|vigi|tapo`)},
	{"axis", regexp.MustCompile(`(?i)axis`)},
}

var dahuaIPCRE = regexp.MustCompile(`(?i)^ipc-h(fw|dw)`)

var nvrRE = regexp.MustCompile(`(?i)nvr|dvr|xvr|^ds-7|^ds-8|^ds-9|^ids-7|^nvr`)

// dev is what is known about one host while discovering.
type dev struct {
	ip                                 string
	name, model, serial, mac, firmware string
	vendor                             string
	channels                           int
	ports                              map[int]bool
	onvif, sadp, dhip, dahuaWeb        bool
	notActivated                       bool
	onvifPort                          int
	otherSubnet                        bool
}

func guessBrand(d *dev) string {
	if d.sadp {
		return "hikvision"
	}
	if d.dhip || d.dahuaWeb {
		return "dahua"
	}
	// Deliberate fix: Node matched only `${name} ${model}`, so the ^-anchored words (ds-, ipc-, rlc-...)
	// could never match. Match name, model and the joined text; Dahua's own IPC-HFW/HDW first.
	cands := []string{d.name, d.model, d.name + " " + d.model}
	for _, c := range cands {
		if dahuaIPCRE.MatchString(c) {
			return "dahua"
		}
	}
	for _, bw := range brandWords {
		for _, c := range cands {
			if bw.re.MatchString(c) {
				return bw.brand
			}
		}
	}
	switch {
	case d.ports[8000]:
		return "hikvision"
	case d.ports[37777]:
		return "dahua"
	case d.ports[9000]:
		return "reolink"
	case d.onvif:
		return "onvif"
	}
	return ""
}

// Discover finds cameras and NVRs: ONVIF WS-Discovery, Hikvision SADP, Dahua DHIP and a TCP scan of
// the server's subnets (or of cidr when given). Each result has ip, brand, model, name, nvr,
// channels, serial, mac, firmware, activated, rtsp, onvif, onvifPort, otherSubnet, factoryIp, via.
// An invalid cidr gives a 400 *httpx.Error.
func Discover(ctx context.Context, cidr string) ([]store.Obj, error) {
	ranges := LocalRanges()
	if cidr != "" {
		if HostsOf(cidr) == nil {
			return nil, httpx.Fail(400, "ช่วง IP ไม่ถูกต้อง ใช้รูปแบบเช่น 192.168.1.0/24 (เฉพาะ IP ภายใน /22 – /30)")
		}
		ranges = []LocalRange{{CIDR: cidr}}
	}
	selfIps := map[string]bool{}
	for _, r := range LocalRanges() {
		selfIps[r.Self] = true
	}
	seen := map[string]bool{}
	var targets []string
	for _, r := range ranges {
		for _, ip := range HostsOf(r.CIDR) {
			if !seen[ip] && !selfIps[ip] {
				seen[ip] = true
				targets = append(targets, ip)
			}
		}
	}

	type scanHit struct {
		ip    string
		rtsp  bool
		dahua *DahuaInfo
	}
	var (
		wg      sync.WaitGroup
		onvif   map[string]onvifHit
		sadp    map[string]sadpHit
		dhip    map[string]dhipHit
		rtspRes []*scanHit
	)
	wg.Add(4)
	go func() { defer wg.Done(); onvif = onvifDiscovery(ctx, udpWait) }()
	go func() { defer wg.Done(); sadp = sadpDiscovery(ctx, udpWait) }()
	go func() { defer wg.Done(); dhip = dhipDiscovery(ctx, udpWait) }()
	go func() {
		defer wg.Done()
		rtspRes = pool(targets, 96, func(ip string) *scanHit {
			var rtsp, dh, web bool
			var iw sync.WaitGroup
			iw.Add(3)
			go func() { defer iw.Done(); rtsp = tcpOpen(ctx, ip, 554, tcpWait) }()
			go func() { defer iw.Done(); dh = tcpOpen(ctx, ip, 37777, tcpWait) }()
			go func() { defer iw.Done(); web = tcpOpen(ctx, ip, 80, tcpWait) }()
			iw.Wait()
			var dahua *DahuaInfo
			if dh {
				dahua = &DahuaInfo{}
			} else if web {
				dahua = DahuaHTTP(ctx, ip, 80, 0)
			}
			if rtsp || dahua != nil {
				return &scanHit{ip, rtsp, dahua}
			}
			return nil
		})
	}()
	wg.Wait()

	devices := map[string]*dev{}
	get := func(ip string) *dev {
		if devices[ip] == nil {
			devices[ip] = &dev{ip: ip, ports: map[int]bool{}}
		}
		return devices[ip]
	}
	for _, h := range rtspRes {
		if h == nil {
			continue
		}
		d := get(h.ip)
		if h.rtsp {
			d.ports[554] = true
		}
		if h.dahua != nil {
			d.dahuaWeb = true
			d.serial = orStr(d.serial, h.dahua.Serial)
		}
	}
	for ip, o := range onvif {
		d := get(ip)
		d.onvif, d.onvifPort, d.name = true, o.OnvifPort, o.Name
		d.model = orStr(o.Model, d.model)
	}
	for ip, s := range sadp {
		d := get(ip)
		d.sadp = true
		d.model = orStr(s.Model, d.model)
		d.notActivated = !s.Activated
		d.channels, d.serial, d.mac, d.firmware = s.Channels, s.Serial, s.MAC, s.Firmware
	}
	for ip, h := range dhip {
		d := get(ip)
		d.dhip = true
		d.model = orStr(h.Model, d.model)
		d.serial = orStr(h.Serial, d.serial)
		d.mac = orStr(h.MAC, d.mac)
		d.firmware = orStr(h.Firmware, d.firmware)
		d.vendor = h.Vendor
	}

	// Cameras that answered a broadcast from another subnet (e.g. a factory-default IP) can't be
	// reached until their IP is changed; mark them instead of probing.
	for _, d := range devices {
		if cidr == "" {
			_, in := InLocalRange(d.ip)
			d.otherSubnet = !in
		}
	}

	// A few extra ports help guess the brand (only for hosts that answered).
	var probeList []*dev
	for _, d := range devices {
		if !d.otherSubnet {
			probeList = append(probeList, d)
		}
	}
	pool(probeList, 32, func(d *dev) struct{} {
		res := make([]bool, 4)
		var pw sync.WaitGroup
		for i, p := range []int{80, 8000, 37777, 9000} {
			pw.Add(1)
			go func() { defer pw.Done(); res[i] = tcpOpen(ctx, d.ip, p, tcpWait) }()
		}
		pw.Wait()
		if _, ok := d.ports[554]; !ok {
			d.ports[554] = tcpOpen(ctx, d.ip, 554, tcpWait)
		}
		d.ports[80], d.ports[8000], d.ports[37777], d.ports[9000] = res[0], res[1], res[2], res[3]
		return struct{}{}
	})

	list := make([]*dev, 0, len(devices))
	for _, d := range devices {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return ipToInt(list[i].ip) < ipToInt(list[j].ip) })
	out := make([]store.Obj, 0, len(list))
	for _, d := range list {
		via := []string{}
		if d.sadp {
			via = append(via, "SADP")
		}
		if d.dhip || d.dahuaWeb {
			via = append(via, "Dahua")
		}
		if d.onvif {
			via = append(via, "ONVIF")
		}
		if d.ports[554] {
			via = append(via, "RTSP")
		}
		op := d.onvifPort
		if op == 0 {
			op = 80
		}
		out = append(out, store.Obj{
			"ip":          d.ip,
			"brand":       guessBrand(d),
			"model":       d.model,
			"name":        d.name,
			"nvr":         nvrRE.MatchString(d.model),
			"channels":    float64(d.channels),
			"serial":      d.serial,
			"mac":         d.mac,
			"firmware":    d.firmware,
			"activated":   !d.notActivated,
			"rtsp":        d.ports[554],
			"onvif":       d.onvif,
			"onvifPort":   float64(op),
			"otherSubnet": d.otherSubnet,
			"factoryIp":   d.ip == "192.168.1.108" || d.ip == "192.168.1.64" || d.ip == "192.0.0.64",
			"via":         via,
		})
	}
	return out, nil
}
