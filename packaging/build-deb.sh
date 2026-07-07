#!/usr/bin/env bash
# Tạo bản cài .deb cho Ubuntu/Debian.
# CHẠY TRÊN Linux (cần dpkg-deb).  Cách dùng: ./build-deb.sh http://IP:8080 [amd64|arm64] [token]
set -euo pipefail

SERVER="${1:-}"
ARCH="${2:-amd64}"
TOKEN="${3:-}"
if [ -z "$SERVER" ]; then
  echo "Cách dùng: ./build-deb.sh http://IP-SERVER:8080 [amd64|arm64] [token]"
  exit 1
fi

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$ROOT/bin/release"
mkdir -p "$OUT"

echo "→ Build agent-linux-$ARCH"
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -o "$OUT/agent-linux-$ARCH" "$ROOT/cmd/agent"

PKG=$(mktemp -d)
mkdir -p "$PKG/usr/local/bin" "$PKG/DEBIAN"
install -m 0755 "$OUT/agent-linux-$ARCH" "$PKG/usr/local/bin/ip-mang-agent"

cat > "$PKG/DEBIAN/control" <<EOF
Package: ip-mang-agent
Version: 0.1.0
Section: admin
Priority: optional
Architecture: $ARCH
Maintainer: IT <it@company.local>
Description: Agent thu thap IP mang, gui ve server quan ly noi bo.
EOF

cat > "$PKG/DEBIAN/postinst" <<EOF
#!/bin/sh
set -e
/usr/local/bin/ip-mang-agent install -server "$SERVER" ${TOKEN:+-token "$TOKEN"}
exit 0
EOF
chmod 0755 "$PKG/DEBIAN/postinst"

cat > "$PKG/DEBIAN/prerm" <<'EOF'
#!/bin/sh
/usr/local/bin/ip-mang-agent uninstall || true
exit 0
EOF
chmod 0755 "$PKG/DEBIAN/prerm"

dpkg-deb --build "$PKG" "$OUT/ip-mang-agent_0.1.0_$ARCH.deb"
rm -rf "$PKG"
echo ""
echo "✓ Đã tạo: $OUT/ip-mang-agent_0.1.0_$ARCH.deb"
echo "  Cài bằng: sudo dpkg -i ip-mang-agent_0.1.0_$ARCH.deb"
