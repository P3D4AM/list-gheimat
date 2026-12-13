#!/usr/bin/env bash
# build_portable.sh — ساخت کامل بستهٔ Portable «VISTORA» (فاز ۲ مأموریت + هویت v2)
#
# خروجی‌ها (زیر dist/):
#   vistora.html                          — محصول تک‌فایلی مستقل (حالت LocalStorage)
#   VISTORA-Portable-win64/VISTORA/VISTORA.exe  — پکیج پرتابل ویندوز (با آیکون/VersionInfo)
#   VISTORA-Portable-win64.zip
#   VISTORA-Portable-linux64/…            — همان پکیج برای تست مسیر لینوکس
#   VISTORA-Portable-linux64.zip
#
# پیش‌نیازها: python3، Go ≥ 1.27 (CGO لازم نیست — SQLite خالص Go است)، go-winres
#   (آیکون/متادیتا EXE — tools/make_syso.sh خودش پیام نصب می‌دهد)
#   GO_BIN=/path/to/go tools/build_portable.sh   (پیش‌فرض: go از PATH)
set -euo pipefail
cd "$(dirname "$0")/.."
REPO="$(pwd)"
GO_BIN="${GO_BIN:-go}"
APPVER="${LG_APPVER:-2.0.0}"
DIST="$REPO/dist"
ENGINE="$REPO/engine"

step() { echo; echo "════════ $1 ════════"; }

command -v "$GO_BIN" >/dev/null 2>&1 || { echo "خطا: Go پیدا نشد. GO_BIN را ست کنید." >&2; exit 1; }
"$GO_BIN" version

# پایتون: در ویندوز/Git Bash فقط python وجود دارد
PY_BIN="${PY_BIN:-$(command -v python3 2>/dev/null || command -v python 2>/dev/null || true)}"
[ -n "$PY_BIN" ] || { echo "خطا: python پیدا نشد." >&2; exit 1; }

step '۱) ساخت UI موتور (HTML تک‌فایل حالت engine — درون باینری)'
"$PY_BIN" tools/build_app.py --mode engine "$ENGINE/ui_embed/app.html"

step '۲) ساخت محصول تک‌فایلی مستقل (حالت LocalStorage)'
"$PY_BIN" tools/build_app.py "$DIST/vistora.html"

step '۳) منابع ویندوزی EXE (آیکون VISTORA + VersionInfo + Manifest)'
GO_BIN="$GO_BIN" tools/make_syso.sh "$APPVER"

step '۴) کامپایل موتور — ویندوز ۶۴بیتی (بدون CGO؛ GUI بدون پنجرهٔ کنسول)'
mkdir -p "$DIST"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "$GO_BIN" build \
  -C "$ENGINE" -tags embed_ui -trimpath -ldflags "-s -w -H=windowsgui -X main.EngineVersion=$APPVER" \
  -o "$DIST/VISTORA-Portable-win64/VISTORA/VISTORA.exe" \
  .

step '۵) کامپایل موتور — لینوکس ۶۴بیتی (برای تست‌های خودکار مسیر)'
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$GO_BIN" build \
  -C "$ENGINE" -tags embed_ui -trimpath -ldflags "-s -w -X main.EngineVersion=$APPVER" \
  -o "$DIST/VISTORA-Portable-linux64/VISTORA/VISTORA" \
  .

step '۶) README داخل پکیج (فارسی)'
cat > "$DIST/VISTORA-Portable-win64/VISTORA/README.txt" <<EOF
ویستورا (VISTORA) — استودیوی محصول و کاتالوگ | نسخهٔ $APPVER (Portable)

▌این چیست؟
برنامهٔ آفلاین ساخت «لیست قیمت و کاتالوگ» — بدون نیاز به اینترنت، نصب یا
حساب کاربری. کل اطلاعات شما داخل همین پوشه ذخیره می‌شود.
نسخهٔ پیشنهادی برای نصب استاندارد ویندوز: VISTORA-Setup (از Release پروژه).

