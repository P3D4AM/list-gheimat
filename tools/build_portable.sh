#!/usr/bin/env bash
# build_portable.sh — ساخت کامل بستهٔ Portable «List Gheimat» (فاز ۲ مأموریت)
#
# خروجی‌ها (زیر dist/):
#   list-gheimat.html                          — محصول تک‌فایلی مستقل (حالت LocalStorage)
#   ListGheimat-Portable-win64/ListGheimat/ListGheimat.exe  — پکیج پرتابل ویندوز
#   ListGheimat-Portable-win64.zip
#   ListGheimat-Portable-linux64/…             — همان پکیج برای تست مسیر لینوکس
#   ListGheimat-Portable-linux64.zip
#
# پیش‌نیازها: python3، Go ≥ 1.27 (CGO لازم نیست — SQLite خالص Go است)
#   GO_BIN=/path/to/go tools/build_portable.sh   (پیش‌فرض: go از PATH)
set -euo pipefail
cd "$(dirname "$0")/.."
REPO="$(pwd)"
GO_BIN="${GO_BIN:-go}"
APPVER="1.7.0"
DIST="$REPO/dist"
ENGINE="$REPO/engine"

step() { echo; echo "════════ $1 ════════"; }

command -v "$GO_BIN" >/dev/null 2>&1 || { echo "خطا: Go پیدا نشد. GO_BIN را ست کنید." >&2; exit 1; }
"$GO_BIN" version

step '۱) ساخت UI موتور (HTML تک‌فایل حالت engine — درون باینری)'
python3 tools/build_app.py --mode engine "$ENGINE/ui_embed/app.html"

step '۲) ساخت محصول تک‌فایلی مستقل (حالت LocalStorage)'
python3 tools/build_app.py "$DIST/list-gheimat.html"

step '۳) کامپایل موتور — ویندوز ۶۴بیتی (بدون CGO؛ GUI بدون پنجرهٔ کنسول)'
mkdir -p "$DIST"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "$GO_BIN" build \
  -C "$ENGINE" -tags embed_ui -trimpath -ldflags "-s -w -H=windowsgui" \
  -o "$DIST/ListGheimat-Portable-win64/ListGheimat/ListGheimat.exe" \
  .

step '۴) کامپایل موتور — لینوکس ۶۴بیتی (برای تست‌های خودکار مسیر)'
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$GO_BIN" build \
  -C "$ENGINE" -tags embed_ui -trimpath -ldflags "-s -w" \
  -o "$DIST/ListGheimat-Portable-linux64/ListGheimat/ListGheimat" \
  .

step '۵) README داخل پکیج (فارسی)'
cat > "$DIST/ListGheimat-Portable-win64/ListGheimat/README.txt" <<'EOF'
لیست قیمت‌ساز — نسخهٔ پرتابل (Portable)
نسخه: 1.7.0 (مدیریت کامل سرور از رابط گرافیکی + Wizard راه‌اندازی + اصلاح Uninstaller)

▌این چیست؟
برنامهٔ ساخت «لیست قیمت» آفلاین برای کسب‌وکارهای ایرانی — بدون نیاز به
اینترنت، نصب یا حساب کاربری. کل اطلاعات شما داخل همین پوشه ذخیره می‌شود.

▌راه‌اندازی
  ۱. فایل ListGheimat.exe را دوبار کلیک کنید.
  ۲. مرورگر پیش‌فرض خودکار باز می‌شود و برنامه اجرا می‌شود.
  ۳. همان اولین اجرا، پوشهٔ Data کنار برنامه ساخته می‌شود.
  ۴. آموزش اولین اجرا خودکار باز می‌شود؛ راهنمای کامل (۲۲ موضوع) از دکمهٔ «راهنما».

▌اجرای خودکار با ورود به ویندوز (جدید در 1.5.0)
از داخل برنامه، تب «شرکت و تنظیمات» → کارت «داده‌های پرتابل» → کلید
«اجرای خودکار با ورود به ویندوز».

