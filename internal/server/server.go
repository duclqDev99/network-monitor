package server

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"check-ip-mang/internal/model"
)

//go:embed web
var webFS embed.FS

// Server gói các handler HTTP của backend.
type Server struct {
	store        *Store
	agentToken   string        // nếu khác rỗng, agent phải gửi header X-Agent-Token khớp
	onlineWindow time.Duration // thấy trong khoảng này thì coi là online
	adminUser    string        // tài khoản admin
	adminPass    string        // mật khẩu admin (rỗng = tắt đăng nhập)
	sessions     *sessionStore // phiên đăng nhập
	downloadDir  string        // thư mục chứa binary agent để phát qua /download/ (rỗng = tắt)
	bwThreshold  float64       // ngưỡng băng thông (Mbps) coi là "ngốn mạng"; dashboard tô đỏ máy vượt ngưỡng

	mu              sync.RWMutex       // bảo vệ targetVersion + onVersionChange
	targetVersion   string             // phiên bản agent admin muốn ép; rỗng = không ép cập nhật
	onVersionChange func(string) error // gọi khi admin đổi phiên bản đích (để ghi ra file config)
}

// SetDownloadDir bật phát binary agent qua HTTP tại /download/ (dùng cho máy
// bị chặn HTTPS/GitHub: cài bằng http://<server>:8080/download/lan-install.sh).
func (s *Server) SetDownloadDir(dir string) { s.downloadDir = dir }

// SetTargetAgentVersion đặt phiên bản đích ban đầu (nạp từ config khi khởi động).
func (s *Server) SetTargetAgentVersion(v string) {
	s.mu.Lock()
	s.targetVersion = strings.TrimSpace(v)
	s.mu.Unlock()
}

// OnTargetVersionChange đăng ký hàm được gọi khi admin đổi phiên bản đích, dùng để
// ghi lại vào file config để giữ nguyên sau khi khởi động lại dịch vụ.
func (s *Server) OnTargetVersionChange(fn func(string) error) {
	s.mu.Lock()
	s.onVersionChange = fn
	s.mu.Unlock()
}

// TargetAgentVersion trả về phiên bản agent đích hiện tại (rỗng = không ép cập nhật).
func (s *Server) TargetAgentVersion() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.targetVersion
}

// setTargetAgentVersion cập nhật phiên bản đích lúc chạy (admin bấm nút) và lưu lại.
func (s *Server) setTargetAgentVersion(v string) error {
	v = strings.TrimSpace(v)
	s.mu.Lock()
	s.targetVersion = v
	fn := s.onVersionChange
	s.mu.Unlock()
	if fn != nil {
		return fn(v)
	}
	return nil
}

// updateFor quyết định có gửi chỉ dẫn tự cập nhật cho một agent hay không.
// Trả về nil nếu: chưa đặt phiên bản đích, chưa bật phát binary, thiếu thông tin
// OS/Arch, phiên bản đích không mới hơn, hoặc chưa có binary phù hợp trong thư mục phát hành.
func (s *Server) updateFor(rep model.Report, host string) *model.UpdateInfo {
	target := s.TargetAgentVersion()
	if target == "" || s.downloadDir == "" || rep.OS == "" || rep.Arch == "" {
		return nil
	}
	if !model.VersionNewer(target, rep.AgentVersion) {
		return nil
	}
	asset := agentAssetName(rep.OS, rep.Arch)
	if _, err := os.Stat(filepath.Join(s.downloadDir, asset)); err != nil {
		return nil // chưa có binary cho nền tảng này -> không ép cập nhật vô ích
	}
	return &model.UpdateInfo{
		Version: target,
		URL:     "http://" + host + "/download/" + asset,
	}
}

// agentAssetName trả về tên file binary agent theo nền tảng, khớp cách Makefile phát hành.
func agentAssetName(goos, goarch string) string {
	name := "agent-" + goos + "-" + goarch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// New tạo Server mới. adminPass rỗng nghĩa là không bật đăng nhập.
// bwThreshold <= 0 sẽ dùng mặc định defaultBwThreshold.
func New(store *Store, agentToken, adminUser, adminPass string, onlineWindow, sessionTTL time.Duration, bwThreshold float64) *Server {
	if bwThreshold <= 0 {
		bwThreshold = defaultBwThreshold
	}
	return &Server{
		store:        store,
		agentToken:   agentToken,
		onlineWindow: onlineWindow,
		adminUser:    adminUser,
		adminPass:    adminPass,
		sessions:     newSessionStore(sessionTTL),
		bwThreshold:  bwThreshold,
	}
}

// defaultBwThreshold là ngưỡng mặc định (Mbps): một máy dùng vượt mức này được
// coi là "ngốn mạng". Chỉnh theo dung lượng gói cước bằng cờ -bw-threshold.
const defaultBwThreshold = 50

// Handler trả về http.Handler đã gắn đủ route.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Agent gửi báo cáo: KHÔNG cần đăng nhập admin (bảo vệ bằng agent-token).
	mux.HandleFunc("POST /api/v1/report", s.handleReport)

	// Đăng nhập / đăng xuất.
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/session", s.handleSession)

	// Khu vực admin: cần đăng nhập.
	mux.Handle("GET /api/v1/machines", s.requireAuth(http.HandlerFunc(s.handleList)))
	mux.Handle("DELETE /api/v1/machines/{id}", s.requireAuth(http.HandlerFunc(s.handleDelete)))
	mux.Handle("POST /api/v1/update", s.requireAuth(http.HandlerFunc(s.handleSetVersion)))

	// Phát binary agent qua HTTP (không cần đăng nhập) — dùng cho máy chặn HTTPS/GitHub.
	if s.downloadDir != "" {
		mux.HandleFunc("GET /download/lan-install.sh", s.handleLanInstall)
		mux.Handle("GET /download/", http.StripPrefix("/download/", http.FileServer(http.Dir(s.downloadDir))))
	}

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("embed web: %v", err)
	}
	mux.Handle("GET /", s.requireAuth(http.FileServer(http.FS(sub))))
	return logMiddleware(mux)
}

