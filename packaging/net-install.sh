#!/usr/bin/env sh
# Cài / cập nhật agent bằng cách TẢI BINARY MỚI NHẤT TỪ GITHUB — không cần copy app thủ công.
# Chạy lại đúng lệnh này bất cứ lúc nào để CẬP NHẬT lên bản mới.
#
# macOS / Linux (cần sudo):
#   curl -fsSL https://raw.githubusercontent.com/duclqDev99/network-monitor/main/packaging/net-install.sh | sudo sh
#
# Tuỳ chọn (đặt sẵn tên / server / token) — nhờ auto-discovery, -server là KHÔNG bắt buộc:
#   curl -fsSL .../net-install.sh | sudo sh -s -- -name "Nguyen Van A" -server http://192.168.0.190:8080 -token abc
set -e

REPO="duclqDev99/network-monitor"
NAME=""
SERVER=""
TOKEN=""

while [ $# -gt 0 ]; do
  case "$1" in
    -name)   NAME="$2";   shift 2 ;;
    -server) SERVER="$2"; shift 2 ;;
    -token)  TOKEN="$2";  shift 2 ;;
    *) echo "Bỏ qua tham số lạ: $1"; shift ;;
  esac
done

# Nhận diện OS / kiến trúc để chọn đúng binary
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "Kiến trúc không hỗ trợ: $ARCH"; exit 1 ;;
esac
case "$OS" in
  darwin) OSN=darwin ;;
  linux)  OSN=linux ;;
  *) echo "Hệ điều hành không hỗ trợ: $OS"; exit 1 ;;
esac

ASSET="agent-$OSN-$ARCH"
URL="https://github.com/$REPO/releases/latest/download/$ASSET"
DEST=/usr/local/bin/ip-mang-agent
TMP=$(mktemp)

echo "→ Tải $ASSET (bản mới nhất) từ GitHub…"
if command -v curl >/dev/null 2>&1; then
  curl -fSL "$URL" -o "$TMP"
elif command -v wget >/dev/null 2>&1; then
  wget -qO "$TMP" "$URL"
else
  echo "Cần curl hoặc wget."; exit 1
fi
chmod 0755 "$TMP"

# Nếu đã cài trước đó: dừng + gỡ dịch vụ cũ để thay binary (cập nhật)
if [ -x "$DEST" ]; then
  echo "→ Dừng dịch vụ cũ để cập nhật…"
  "$DEST" stop      2>/dev/null || true
  "$DEST" uninstall 2>/dev/null || true
fi

echo "→ Cài binary vào $DEST"
mv "$TMP" "$DEST"

# Đăng ký dịch vụ. -server là TUỲ CHỌN nhờ auto-discovery (agent tự dò server trong LAN).
set -- install
[ -n "$SERVER" ] && set -- "$@" -server "$SERVER"
[ -n "$TOKEN" ]  && set -- "$@" -token  "$TOKEN"
[ -n "$NAME" ]   && set -- "$@" -name   "$NAME"
echo "→ Đăng ký dịch vụ: ip-mang-agent $*"
"$DEST" "$@"

echo ""
echo "✓ Xong. Agent đã chạy ngầm và tự bật cùng máy."
[ -z "$SERVER" ] && echo "  (Không đặt -server → agent TỰ DÒ TÌM server trong mạng LAN.)"
echo "  Nhân viên mở http://127.0.0.1:8787 để nhập tên."
