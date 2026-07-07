// Package model chứa các struct dùng chung giữa agent (client) và server.
package model

import "time"

// Report là dữ liệu agent gửi lên server mỗi lần "heartbeat".
type Report struct {
	MachineID    string   `json:"machine_id"`    // ID cố định của máy, tạo tự động lần đầu
	Name         string   `json:"name"`          // Tên người dùng nhập
	Hostname     string   `json:"hostname"`      // Tên máy trong hệ điều hành
	OS           string   `json:"os"`            // windows / linux / darwin
	Arch         string   `json:"arch"`          // amd64 / arm64
	LANIPs       []string `json:"lan_ips"`       // Các IP nội bộ (LAN)
	WANIP        string   `json:"wan_ip"`        // IP công cộng (WAN), có thể rỗng nếu không có internet
	MAC          string   `json:"mac"`           // Địa chỉ MAC của card mạng chính
	AgentVersion string   `json:"agent_version"` // Phiên bản agent

	// Chỉ số băng thông đo trong chu kỳ vừa qua (để phát hiện máy "ngốn mạng").
	RxMbps     float64 `json:"rx_mbps"`      // Tải xuống trung bình (Mbps)
	TxMbps     float64 `json:"tx_mbps"`      // Tải lên trung bình (Mbps)
	RxPeakMbps float64 `json:"rx_peak_mbps"` // Đỉnh tải xuống tức thời (Mbps)
	TxPeakMbps float64 `json:"tx_peak_mbps"` // Đỉnh tải lên tức thời (Mbps)

	// Tín hiệu nghẽn đường truyền: độ trễ ra internet đo bằng TCP-connect.
	// Khi ai đó bão hoà uplink, độ trễ này tăng vọt ở tất cả các máy (bufferbloat).
	WANLatencyMs float64 `json:"wan_latency_ms"` // Độ trễ ra internet (ms), 0 nếu không đo được
	WANLoss      float64 `json:"wan_loss"`       // Tỉ lệ mất kết nối khi đo (0..1)
}

// Machine là bản ghi lưu trên server: Report + dấu thời gian phía server.
type Machine struct {
	Report
	FirstSeen time.Time `json:"first_seen"` // Lần đầu tiên thấy máy này
	LastSeen  time.Time `json:"last_seen"`  // Lần cuối nhận được tin
	Online    bool      `json:"online"`     // Tính tại thời điểm truy vấn (không lưu)
}
