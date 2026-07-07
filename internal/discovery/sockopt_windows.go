//go:build windows

package discovery

import (
	"net"

	"golang.org/x/sys/windows"
)

// setBroadcast bật quyền gửi gói tới địa chỉ broadcast trên socket UDP (Windows).
func setBroadcast(conn *net.UDPConn) error {
	rc, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	if err := rc.Control(func(fd uintptr) {
		serr = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, windows.SO_BROADCAST, 1)
	}); err != nil {
		return err
	}
	return serr
}