// handleLanInstall trả về script cài đặt tự cấu hình theo địa chỉ server mà máy
// khách vừa dùng để truy cập (r.Host), tải binary từ chính server này qua HTTP.
func (s *Server) handleLanInstall(w http.ResponseWriter, r *http.Request) {
	base := "http://" + r.Host
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	fmt.Fprintf(w, lanInstallScript, base)
}

// lanInstallScript: %[1]s là base URL (vd http://192.168.0.190:8080).
const lanInstallScript = `#!/usr/bin/env sh
# Cài/cập nhật agent từ SERVER NỘI BỘ qua HTTP (không cần internet/GitHub/TLS).
# Dùng:  curl -fsSL %[1]s/download/lan-install.sh | sudo sh
set -e
BASE="%[1]s/download"
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) echo "Arch không hỗ trợ: $ARCH"; exit 1 ;; esac
case "$OS" in darwin) OSN=darwin ;; linux) OSN=linux ;; *) echo "OS không hỗ trợ: $OS"; exit 1 ;; esac
ASSET="agent-$OSN-$ARCH"
DEST=/usr/local/bin/ip-mang-agent
TMP=$(mktemp)
echo "→ Tải $ASSET từ $BASE"
curl -fSL "$BASE/$ASSET" -o "$TMP"
chmod 0755 "$TMP"
if [ -x "$DEST" ]; then "$DEST" stop 2>/dev/null || true; "$DEST" uninstall 2>/dev/null || true; fi
mv "$TMP" "$DEST"
"$DEST" install
echo "✓ Xong. Agent chạy ngầm, tự dò tìm server trong LAN."
`

// handleReport nhận heartbeat từ agent.
func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if s.agentToken != "" && r.Header.Get("X-Agent-Token") != s.agentToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var rep model.Report
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&rep); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if rep.MachineID == "" {
		http.Error(w, "machine_id required", http.StatusBadRequest)
		return
	}
	if err := s.store.Upsert(rep, time.Now()); err != nil {
		log.Printf("upsert error: %v", err)
		http.Error(w, "store error", http.StatusInternalServerError)
		return
	}
	// Trả về chỉ dẫn tự cập nhật (nếu có). Dùng r.Host để agent tải binary từ đúng
	// địa chỉ nó vừa gửi tới, kể cả khi server có nhiều IP/tên miền nội bộ.
	resp := model.ReportResponse{Update: s.updateFor(rep, r.Host)}
	if resp.Update != nil {
		log.Printf("báo agent %s (%s/%s) cập nhật %s -> %s", rep.MachineID, rep.OS, rep.Arch, rep.AgentVersion, resp.Update.Version)
	}
	writeJSON(w, resp)
}

// handleSetVersion đặt phiên bản agent đích. Đặt rỗng để tắt ép cập nhật.
// Mọi agent đang chạy phiên bản cũ hơn sẽ tự nâng cấp ở lần heartbeat kế tiếp.
func (s *Server) handleSetVersion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := s.setTargetAgentVersion(req.Version); err != nil {
		log.Printf("lưu phiên bản đích lỗi: %v", err)
		http.Error(w, "store error", http.StatusInternalServerError)
		return
	}
	log.Printf("admin đặt phiên bản agent đích = %q", s.TargetAgentVersion())
	writeJSON(w, map[string]any{"target_agent_version": s.TargetAgentVersion()})
}

// handleList trả về danh sách máy cho dashboard admin.
func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	list := s.store.List(s.onlineWindow, time.Now())
	writeJSON(w, list)
}

// handleDelete xoá một máy khỏi danh sách.
func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.Delete(id); err != nil {
		log.Printf("delete error: %v", err)
		http.Error(w, "store error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
