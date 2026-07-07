package discovery

import (
	"context"
	"fmt"
	"log"
	"net"
)

// Serve lắng nghe truy vấn dò tìm trên UDP :Port và trả lời bằng URL HTTP của
// server: http://<ip-hướng-về-agent>:<httpPort>. Chạy tới khi ctx bị huỷ.
//
// IP quảng bá được chọn theo đúng card mạng mà máy dùng để đi tới agent, nên
// luôn là IP thật hiện tại của server trong LAN — kể cả sau khi đổi IP.
func Serve(ctx context.Context, httpPort int, token string) error {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: Port})
	if err != nil {
		return fmt.Errorf("mở cổng dò tìm UDP :%d: %w", Port, err)
	}
	go func() {
		<-ctx.Done()
		conn.Close()
	}()

	buf := make([]byte, 512)
	for {
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-ctx.Done():
				return nil // đóng do huỷ context, không phải lỗi
			default:
				return err
			}
		}
		nonce, ok := ParseQuery(buf[:n])
		if !ok {
			continue
		}
		ip := outboundIP(src)
		if ip == nil {
			continue
		}
		url := fmt.Sprintf("http://%s:%d", ip, httpPort)
		if _, err := conn.WriteToUDP(BuildReply(url, nonce, token), src); err != nil {
			log.Printf("dò tìm: trả lời %s lỗi: %v", src, err)
		}
	}
}

// outboundIP trả về IP nội bộ mà máy sẽ dùng để đi tới dst (đúng card mạng,
// bỏ qua card VPN nếu agent ở cùng subnet vì route trực tiếp cụ thể hơn).
func outboundIP(dst *net.UDPAddr) net.IP {
	c, err := net.DialUDP("udp4", nil, dst)
	if err != nil {
		return nil
	}
	defer c.Close()
	if la, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return la.IP
	}
	return nil
}
