// Command server là backend on-premise: nhận report từ agent và phục vụ dashboard admin.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"check-ip-mang/internal/discovery"
	"check-ip-mang/internal/server"
)

func main() {
	addr := flag.String("addr", envOr("IPMANG_ADDR", ":8080"), "địa chỉ lắng nghe, vd :8080")
	dbPath := flag.String("db", envOr("IPMANG_DB", "data.json"), "đường dẫn file dữ liệu")
	token := flag.String("agent-token", os.Getenv("IPMANG_AGENT_TOKEN"), "token bí mật agent phải gửi (tuỳ chọn)")
	adminUser := flag.String("admin-user", envOr("IPMANG_ADMIN_USER", "admin"), "tài khoản đăng nhập admin")
	adminPass := flag.String("admin-pass", os.Getenv("IPMANG_ADMIN_PASSWORD"), "mật khẩu admin (đặt để BẬT đăng nhập)")
	window := flag.Duration("online-window", 2*time.Minute, "coi máy là online nếu thấy trong khoảng này")
	sessionTTL := flag.Duration("session-ttl", 12*time.Hour, "thời gian sống của phiên đăng nhập")
	downloadDir := flag.String("download-dir", envOr("IPMANG_DOWNLOAD_DIR", "bin/release"), "thư mục binary agent để phát qua /download/ (rỗng = tắt)")
	flag.Parse()

	store, err := server.NewStore(*dbPath)
	if err != nil {
		log.Fatalf("mở file dữ liệu: %v", err)
	}
	srv := server.New(store, *token, *adminUser, *adminPass, *window, *sessionTTL)
	srv.SetDownloadDir(*downloadDir)
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Dịch vụ dò tìm: trả lời agent broadcast để chúng tự tìm được IP server,
	// không cần nhúng cứng IP và tự bắt lại khi server đổi IP.
	dctx, dcancel := context.WithCancel(context.Background())
	defer dcancel()
	if port, perr := httpPort(*addr); perr == nil {
		go func() {
			if err := discovery.Serve(dctx, port, *token); err != nil {
				log.Printf("dịch vụ dò tìm dừng: %v", err)
			}
		}()
		log.Printf("dò tìm LAN đang BẬT (UDP :%d) — agent có thể tự tìm server", discovery.Port)
	} else {
		log.Printf("tắt dò tìm (không đọc được cổng HTTP từ %q): %v", *addr, perr)
	}

	go func() {
		log.Printf("server đang chạy tại %s  →  dashboard: http://localhost%s", *addr, *addr)
		if *token != "" {
			log.Printf("agent-token đang BẬT (agent phải gửi header X-Agent-Token)")
		}
		if *adminPass != "" {
			log.Printf("đăng nhập admin đang BẬT (user: %s)", *adminUser)
		} else {
			log.Printf("CẢNH BÁO: đăng nhập admin đang TẮT — đặt -admin-pass hoặc IPMANG_ADMIN_PASSWORD để bật")
		}
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("đang tắt server…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// httpPort tách số cổng từ địa chỉ lắng nghe (vd ":8080" -> 8080).
func httpPort(addr string) (int, error) {
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(portStr)
}
