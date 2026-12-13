#!/usr/bin/env bash
# build_installer.sh — ساخت ListGheimat-Setup (نصاب ویندوزی — بخش ۳ v1.5.0)
#
# خروجی:
#   dist/ListGheimat-Setup-win64-v1.5.0.exe   — نصاب خودبسنده (per-user، بدون مدیر)
#
# وابستگی‌ها: Go (خالص، بدون CGO) + بستهٔ Portable ویندوزی از build_portable.sh
set -euo pipefail
cd "$(dirname "$0")/.."
REPO="$(pwd)"
GO_BIN="${GO_BIN:-go}"
APPVER="${LG_APPVER:-1.6.0}"
DIST="$REPO/dist"
INSTALLER="$REPO/installer"
ZIPWIN="$DIST/ListGheimat-Portable-win64-v$APPVER.zip"
OUTEXE="$DIST/ListGheimat-Setup-win64-v$APPVER.exe"

command -v "$GO_BIN" >/dev/null 2>&1 || { echo "خطا: Go پیدا نشد. GO_BIN را ست کنید." >&2; exit 1; }

step() { echo; echo "════════ $1 ════════"; }

[ -f "$ZIPWIN" ] || { echo "خطا: $ZIPWIN پیدا نشد — ابتدا tools/build_portable.sh" >&2; exit 1; }

step '۱) جایگزینی payload با بستهٔ Portable ویندوزی'
rm -f "$INSTALLER/payload/"*.zip
cp "$ZIPWIN" "$INSTALLER/payload/portable-win64.zip"

step '۲) کامپایل نصاب — ویندوز ۶۴بیتی (GUI، بدون کنسول)'
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "$GO_BIN" build \
  -C "$INSTALLER" -trimpath \
  -ldflags "-s -w -H=windowsgui -X main.AppVersion=$APPVER" \
  -o "$OUTEXE" .

step '۳) گزارش'
ls -la "$OUTEXE" | awk '{print $5" bytes  "$9}'
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$DIST" && sha256sum "ListGheimat-Setup-win64-v$APPVER.exe")
fi
echo
echo "✅ نصاب ساخته شد — حذف payload موقت:"
rm -f "$INSTALLER/payload/"*.zip
git -C "$REPO" status --porcelain installer/payload/ | head -2 || true
