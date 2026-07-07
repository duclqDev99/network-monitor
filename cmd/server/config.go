package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// ServerConfig lưu cấu hình server để dịch vụ (chạy nền) đọc lại khi khởi động.
// File này chứa mật khẩu admin nên lưu quyền 0600 (chỉ root đọc được).
type ServerConfig struct {
	Addr         string  `json:"addr"`
	DBPath       string  `json:"db_path"`
	AdminUser    string  `json:"admin_user"`
	AdminPass    string  `json:"admin_pass"`
	AgentToken   string  `json:"agent_token,omitempty"`
	DownloadDir  string  `json:"download_dir,omitempty"`
	OnlineWindow string  `json:"online_window"`     // dạng "2m"
	SessionTTL   string  `json:"session_ttl"`       // dạng "12h"
	BwThreshold  float64 `json:"bw_threshold_mbps"` // ngưỡng "ngốn mạng" (Mbps); 0 = mặc định

	// TargetAgentVersion: phiên bản agent admin muốn ép; rỗng = không ép cập nhật.
	// Admin đổi qua dashboard; giá trị được ghi lại vào file này để giữ sau khi khởi động lại.
	TargetAgentVersion string `json:"target_agent_version,omitempty"`
}

// defaultServerConfigPath: nơi lưu config CỐ ĐỊNH theo máy (để dịch vụ root đọc).
func defaultServerConfigPath() string {
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("ProgramData")
		if base == "" {
			base = `C:\ProgramData`
		}
		return filepath.Join(base, "ip-mang-server", "config.json")
	default:
		return "/etc/ip-mang-server/config.json"
	}
}

func loadServerConfig(path string) (*ServerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c ServerConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func saveServerConfig(path string, c *ServerConfig) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600) // 0600: chứa mật khẩu admin
}

func (c *ServerConfig) onlineWindow() time.Duration {
	if d, err := time.ParseDuration(c.OnlineWindow); err == nil && d > 0 {
		return d
	}
	return 2 * time.Minute
}

func (c *ServerConfig) sessionTTL() time.Duration {
	if d, err := time.ParseDuration(c.SessionTTL); err == nil && d > 0 {
		return d
	}
	return 12 * time.Hour
}
