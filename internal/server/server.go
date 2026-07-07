package server

import (
	"embed"
	"encoding/json"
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
}

// New tạo Server mới. adminPass rỗng nghĩa là không bật đăng nhập.
func New(store *Store, agentToken, adminUser, adminPass string, onlineWindow, sessionTTL time.Duration) *Server {
	return &Server{
		store:        store,
		agentToken:   agentToken,
		onlineWindow: onlineWindow,
		adminUser:    adminUser,
		adminPass:    adminPass,
		sessions:     newSessionStore(sessionTTL),
	}
}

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

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("embed web: %v", err)
	}
	mux.Handle("GET /", s.requireAuth(http.FileServer(http.FS(sub))))
	return logMiddleware(mux)
}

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
