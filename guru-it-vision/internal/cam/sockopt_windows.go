//go:build windows

package cam

import (
	"net"
	"syscall"
)

const (
	ipMulticastIF   = 9  // IP_MULTICAST_IF
	ipAddMembership = 12 // IP_ADD_MEMBERSHIP
)

// reuseControl sets SO_REUSEADDR so several sockets can share a discovery port.
func reuseControl(network, address string, c syscall.RawConn) error {
	var serr error
	if err := c.Control(func(fd uintptr) {
		serr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	}); err != nil {
		return err
	}
	return serr
}

func setMulticastIF(c *net.UDPConn, ip net.IP) error {
	rc, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var a [4]byte
	copy(a[:], ip.To4())
	var serr error
	if err := rc.Control(func(fd uintptr) {
		serr = syscall.SetsockoptInet4Addr(syscall.Handle(fd), syscall.IPPROTO_IP, ipMulticastIF, a)
	}); err != nil {
		return err
	}
	return serr
}

func joinGroup(c *net.UDPConn, group, ifaceIP net.IP) error {
	rc, err := c.SyscallConn()
	if err != nil {
		return err
	}
	mreq := &syscall.IPMreq{}
	copy(mreq.Multiaddr[:], group.To4())
	copy(mreq.Interface[:], ifaceIP.To4())
	var serr error
	if err := rc.Control(func(fd uintptr) {
		serr = syscall.SetsockoptIPMreq(syscall.Handle(fd), syscall.IPPROTO_IP, ipAddMembership, mreq)
	}); err != nil {
		return err
	}
	return serr
}
