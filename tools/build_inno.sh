#!/usr/bin/env bash
# build_inno.sh — ساخت VISTORA-Setup.exe (نصاب رسمی Inno Setup — فاز ۲ VISTORA)
#
# خروجی:
#   dist/VISTORA-Setup-win64-v<VER>.exe — تنها فایل عمومی محصول (§۶)
#
# پیش‌نیازها:
#   - موتور ویندوزی قبلاً ساخته شده باشد (dist/payload-win64/VISTORA.exe)
#   - Inno Setup 6 (ISCC):
#       ویندوز/CI:  choco install innosetup   (یا ISCC_BIN را ست کنید)
#       لینوکس:     بدون wine پشتیبانی نمی‌شود — Build رسمی در CI ویندوز واقعی است
set -euo pipefail
cd "$(dirname "$0")/.."
REPO="$(pwd)"
GO_BIN="${GO_BIN:-go}"
APPVER="${LG_APPVER:-3.0.0}"
ISS="$REPO/installer-inno/vistora.iss"
PAYLOAD="$REPO/installer-inno/payload"
VEXE="$REPO/dist/payload-win64/VISTORA.exe"
VREADME="$REPO/dist/payload-win64/README.txt"
OUT="$REPO/dist/VISTORA-Setup-win64-v$APPVER.exe"

step() { echo; echo "════════ $1 ════════"; }

[ -f "$VEXE" ] || { echo "خطا: $VEXE پیدا نشد — ابتدا tools/build_portable.sh" >&2; exit 1; }

# README پکیج: اگر بیلد کامل پرتابل اجرا شده از همان؛ وگرنی نسخهٔ خلاصهٔ معتبر
if [ ! -f "$VREADME" ]; then
  cat > "$VREADME" <<EOF
ویستورا (VISTORA) — استودیوی محصول و کاتالوگ | نسخهٔ $APPVER (Server-Only)

این EXE موتور کامل برنامه است و از سرویس ویندوز یا خط فرمان اجرا می‌شود؛
دسترسی همهٔ کاربران (از جمله کاربر خودِ سرور) از مرورگر است:
http://<IP-سرور>:<پورت>

نصب: VISTORA-Setup.exe — کاملاً آفلاین، بدون پیش‌نیاز. تغییر پورت/شبکه
از داخل برنامه («مدیریت ← سرور و شبکه»).

— ویستورا VISTORA (github.com/P3D4AM/list-gheimat)
EOF
  echo "هشدار: README بیلد پرتابل نبود — نسخهٔ خلاصه ساخته شد"
fi

# ── ISCC (Inno Setup Compiler) ──
ISCC_BIN="${ISCC_BIN:-}"
if [ -z "$ISCC_BIN" ]; then
  for cand in "$(command -v ISCC.exe 2>/dev/null || true)" \
              "$(command -v iscc 2>/dev/null || true)" \
              "/c/Program Files (x86)/Inno Setup 6/ISCC.exe" \
              "C:/Program Files (x86)/Inno Setup 6/ISCC.exe"; do
    if [ -n "${cand:-}" ] && [ -e "$cand" ]; then ISCC_BIN="$cand"; break; fi
  done
fi
if [ -z "$ISCC_BIN" ]; then
  echo "خطا: ISCC (Inno Setup 6) پیدا نشد." >&2
  echo "  ویندوز/CI: choco install innosetup   |   یا ISCC_BIN=... tools/build_inno.sh" >&2
  exit 1
fi

step "۱) پیلود نصاب (VISTORA.exe + README از بیلد رسمی)"
mkdir -p "$PAYLOAD"
rm -f "$PAYLOAD/VISTORA.exe" "$PAYLOAD/README.txt"
cp "$VEXE" "$PAYLOAD/VISTORA.exe"
cp "$VREADME" "$PAYLOAD/README.txt"

# (۳.۱.۱) امضای Authenticode پیلود پیش از کامپایل نصاب — تا EXE نصب‌شده هم
# امضاداشته باشد. بدون گواهی (env خالی) اسکریپت بی‌صدا عبور می‌کند.
bash "$REPO/tools/sign_windows.sh" "$PAYLOAD/VISTORA.exe"

step "۲) کامپایل اسکریپت Inno (نسخهٔ $APPVER)"
# در Git Bash ویندوز، MSYS پیشوند «/» را به مسیر تبدیل می‌کند؛ نوشتن //D
# به /D تبدیل می‌شود و مسیر اسکریپت همچنان خودکار به مسیر ویندوزی برمی‌گردد.
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) DEF_FLAG="//DVistoraVer=$APPVER" ;;
  *)                    DEF_FLAG="/DVistoraVer=$APPVER" ;;
esac
"$ISCC_BIN" "$DEF_FLAG" "$ISS"

# (۳.۱.۱) امضای خود نصاب — همین فایل است که SmartScreen هنگام دانلود
# بررسی می‌کند. بدون گواهی، بیلد بدون امضا باقی می‌ماند.
bash "$REPO/tools/sign_windows.sh" "$OUT"

step "۳) گزارش"
ls -la "$OUT" | awk '{print $5" bytes  "$9}'
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$REPO/dist" && sha256sum "VISTORA-Setup-win64-v$APPVER.exe")
fi
echo
echo "✅ VISTORA-Setup ساخته شد — تنها فایل عمومی محصول (§۶ مأموریت)."
