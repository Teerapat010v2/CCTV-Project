package cam

import (
	"context"
	"net"
	"regexp"
	"strings"
	"time"
)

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
