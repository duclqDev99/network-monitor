// Command agent chạy trên máy nhân viên.
//
// Cách dùng:
//
//	agent                     mở form nhập tên (trình duyệt) + chạy (khi double-click)
//	agent install -server URL cài chạy ngầm tự khởi động (cần quyền quản trị/sudo)
//	agent uninstall           gỡ dịch vụ
//	agent start|stop|status   điều khiển dịch vụ
//	agent run                 thân dịch vụ (trình quản lý dịch vụ gọi, không mở trình duyệt)
//	agent -once -server URL   gửi 1 lần rồi thoát (để test)
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"check-ip-mang/internal/discovery"
	"check-ip-mang/internal/model"
)

// Agent giữ trạng thái dùng chung giữa vòng lặp gửi báo cáo và giao diện cục bộ.
type Agent struct {
	mu            sync.Mutex
	cfg           *Config
	cfgPath       string
	client        *http.Client
	mon           *netMonitor // đo băng thông + độ trễ ra internet
	lastOK        bool
	lastTime      time.Time
	lastErr       string
	lastRep       model.Report
	kick          chan struct{} // báo hiệu "gửi ngay" khi người dùng đổi tên
	updating      bool          // đang trong quá trình tự cập nhật (chặn kích hoạt trùng)
	updateSkipped string        // phiên bản đã bỏ qua và ghi log (tránh spam log mỗi heartbeat)
}

var verbs = map[string]bool{
	"install": true, "uninstall": true, "start": true, "stop": true,
	"restart": true, "status": true, "run": true,
}

func main() {
	log.SetFlags(log.LstdFlags)

	// Tách lệnh con (nếu có) khỏi danh sách cờ.
	verb := ""
	rest := os.Args[1:]
	if len(rest) > 0 && verbs[rest[0]] {
		verb = rest[0]
		rest = rest[1:]
	}

	fs := flag.NewFlagSet("agent", flag.ExitOnError)
	var (
		nameFlag   = fs.String("name", "", "tên nhân viên (đặt sẵn khi cài)")
		serverFlag = fs.String("server", "", "địa chỉ server, vd http://192.168.1.10:8080")
		tokenFlag  = fs.String("token", "", "token agent (nếu server bật)")
		interval   = fs.Int("interval", 60, "chu kỳ gửi báo cáo (giây)")
		uiAddr     = fs.String("ui", "127.0.0.1:8787", "địa chỉ giao diện cục bộ")
		configFlag = fs.String("config", defaultConfigPath(), "đường dẫn file config")
		once       = fs.Bool("once", false, "gửi 1 báo cáo rồi thoát (để test)")
	)
	_ = fs.Parse(rest)

	// Nạp config (nếu chưa có thì tạo mới) và áp dụng cờ dòng lệnh.
	cfg, err := loadConfig(*configFlag)
	if err != nil {
		cfg = &Config{}
	}
	if cfg.MachineID == "" {
		cfg.MachineID = newMachineID()
	}
	if *nameFlag != "" {
		cfg.Name = *nameFlag
	}
	if *serverFlag != "" {
		cfg.ServerURL = *serverFlag
	}
	if *tokenFlag != "" {
		cfg.Token = *tokenFlag
	}
	if *interval > 0 {
		cfg.Interval = *interval
	}
	if cfg.Interval <= 0 {
		cfg.Interval = 60
	}
	if err := saveConfig(*configFlag, cfg); err != nil {
		log.Printf("cảnh báo: không lưu được config (%s): %v", *configFlag, err)
	}

	a := &Agent{
		cfg:     cfg,
		cfgPath: *configFlag,
		client:  &http.Client{Timeout: 10 * time.Second},
		mon:     newNetMonitor(),
		kick:    make(chan struct{}, 1),
	}

	svc, err := newService(a, *configFlag, *uiAddr)
	if err != nil {
		log.Fatalf("khởi tạo dịch vụ: %v", err)
	}

	switch {
	case verb == "run":
		// Thân dịch vụ: kardianos tự lo vòng đời (Start/Stop).
		if err := svc.Run(); err != nil {
			log.Fatalf("chạy dịch vụ: %v", err)
		}
		return

	case verb != "": // install / uninstall / start / stop / restart / status
		if err := controlService(svc, verb); err != nil {
			log.Fatal(err)
		}
		return

	case *once:
		// Chạy monitor một nhịp ngắn để có ít nhất 1 mẫu tốc độ rồi mới gửi.
		octx, ocancel := context.WithCancel(context.Background())
		go a.mon.run(octx)
		time.Sleep(sampleInterval + 500*time.Millisecond)
		err := a.report()
		ocancel()
		if err != nil {
			log.Fatalf("gửi thất bại: %v", err)
		}
		log.Println("đã gửi 1 báo cáo, thoát.")
		return
	}

	// Chế độ tương tác (double-click): mở form nhập tên.
	log.Printf("agent %s | máy=%s | tên=%q | server=%q", agentVersion, cfg.MachineID, cfg.Name, orDash(cfg.ServerURL))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if !a.serveUI(ctx, *uiAddr) {
		// Không mở được cổng UI -> đã có dịch vụ/tiến trình agent chạy sẵn.
		// Chỉ cần mở trình duyệt tới giao diện của tiến trình đó rồi thoát.
		log.Println("đã có agent chạy sẵn — mở giao diện của tiến trình đó.")
		openBrowser("http://" + *uiAddr)
		return
	}
	openBrowser("http://" + *uiAddr)
	a.loop(ctx)
	log.Println("agent đã dừng.")
}

