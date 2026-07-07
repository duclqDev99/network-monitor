//go:build !windows

package main

import (
	"log"
	"os"
)

// applyUpdate (Linux/macOS): thay binary tại chỗ bằng đổi tên nguyên tử rồi thoát.
// Tiến trình đang chạy vẫn giữ inode cũ trong RAM nên không sao; trình quản lý dịch
// vụ khởi động lại bằng binary mới:
//   - systemd cấu hình Restart=always (kardianos mặc định) -> chạy lại sau ~120s.
//   - launchd cấu hình KeepAlive=true -> chạy lại gần như ngay lập tức.
func applyUpdate(exe, newPath string) error {
	if err := os.Rename(newPath, exe); err != nil {
		os.Remove(newPath)
		return err
	}
	log.Printf("✓ đã thay binary — thoát để trình quản lý dịch vụ khởi động lại bản mới")
	os.Exit(0)
	return nil // không bao giờ chạy tới đây
}
