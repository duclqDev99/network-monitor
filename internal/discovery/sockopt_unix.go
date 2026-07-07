//go:build !windows

package discovery

import (
	"net"
	"syscall"
)

// setBroadcast bật quyền gửi gói tới địa chỉ broadcast trên socket UDP (Unix).
func setBroadcast(conn *net.UDPConn) error {
	rc, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	if err := rc.Control(func(fd uintptr) {
		serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
	}); err != nil {
		return err
	}
	return serr
}
