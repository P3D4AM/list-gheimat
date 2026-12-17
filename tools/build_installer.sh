#!/usr/bin/env bash
# build_installer.sh — ساخت نصاب قدیمی «ListGheimat-Setup» (سازگاری v1.x)
#
# ⚠️ مأموریت VISTORA (v2.0.0): نصاب عمومی محصول، VISTORA-Setup است که با
# Inno Setup ساخته می‌شود (installer-inno/). این اسکریپت و پوشهٔ installer/
# فقط برای نگه‌داشتن و تستِ «قرارداد حذف نسخه‌های v1.5–v1.7 روی سیستم
# کاربران» زنده‌اند — همان EXE که حین مهاجرت نصب قدیمی روی دیسک کاربر اجرا
# می‌شود. پیلود عمداً ساختار قدیمی ListGheimat/ListGheimat.exe دارد.
#
# خروجی:
#   dist/ListGheimat-Setup-win64-v<APPVER>.exe   — نصاب قدیمی (بدون VISTORA-Setup)
set -euo pipefail
cd "$(dirname "$0")/.."
REPO="$(pwd)"
GO_BIN="${GO_BIN:-go}"
APPVER="${LG_APPVER:-1.7.0}"
DIST="$REPO/dist"
INSTALLER="$REPO/installer"
VEXE="$DIST/VISTORA-Portable-win64/VISTORA/VISTORA.exe"
OUTEXE="$DIST/ListGheimat-Setup-win64-v$APPVER.exe"

command -v "$GO_BIN" >/dev/null 2>&1 || { echo "خطا: Go پیدا نشد. GO_BIN را ست کنید." >&2; exit 1; }

step() { echo; echo "════════ $1 ════════"; }

[ -f "$VEXE" ] || { echo "خطا: $VEXE پیدا نشد — ابتدا tools/build_portable.sh" >&2; exit 1; }

step '۱) ساخت پیلود با ساختار قدیمی (ListGheimat/ListGheimat.exe از باینری VISTORA)'
rm -f "$INSTALLER/payload/"*.zip
python3 - "$VEXE" "$INSTALLER/payload/portable-win64.zip" <<'PYEOF'
import sys, zipfile
src, out = sys.argv[1], sys.argv[2]
z = zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED)
z.write(src, 'ListGheimat/ListGheimat.exe')
z.writestr('ListGheimat/README.txt',
           'ListGheimat (legacy compatibility layout) — built from the VISTORA engine.\n')
z.close()
print('OK — payload (legacy layout):', out)
PYEOF

step '۲) کامپایل نصاب قدیمی — ویندوز ۶۴بیتی (GUI، بدون کنسول)'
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
echo "✅ نصاب قدیمی (سازگاری v1.x) ساخته شد — حذف payload موقت:"
rm -f "$INSTALLER/payload/"*.zip
git -C "$REPO" status --porcelain installer/payload/ | head -2 || true
