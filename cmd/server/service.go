package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/kardianos/service"

	"check-ip-mang/internal/discovery"
	"check-ip-mang/internal/server"
)

const serverServiceName = "ip-mang-server"

// startServer dựng HTTP server + dịch vụ dò tìm theo cfg; trả về hàm dừng.
// Dùng chung cho cả chế độ foreground (dev) lẫn thân dịch vụ (kardianos).
// cfgPath là nơi ghi lại cấu hình khi admin đổi phiên bản agent đích (rỗng = không ghi).
func startServer(cfg *ServerConfig, cfgPath string) (stop func(), err error) {
	store, err := server.NewStore(cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("mở file dữ liệu (%s): %w", cfg.DBPath, err)
	}
	srv := server.New(store, cfg.AgentToken, cfg.AdminUser, cfg.AdminPass, cfg.onlineWindow(), cfg.sessionTTL(), cfg.BwThreshold)
	srv.SetDownloadDir(cfg.DownloadDir)
	srv.SetTargetAgentVersion(cfg.TargetAgentVersion)
	// Khi admin đổi phiên bản đích qua dashboard: cập nhật cfg trong bộ nhớ và ghi ra file
	// để giữ nguyên sau khi khởi động lại dịch vụ.
	srv.OnTargetVersionChange(func(v string) error {
		cfg.TargetAgentVersion = v
		if cfgPath == "" {
			return nil
		}
		return saveServerConfig(cfgPath, cfg)
	})
	httpSrv := &http.Server{Addr: cfg.Addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	dctx, dcancel := context.WithCancel(context.Background())
	if port, perr := httpPort(cfg.Addr); perr == nil {
		go func() {
			if err := discovery.Serve(dctx, port, cfg.AgentToken); err != nil {
				log.Printf("dịch vụ dò tìm dừng: %v", err)
			}
		}()
		log.Printf("dò tìm LAN đang BẬT (UDP :%d) — agent có thể tự tìm server", discovery.Port)
	} else {
		log.Printf("tắt dò tìm (không đọc được cổng HTTP từ %q): %v", cfg.Addr, perr)
	}

	go func() {
		log.Printf("server đang chạy tại %s  →  dashboard: http://localhost%s", cfg.Addr, cfg.Addr)
		if cfg.AgentToken != "" {
			log.Printf("agent-token đang BẬT (agent phải gửi header X-Agent-Token)")
		}
		if cfg.AdminPass != "" {
			log.Printf("đăng nhập admin đang BẬT (user: %s)", cfg.AdminUser)
		} else {
			log.Printf("CẢNH BÁO: đăng nhập admin đang TẮT — đặt -admin-pass để bật")
		}
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	return func() {
		dcancel()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}, nil
}

// httpPort tách số cổng từ địa chỉ lắng nghe (vd ":8080" -> 8080).
func httpPort(addr string) (int, error) {
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(portStr)
}

// serverProgram là thân chạy dưới trình quản lý dịch vụ (systemd/launchd/Windows).
type serverProgram struct {
	cfg     *ServerConfig
	cfgPath string
	stop    func()
}

func (p *serverProgram) Start(s service.Service) error {
	stop, err := startServer(p.cfg, p.cfgPath)
	if err != nil {
		return err
	}
	p.stop = stop
	return nil
}

func (p *serverProgram) Stop(s service.Service) error {
	if p.stop != nil {
		p.stop()
	}
	return nil
}

// newServerService tạo đối tượng dịch vụ, đăng ký chạy "<exe> run -config ...".
func newServerService(cfg *ServerConfig, cfgPath string) (service.Service, error) {
	prg := &serverProgram{cfg: cfg, cfgPath: cfgPath}
	sc := &service.Config{
		Name:        serverServiceName,
		DisplayName: "IP Mang Server",
		Description: "Dashboard quản lý + nhận báo cáo IP mạng nội bộ.",
		Arguments:   []string{"run", "-config", cfgPath},
	}
	return service.New(prg, sc)
}

// controlServerService xử lý install/uninstall/start/stop/restart/status.
func controlServerService(s service.Service, verb string) error {
	switch verb {
	case "install":
		if err := service.Control(s, "install"); err != nil {
			return fmt.Errorf("cài dịch vụ: %w (cần chạy bằng quyền quản trị/sudo)", err)
		}
		log.Println("✓ đã cài dịch vụ server, đang khởi động…")
		if err := service.Control(s, "start"); err != nil {
			return fmt.Errorf("khởi động dịch vụ: %w", err)
		}
		log.Println("✓ server đang chạy. Sẽ tự bật cùng máy.")
		return nil
	case "uninstall":
		_ = service.Control(s, "stop")
		if err := service.Control(s, "uninstall"); err != nil {
			return fmt.Errorf("gỡ dịch vụ: %w (cần quyền quản trị/sudo)", err)
		}
		log.Println("✓ đã gỡ dịch vụ server.")
		return nil
	case "status":
		st, err := s.Status()
		if err != nil {
			return err
		}
		log.Printf("trạng thái dịch vụ server: %v", st)
		return nil
	default: // start, stop, restart
		if err := service.Control(s, verb); err != nil {
			return fmt.Errorf("%s dịch vụ: %w", verb, err)
		}
		log.Printf("✓ đã %s dịch vụ server.", verb)
		return nil
	}
}
