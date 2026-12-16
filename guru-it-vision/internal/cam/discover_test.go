package cam

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"giv/internal/httpx"
)

func TestHostsOf(t *testing.T) {
	h := HostsOf("192.168.1.0/24")
	if len(h) != 254 || h[0] != "192.168.1.1" || h[253] != "192.168.1.254" {
		t.Fatalf("%d %v", len(h), h[:2])
	}
	if !reflect.DeepEqual(HostsOf(" 192.168.1.77/24 "), h) {
		t.Error("host bits and spaces must be ignored")
	}
	if got := HostsOf("10.0.0.4/30"); !reflect.DeepEqual(got, []string{"10.0.0.5", "10.0.0.6"}) {
		t.Errorf("%v", got)
	}
	if got := HostsOf("10.0.4.9/22"); len(got) != 1022 || got[0] != "10.0.4.1" || got[1021] != "10.0.7.254" {
		t.Errorf("%d", len(got))
	}
	if got := HostsOf("172.16.5.0/25"); len(got) != 126 {
		t.Errorf("%d", len(got))
	}
	for _, bad := range []string{"", "garbage", "192.168.1.0", "192.168.1.0/21", "192.168.1.0/31", "192.168.1.0/32", "8.8.8.0/24", "172.32.0.0/24",
		"172.15.0.0/24", "192.168.1.256/24", "192.168.1.0/024", "192.168.1/24", "1.2.3.4/24", "010.0.0.0/24"} {
		if HostsOf(bad) != nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestIPInt(t *testing.T) {
	if ipToInt("192.168.1.10") != 3232235786 || intToIP(3232235786) != "192.168.1.10" || ipToInt("255.255.255.255") != 4294967295 {
		t.Error("ip conversion")
	}
	for ip, ok := range map[string]bool{"1.2.3.4": true, "01.2.3.4": false, "1.2.3": false, "256.1.1.1": false, "a.b.c.d": false, "::1": false, "1.2.3.4.5": false} {
		if isIPv4(ip) != ok {
			t.Errorf("%s", ip)
		}
	}
}

func TestLocalRanges(t *testing.T) {
	for _, r := range LocalRanges() {
		if !isPrivate(r.Self) {
			t.Errorf("%+v", r)
		}
		hs := HostsOf(r.CIDR)
		if hs == nil {
			t.Errorf("local range %s must be scannable", r.CIDR)
		}
		if !strings.HasSuffix(r.CIDR, "/24") && !strings.HasSuffix(r.CIDR, "/25") && !strings.HasSuffix(r.CIDR, "/26") && !strings.HasSuffix(r.CIDR, "/27") &&
			!strings.HasSuffix(r.CIDR, "/28") && !strings.HasSuffix(r.CIDR, "/29") && !strings.HasSuffix(r.CIDR, "/30") && !strings.HasSuffix(r.CIDR, "/31") && !strings.HasSuffix(r.CIDR, "/32") {
			t.Errorf("range wider than /24: %s", r.CIDR)
		}
	}
}

func TestGuessBrand(t *testing.T) {
	cases := []struct {
		d    dev
		want string
	}{
		{dev{sadp: true, name: "x"}, "hikvision"},
		{dev{dhip: true}, "dahua"},
		{dev{dahuaWeb: true}, "dahua"},
		{dev{model: "DS-2CD2143G0-I"}, "hikvision"},
		{dev{model: "IPC-HFW1230"}, "dahua"},
		{dev{model: "IPC-B140H"}, "hikvision"},
		{dev{model: "DH-SD49225"}, "dahua"},
		{dev{name: "Amcrest"}, "dahua"},
		{dev{model: "IPC2122"}, "uniview"},
		{dev{model: "RLC-510A"}, "reolink"},
		{dev{model: "Tapo C200"}, "tplink"},
		{dev{model: "AXIS P3245"}, "axis"},
		{dev{ports: map[int]bool{8000: true}}, "hikvision"},
		{dev{ports: map[int]bool{37777: true}}, "dahua"},
		{dev{ports: map[int]bool{9000: true}}, "reolink"},
		{dev{onvif: true}, "onvif"},
		{dev{}, ""},
	}
	for i, c := range cases {
		if got := guessBrand(&c.d); got != c.want {
			t.Errorf("%d: got %q want %q", i, got, c.want)
		}
	}
	if !nvrRE.MatchString("DS-7608NI") || !nvrRE.MatchString("XVR5108") || nvrRE.MatchString("DS-2CD2143") {
		t.Error("nvrRE")
	}
}

func TestParseWSD(t *testing.T) {
	xml := `<d:ProbeMatches><d:ProbeMatch><d:Scopes>onvif://www.onvif.org/name/Front%20Door onvif://www.onvif.org/hardware/IPC-X1 onvif://www.onvif.org/type/video_encoder</d:Scopes>` +
		`<d:XAddrs>http://10.9.9.9:8080/onvif/device_service http://192.168.1.20:8899/onvif/device_service</d:XAddrs></d:ProbeMatch></d:ProbeMatches>`
	h := parseWSD(xml, "192.168.1.20")
	if h.Name != "Front Door" || h.Model != "IPC-X1" || h.OnvifPort != 8899 || h.IP != "192.168.1.20" {
		t.Errorf("%+v", h)
	}
	h = parseWSD(xml, "1.1.1.1") // no XAddr for that IP: first one
	if h.OnvifPort != 8080 {
		t.Errorf("%+v", h)
	}
	if h = parseWSD("<x/>", "1.1.1.1"); h.OnvifPort != 80 || h.Name != "" {
		t.Errorf("%+v", h)
	}
}

func TestParseSADP(t *testing.T) {
	xml := `<?xml version="1.0"?><ProbeMatch><Uuid>X</Uuid><Types>inquiry</Types><DeviceType>DS-2CD2143G0-I</DeviceType><DeviceDescription>DS-2CD2143G0-I</DeviceDescription>` +
		`<DeviceSN>DS-SN1</DeviceSN><CommandPort>8000</CommandPort><HttpPort>8080</HttpPort><MAC>aa-bb-cc-dd-ee-ff</MAC><IPv4Address>192.168.1.64</IPv4Address>` +
		`<Activated>false</Activated><DigitalChannelNum>0</DigitalChannelNum><AnalogChannelNum>4</AnalogChannelNum><SoftwareVersion>V5.6</SoftwareVersion></ProbeMatch>`
	h, ok := parseSADP(xml)
	want := sadpHit{IP: "192.168.1.64", Model: "DS-2CD2143G0-I", HTTPPort: 8080, Activated: false, Channels: 4, Serial: "DS-SN1", MAC: "aa-bb-cc-dd-ee-ff", Firmware: "V5.6"}
	if !ok || h != want {
		t.Errorf("%+v", h)
	}
	if _, ok := parseSADP("<Probe><Uuid>x</Uuid></Probe>"); ok {
		t.Error("our own probe must be ignored")
	}
	if _, ok := parseSADP("<ProbeMatch><IPv4Address>nope</IPv4Address></ProbeMatch>"); ok {
		t.Error("bad ip")
	}
	h, _ = parseSADP("<ProbeMatch><IPv4Address>1.2.3.4</IPv4Address></ProbeMatch>")
	if !h.Activated || h.HTTPPort != 80 {
		t.Errorf("%+v", h)
	}
}

func TestDHIPPackets(t *testing.T) {
	p := dhipSearchPacket()
	body := `{"method":"DHDiscover.search","params":{"mac":"","uni":1}}`
	if string(p[32:]) != body || binary.LittleEndian.Uint32(p[0:]) != 0x20 || string(p[4:8]) != "DHIP" ||
		binary.LittleEndian.Uint32(p[8:]) != 0 || binary.LittleEndian.Uint32(p[12:]) != 2 ||
		binary.LittleEndian.Uint32(p[16:]) != uint32(len(body)) || binary.LittleEndian.Uint32(p[24:]) != uint32(len(body)) || len(p) != 32+len(body) {
		t.Errorf("%x", p)
	}
	vs := dhipSetVariants(SetIPParams{MAC: "aa:bb:cc:dd:ee:ff", IP: "192.168.1.9", Mask: "255.255.255.0", Gateway: "192.168.1.1", User: "admin", Password: "p&<w>"})
	want := []string{
		`{"method":"DHDiscover.setConfig","params":{"mac":"aa:bb:cc:dd:ee:ff","uni":1,"userName":"admin","password":"p&<w>","Network":{"IPAddress":"192.168.1.9","SubnetMask":"255.255.255.0","DefaultGateway":"192.168.1.1","DhcpEnable":false}}}`,
		`{"method":"DHDiscover.setConfig","params":{"mac":"aa:bb:cc:dd:ee:ff","uni":1,"userName":"admin","password":"p&<w>","Network":{"eth0":{"IPAddress":"192.168.1.9","SubnetMask":"255.255.255.0","DefaultGateway":"192.168.1.1","DhcpEnable":false}}}}`,
		`{"method":"DHDiscover.setConfig","params":{"mac":"aa:bb:cc:dd:ee:ff","uni":1,"userName":"admin","password":"p&<w>","Network":{"IPAddress":"192.168.1.9","SubnetMask":"255.255.255.0","DefaultGateway":"192.168.1.1","DhcpEnable":false,"DnsServers":["192.168.1.1"]}}}`,
	}
	for i, v := range vs {
		pk := dhipPacket(v, uint32(10+i))
		if string(pk[32:]) != want[i] || binary.LittleEndian.Uint32(pk[12:]) != uint32(10+i) || binary.LittleEndian.Uint32(pk[8:]) != 0 {
			t.Errorf("variant %d: %s", i, pk[32:])
		}
	}
}

func TestParseDHIP(t *testing.T) {
	j := map[string]any{"method": "client.notifyDevInfo", "params": map[string]any{"deviceInfo": map[string]any{
		"DeviceType": "IPC-HFW1230", "SerialNo": "4K01", "Mac": "aa:bb:cc:00:11:22", "Version": "2.8", "Vendor": "Dahua",
		"IPv4Address": map[string]any{"IPAddress": "192.168.1.108", "SubnetMask": "255.255.255.0", "DefaultGateway": "192.168.1.1"}}}}
	b, _ := json.Marshal(j)
	pkt := append(make([]byte, 32), b...)
	pkt = append(pkt, 0, 0, 0)
	h, ok := parseDHIP(pkt)
	want := dhipHit{IP: "192.168.1.108", Model: "IPC-HFW1230", Serial: "4K01", MAC: "aa:bb:cc:00:11:22", Firmware: "2.8", Vendor: "Dahua", Mask: "255.255.255.0", Gateway: "192.168.1.1"}
	if !ok || h != want {
		t.Errorf("%+v %v", h, ok)
	}
	for _, bad := range [][]byte{nil, []byte("nojson"), []byte("{not json"), []byte(`{"params":{}}`), []byte(`{"params":{"deviceInfo":{"IPv4Address":{"IPAddress":"x"}}}}`)} {
		if _, ok := parseDHIP(bad); ok {
			t.Errorf("%q", bad)
		}
	}
}

func TestDahuaHTTP(t *testing.T) {
	mk := func(server, auth string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/cgi-bin/magicBox.cgi" {
				w.WriteHeader(404)
			}
			if server != "" {
				w.Header().Set("Server", server)
			}
			if auth != "" {
				w.Header().Set("WWW-Authenticate", auth)
			}
			w.WriteHeader(401)
		}))
	}
	cases := []struct {
		server, auth string
		want         *DahuaInfo
	}{
		{"", `Digest realm="Login to 4K0123ABC", nonce="x"`, &DahuaInfo{Serial: "4K0123ABC"}},
		{"DVRDVS-Webs", "", &DahuaInfo{}},
		{"Webs", `Digest realm="x"`, &DahuaInfo{}},
		{"Webs", `Basic realm="x"`, nil},
		{"nginx", `Digest realm="x"`, nil},
	}
	for i, c := range cases {
		s := mk(c.server, c.auth)
		h, p := srvPort(t, s)
		got := DahuaHTTP(context.Background(), h, p, time.Second)
		s.Close()
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%d: %+v want %+v", i, got, c.want)
		}
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	_, dp, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	var n int
	fmt.Sscan(dp, &n)
	if DahuaHTTP(context.Background(), "127.0.0.1", n, time.Second) != nil {
		t.Error("closed port")
	}
}

