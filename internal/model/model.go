// Package model chứa các struct dùng chung giữa agent (client) và server.
package model

import (
	"strconv"
	"strings"
	"time"
)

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

	// Tài nguyên hệ thống của máy — để biết máy nhân viên có đang quá tải không
	// (CPU cao kéo dài, RAM/ổ đĩa gần đầy). Rỗng/0 nếu agent cũ chưa gửi.
	CPUPercent  float64 `json:"cpu_percent"`   // % CPU dùng trong chu kỳ vừa qua
	MemUsedMB   float64 `json:"mem_used_mb"`   // RAM đã dùng (MB)
	MemTotalMB  float64 `json:"mem_total_mb"`  // RAM tổng (MB)
	DiskUsedGB  float64 `json:"disk_used_gb"`  // Ổ đĩa hệ thống đã dùng (GB)
	DiskTotalGB float64 `json:"disk_total_gb"` // Ổ đĩa hệ thống tổng (GB)
	UptimeSec   uint64  `json:"uptime_sec"`    // Thời gian máy đã bật (giây)
}

// Machine là bản ghi lưu trên server: Report + dấu thời gian phía server.
type Machine struct {
	Report
	FirstSeen time.Time `json:"first_seen"` // Lần đầu tiên thấy máy này
	LastSeen  time.Time `json:"last_seen"`  // Lần cuối nhận được tin
	Online    bool      `json:"online"`     // Tính tại thời điểm truy vấn (không lưu)
}

// UpdateInfo là chỉ dẫn tự cập nhật mà server gửi kèm trong phản hồi heartbeat.
// Khác nil nghĩa là admin đã yêu cầu agent nâng lên phiên bản mới.
type UpdateInfo struct {
	Version string `json:"version"` // phiên bản đích agent nên chạy
	URL     string `json:"url"`     // nơi tải binary mới (HTTP từ chính server)
}

// ReportResponse là phần thân JSON server trả về cho mỗi heartbeat của agent.
// Agent phiên bản cũ (chỉ đọc mã trạng thái) vẫn hoạt động bình thường vì bỏ qua thân này.
type ReportResponse struct {
	Update *UpdateInfo `json:"update,omitempty"`
}

// VersionNewer trả về true nếu a mới hơn b khi so sánh dạng "x.y.z" (bỏ qua tiền tố "v").
// Nếu một trong hai không phân tích được, coi là "mới hơn" khi hai chuỗi khác nhau
// và a khác rỗng — đủ an toàn để admin chủ động ép cập nhật.
func VersionNewer(a, b string) bool {
	pa, oka := parseVersion(a)
	pb, okb := parseVersion(b)
	if !oka || !okb {
		return a != "" && a != b
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// parseVersion tách "1.2.3" thành []int{1,2,3}; trả về ok=false nếu có phần không phải số.
func parseVersion(s string) ([]int, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	out := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}
