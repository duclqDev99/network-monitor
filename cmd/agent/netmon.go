package main

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	gnet "github.com/shirou/gopsutil/v3/net"
)

const (
	sampleInterval = 3 * time.Second  // chu kỳ lấy mẫu byte counter
	wanProbeEvery  = 30 * time.Second // chu kỳ đo độ trễ ra internet
	wanProbeTries  = 3                // số lần thử mỗi lượt đo
)

// wanTargets là các đích TCP dùng để đo độ trễ ra internet (cổng 53 = DNS, gần
// như luôn mở). Dùng TCP-connect nên KHÔNG cần quyền root như ping ICMP.
var wanTargets = []string{"1.1.1.1:53", "8.8.8.8:53"}

// netMonitor theo dõi lưu lượng card mạng và độ trễ ra internet theo thời gian.
// Một goroutine nền lấy mẫu liên tục (mỗi vài giây), còn snapshot() trả về tóm
// tắt của "cửa sổ" kể từ lần snapshot trước — dùng cho mỗi lần agent báo cáo.
type netMonitor struct {
	mu sync.Mutex

	// tích luỹ cho cửa sổ báo cáo hiện tại
	rxSum, txSum   float64 // tổng Mbps của các mẫu (để tính trung bình)
	rxPeak, txPeak float64 // đỉnh Mbps trong cửa sổ
	samples        int

	// mẫu byte counter trước đó (để tính delta)
	prevRx, prevTx uint64
	prevAt         time.Time
	havePrev       bool

	// kết quả đo WAN gần nhất
	wanMs   float64
	wanLoss float64

	// % CPU của lần lấy mẫu gần nhất (gauge, không cộng dồn theo cửa sổ)
	cpuPct float64
}

func newNetMonitor() *netMonitor { return &netMonitor{} }

// run chạy vòng lặp lấy mẫu tới khi ctx bị huỷ. Gọi trong goroutine riêng.
func (m *netMonitor) run(ctx context.Context) {
	m.sampleThroughput() // mẫu đầu chỉ đặt mốc, chưa tính được tốc độ
	m.sampleSystem()     // mẫu CPU đầu đặt mốc (giá trị kể từ khi máy bật)
	m.probeWAN()

	tp := time.NewTicker(sampleInterval)
	defer tp.Stop()
	wp := time.NewTicker(wanProbeEvery)
	defer wp.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-tp.C:
			m.sampleThroughput()
			m.sampleSystem()
		case <-wp.C:
			m.probeWAN()
		}
	}
}

// sampleSystem đọc % CPU dùng kể từ lần gọi trước (không chặn). Vì cpu.Percent(0,…)
// tính delta so với lần trước, mẫu đầu tiên chỉ đặt mốc.
func (m *netMonitor) sampleSystem() {
	pcts, err := cpu.Percent(0, false)
	if err != nil || len(pcts) == 0 {
		return
	}
	m.mu.Lock()
	m.cpuPct = pcts[0]
	m.mu.Unlock()
}

// cpuUsage trả về % CPU của lần lấy mẫu gần nhất.
func (m *netMonitor) cpuUsage() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cpuPct
}

// sampleThroughput đọc byte counter hiện tại và tính tốc độ so với mẫu trước.
func (m *netMonitor) sampleThroughput() {
	rx, tx, ok := readCounters()
	if !ok {
		return
	}
	now := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.havePrev {
		dt := now.Sub(m.prevAt).Seconds()
		// Bỏ mẫu âm khi counter bị reset (card mạng lên/xuống, tràn số...).
		if dt > 0 && rx >= m.prevRx && tx >= m.prevTx {
			rxMbps := float64(rx-m.prevRx) * 8 / dt / 1e6
			txMbps := float64(tx-m.prevTx) * 8 / dt / 1e6
			m.rxSum += rxMbps
			m.txSum += txMbps
			m.samples++
			if rxMbps > m.rxPeak {
				m.rxPeak = rxMbps
			}
			if txMbps > m.txPeak {
				m.txPeak = txMbps
			}
		}
	}
	m.prevRx, m.prevTx, m.prevAt, m.havePrev = rx, tx, now, true
}

// snapshot trả về tóm tắt băng thông + độ trễ của cửa sổ vừa qua rồi mở cửa sổ
// mới (đặt lại tổng/đỉnh nhưng giữ mốc counter để không bỏ sót mẫu kế tiếp).
func (m *netMonitor) snapshot() (rxAvg, txAvg, rxPeak, txPeak, wanMs, wanLoss float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.samples > 0 {
		rxAvg = m.rxSum / float64(m.samples)
		txAvg = m.txSum / float64(m.samples)
	}
	rxPeak, txPeak = m.rxPeak, m.txPeak
	wanMs, wanLoss = m.wanMs, m.wanLoss
	m.rxSum, m.txSum, m.rxPeak, m.txPeak, m.samples = 0, 0, 0, 0, 0
	return
}

// readCounters cộng dồn byte gửi/nhận trên mọi card mạng đang hoạt động, bỏ qua
// loopback (traffic localhost không tính là dùng mạng).
func readCounters() (rx, tx uint64, ok bool) {
	stats, err := gnet.IOCounters(true)
	if err != nil {
		return 0, 0, false
	}
	for _, st := range stats {
		if isLoopback(st.Name) {
			continue
		}
		rx += st.BytesRecv
		tx += st.BytesSent
	}
	return rx, tx, true
}

func isLoopback(name string) bool {
	if iface, err := net.InterfaceByName(name); err == nil {
		return iface.Flags&net.FlagLoopback != 0
	}
	// dự phòng khi không tra được card: đoán theo tên
	n := strings.ToLower(name)
	return strings.HasPrefix(n, "lo") || strings.Contains(n, "loopback")
}

// probeWAN đo độ trễ ra internet bằng cách TCP-connect tới vài đích cố định.
// Dưới tải nặng (uplink bão hoà) độ trễ này tăng vọt -> tín hiệu "đang nghẽn".
func (m *netMonitor) probeWAN() {
	var total time.Duration
	var okCount, fail int
	for i := range wanProbeTries {
		target := wanTargets[i%len(wanTargets)]
		start := time.Now()
		conn, err := net.DialTimeout("tcp", target, 2*time.Second)
		if err != nil {
			fail++
			continue
		}
		conn.Close()
		total += time.Since(start)
		okCount++
	}

	m.mu.Lock()
	if okCount > 0 {
		m.wanMs = float64(total.Microseconds()) / float64(okCount) / 1000
	} else {
		m.wanMs = 0
	}
	m.wanLoss = float64(fail) / float64(wanProbeTries)
	m.mu.Unlock()
}
