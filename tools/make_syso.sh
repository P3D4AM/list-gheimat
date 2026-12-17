#!/usr/bin/env bash
# make_syso.sh — ساخت منابع ویندوزی EXE (آیکون + VersionInfo + Manifest) برای VISTORA
#
# خروجی: engine/rsrc_windows_amd64.syso — «go build» آن را خودکار به EXE ویندوزی
# پیوند می‌زند (فایل‌های .syso در بیلدهای لینوکسی بی‌اثرند).
#
# استفاده:
#   tools/make_syso.sh 2.0.0            # نسخهٔ محصول/فایل
#   GO_BIN=/path/to/go tools/make_syso.sh 2.0.0
#
# پیش‌نیاز: go-winres  —  go install github.com/tc-hib/go-winres@v0.3.3
#   (مسیر GOWINRES_BIN هم قابل رد شدن است.)
set -euo pipefail
cd "$(dirname "$0")/.."
REPO="$(pwd)"

VER="${1:?استفاده: tools/make_syso.sh <نسخه مثلاً 2.0.0>}"
GO_BIN="${GO_BIN:-go}"
GOBIN_DIR="$(dirname "$(command -v "$GO_BIN" 2>/dev/null || echo go)")"
GOWINRES_BIN="${GOWINRES_BIN:-}"

if [ -z "$GOWINRES_BIN" ]; then
  for cand in "$GOBIN_DIR/go-winres" "$(go env GOPATH 2>/dev/null)/bin/go-winres" "$HOME/go/bin/go-winres"; do
    if [ -x "$cand" ]; then GOWINRES_BIN="$cand"; break; fi
  done
fi
if [ -z "$GOWINRES_BIN" ]; then
  echo "خطا: go-winres پیدا نشد. نصب:" >&2
  echo "  go install github.com/tc-hib/go-winres@v0.3.3" >&2
  exit 1
fi

cd engine
rm -f rsrc_windows_amd64.syso rsrc_windows_386.syso
"$GOWINRES_BIN" make \
  --in winres.json \
  --arch amd64 \
  --product-version "$VER" \
  --file-version "${VER}.0"
ls -la rsrc_windows_amd64.syso
echo "✅ syso ساخته شد (نسخهٔ $VER)"
