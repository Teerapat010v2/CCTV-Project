package cam

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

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
