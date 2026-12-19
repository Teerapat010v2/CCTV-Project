package cam

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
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
