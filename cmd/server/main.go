// Command server là backend on-premise: nhận report từ agent và phục vụ dashboard admin.
//
// Cách dùng:
//
//	server                         chạy trực tiếp (dev), dùng cờ/biến môi trường
//	server install -admin-pass ... cài chạy ngầm tự khởi động (cần quản trị/sudo)
//	server uninstall               gỡ dịch vụ
//	server start|stop|status       điều khiển dịch vụ
//	server run -config FILE         thân dịch vụ (trình quản lý dịch vụ gọi)
package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

var serverVerbs = map[string]bool{
	"install": true, "uninstall": true, "start": true, "stop": true,
	"restart": true, "status": true, "run": true,
}

func main() {
	log.SetFlags(log.LstdFlags)

	// Tách lệnh con (nếu có) khỏi danh sách cờ.
	verb := ""
	rest := os.Args[1:]
	if len(rest) > 0 && serverVerbs[rest[0]] {
		verb = rest[0]
		rest = rest[1:]
	}

	fs := flag.NewFlagSet("server", flag.ExitOnError)
	var (
		addr        = fs.String("addr", envOr("IPMANG_ADDR", ":8080"), "địa chỉ lắng nghe, vd :8080")
		dbPath      = fs.String("db", envOr("IPMANG_DB", "data.json"), "đường dẫn file dữ liệu")
		token       = fs.String("agent-token", os.Getenv("IPMANG_AGENT_TOKEN"), "token bí mật agent phải gửi (tuỳ chọn)")
		adminUser   = fs.String("admin-user", envOr("IPMANG_ADMIN_USER", "admin"), "tài khoản đăng nhập admin")
		adminPass   = fs.String("admin-pass", os.Getenv("IPMANG_ADMIN_PASSWORD"), "mật khẩu admin (đặt để BẬT đăng nhập)")
		window      = fs.Duration("online-window", 2*time.Minute, "coi máy là online nếu thấy trong khoảng này")
		sessionTTL  = fs.Duration("session-ttl", 12*time.Hour, "thời gian sống của phiên đăng nhập")
		downloadDir = fs.String("download-dir", envOr("IPMANG_DOWNLOAD_DIR", "bin/release"), "thư mục binary agent để phát qua /download/ (rỗng = tắt)")
		bwThreshold = fs.Float64("bw-threshold", envFloat("IPMANG_BW_THRESHOLD", 50), "ngưỡng băng thông (Mbps) coi là ngốn mạng — dashboard tô đỏ máy vượt ngưỡng")
		configFlag  = fs.String("config", defaultServerConfigPath(), "đường dẫn file config (dùng cho dịch vụ)")
	)
	_ = fs.Parse(rest)

	// Thân dịch vụ: nạp cấu hình từ FILE (bỏ qua cờ) rồi để kardianos quản lý.
	if verb == "run" {
		cfg, err := loadServerConfig(*configFlag)
		if err != nil {
			log.Fatalf("đọc config %s: %v", *configFlag, err)
		}
		svc, err := newServerService(cfg, *configFlag)
		if err != nil {
			log.Fatalf("khởi tạo dịch vụ: %v", err)
		}
		if err := svc.Run(); err != nil {
			log.Fatalf("chạy dịch vụ: %v", err)
		}
		return
	}

	// Cấu hình từ cờ / biến môi trường.
	cfg := &ServerConfig{
		Addr:         *addr,
		DBPath:       *dbPath,
		AdminUser:    *adminUser,
		AdminPass:    *adminPass,
		AgentToken:   *token,
		DownloadDir:  *downloadDir,
		OnlineWindow: window.String(),
		SessionTTL:   sessionTTL.String(),
		BwThreshold:  *bwThreshold,
	}

	switch {
	case verb == "install":
		// Đường dẫn tuyệt đối để dịch vụ (cwd=/) tìm đúng file khi chạy nền.
		cfg.DBPath = absPath(cfg.DBPath)
		if cfg.DownloadDir != "" {
			cfg.DownloadDir = absPath(cfg.DownloadDir)
		}
		if err := saveServerConfig(*configFlag, cfg); err != nil {
			log.Fatalf("lưu config %s: %v", *configFlag, err)
		}
		svc, err := newServerService(cfg, *configFlag)
		if err != nil {
			log.Fatalf("khởi tạo dịch vụ: %v", err)
		}
		if err := controlServerService(svc, "install"); err != nil {
			log.Fatal(err)
		}
		return

	case verb != "": // uninstall / start / stop / restart / status
		fileCfg, err := loadServerConfig(*configFlag)
		if err != nil {
			fileCfg = cfg // chưa có file config vẫn tạo được đối tượng dịch vụ để điều khiển
		}
		svc, err := newServerService(fileCfg, *configFlag)
		if err != nil {
			log.Fatalf("khởi tạo dịch vụ: %v", err)
		}
		if err := controlServerService(svc, verb); err != nil {
			log.Fatal(err)
		}
		return
	}

	// Mặc định: chạy foreground (dev / thủ công).
	stop, err := startServer(cfg, *configFlag)
	if err != nil {
		log.Fatalf("%v", err)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Println("đang tắt server…")
	stop()
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// envFloat đọc biến môi trường dạng số thực, trả về def nếu rỗng/không hợp lệ.
func envFloat(k string, def float64) float64 {
	if v := os.Getenv(k); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

// absPath chuyển đường dẫn tương đối thành tuyệt đối (theo thư mục hiện tại).
func absPath(p string) string {
	if p == "" {
		return p
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