▌راه‌اندازی
  ۱. فایل VISTORA.exe را دوبار کلیک کنید.
  ۲. مرورگر پیش‌فرض خودکار باز می‌شود و برنامه اجرا می‌شود.
  ۳. همان اولین اجرا، پوشهٔ Data کنار برنامه ساخته می‌شود.
  ۴. آموزش اولین اجرا خودکار باز می‌شود؛ راهنمای کامل از دکمهٔ «راهنما».

▌حالت سرور چندکاربره (همان یک EXE)
  VISTORA.exe --server-gui   ← سرور شبکهٔ محلی + ترِی + مرورگر + ویزارد راه‌اندازی
  VISTORA.exe --server       ← سرور Headless (بدون مرورگر)
  مستندات: docs/SERVER-DEPLOYMENT.md

▌اطلاعات من کجاست؟
همه‌چیز در پوشهٔ Data کنار برنامه (نه در مرورگر، نه در جای دیگری):
  Data/database/list-gheimat.db   ← پایگاه دادهٔ SQLite (محصولات/دسته‌ها/تنظیمات)
  Data/images/…                   ← عکس‌های محصولات و لوگو (فایل‌های واقعی)
  Data/backups/…                  ← پشتیبان‌های ZIP که برنامه می‌سازد
  Data/exports/…                  ← خروجی‌های PDF/Excel/PowerPoint
  Data/logs/engine.log            ← لاگ کامل چرخهٔ حیات موتور

▌انتقال به سیستم/فلش دیگر
کل پوشهٔ VISTORA را کپی کنید — برنامه و همهٔ اطلاعات با هم منتقل می‌شوند.
(از داخل برنامه هم می‌توانید «پشتیبان کامل (ZIP)» بگیرید و در هر نسخهٔ
دیگری از برنامه «بازیابی کامل» کنید.)

▌نکته‌های مهم
  • پوشه را داخل Program Files نگذارید (نیاز به دسترسی نوشتن دارد).
  • برنامه هیچ اتصالی به اینترنت ندارد و فقط روی رایانهٔ خود شما کار می‌کند.
  • اگر VISTORA.exe دوبار اجرا شود، فقط یک نمونه باز می‌ماند (تک‌نمونه).
  • بستن تب/پنجرهٔ مرورگر، برنامه را خاموش نمی‌کند — موتور روشن می‌ماند و
    در ویندوز آیکونش کنار ساعت می‌نشیند (کلیک چپ: باز کردن برنامه،
    راست‌کلیک: «خروج کامل» یا از خط فرمان: VISTORA.exe --exit).
  • اگر موتور بسته/کرش شود، خودکار با همان آدرس (پورت پایدار 47699)
    برمی‌گردد و صفحهٔ باز خودش دوباره وصل می‌شود.
  • حذف کامل برنامه = حذف همین پوشه. هیچ ردپایی جای دیگری نمی‌گذارد.

▌اگر پیام خطای پایگاه داده دیدید
داده‌هایتان حذف نشده. از داخل برنامه روی پشتیبان‌های ZIP «بازیابی کامل»
بزنید، یا از خط فرمان:
  VISTORA.exe --restore "Data\backups\listgheimat-backup-….zip"

— ویستورا VISTORA (github.com/P3D4AM/list-gheimat)
EOF
cp "$DIST/VISTORA-Portable-win64/VISTORA/README.txt" \
   "$DIST/VISTORA-Portable-linux64/VISTORA/README.txt"

step '۷) بسته‌بندی ZIP (با پایتون — سازگار با ویندوز/Git Bash بدون zip)'
for plat in win64 linux64; do
  "$PY_BIN" - "$DIST/VISTORA-Portable-$plat" "$DIST/VISTORA-Portable-$plat-v$APPVER.zip" <<'PYEOF'
import sys, zipfile, pathlib
src, out = pathlib.Path(sys.argv[1]), sys.argv[2]
with zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED) as z:
    for p in sorted(src.rglob('*')):
        z.write(p, p.relative_to(src.parent).as_posix())
print('OK —', out)
PYEOF
done

step '۸) گزارش حجم'
ls -la "$DIST/VISTORA-Portable-win64/VISTORA/" | awk '{print $5, $9}'
du -sh "$DIST"/*.zip "$DIST/vistora.html" || true

echo
echo "✅ ساخت Portable کامل شد — خروجی در dist/"
