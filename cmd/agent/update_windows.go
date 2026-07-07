//go:build windows

package main

import (
	"log"
	"os"
	"os/exec"
	"syscall"
)

// Cờ tạo tiến trình Windows để chạy trình trợ giúp khởi động lại một cách tách rời,
// không bị dừng theo khi dịch vụ (tiến trình cha) dừng.
const (
	detachedProcess     = 0x00000008 // DETACHED_PROCESS
	createNewProcessGrp = 0x00000200 // CREATE_NEW_PROCESS_GROUP
)

// applyUpdate (Windows): không thể ghi đè .exe đang chạy, cũng không dựa được vào
// SCM tự khởi động lại khi thoát thường. Cách làm:
//  1. đổi tên exe đang chạy sang .old (Windows cho phép đổi tên file ảnh đang chạy),
//  2. đặt binary mới vào đúng đường dẫn exe,
//  3. chạy một tiến trình TÁCH RỜI "<exe> restart" để SCM dừng tiến trình cũ và
//     khởi động lại bằng binary mới.
//
// Tiến trình hiện tại vẫn chạy tới khi trình trợ giúp dừng nó — cờ a.updating đã
// chặn kích hoạt cập nhật lần nữa trong lúc chờ.
func applyUpdate(exe, newPath string) error {
	old := exe + ".old"
	_ = os.Remove(old) // dọn bản .old còn sót từ lần cập nhật trước (nếu có)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(newPath)
		return err
	}
	if err := os.Rename(newPath, exe); err != nil {
		_ = os.Rename(old, exe) // khôi phục nếu đặt bản mới thất bại
		return err
	}

	log.Printf("✓ đã thay binary — khởi động lại dịch vụ để chạy bản mới")
	cmd := exec.Command(exe, "restart")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | createNewProcessGrp}
	if err := cmd.Start(); err != nil {
		return err
	}
	return nil
}
