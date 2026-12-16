//go:build !windows && !unix

package cam

import (
	"errors"
	"net"
	"syscall"
)

var errNoSockopt = errors.New("socket options unsupported on this platform")

func reuseControl(network, address string, c syscall.RawConn) error { return nil }
func setMulticastIF(c *net.UDPConn, ip net.IP) error                { return errNoSockopt }
func joinGroup(c *net.UDPConn, group, ifaceIP net.IP) error         { return errNoSockopt }
