#!/usr/bin/env bash
# sign_windows.sh — امضای Authenticode (اختیاری) باینری‌های ویندوزی VISTORA
#
# چرا؟ فایل EXE امضانشدهٔ دانلودشده از اینترنت، هشدار SmartScreen
# («Windows protected your PC» / «Run anyway») و UAC با «ناشر نامعلوم» می‌گیرد.
# تنها راه حذف این هشدارها، امضای کد با گواهی معتبر است؛ هیچ تغییر کدی آن را
# حذف نمی‌کند. این اسکریپت وقتی گواهی در دسترس باشد، بیلد را امضا می‌کند و
# وقتی نیست، بی‌صدا از آن عبور می‌کند (بیلد بدون امضا = رفتار قبلی).
#
# ورودی‌ها (متغیر محیطی):
#   CODESIGN_PFX            مسیر فایل PFX؛ یا
#   CODESIGN_PFX_BASE64     محتوای Base64 فایل PFX (برای CI/GitHub Secrets)
#   CODESIGN_PFX_PASSWORD   رمز فایل PFX
#   CODESIGN_TIMESTAMP      سرویس Timestamp (پیش‌فرض DigiCert)
#   SIGNTOOL_BIN            مسیر signtool.exe (پیش‌فرض: جست‌وجوی خودکار)
#
# استفاده (فقط ویندوز/CI ویندوز):
#   tools/sign_windows.sh dist/payload-win64/VISTORA.exe
#   tools/sign_windows.sh dist/VISTORA-Setup-win64-v3.1.1.exe
#
# در CI، این دو secret را تنظیم کنید:
#   CODESIGN_PFX_BASE64  (base64 -w0 cert.pfx)
#   CODESIGN_PFX_PASSWORD
set -euo pipefail

PFX="${CODESIGN_PFX:-}"
PASS="${CODESIGN_PFX_PASSWORD:-}"
TS="${CODESIGN_TIMESTAMP:-http://timestamp.digicert.com}"
PFX_B64="${CODESIGN_PFX_BASE64:-}"

if [ -z "$PFX" ] && [ -n "$PFX_B64" ]; then
  PFX="${RUNNER_TEMP:-/tmp}/vistora-signing.pfx"
  printf '%s' "$PFX_B64" | base64 -d > "$PFX"
fi

if [ -z "$PFX" ]; then
  echo "sign_windows: گواهی امضا تنظیم نشده — بیلد بدون امضا ادامه می‌یابد" >&2
  exit 0
fi
if [ -z "$PASS" ]; then
  echo "sign_windows: CODESIGN_PFX_PASSWORD خالی است — برای امضا رمز PFX لازم است" >&2
  exit 1
fi
if [ ! -f "$PFX" ]; then
  echo "sign_windows: فایل PFX پیدا نشد: $PFX" >&2
  exit 1
fi

find_signtool() {
  if [ -n "${SIGNTOOL_BIN:-}" ] && [ -x "${SIGNTOOL_BIN}" ]; then
    echo "$SIGNTOOL_BIN"
    return 0
  fi
  local c
  for c in "$(command -v signtool.exe 2>/dev/null || true)" \
           "$(command -v signtool 2>/dev/null || true)" \
           "/c/Program Files (x86)/Windows Kits/10/bin/x64/signtool.exe" \
           "/c/Program Files (x86)/Windows Kits/10/bin/x86/signtool.exe" \
           "/c/Program Files (x86)/Microsoft SDKs/Windows/v7.1A/Bin/signtool.exe"; do
    if [ -n "$c" ] && [ -x "$c" ]; then
      echo "$c"
      return 0
    fi
  done
  # نسخه‌های مختلف Windows Kits (10.0.xxxxx)
  for c in "/c/Program Files (x86)/Windows Kits/10/bin"/*/x64/signtool.exe; do
    if [ -x "$c" ]; then
      echo "$c"
      return 0
    fi
  done
  return 1
}

SIGNTOOL="$(find_signtool || true)"
if [ -z "$SIGNTOOL" ]; then
  echo "sign_windows: signtool.exe پیدا نشد — Windows SDK را نصب کنید یا SIGNTOOL_BIN را تنظیم کنید" >&2
  exit 1
fi

sign_one() {
  local f="$1"
  if [ ! -f "$f" ]; then
    echo "sign_windows: فایل نیست: $f" >&2
    return 1
  fi
  echo "sign_windows: امضای $f"
  "$SIGNTOOL" sign /f "$PFX" /p "$PASS" /fd sha256 /td sha256 /tr "$TS" "$f"
  "$SIGNTOOL" verify /pa /v "$f" >/dev/null
  echo "sign_windows: امضا تأیید شد: $f"
}

if [ "$#" -eq 0 ]; then
  echo "استفاده: tools/sign_windows.sh <فایل.exe> [...]" >&2
  exit 1
fi

for f in "$@"; do
  sign_one "$f"
done

echo "✅ امضای Authenticode انجام شد (Timestamp: $TS)"
