#!/usr/bin/env bash
# اجرای کل مجموعهٔ تست پروژه — خروج: 0 = همه سبز
# پیش‌نیازها: python3 + playwright (chromium و firefox) + node + openpyxl + pillow + poppler-utils (pdfinfo/pdftoppm)
set -u
cd "$(dirname "$0")/.."
REPO="$(pwd)"
ROOT="$(dirname "$REPO")"

FAIL=0
step() { echo; echo "════════ $1 ════════"; }

step '۱) ساخت اپ و لندینگ (Build)'
python3 tools/build_app.py "$REPO/list-gheimat.html" "$ROOT/build/webroot/app.html" "$ROOT/download/لیست-قیمت.html" || FAIL=1
python3 tools/build_landing.py "$REPO/yalda-landing.html" "$ROOT/download/لندینگ-شب-یلدا.html" || FAIL=1

step '۲) تست واحد (Node — بدون مرورگر)'
node tests/unit/test_units.js || FAIL=1

step '۳) سرور محلی تست (:8099)'
if ! curl -s -o /dev/null http://localhost:8099/app.html; then
  (cd "$ROOT/build/webroot" && nohup python3 -m http.server 8099 >/tmp/serve8099.log 2>&1 &)
  sleep 1.5
fi

step '۴) تست امنیت (تزریق واقعی در مرورگر)'
python3 tests/e2e/test_security.py || FAIL=1

step '۵) تست خروجی‌های واقعی (PDF/XLSX/PPTX) + ذخیره/بازیابی + کارایی'
python3 tests/e2e/test_exports.py || FAIL=1

step '۶) تست دودبین چندمرورگری (کروم + فایرفاکس)'
python3 tests/e2e/test_browsers.py || FAIL=1

step '۷) رگرسیون کامل اپ (موجود از نسخهٔ قبل)'
python3 "$ROOT/scripts/test_app.py" || FAIL=1

step '۸) رگرسیون لندینگ یلدا (موجود از نسخهٔ قبل)'
python3 "$ROOT/scripts/check_yalda_landing.py" || FAIL=1
python3 "$ROOT/scripts/check_yalda_admin.py" || FAIL=1

echo
if [ "$FAIL" = "0" ]; then
  echo '✅ همهٔ تست‌ها سبز است.'
else
  echo '❌ حداقل یک مجموعه شکست خورده — خروجی‌های بالا را ببینید.'
fi
exit $FAIL
