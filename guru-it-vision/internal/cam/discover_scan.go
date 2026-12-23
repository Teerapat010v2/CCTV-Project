package cam

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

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
			if bits > 30 { // a point-to-point or VPN address (/31, /32): nothing to scan
				continue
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
