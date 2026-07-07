#!/usr/bin/env sh
# Gỡ agent trên Linux/macOS.  Cách dùng: sudo ./uninstall.sh
set -e
DEST=/usr/local/bin/ip-mang-agent
if [ -x "$DEST" ]; then
  "$DEST" uninstall || true
  rm -f "$DEST"
  echo "✓ Đã gỡ dịch vụ và xoá binary."
else
  echo "Không thấy $DEST — có thể đã gỡ rồi."
fi
