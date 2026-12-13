#!/usr/bin/env bash
# build_server.sh — بستهٔ استقرار سرور List Gheimat (بخش ۱۳ مأموریت)
#
# خروجی:
#   dist/ListGheimat-Server-win64-v<VER>.zip   — ویندوز: EXE + systemd معادل ویندوزی (sc) + مستندات
#   dist/ListGheimat-Server-linux64-v<VER>.zip — لینوکس: باینری + واحد systemd + راهنما
#
# خودبسنده: همان موتور خالص Go؛ بدون Node/Docker/دیتابیس جداگانه.
# پیش‌نیاز: tools/build_portable.sh اجرا شده باشد (باینری‌ها موجودند).
set -euo pipefail
cd "$(dirname "$0")/.."
REPO="$(pwd)"
GO_BIN="${GO_BIN:-go}"
APPVER="${LG_APPVER:-1.7.0}"
DIST="$REPO/dist"
PORTABLE="$REPO/dist/ListGheimat-Portable"

command -v "$GO_BIN" >/dev/null 2>&1 || { echo "خطا: Go پیدا نشد. GO_BIN را ست کنید." >&2; exit 1; }

step() { echo; echo "════════ $1 ════════"; }

[ -f "$DIST/ListGheimat-Portable-win64/ListGheimat/ListGheimat.exe" ] || {
  echo "خطا: ابتدا tools/build_portable.sh را اجرا کنید." >&2; exit 1; }

write_readme() {
cat > "$1" <<EOF
لیست قیمت‌ساز — بستهٔ سرور (Server) نسخهٔ $APPVER
================================================

سرور چندکاربرهٔ شبکهٔ محلی: یک‌بار روی یک رایانهٔ سرور اجرا می‌شود و
کاربران از مرورگر (بدون نصب) با حساب‌های جداگانه و مجوزهای قابل تنظیم
به داده‌های مشترک دسترسی دارند.

راه‌اندازی سریع (بدون خط فرمان — v1.7.0):
  1) این پوشه را در مسیری قابل‌نوشتن قرار دهید (نه Program Files).
  2) فایل ListGheimat(.exe) را باز کنید (دوبار کلیک) — حالت گرافیکی سرور.
  3) در اولین اجرا، «ویزارد راه‌اندازی» خودکار در مرورگر باز می‌شود:
     ساخت اولین مدیر کل ← تنظیم شبکه و پورت ← نمایش نشانی کلاینت‌ها.
  4) مدیر کل از «مدیریت ← سرور و شبکه» اشتراک‌گذاری را فعال و نشانی را
     به کلاینت‌ها می‌دهد؛ کاربران را از «مدیریت ← کاربران» می‌سازد.

اجرای دائمی:
  ویندوز  → از داخل برنامه: «مدیریت ← سرور و شبکه ← سرویس ویندوز ← نصب سرویس»
            (سرویس واقعی SCM؛ فقط همان عملیات تأیید مدیر ویندوز می‌گیرد)
            معادل CLI برای اتوماسیون: ListGheimat --service-op install --data <مسیر>
  لینوکس  → فایل listgheimat.service (systemd)

عیب‌یابی پیشرفته (CLI — مسیر اصلی استفاده نیست):
  ListGheimat --setup-server    ← تولید توکن راه‌اندازی (سرور بدون نمایشگر)
  ListGheimat --server         ← اجرای Headless

مستندات کامل: docs/SERVER-DEPLOYMENT.md و docs/NETWORK-SECURITY.md
(نسخهٔ همراه متن داخل همین ZIP در پوشهٔ docs/)

نکته‌های امنیتی مهم:
  • پیش‌فرض فقط Loopback؛ فعال‌سازی شبکه با تصمیم مدیر کل است.
  • برای HTTPS گواهی PEM تنظیم کنید (server.json → tlsCertFile/tlsKeyFile).
  • فایروال را فقط برای زیرشبکهٔ محلی باز کنید.
  • اینترنت عمومی: از VPN استفاده کنید؛ سرویس برای شبکهٔ محلی است.
EOF
}