func TestTCPOpenAndPool(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	_, ps, _ := net.SplitHostPort(ln.Addr().String())
	var p int
	fmt.Sscan(ps, &p)
	if !tcpOpen(context.Background(), "127.0.0.1", p, time.Second) {
		t.Error("open port")
	}
	ln2, _ := net.Listen("tcp", "127.0.0.1:0")
	_, ps2, _ := net.SplitHostPort(ln2.Addr().String())
	ln2.Close()
	fmt.Sscan(ps2, &p)
	if tcpOpen(context.Background(), "127.0.0.1", p, time.Second) {
		t.Error("closed port")
	}
	got := pool([]int{1, 2, 3, 4, 5, 6, 7}, 3, func(i int) int { return i * i })
	if !reflect.DeepEqual(got, []int{1, 4, 9, 16, 25, 36, 49}) {
		t.Error(got)
	}
	if len(pool([]int{}, 3, func(i int) int { return i })) != 0 {
		t.Error("empty")
	}
}

func TestDiscoverRejectsBadCIDR(t *testing.T) {
	for _, c := range []string{"8.8.8.0/24", "192.168.1.0/16", "nope"} {
		_, err := Discover(context.Background(), c)
		if err == nil || httpx.StatusOf(err) != 400 || err.Error() != "ช่วง IP ไม่ถูกต้อง ใช้รูปแบบเช่น 192.168.1.0/24 (เฉพาะ IP ภายใน /22 – /30)" {
			t.Errorf("%s: %v", c, err)
		}
	}
}

func TestDiscoverCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	start := time.Now()
	out, err := Discover(ctx, "192.0.2.0/30") // not private -> error
	_ = out
	if err == nil {
		t.Error("192.0.2.0/30 is not a private range")
	}
	out, err = Discover(ctx, "10.254.254.0/30")
	if err != nil || out == nil {
		t.Fatalf("%v %v", out, err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("cancel not honoured: %v", time.Since(start))
	}
	for _, d := range out { // only if a real device answered; check the shape
		for _, k := range []string{"ip", "brand", "model", "name", "nvr", "channels", "serial", "mac", "firmware", "activated", "rtsp", "onvif", "onvifPort", "otherSubnet", "factoryIp", "via"} {
			if _, ok := d[k]; !ok {
				t.Errorf("missing key %s", k)
			}
		}
	}
}

func TestUDPSocketsBindAndShare(t *testing.T) {
	ctx := context.Background()
	a, err := listenUDP(ctx, 0)
	if err != nil {
		t.Skip("no UDP in this environment:", err)
	}
	a.Close()
	// two sockets may share a discovery port (SO_REUSEADDR) like the Node code relies on
	p1, err := listenUDP(ctx, 37099)
	if err != nil {
		t.Skip(err)
	}
	defer p1.Close()
	p2, err := listenUDP(ctx, 37099)
	if err != nil {
		t.Fatalf("second bind on the same port failed: %v", err)
	}
	p2.Close()
	// the three probes must return quickly and without panicking, whatever is on the LAN
	start := time.Now()
	onvifDiscovery(ctx, 300*time.Millisecond)
	sadpDiscovery(ctx, 300*time.Millisecond)
	dhipDiscovery(ctx, 300*time.Millisecond)
	if time.Since(start) > 3*time.Second {
		t.Errorf("probes overran: %v", time.Since(start))
	}
}

func TestUDPLoopbackSession(t *testing.T) {
	// udpSession delivers datagrams that arrive during the window
	ctx := context.Background()
	got := make(chan string, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 37098})
		if err == nil {
			c.Write([]byte("hello"))
			c.Close()
		}
	}()
	udpSession(ctx, 37098, 500*time.Millisecond, nil, func(*net.UDPConn) {}, func(b []byte, from net.IP) {
		select {
		case got <- string(b) + "@" + from.String():
		default:
		}
	})
	select {
	case s := <-got:
		if s != "hello@127.0.0.1" {
			t.Error(s)
		}
	default:
		t.Error("datagram not delivered")
	}
}
