// Package discovery cho phép agent tự dò tìm địa chỉ server trong mạng LAN
// qua UDP broadcast. Nhờ vậy agent không cần nhúng cứng IP server và tự bắt lại
// được khi server đổi IP (vd DHCP cấp IP mới).
//
// Giao thức (dạng text, gọn):
//
//	Truy vấn (agent broadcast → 255.255.255.255:Port):  "IPMANG-Q1 <nonce>"
//	Trả lời (server unicast → agent):                   "IPMANG-R1 <url> <sig>"
//
// sig = HMAC-SHA256(token, nonce|url) để agent chắc chắn trả lời đến từ server
// thật (biết token), chống máy lạ giả mạo. Nếu token rỗng thì sig = "-".
package discovery

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Port là cổng UDP dùng cho dò tìm (khác cổng HTTP 8080 của dashboard, khác 8787 của UI agent).
const Port = 8788

const (
	magicQuery = "IPMANG-Q1"
	magicReply = "IPMANG-R1"
	noSig      = "-"
)

// BuildQuery tạo gói truy vấn broadcast.
func BuildQuery(nonce string) []byte {
	return []byte(magicQuery + " " + nonce)
}

// ParseQuery đọc gói truy vấn, trả về nonce nếu hợp lệ.
func ParseQuery(b []byte) (nonce string, ok bool) {
	f := strings.Fields(string(b))
	if len(f) != 2 || f[0] != magicQuery {
		return "", false
	}
	return f[1], true
}

// BuildReply tạo gói trả lời có ký HMAC theo token (nếu có).
func BuildReply(url, nonce, token string) []byte {
	sig := noSig
	if token != "" {
		sig = sign(token, nonce+"|"+url)
	}
	return []byte(magicReply + " " + url + " " + sig)
}

// ParseReply kiểm tra gói trả lời khớp nonce & token; trả về url server nếu hợp lệ.
func ParseReply(b []byte, nonce, token string) (url string, ok bool) {
	f := strings.Fields(string(b))
	if len(f) != 3 || f[0] != magicReply {
		return "", false
	}
	url, sig := f[1], f[2]
	if token == "" {
		return url, sig == noSig
	}
	want := sign(token, nonce+"|"+url)
	if hmac.Equal([]byte(sig), []byte(want)) {
		return url, true
	}
	return "", false
}

func sign(token, msg string) string {
	m := hmac.New(sha256.New, []byte(token))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}
