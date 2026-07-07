#!/usr/bin/env sh
# Cài SERVER (dashboard + nhận báo cáo) như DỊCH VỤ tự khởi động, bằng 1 lệnh.
# Chạy trên máy sẽ làm server (Linux hoặc macOS), cần sudo.
#
# Cách dùng:
#   curl -fsSL https://raw.githubusercontent.com/duclqDev99/network-monitor/main/packaging/server-install.sh | sudo sh -s -- -pass 'MAT-KHAU-ADMIN'
#
# Tuỳ chọn:
#   -port 8080            cổng dashboard (mặc định 8080)
#   -token 'CHUOI-BI-MAT' bật agent-token (agent phải cài kèm -token cùng giá trị)
#   -src  <URL|thư-mục>   nguồn tải binary (mặc định GitHub Release). Dùng khi máy
#                         chặn GitHub: trỏ tới server nội bộ /download hoặc thư mục USB.
#   Chạy lại lệnh này bất cứ lúc nào để CẬP NHẬT lên bản mới.
set -e

REPO="duclqDev99/network-monitor"
PASS=""; TOKEN=""; PORT="8080"; SRC=""

while [ $# -gt 0 ]; do
  case "$1" in
    -pass)  PASS="$2";  shift 2 ;;
    -token) TOKEN="$2"; shift 2 ;;
    -port)  PORT="$2";  shift 2 ;;
    -src)   SRC="$2";   shift 2 ;;
    *) echo "Bỏ qua tham số lạ: $1"; shift ;;
  esac
done
[ -n "$PASS" ] || { echo "Thiếu -pass 'MAT-KHAU-ADMIN'. VD: ... | sudo sh -s -- -pass 'MatKhauManh'"; exit 1; }

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) echo "Kiến trúc không hỗ trợ: $ARCH"; exit 1 ;; esac
case "$OS" in
  darwin) OSN=darwin ;;
  linux)  OSN=linux ;;
  *) echo "Server nên chạy Linux/macOS (OS này: $OS)"; exit 1 ;;
esac

DATADIR=/var/lib/ip-mang-server
DLDIR="$DATADIR/download"
DEST=/usr/local/bin/ip-mang-server
mkdir -p "$DATADIR" "$DLDIR"

# fetch <asset> <out>  — tải từ GitHub, hoặc từ -src (URL http hoặc thư mục cục bộ)
fetch() {
  if [ -z "$SRC" ]; then
    URL="https://github.com/$REPO/releases/latest/download/$1"
  elif echo "$SRC" | grep -q '://'; then
    URL="$SRC/$1"
  else
    cp "$SRC/$1" "$2"; return 0
  fi
  if command -v curl >/dev/null 2>&1; then curl -fSL "$URL" -o "$2"; else wget -qO "$2" "$URL"; fi
}

TMP=$(mktemp)
echo "→ Tải server-$OSN-$ARCH"
fetch "server-$OSN-$ARCH" "$TMP"
chmod 0755 "$TMP"

# Gỡ dịch vụ cũ nếu đang chạy (để cập nhật)
if [ -x "$DEST" ]; then
  echo "→ Dừng dịch vụ server cũ để cập nhật…"
  "$DEST" stop      2>/dev/null || true
  "$DEST" uninstall 2>/dev/null || true
fi
mv "$TMP" "$DEST"

# Tải kèm binary agent để server phát qua /download (cho máy chặn HTTPS/GitHub)
echo "→ Tải binary agent vào $DLDIR (để cài agent qua HTTP nội bộ)"
for a in agent-darwin-amd64 agent-darwin-arm64 agent-linux-amd64 agent-linux-arm64 agent-windows-amd64.exe agent-windows-arm64.exe; do
  fetch "$a" "$DLDIR/$a" 2>/dev/null && chmod 0755 "$DLDIR/$a" 2>/dev/null || echo "  (bỏ qua $a)"
done

echo "→ Đăng ký dịch vụ server (cổng :$PORT)"
set -- install -addr ":$PORT" -admin-pass "$PASS" -db "$DATADIR/data.json" -download-dir "$DLDIR"
[ -n "$TOKEN" ] && set -- "$@" -agent-token "$TOKEN"
"$DEST" "$@"

echo ""
echo "✓ Xong. Server chạy ngầm và tự bật cùng máy."
echo "  Dashboard:  http://<ip-máy-này>:$PORT   (user: admin)"
echo "  Cài agent máy khác (cùng LAN):  curl -fsSL http://<ip-máy-này>:$PORT/download/lan-install.sh | sudo sh"