▌نسخهٔ نصبی ویندوز (جدید در 1.5.0)
بستهٔ ListGheimat-Setup از Release پروژه: بدون دسترسی مدیر در پروفایل کاربری
نصب می‌شود، میان‌بر دسکتاپ/استارت‌منو می‌سازد، نصب نسخهٔ جدید داده‌ها را حفظ
می‌کند و حذفش هم به‌طور پیش‌فرض Data را نگه می‌دارد. برای منتقل‌کردن دادهٔ
این نسخهٔ پرتابل به نسخهٔ نصبی:
  ListGheimat.exe --import-data "…\\مسیر\\Portable\\Data"

▌اطلاعات من کجاست؟
همه‌چیز در پوشهٔ Data کنار برنامه (نه در مرورگر، نه در جای دیگری):
  Data/database/list-gheimat.db   ← پایگاه دادهٔ SQLite (محصولات/دسته‌ها/تنظیمات)
  Data/images/…                   ← عکس‌های محصولات و لوگو (فایل‌های واقعی)
  Data/backups/…                  ← پشتیبان‌های ZIP که برنامه می‌سازد
  Data/exports/…                  ← خروجی‌های PDF/Excel/PowerPoint
  Data/logs/engine.log            ← لاگ کامل چرخهٔ حیات موتور

▌انتقال به سیستم/فلش دیگر
کل پوشهٔ ListGheimat را کپی کنید — برنامه و همهٔ اطلاعات با هم منتقل می‌شوند.
(از داخل برنامه هم می‌توانید «پشتیبان کامل (ZIP)» بگیرید و در هر نسخهٔ
دیگری از برنامه «بازیابی کامل» کنید.)

▌نکته‌های مهم
  • پوشه را داخل Program Files نگذارید (نیاز به دسترسی نوشتن دارد)؛
    مثلاً روی دسکتاپ، درایو D: یا یک فلش USB قرارش دهید.
  • برنامه هیچ اتصالی به اینترنت ندارد و فقط روی رایانهٔ خود شما کار می‌کند.
  • اگر ListGheimat.exe دوبار اجرا شود، فقط یک پنجرهٔ جدید از همان برنامه
    باز می‌شود (داده‌تان هرگز دو نسخه‌ای نمی‌شود).
  • بستن تب/پنجرهٔ مرورگر، برنامه را خاموش نمی‌کند — موتور روشن می‌ماند و
    در ویندوز آیکونش کنار ساعت می‌نشیند (کلیک چپ: باز کردن برنامه،
    راست‌کلیک: «خروج کامل» یا از خط فرمان: ListGheimat.exe --exit).
  • اگر موتور بسته/کرش شود، خودکار با همان آدرس (پورت پایدار 47699)
    برمی‌گردد و صفحهٔ باز خودش دوباره وصل می‌شود.
  • حذف کامل برنامه = حذف همین پوشه. هیچ ردپایی جای دیگری نمی‌گذارد.

▌اگر پیام خطای پایگاه داده دیدید
داده‌هایتان حذف نشده. از داخل برنامه روی پشتیبان‌های ZIP «بازیابی کامل»
بزنید، یا از خط فرمان:
  ListGheimat.exe --restore "Data\backups\listgheimat-backup-….zip"

— ساخته‌شده با List Gheimat (github.com/P3D4AM/list-gheimat)
EOF
cp "$DIST/ListGheimat-Portable-win64/ListGheimat/README.txt" \
   "$DIST/ListGheimat-Portable-linux64/ListGheimat/README.txt"

step '۶) بسته‌بندی ZIP'
for plat in win64 linux64; do
  (cd "$DIST/ListGheimat-Portable-$plat" && rm -f "../ListGheimat-Portable-$plat-v$APPVER.zip" \
    && zip -qr "../ListGheimat-Portable-$plat-v$APPVER.zip" .)
done

step '۷) گزارش حجم'
ls -la "$DIST/ListGheimat-Portable-win64/ListGheimat/" | awk '{print $5, $9}'
du -sh "$DIST"/*.zip "$DIST/list-gheimat.html" || true

echo
echo "✅ ساخت Portable کامل شد — خروجی در dist/"
