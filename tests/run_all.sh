#!/usr/bin/env bash
# اجرای کل مجموعهٔ تست «محصول اصلی» — خروج: 0 = همه سبز
#
# فاز ۲ مأموریت (بخش ۹): این جریان کاملاً از لندینگ یلدا جدا شده است؛
#   - yalda-landing.html در Build ساخته نمی‌شود.
#   - هیچ تست محصول اصلی به آن اشاره یا وابستگی ندارد.
#   - تست‌های رگرسیون اپ، درون همین مخزن (tests/regression/) نگه‌داری می‌شوند.
#
# پیش‌نیازها: python3 + playwright (chromium و firefox) + node + openpyxl + poppler-utils + Go ≥ 1.27
#   (GO_BIN=/path/to/go برای مسیر غیرپیش‌فرض؛ LG_SKIP_PORTABLE=1 برای حذف گام‌های پرتابل)
set -u
cd "$(dirname "$0")/.."
REPO="$(pwd)"
OUT="${LG_TEST_OUT:-$REPO/.testout}"
WEBROOT="${LG_WEBROOT:-$REPO/.webroot}"
export LG_TEST_OUT="$OUT"
export LG_APP_URL="${LG_APP_URL:-http://localhost:8099/app.html}"
PORT="${LG_PORT:-8099}"

FAIL=0
step() { echo; echo "════════ $1 ════════"; }

step '۱) ساخت محصول اصلی (Build — فقط اپ اصلی)'
python3 tools/build_app.py "$REPO/vistora.html" "$WEBROOT/app.html" || FAIL=1

step '۲) تست واحد (Node — بدون مرورگر)'
node tests/unit/test_units.js || FAIL=1
node tests/unit/test_merge.js || FAIL=1

step '۲.۵) تست واحد موتور محلی (Go + race detector — SQLite/فایل/مهاجرت/بکاپ/سرور)'
GO_BIN="${GO_BIN:-go}"
if ! command -v "$GO_BIN" >/dev/null 2>&1; then
  echo "⚠️  Go پیدا نشد — GO_BIN را ست کنید؛ گام موتور رد شد (بدون Pass نقلی)" >&2
  FAIL=1
else
  (cd engine && GOFLAGS=-mod=mod "$GO_BIN" test -race -count=1 ./...) || FAIL=1
fi

step '۳) سرور محلی تست (:'"$PORT"')'
if ! curl -s -o /dev/null "http://localhost:$PORT/app.html"; then
  mkdir -p "$WEBROOT"
  (cd "$WEBROOT" && nohup python3 -m http.server "$PORT" >/tmp/serve8099.log 2>&1 &)
  sleep 1.5
fi

step '۴) تست امنیت (تزریق واقعی در مرورگر)'
python3 tests/e2e/test_security.py || FAIL=1

step '۵) تست خروجی‌های واقعی (PDF/XLSX/PPTX) + ذخیره/بازیابی + کارایی'
python3 tests/e2e/test_exports.py || FAIL=1

step '۶) تست دودبین چندمرورگری (کروم + فایرفاکس)'
python3 tests/e2e/test_browsers.py || FAIL=1

step '۷) رگرسیون کامل اپ (درون‌مخزنی)'
python3 tests/regression/test_app_full.py || FAIL=1

step '۸) تست ویژگی‌ها (موبایل/سبک‌ها/جدول)'
python3 tests/regression/test_features.py || FAIL=1

step '۸.۵) تست‌های پذیرش v1.4.0 (پنل کناری/صفحه‌بندی ۲۰تایی/9:19.5/فصلی/Thumbnail)'
python3 tests/regression/test_v14.py || FAIL=1

step '۹) تست پروتکل file:// (خروجی تک‌فایلی بدون سرور)'
python3 tests/regression/test_file_protocol.py "$REPO/vistora.html" || FAIL=1

if [ "${LG_SKIP_PORTABLE:-0}" != "1" ]; then
  step '۱۰) ساخت بستهٔ Portable (ویندوز + لینوکس)'
  GO_BIN="$GO_BIN" bash tools/build_portable.sh || FAIL=1

  step '۱۱) تست یکپارچگی پرتابل (جابه‌جایی پوشه بین دو مسیر + مهاجرت + نجات)'
  python3 tests/portable/test_portable.py || FAIL=1

  step '۱۱.۵) تست چرخهٔ حیات موتور (بخش ۲ v1.5.0: بی‌کاری/کرش/ریکاوری/اتصال مجدد)'
  python3 tests/portable/test_lifecycle.py || FAIL=1

  step '۱۱.۶) تست مرکز راهنما و گالری فصلی (بخش ۵ و ۶ v1.5.0)'
  python3 tests/e2e/sanity_help.py || FAIL=1

  step '۱۲) ساخت نصاب قدیمی ListGheimat-Setup (سازگاری v1.x — پیلود ساختار قدیم)'
  # مأموریت VISTORA: نصاب عمومی = VISTORA-Setup (Inno). این گام فقط نسخهٔ
  # قدیمی را برای تست قرارداد حذفِ روی سیستم کاربران (v1.5–v1.7) می‌سازد؛
  # پیلود عمداً همان ساختار قدیمی ListGheimat/ListGheimat.exe را دارد.
  GO_BIN="$GO_BIN" LG_APPVER="$(awk -F'"' '/^APPVER=/{print $2}' tools/build_portable.sh)" bash tools/build_installer.sh || FAIL=1

  step '۱۲.۵) تست منطق نصاب (Go: استخراج امن/ارتقا بدون آسیب Data/حذف با حفظ Data)'
  (cd installer && GOFLAGS=-mod=mod GO_BIN="${GO_BIN:-go}" "$GO_BIN" test -count=1 ./...) || FAIL=1
fi

step '۱۲.۷) تست پذیرش حالت Server (موتور واقعی + ۱۰ کاربر هم‌زمان + ۲۵ مجازی)'
python3 tests/server/test_server_multiuser.py || FAIL=1

step '۱۲.۸) تست پذیرش رابط گرافیکی مدیریت سرور (Wizard + پنل + ری‌استارت از UI)'
python3 tests/server/test_server_adminui.py || FAIL=1

step '۱۲.۹) تست پذیرش فعال‌سازی سرور از UI حالت Local (فاز ۳ VISTORA)'
python3 tests/server/test_local_activation.py || FAIL=1

step '۱۲.۱۰) (2.1.3 §۱۱) تست پذیرش معماری متمرکز: لایهٔ اشتراکی اندازه + چندکاربره + امنیت'
python3 tests/server/test_theme_shared_e2e.py || FAIL=1

step '۱۲.۱۱) (2.1.4 §۴) تست پذیرش چرخهٔ تغییر حالت Local↔Server + ماتریس وضعیت UI'
python3 tests/server/test_mode_switch_e2e.py || FAIL=1

echo
if [ "$FAIL" = "0" ]; then
  echo '✅ همهٔ تست‌های محصول اصلی و موتور پرتابل سبز است.'
else
  echo '❌ حداقل یک مجموعه شکست خورده — خروجی‌های بالا را ببینید.'
fi
exit $FAIL
