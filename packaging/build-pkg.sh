#!/usr/bin/env bash
# Tạo bản cài .pkg cho macOS (universal: chạy cả Intel lẫn Apple Silicon).
# CHẠY TRÊN macOS.  Cách dùng: ./build-pkg.sh http://192.168.1.10:8080 [token]
set -euo pipefail

SERVER="${1:-}"
TOKEN="${2:-}"
if [ -z "$SERVER" ]; then
  echo "Cách dùng: ./build-pkg.sh http://IP-SERVER:8080 [token]"
  exit 1
fi

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$ROOT/bin/release"
mkdir -p "$OUT"

echo "→ Build 2 kiến trúc macOS rồi gộp universal"
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -o "$OUT/agent-darwin-amd64" "$ROOT/cmd/agent"
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o "$OUT/agent-darwin-arm64" "$ROOT/cmd/agent"

STAGE=$(mktemp -d)
mkdir -p "$STAGE/root/usr/local/bin" "$STAGE/scripts"
lipo -create "$OUT/agent-darwin-amd64" "$OUT/agent-darwin-arm64" \
  -output "$STAGE/root/usr/local/bin/ip-mang-agent"
chmod 0755 "$STAGE/root/usr/local/bin/ip-mang-agent"

# postinstall: đăng ký dịch vụ với server URL đã nhúng sẵn khi build
cat > "$STAGE/scripts/postinstall" <<EOF
#!/bin/sh
/usr/local/bin/ip-mang-agent install -server "$SERVER" ${TOKEN:+-token "$TOKEN"}
exit 0
EOF
chmod 0755 "$STAGE/scripts/postinstall"

echo "→ Đóng gói .pkg"
pkgbuild \
  --root "$STAGE/root" \
  --scripts "$STAGE/scripts" \
  --identifier com.company.ipmangagent \
  --version 0.1.0 \
  --install-location / \
  "$OUT/ip-mang-agent-macos.pkg"

rm -rf "$STAGE"
echo ""
echo "✓ Đã tạo: $OUT/ip-mang-agent-macos.pkg"
echo "  Nhân viên double-click, nhập mật khẩu máy → cài xong, tự chạy ngầm."
