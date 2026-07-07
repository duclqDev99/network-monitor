package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

// statusResp là dữ liệu giao diện cục bộ hiển thị cho người dùng.
type statusResp struct {
	MachineID  string   `json:"machine_id"`
	Name       string   `json:"name"`
	ServerURL  string   `json:"server_url"`
	Hostname   string   `json:"hostname"`
	OS         string   `json:"os"`
	Arch       string   `json:"arch"`
	LANIPs     []string `json:"lan_ips"`
	WANIP      string   `json:"wan_ip"`
	MAC        string   `json:"mac"`
	IntervalS  int      `json:"interval_seconds"`
	RxMbps     float64  `json:"rx_mbps"`
	TxMbps     float64  `json:"tx_mbps"`
	WANLatency float64  `json:"wan_latency_ms"`
	LastOK     bool     `json:"last_ok"`
	LastError  string   `json:"last_error"`
	LastReport string   `json:"last_report"`
}

// serveUI mở một web server nhỏ trên 127.0.0.1 để nhập tên và xem trạng thái.
// Trả về true nếu mở được cổng (false nếu đã có tiến trình agent khác giữ cổng).
func (a *Agent) serveUI(ctx context.Context, addr string) bool {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("giao diện cục bộ: không mở được %s (%v) — có thể agent đã chạy sẵn", addr, err)
		return false
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", a.handleStatus)
	mux.HandleFunc("POST /api/config", a.handleConfig)
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServer(http.FS(sub)))

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("giao diện cục bộ dừng: %v", err)
		}
	}()
	log.Printf("giao diện nhập tên: http://%s", addr)
	return true
}

func (a *Agent) handleStatus(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	cfg := *a.cfg
	rep := a.lastRep
	resp := statusResp{
		MachineID:  cfg.MachineID,
		Name:       cfg.Name,
		ServerURL:  cfg.ServerURL,
		Hostname:   rep.Hostname,
		OS:         rep.OS,
		Arch:       rep.Arch,
		LANIPs:     rep.LANIPs,
		WANIP:      rep.WANIP,
		MAC:        rep.MAC,
		IntervalS:  cfg.Interval,
		RxMbps:     rep.RxMbps,
		TxMbps:     rep.TxMbps,
		WANLatency: rep.WANLatencyMs,
		LastOK:     a.lastOK,
		LastError:  a.lastErr,
	}
	if !a.lastTime.IsZero() {
		resp.LastReport = a.lastTime.Format(time.RFC3339)
	}
	a.mu.Unlock()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}

type configReq struct {
	Name      string `json:"name"`
	ServerURL string `json:"server_url"`
	Token     string `json:"token"`
}

func (a *Agent) handleConfig(w http.ResponseWriter, r *http.Request) {
	var req configReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	if n := strings.TrimSpace(req.Name); n != "" {
		a.cfg.Name = n
	}
	if s := strings.TrimSpace(req.ServerURL); s != "" {
		a.cfg.ServerURL = s
	}
	a.cfg.Token = strings.TrimSpace(req.Token)
	cfgCopy := *a.cfg
	path := a.cfgPath
	a.mu.Unlock()

	if err := saveConfig(path, &cfgCopy); err != nil {
		log.Printf("lưu config lỗi: %v", err)
	}
	// yêu cầu gửi báo cáo ngay để admin thấy tên mới ngay lập tức
	select {
	case a.kick <- struct{}{}:
	default:
	}
	w.WriteHeader(http.StatusNoContent)
}

// openBrowser mở URL bằng trình duyệt mặc định của hệ điều hành.
func openBrowser(url string) {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "windows":
		cmd, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		cmd, args = "open", []string{url}
	default: // linux và các hệ khác
		cmd, args = "xdg-open", []string{url}
	}
	if err := exec.Command(cmd, args...).Start(); err != nil {
		log.Printf("không tự mở được trình duyệt, hãy truy cập: %s", url)
	}
}
