#!/usr/bin/env bash
# اجرای کل مجموعهٔ تست «محصول اصلی» — خروج: 0 = همه سبز
#
# (۳.۰ Server-Only) معماری سرور-محور:
#   - دیگر webroot استاتیک و app.html روی :8099 وجود ندارد؛ هر مجموعه
#     با هارنس مشترک tests/server/e2e_harness.py موتور واقعی خودش را
#     می‌سازد (پورت آزاد + Data موقت + مدیر کل اول) و UI جاسازی‌شده
#     (engine/ui_embed/app.html) را از همان موتور سرو می‌کند.
#   - Build موتور/UI در صورت قدیمی‌بودن، خودکار در هارنس انجام می‌شود.
#
# فاز ۲ مأموریت (بخش ۹): این جریان کاملاً از لندینگ یلدا جدا شده است؛
#   - yalda-landing.html در Build ساخته نمی‌شود.
#   - هیچ تست محصول اصلی به آن اشاره یا وابستگی ندارد.
#   - تست‌های رگرسیون اپ، درون همین مخزن (tests/regression/) نگه‌داری می‌شوند.
#
# پیش‌نیازها: python3 + playwright (chromium؛ firefox اختیاری) + node + openpyxl + poppler-utils + Go
#   (GO_BIN=/path/to/go برای مسیر غیرپیش‌فرض)
set -u
cd "$(dirname "$0")/.."
REPO="$(pwd)"
OUT="${LG_TEST_OUT:-$REPO/.testout}"
export LG_TEST_OUT="$OUT"

FAIL=0
step() { echo; echo "════════ $1 ════════"; }

step '۰) UI جاسازی‌شدهٔ موتور (engine/ui_embed/app.html)'
# (۳.۰) UI از پیش ساخته‌شده است؛ فقط در نبودش Build می‌شود (سازندهٔ رسمی: tools/build_app.py)
if [ ! -f "$REPO/engine/ui_embed/app.html" ]; then
  python3 tools/build_app.py || FAIL=1
else
  echo 'UI جاسازی‌شده حاضر است (بدون Build مجدد).'
fi

step '۲) تست واحد (Node — بدون مرورگر)'
node tests/unit/test_units.js || FAIL=1
node tests/unit/test_merge.js || FAIL=1

step '۲.۵) تست واحد موتور (Go + race detector — SQLite/فایل/مهاجرت/بکاپ/سرور)'
GO_BIN="${GO_BIN:-go}"
if ! command -v "$GO_BIN" >/dev/null 2>&1; then
  echo "⚠️  Go پیدا نشد — GO_BIN را ست کنید؛ گام موتور رد شد (بدون Pass نقلی)" >&2
  FAIL=1
else
  (cd engine && GOFLAGS=-mod=mod "$GO_BIN" test -race -count=1 ./...) || FAIL=1
fi

step '۳) (۳.۰) ماتریس پذیرش معماری Server-Only (سلامت/Wizard/خطاها/مهاجرت/پورت)'
python3 tests/server/test_server_only_e2e.py || FAIL=1

step '۴) تست امنیت (تزریق واقعی در مرورگر + state آلوده از API)'
python3 tests/e2e/test_security.py || FAIL=1

step '۵) تست خروجی‌های واقعی (PDF/XLSX/PPTX) + ذخیره/بازیابی + کارایی'
python3 tests/e2e/test_exports.py || FAIL=1

step '۵.۵) جلد/پاصفحه/تاریخ/شمارهٔ صفحه/خطوط عمودی (3.2.0)'
python3 tests/e2e/test_features320.py || FAIL=1

step '۶) تست دودبین چندمرورگری (کروم + فایرفاکس)'
python3 tests/e2e/test_browsers.py || FAIL=1

step '۷) رگرسیون کامل اپ (درون‌مخزنی)'
python3 tests/regression/test_app_full.py || FAIL=1

step '۸) تست ویژگی‌ها (موبایل/سبک‌ها/جدول)'
python3 tests/regression/test_features.py || FAIL=1

step '۸.۵) تست‌های پذیرش v1.4.0 (پنل کناری/صفحه‌بندی ۲۰تایی/9:19.5/فصلی/Thumbnail)'
python3 tests/regression/test_v14.py || FAIL=1

step '۸.۶) تست مرکز راهنما و گالری فصلی (بخش ۵ و ۶ v1.5.0)'
python3 tests/e2e/sanity_help.py || FAIL=1

# (۳.۰ Server-Only) بستهٔ Portable و Build مستقل حذف شده‌اند (tools/build_portable.sh
# و tests/portable/)؛ چرخهٔ حیات سرور توسط تست‌های Go + ماتریس Server-Only پوشش داده می‌شود.

step '۱۲.۵) تست منطق نصاب (Go: استخراج امن/ارتقا بدون آسیب Data/حذف با حفظ Data)'
if command -v "$GO_BIN" >/dev/null 2>&1; then
  (cd installer && GOFLAGS=-mod=mod GO_BIN="$GO_BIN" "$GO_BIN" test -count=1 ./...) || FAIL=1
else
  echo '⚠️  Go پیدا نیست — گام نصاب رد شد.' >&2
  FAIL=1
fi

step '۱۲.۶) تست انتخاب گروه و ذخیرهٔ زمان‌بندی WhatsApp (UI → WAHA)'
python3 tests/server/test_whatsapp_e2e.py || FAIL=1

step '۱۲.۷) تست پذیرش حالت Server (موتور واقعی + ۱۰ کاربر هم‌زمان + ۲۵ مجازی)'
python3 tests/server/test_server_multiuser.py || FAIL=1

step '۱۲.۸) تست پذیرش رابط گرافیکی مدیریت سرور (Wizard + پنل + ری‌استارت از UI)'
python3 tests/server/test_server_adminui.py || FAIL=1

step '۱۲.۹) (2.1.1) تست پذیرش Client/Server دو کلاینت واقعی + قطع/اتصال مجدد'
python3 tests/server/test_client_server_e2e.py || FAIL=1

step '۱۲.۱۰) (2.1.3 §۱۱) تست پذیرش معماری متمرکز: لایهٔ اشتراکی اندازه + چندکاربره + امنیت'
python3 tests/server/test_theme_shared_e2e.py || FAIL=1

step '۱۲.۱۱) (2.1.1 فاز ۱+۲) تست پذیرش UI ماتریس مجوزها'
python3 tests/server/test_perm_matrix_ui.py || FAIL=1

step '۱۲.۱۲) (3.2.1) قرارداد CLI گیت ارتقا/بازیابی (ژورنال Restore ناتمام → بدون Rollback همیشگی)'
python3 tests/server/test_upgrade_gate_cli.py || FAIL=1

echo
if [ "$FAIL" = "0" ]; then
  echo '✅ همهٔ تست‌های محصول اصلی و موتور سرور سبز است.'
else
  echo '❌ حداقل یک مجموعه شکست خورده — خروجی‌های بالا را ببینید.'
fi
exit $FAIL