write_win_service() {
cat > "$1" <<'EOF'
@echo off
REM نصب List Gheimat به‌عنوان «سرویس واقعی ویندوز»
REM (مأموریت ۸ — v1.6.0: موتور پروتکل Service Control Manager را پیاده می‌کند؛
REM  یعنی پاسخ صحیح به Start/Stop/Shutdown، خاموشی Graceful و Recovery پس از خرابی.
REM  این فایل را به‌صورت Administrator اجرا کنید.)
set SRVDIR=%~dp0
set EXE=%SRVDIR%ListGheimat.exe

sc create ListGheimat binPath= "%EXE% --server --data %SRVDIR%Data" start= auto DisplayName= "List Gheimat Server"
sc description ListGheimat "List Gheimat Server - local network price list (real Windows service)"
REM بازیابی خودکار پس از خرابی: ۶۰ ثانیه بعد از Stop غیرعادی، دوباره بالا بیا
sc failure ListGheimat reset= 86400 actions= restart/60000/restart/60000/restart/60000

echo.
echo سرویس ساخته شد. شروع:
sc start ListGheimat
echo.
echo مدیریت سرویس:
echo   توقف/شروع:   sc stop ListGheimat    ^|^|    sc start ListGheimat
echo   وضعیت:       sc query ListGheimat
echo   حذف سرویس:   sc stop ListGheimat ^&^& sc delete ListGheimat
echo.
echo لاگ سرویس: Event Viewer (Application) + %SRVDIR%Data\logs\engine.log
echo نکته: حساب سرویس پیش‌فرض LocalSystem است. برای محدودکردن، از
echo       «سرویس‌ها → ListGheimat → Log On» یک حساب اختصاصی با دسترسی
echo       نوشتن فقط روی %SRVDIR%Data بدهید.
pause
EOF
}

write_systemd() {
cat > "$1" <<'EOF'
# List Gheimat — واحد systemd (کاربر اختصاصی غیر root)
# نصب: sudo cp listgheimat.service /etc/systemd/system/ && sudo systemctl daemon-reload
#       sudo useradd -r -s /usr/sbin/nologin listgheimat
#       sudo mkdir -p /var/lib/listgheimat/Data && sudo chown -R listgheimat:listgheimat /var/lib/listgheimat
#       sudo systemctl enable --now listgheimat
[Unit]
Description=List Gheimat Server
After=network.target

[Service]
Type=simple
User=listgheimat
WorkingDirectory=/srv/listgheimat
ExecStart=/srv/listgheimat/ListGheimat --server --data /var/lib/listgheimat/Data
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ReadWritePaths=/var/lib/listgheimat

[Install]
WantedBy=multi-user.target
EOF
}

for plat in win64 linux64; do
  step "۱) بستهٔ سرور $plat"
  SRV="$DIST/ListGheimat-Server-$plat"
  rm -rf "$SRV"; mkdir -p "$SRV/docs"
  if [ "$plat" = "win64" ]; then
    cp "$DIST/ListGheimat-Portable-win64/ListGheimat/ListGheimat.exe" "$SRV/"
    write_win_service "$SRV/install-service.bat"
  else
    cp "$DIST/ListGheimat-Portable-linux64/ListGheimat/ListGheimat" "$SRV/"
    chmod +x "$SRV/ListGheimat"
    write_systemd "$SRV/listgheimat.service"
  fi
  write_readme "$SRV/README.txt"
  cp docs/SERVER-DEPLOYMENT.md docs/NETWORK-SECURITY.md docs/AUTHENTICATION.md docs/ROLE-PERMISSIONS.md "$SRV/docs/"
  (cd "$DIST" && rm -f "ListGheimat-Server-$plat-v$APPVER.zip" && zip -qr "ListGheimat-Server-$plat-v$APPVER.zip" "ListGheimat-Server-$plat")
  echo "OK: dist/ListGheimat-Server-$plat-v$APPVER.zip"
done

step '۲) گزارش'
ls -la "$DIST"/ListGheimat-Server-*-v"$APPVER".zip | awk '{print $5" bytes  "$9}'
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$DIST" && sha256sum ListGheimat-Server-*-v"$APPVER".zip)
fi
echo
echo "✅ بسته‌های سرور ساخته شدند — بدون Docker/Node/دیتابیس جداگانه."
