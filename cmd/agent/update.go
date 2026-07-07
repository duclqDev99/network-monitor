package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/kardianos/service"

	"check-ip-mang/internal/model"
)

// minBinarySize là ngưỡng tối thiểu (byte) để coi file tải về là binary hợp lệ —
// tránh trường hợp tải nhầm trang lỗi HTML (vài KB) rồi ghi đè nhầm agent.
const minBinarySize = 1 << 20 // 1 MB

// maybeUpdate kích hoạt tự cập nhật nếu server yêu cầu một phiên bản mới hơn.
// Chỉ chạy khi agent đang được trình quản lý dịch vụ điều khiển (để còn khởi động
// lại được sau khi thay binary). Khi chạy tương tác (double-click) thì bỏ qua.
func (a *Agent) maybeUpdate(up model.UpdateInfo) {
	if up.Version == "" || up.URL == "" {
		return
	}
	if !model.VersionNewer(up.Version, agentVersion) {
		return
	}
	if service.Interactive() {
		log.Printf("có bản cập nhật %s nhưng agent đang chạy tương tác — bỏ qua tự cập nhật", up.Version)
		return
	}

	a.mu.Lock()
	if a.updating {
		a.mu.Unlock()
		return
	}
	// Đã thử phiên bản này trước đó mà vẫn chưa lên được -> nhiều khả năng binary trên
	// server bị sai phiên bản. Bỏ qua để không lặp tải/khởi động lại vô hạn.
	if up.Version == a.cfg.LastUpdateVersion {
		warn := a.updateSkipped != up.Version
		a.updateSkipped = up.Version
		a.mu.Unlock()
		if warn {
			log.Printf("đã thử cập nhật lên %s trước đó nhưng vẫn ở %s — bỏ qua (kiểm tra binary agent-%s-%s trên server?)",
				up.Version, agentVersion, runtime.GOOS, runtime.GOARCH)
		}
		return
	}
	a.updating = true
	a.mu.Unlock()

	go func() {
		if err := a.selfUpdate(up); err != nil {
			log.Printf("tự cập nhật thất bại: %v", err)
			a.mu.Lock()
			a.updating = false // cho phép thử lại ở heartbeat sau
			a.mu.Unlock()
		}
	}()
}

// selfUpdate tải binary mới, kiểm tra sơ bộ rồi giao cho applyUpdate (tuỳ nền tảng)
// thay binary và khởi động lại. Khi thành công, hàm này KHÔNG trở về (tiến trình
// thoát/được khởi động lại), nên đường trở về chỉ xảy ra khi có lỗi.
func (a *Agent) selfUpdate(up model.UpdateInfo) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, e := filepath.EvalSymlinks(exe); e == nil {
		exe = resolved
	}

	log.Printf("↑ tự cập nhật lên %s — tải %s", up.Version, up.URL)
	newPath := exe + ".new"
	if err := downloadFile(up.URL, newPath); err != nil {
		return err
	}
	if fi, err := os.Stat(newPath); err != nil || fi.Size() < minBinarySize {
		os.Remove(newPath)
		return fmt.Errorf("binary tải về không hợp lệ (thiếu hoặc quá nhỏ)")
	}
	if err := os.Chmod(newPath, 0o755); err != nil {
		log.Printf("cảnh báo: không đặt được quyền thực thi cho bản mới: %v", err)
	}

	// Ghi nhớ đã cố cập nhật lên phiên bản này (sau khi tải & kiểm tra xong, ngay trước
	// khi thay binary). Nhờ vậy nếu binary trên server bị sai phiên bản thì agent không
	// lặp tải/khởi động lại vô hạn; lỗi mạng lúc tải xảy ra TRƯỚC mốc này nên không dính.
	a.mu.Lock()
	a.cfg.LastUpdateVersion = up.Version
	cfgCopy := *a.cfg
	path := a.cfgPath
	a.mu.Unlock()
	if err := saveConfig(path, &cfgCopy); err != nil {
		log.Printf("cảnh báo: không lưu được mốc cập nhật: %v", err)
	}

	log.Printf("✓ đã tải bản %s — thay binary & khởi động lại dịch vụ…", up.Version)
	return applyUpdate(exe, newPath)
}

// downloadFile tải url về đường dẫn dst. Dùng client riêng với timeout rộng hơn
// client heartbeat vì binary có thể vài chục MB.
func downloadFile(url, dst string) error {
	client := &http.Client{Timeout: 3 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tải về lỗi HTTP %s", resp.Status)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		os.Remove(dst)
		return closeErr
	}
	return nil
}
