package cam

import (
	"context"
	"regexp"
	"sort"
	"sync"

	"giv/internal/httpx"
	"giv/internal/store"
)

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
