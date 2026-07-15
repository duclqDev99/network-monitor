//go:build windows

package main

import (
	"log"
	"os"
)

// applyUpdate (Windows): không thể ghi đè .exe đang chạy nên đổi tên bản đang chạy
// sang .old (Windows cho phép đổi tên file ảnh đang chạy), đặt binary mới vào đúng
// đường dẫn exe, rồi THOÁT với mã khác 0 để Windows SCM coi là lỗi và áp recovery
// (restart) — dịch vụ được dựng lại bằng binary mới. Cách này giống hệt Unix
// (thay binary rồi thoát, để trình quản lý dịch vụ khởi động lại).
//
// ĐIỀU KIỆN TIÊN QUYẾT: dịch vụ phải được cài với recovery "restart-on-failure"
// (xem Option trong newService). Không dùng service.Control("restart") vì đó là lệnh
// dừng "êm" (graceful) — SCM sẽ KHÔNG kích hoạt recovery, nên nếu tiến trình trợ giúp
// chết giữa chừng thì dịch vụ nằm im ở Stopped. Thoát bất thường (exit != 0) mới đảm
// bảo SCM tự bật lại.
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

	log.Printf("✓ đã thay binary — thoát (exit 1) để Windows SCM khởi động lại bản mới")
	os.Exit(1) // mã khác 0 -> SCM coi là lỗi -> recovery restart bằng binary mới
	return nil // không bao giờ chạy tới đây
}
