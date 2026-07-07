package server

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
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
}

// SetDownloadDir bật phát binary agent qua HTTP tại /download/ (dùng cho máy
// bị chặn HTTPS/GitHub: cài bằng http://<server>:8080/download/lan-install.sh).
func (s *Server) SetDownloadDir(dir string) { s.downloadDir = dir }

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
	w.WriteHeader(http.StatusNoContent)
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
