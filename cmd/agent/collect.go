package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"check-ip-mang/internal/model"

	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

// agentVersion là phiên bản agent, gắn theo tag release lúc build qua ldflags
// (-X main.agentVersion=0.4.0). Mặc định "dev" khi build tay để dễ phân biệt.
var agentVersion = "dev"

// collect thu thập thông tin mạng hiện tại của máy. Nếu mon != nil thì kèm theo
// chỉ số băng thông/độ trễ đo được trong chu kỳ vừa qua.
func collect(cfg *Config, mon *netMonitor) model.Report {
	host, _ := os.Hostname()
	lan, mac := localNet()
	rep := model.Report{
		MachineID:    cfg.MachineID,
		Name:         cfg.Name,
		Hostname:     host,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		LANIPs:       lan,
		WANIP:        publicIP(),
		MAC:          mac,
		AgentVersion: agentVersion,
	}
	rep.MemUsedMB, rep.MemTotalMB, rep.DiskUsedGB, rep.DiskTotalGB, rep.UptimeSec = sysStats()
	if mon != nil {
		rep.RxMbps, rep.TxMbps, rep.RxPeakMbps, rep.TxPeakMbps, rep.WANLatencyMs, rep.WANLoss = mon.snapshot()
		rep.CPUPercent = mon.cpuUsage()
	}
	return rep
}

// sysStats đọc tài nguyên hệ thống tức thời: RAM đang dùng, dung lượng ổ đĩa hệ
// thống và thời gian máy đã bật. Các lệnh này đọc cục bộ (syscall/procfs), rất nhẹ
// và KHÔNG ra mạng — an toàn để gọi mỗi chu kỳ báo cáo.
func sysStats() (memUsedMB, memTotalMB, diskUsedGB, diskTotalGB float64, uptime uint64) {
	if vm, err := mem.VirtualMemory(); err == nil {
		memUsedMB = float64(vm.Used) / (1 << 20)
		memTotalMB = float64(vm.Total) / (1 << 20)
	}
	if du, err := disk.Usage(rootPath()); err == nil {
		diskUsedGB = float64(du.Used) / (1 << 30)
		diskTotalGB = float64(du.Total) / (1 << 30)
	}
	if up, err := host.Uptime(); err == nil {
		uptime = up
	}
	return
}

// rootPath trả về ổ đĩa hệ thống để đo dung lượng, theo từng hệ điều hành.
func rootPath() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("SystemDrive"); d != "" {
			return d + `\`
		}
		return `C:\`
	}
	return "/"
}

// localNet trả về danh sách IPv4 nội bộ và địa chỉ MAC của card mạng chính.
func localNet() (ips []string, mac string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, ""
	}
	for _, iface := range ifaces {
		// bỏ qua card đang tắt hoặc loopback
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil {
				continue // tạm bỏ IPv6
			}
			ips = append(ips, ip4.String())
			// lấy MAC của card đầu tiên có IPv4 hợp lệ
			if mac == "" && len(iface.HardwareAddr) > 0 {
				mac = iface.HardwareAddr.String()
			}
		}
	}
	return ips, mac
}

// publicIP truy vấn IP công cộng (WAN). Trả về rỗng nếu máy không có internet.
func publicIP() string {
	client := &http.Client{Timeout: 5 * time.Second}
	for _, url := range []string{"https://api.ipify.org", "https://ifconfig.me/ip", "https://icanhazip.com"} {
		resp, err := client.Get(url)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 64))
		resp.Body.Close()
		if err != nil {
			continue
		}
		ip := strings.TrimSpace(string(b))
		if net.ParseIP(ip) != nil {
			return ip
		}
	}
	return ""
}
