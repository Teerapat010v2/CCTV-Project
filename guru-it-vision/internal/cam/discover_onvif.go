package cam

import (
	"context"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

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
