package discovery

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"time"
)

// Discover phát truy vấn broadcast trong LAN và chờ server trả lời trong
// khoảng timeout. Trả về URL server (vd http://192.168.0.190:8080) nếu tìm thấy.
//
// Hàm gửi lặp lại vài lần phòng khi rớt gói UDP, và chỉ chấp nhận trả lời có
// chữ ký khớp token (chống giả mạo).
func Discover(token string, timeout time.Duration) (string, bool) {
	nb := make([]byte, 8)
	if _, err := rand.Read(nb); err != nil {
		return "", false
	}
	nonce := hex.EncodeToString(nb)

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return "", false
	}
	defer conn.Close()
	if err := setBroadcast(conn); err != nil {
		return "", false
	}

	query := BuildQuery(nonce)
	targets := broadcastTargets()
	send := func() {
		for _, ip := range targets {
			_, _ = conn.WriteToUDP(query, &net.UDPAddr{IP: ip, Port: Port})
		}
	}

	deadline := time.Now().Add(timeout)
	buf := make([]byte, 512)
	nextSend := time.Now() // gửi ngay lần đầu
	for time.Now().Before(deadline) {
		if !time.Now().Before(nextSend) {
			send()
			nextSend = time.Now().Add(500 * time.Millisecond) // gửi lại mỗi 500ms
		}
		_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue // hết hạn đọc ngắn -> vòng lại để gửi lại / chờ tiếp
		}
		if url, ok := ParseReply(buf[:n], nonce, token); ok {
			return url, true
		}
	}
	return "", false
}

// broadcastTargets liệt kê các địa chỉ broadcast để gửi: 255.255.255.255 và
// broadcast của từng subnet trên mỗi card mạng đang bật (phòng máy nhiều card).
func broadcastTargets() []net.IP {
	targets := []net.IP{net.IPv4bcast}
	ifaces, err := net.Interfaces()
	if err != nil {
		return targets
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || len(ipnet.Mask) != 4 {
				continue
			}
			bc := make(net.IP, 4)
			for i := 0; i < 4; i++ {
				bc[i] = ip4[i] | ^ipnet.Mask[i]
			}
			targets = append(targets, bc)
		}
	}
	return targets
}
