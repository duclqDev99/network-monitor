package main

import (
	"context"
	"fmt"
	"log"

	"github.com/kardianos/service"
)

const serviceName = "ip-mang-agent"

// program là phần thân chạy dưới trình quản lý dịch vụ (systemd/launchd/Windows SCM).
type program struct {
	a      *Agent
	uiAddr string
	cancel context.CancelFunc
}

// Start được trình quản lý dịch vụ gọi; KHÔNG được chặn -> chạy loop trong goroutine.
func (p *program) Start(s service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go p.run(ctx)
	return nil
}

func (p *program) run(ctx context.Context) {
	// Chế độ dịch vụ: vẫn phục vụ giao diện nhập tên cục bộ (127.0.0.1)
	// để người dùng đặt tên bất cứ lúc nào, nhưng KHÔNG tự mở trình duyệt.
	p.a.serveUI(ctx, p.uiAddr)
	p.a.loop(ctx)
}

func (p *program) Stop(s service.Service) error {
	if p.cancel != nil {
		p.cancel()
	}
	return nil
}

// newService tạo đối tượng service, đăng ký chạy "<exe> run -config ... -ui ...".
func newService(a *Agent, cfgPath, uiAddr string) (service.Service, error) {
	prg := &program{a: a, uiAddr: uiAddr}
	cfg := &service.Config{
		Name:        serviceName,
		DisplayName: "IP Mang Agent",
		Description: "Thu thập và gửi IP mạng của máy này về server quản lý nội bộ.",
		Arguments:   []string{"run", "-config", cfgPath, "-ui", uiAddr},

		// Cấu hình tự khởi động lại khi tiến trình chết. Trên macOS/Linux kardianos
		// đã bật sẵn (launchd KeepAlive=true, systemd Restart=always) nên agent tự
		// hồi phục sau mọi lần thoát/crash và luôn online. Windows SCM thì KHÔNG tự
		// bật lại trừ khi có cấu hình recovery này — thiếu nó, agent Windows offline
		// vĩnh viễn sau lần thoát đầu tiên (kể cả lúc tự cập nhật). Các key này chỉ
		// có ý nghĩa trên Windows; macOS/Linux bỏ qua.
		Option: service.KeyValue{
			"OnFailure":              "restart", // SCM dựng lại dịch vụ khi tiến trình lỗi
			"OnFailureDelayDuration": "5s",      // chờ 5s rồi mới bật lại
			"OnFailureResetPeriod":   10,        // reset bộ đếm lỗi sau 10s chạy ổn định
		},
	}
	return service.New(prg, cfg)
}

// controlService xử lý các lệnh install/uninstall/start/stop/restart/status.
func controlService(s service.Service, verb string) error {
	switch verb {
	case "install":
		if err := service.Control(s, "install"); err != nil {
			return fmt.Errorf("cài dịch vụ: %w (cần chạy bằng quyền quản trị/sudo)", err)
		}
		log.Println("✓ đã cài dịch vụ, đang khởi động…")
		if err := service.Control(s, "start"); err != nil {
			return fmt.Errorf("khởi động dịch vụ: %w", err)
		}
		log.Println("✓ dịch vụ đang chạy. Agent sẽ tự bật cùng máy.")
		return nil
	case "uninstall":
		_ = service.Control(s, "stop") // dừng trước, bỏ qua lỗi nếu chưa chạy
		if err := service.Control(s, "uninstall"); err != nil {
			return fmt.Errorf("gỡ dịch vụ: %w (cần quyền quản trị/sudo)", err)
		}
		log.Println("✓ đã gỡ dịch vụ.")
		return nil
	case "status":
		st, err := s.Status()
		if err != nil {
			return err
		}
		log.Printf("trạng thái dịch vụ: %s", statusText(st))
		return nil
	default: // start, stop, restart
		if err := service.Control(s, verb); err != nil {
			return fmt.Errorf("%s dịch vụ: %w", verb, err)
		}
		log.Printf("✓ đã %s dịch vụ.", verb)
		return nil
	}
}

func statusText(st service.Status) string {
	switch st {
	case service.StatusRunning:
		return "đang chạy"
	case service.StatusStopped:
		return "đã dừng"
	default:
		return "không rõ (chưa cài?)"
	}
}
