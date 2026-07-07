#!/usr/bin/env sh
# Cài agent chạy ngầm trên Linux (Ubuntu) hoặc macOS.
# Cách dùng:  sudo ./install.sh http://192.168.1.10:8080 [token]
set -e

SERVER="$1"
TOKEN="$2"
if [ -z "$SERVER" ]; then
  echo "Cách dùng: sudo ./install.sh http://IP-SERVER:8080 [token]"
  exit 1
fi

# Nhận diện OS/kiến trúc để chọn đúng binary
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "Kiến trúc không hỗ trợ: $ARCH"; exit 1 ;;
esac
case "$OS" in
  darwin) OSN=darwin ;;
  linux)  OSN=linux ;;
  *) echo "Hệ điều hành không hỗ trợ: $OS"; exit 1 ;;
esac

BIN="agent-$OSN-$ARCH"
DIR=$(cd "$(dirname "$0")" && pwd)
SRC="$DIR/$BIN"
[ -f "$SRC" ] || SRC="$DIR/../bin/release/$BIN"
if [ ! -f "$SRC" ]; then
  echo "Không tìm thấy binary '$BIN'. Hãy chạy 'make release' trước, hoặc để file cạnh script này."
  exit 1
fi

DEST=/usr/local/bin/ip-mang-agent
echo "→ Cài $BIN vào $DEST"
install -m 0755 "$SRC" "$DEST"

echo "→ Đăng ký dịch vụ chạy ngầm (server: $SERVER)"
if [ -n "$TOKEN" ]; then
  "$DEST" install -server "$SERVER" -token "$TOKEN"
else
  "$DEST" install -server "$SERVER"
fi

echo ""
echo "✓ Xong. Dịch vụ 'ip-mang-agent' đã chạy và sẽ tự bật cùng máy."
echo "  Nhân viên mở http://127.0.0.1:8787 để nhập tên (hoặc chạy: ip-mang-agent)."
