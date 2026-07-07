package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

// Config lưu thông tin cấu hình của agent trên máy người dùng.
type Config struct {
	MachineID string `json:"machine_id"`       // tạo tự động lần đầu, giữ cố định
	Name      string `json:"name"`             // tên nhân viên (nhập qua giao diện)
	ServerURL string `json:"server_url"`       // địa chỉ server admin
	Token     string `json:"token,omitempty"`  // token (nếu server bật)
	Interval  int    `json:"interval_seconds"` // chu kỳ gửi (giây)

	// LastUpdateVersion: phiên bản mà agent đã cố tự cập nhật lên gần nhất. Dùng để
	// KHÔNG lặp tải/khởi động lại vô hạn nếu binary trên server bị sai phiên bản.
	LastUpdateVersion string `json:"last_update_version,omitempty"`
}

// defaultConfigPath trả về đường dẫn config CỐ ĐỊNH theo máy (không phụ thuộc user),
// để dịch vụ chạy nền (thường là root/SYSTEM) và giao diện nhập tên dùng chung 1 file.
//   - Windows: C:\ProgramData\ip-mang-agent\config.json
//   - macOS/Linux: /etc/ip-mang-agent/config.json
func defaultConfigPath() string {
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("ProgramData")
		if base == "" {
			base = `C:\ProgramData`
		}
		return filepath.Join(base, "ip-mang-agent", "config.json")
	default:
		return "/etc/ip-mang-agent/config.json"
	}
}

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func saveConfig(path string, c *Config) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// newMachineID sinh một ID ngẫu nhiên 16 byte dạng hex (không cần thư viện ngoài).
func newMachineID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
