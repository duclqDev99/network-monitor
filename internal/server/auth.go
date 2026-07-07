package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

const sessionCookie = "ipmang_session"

// sessionStore giữ các phiên đăng nhập hợp lệ trong bộ nhớ.
type sessionStore struct {
	mu     sync.Mutex
	tokens map[string]time.Time // token -> thời điểm hết hạn
	ttl    time.Duration
}

func newSessionStore(ttl time.Duration) *sessionStore {
	return &sessionStore{tokens: make(map[string]time.Time), ttl: ttl}
}

func (s *sessionStore) create() string {
	tok := randToken()
	s.mu.Lock()
	s.tokens[tok] = time.Now().Add(s.ttl)
	// dọn phiên hết hạn nhân tiện
	now := time.Now()
	for t, exp := range s.tokens {
		if now.After(exp) {
			delete(s.tokens, t)
		}
	}
	s.mu.Unlock()
	return tok
}

func (s *sessionStore) valid(tok string) bool {
	if tok == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.tokens[tok]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(s.tokens, tok)
		return false
	}
	return true
}

func (s *sessionStore) delete(tok string) {
	s.mu.Lock()
	delete(s.tokens, tok)
	s.mu.Unlock()
}

func randToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// authEnabled cho biết có bật đăng nhập hay không (bật khi đặt mật khẩu admin).
func (s *Server) authEnabled() bool { return s.adminPass != "" }

// authed kiểm tra request đã đăng nhập chưa.
func (s *Server) authed(r *http.Request) bool {
	if !s.authEnabled() {
		return true // đăng nhập tắt -> cho qua
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	return s.sessions.valid(c.Value)
}

// requireAuth bọc một handler, bắt buộc đăng nhập.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.authed(r) {
			next.ServeHTTP(w, r)
			return
		}
		if wantsHTML(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		} else {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}
	})
}

func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// handleLoginPage hiển thị trang đăng nhập.
func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if s.authed(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	page, err := webFS.ReadFile("web/login.html")
	if err != nil {
		http.Error(w, "login page missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

// handleLogin xử lý gửi form đăng nhập.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	user := r.PostFormValue("username")
	pass := r.PostFormValue("password")

	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(s.adminUser)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(pass), []byte(s.adminPass)) == 1
	if !userOK || !passOK {
		http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
		return
	}

	tok := s.sessions.create()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(s.sessions.ttl),
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// handleLogout xoá phiên đăng nhập.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.sessions.delete(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// handleSession cho dashboard biết trạng thái đăng nhập (hiện/ẩn nút Đăng xuất)
// và ngưỡng băng thông để tô đỏ máy vượt ngưỡng.
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"auth_enabled":         s.authEnabled(),
		"authenticated":        s.authed(r),
		"bw_threshold_mbps":    s.bwThreshold,
		"target_agent_version": s.TargetAgentVersion(),
	})
}