// loop gửi báo cáo ngay lập tức rồi lặp lại theo chu kỳ.
func (a *Agent) loop(ctx context.Context) {
	a.mu.Lock()
	iv := time.Duration(a.cfg.Interval) * time.Second
	a.mu.Unlock()

	ticker := time.NewTicker(iv)
	defer ticker.Stop()

	// Bắt đầu đo băng thông/độ trễ nền trong suốt vòng đời agent.
	go a.mon.run(ctx)

	a.tryReport()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.tryReport()
		case <-a.kick: // người dùng vừa đổi tên -> gửi ngay
			a.tryReport()
		}
	}
}

func (a *Agent) tryReport() {
	if err := a.report(); err != nil {
		log.Printf("gửi lỗi: %v", err)
	}
}

// report thu thập thông tin và POST lên server; cập nhật trạng thái để giao diện hiển thị.
func (a *Agent) report() error {
	a.mu.Lock()
	cfg := *a.cfg
	a.mu.Unlock()

	rep := collect(&cfg, a.mon)

	var (
		update  *model.UpdateInfo
		sendErr error
	)
	if cfg.ServerURL == "" {
		sendErr = fmt.Errorf("chưa cấu hình địa chỉ server")
	} else {
		update, sendErr = a.send(&cfg, rep)
	}

	// Gửi thất bại (hoặc chưa biết server): dò tìm server trong LAN rồi thử lại.
	// Nhờ vậy khi server đổi IP, agent tự cập nhật mà không cần cài lại.
	if sendErr != nil {
		if url, ok := discovery.Discover(cfg.Token, 3*time.Second); ok && url != cfg.ServerURL {
			log.Printf("dò tìm thấy server trong LAN: %s (trước đó: %s)", url, orDash(cfg.ServerURL))
			a.setServerURL(url)
			cfg.ServerURL = url
			update, sendErr = a.send(&cfg, rep)
		}
	}

	// Server yêu cầu nâng cấp -> tự tải bản mới, thay binary và khởi động lại.
	if sendErr == nil && update != nil {
		a.maybeUpdate(*update)
	}

	a.mu.Lock()
	a.lastRep = rep
	a.lastTime = time.Now()
	a.lastOK = sendErr == nil
	if sendErr != nil {
		a.lastErr = sendErr.Error()
	} else {
		a.lastErr = ""
		log.Printf("đã gửi: LAN=%v WAN=%s ↓%.1f/↑%.1f Mbps (đỉnh ↓%.1f/↑%.1f) WAN=%.0fms",
			rep.LANIPs, orDash(rep.WANIP), rep.RxMbps, rep.TxMbps, rep.RxPeakMbps, rep.TxPeakMbps, rep.WANLatencyMs)
	}
	a.mu.Unlock()
	return sendErr
}

// send POST báo cáo lên server và trả về chỉ dẫn tự cập nhật (nếu server gửi kèm).
func (a *Agent) send(cfg *Config, rep model.Report) (*model.UpdateInfo, error) {
	body, _ := json.Marshal(rep)
	url := strings.TrimRight(cfg.ServerURL, "/") + "/api/v1/report"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.Token != "" {
		req.Header.Set("X-Agent-Token", cfg.Token)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("server trả về %s", resp.Status)
	}
	// Thân phản hồi là JSON tuỳ chọn (server cũ trả 204 rỗng -> bỏ qua).
	var rr model.ReportResponse
	if len(bytes.TrimSpace(respBody)) > 0 {
		_ = json.Unmarshal(respBody, &rr)
	}
	return rr.Update, nil
}

// setServerURL cập nhật địa chỉ server (thường sau khi dò tìm được) và lưu vào
// config để lần sau dùng ngay, khỏi phải dò lại.
func (a *Agent) setServerURL(url string) {
	a.mu.Lock()
	a.cfg.ServerURL = url
	cfg := *a.cfg
	path := a.cfgPath
	a.mu.Unlock()
	if err := saveConfig(path, &cfg); err != nil {
		log.Printf("cảnh báo: không lưu được địa chỉ server mới: %v", err)
	}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
