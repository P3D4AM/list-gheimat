#!/usr/bin/env bash
# build_server.sh — بستهٔ استقرار سرور VISTORA (بخش ۱۳ مأموریت + هویت v2)
#
# خروجی:
#   dist/VISTORA-Server-win64-v<VER>.zip   — ویندوز: EXE + run-server.cmd + سرویس (sc) + مستندات
#   dist/VISTORA-Server-linux64-v<VER>.zip — لینوکس: باینری + واحد systemd + راهنما
#
# خودبسنده: همان موتور خالص Go؛ بدون Node/Docker/دیتابیس جداگانه.
# پیش‌نیاز: tools/build_portable.sh اجرا شده باشد (باینری‌های VISTORA موجودند).
#
# توجه: بستهٔ سرور برای استقرار سرورِ شبکهٔ محلی است؛ مسیر اصلی کاربر عادی
# همان VISTORA-Setup است که همهٔ حالت‌ها را در همان برنامه دارد.
set -euo pipefail
cd "$(dirname "$0")/.."
REPO="$(pwd)"
GO_BIN="${GO_BIN:-go}"
APPVER="${LG_APPVER:-2.0.0}"
DIST="$REPO/dist"

step() { echo; echo "════════ $1 ════════"; }

[ -f "$DIST/VISTORA-Portable-win64/VISTORA/VISTORA.exe" ] || {
  echo "خطا: ابتدا tools/build_portable.sh را اجرا کنید." >&2; exit 1; }

write_readme() {
cat > "$1" <<EOF
ویستورا (VISTORA) — بستهٔ سرور (Server) نسخهٔ $APPVER
======================================================

سرور چندکاربرهٔ شبکهٔ محلی: یک‌بار روی یک رایانهٔ سرور اجرا می‌شود و
کاربران از مرورگر (بدون نصب) با حساب‌های جداگانه و مجوزهای قابل تنظیم
به داده‌های مشترک دسترسی دارند.

راه‌اندازی سریع (بدون خط فرمان):
  1) این پوشه را در مسیری قابل‌نوشتن قرار دهید (نه Program Files).
  2) فایل «run-server.cmd» را دوبار کلیک کنید — سرور با ترِی و مرورگر
     بالا می‌آید (دوبار کلیک خود EXE = حالت تک‌کاربره Local است؛
     run-server.cmd همان EXE را با پرچم --server-gui اجرا می‌کند).
  3) در اولین اجرا، «ویزارد راه‌اندازی» خودکار در مرورگر باز می‌شود:
     ساخت اولین مدیر کل ← تنظیم شبکه و پورت ← نمایش نشانی کلاینت‌ها.
  4) مدیر کل از «مدیریت ← سرور و شبکه» اشتراک‌گذاری را فعال و نشانی را
     به کلاینت‌ها می‌دهد؛ کاربران را از «مدیریت ← کاربران» می‌سازد.

اجرای دائمی:
  ویندوز  → از داخل برنامه: «مدیریت ← سرور و شبکه ← سرویس ویندوز ← نصب سرویس»
            (سرویس واقعی SCM؛ فقط همان عملیات تأیید مدیر ویندوز می‌گیرد)
            معادل CLI برای اتوماسیون: VISTORA --service-op install --data <مسیر>
  لینوکس  → فایل vistora.service (systemd)

عیب‌یابی پیشرفته (CLI — مسیر اصلی استفاده نیست):
  VISTORA --setup-server    ← تولید توکن راه‌اندازی (سرور بدون نمایشگر)
  VISTORA --server          ← اجرای Headless

مستندات کامل: docs/SERVER-DEPLOYMENT.md و docs/NETWORK-SECURITY.md
(نسخهٔ همراه متن داخل همین ZIP در پوشهٔ docs/)

نکته‌های امنیتی مهم:
  • پیش‌فرض فقط Loopback؛ فعال‌سازی شبکه با تصمیم مدیر کل است.
  • برای HTTPS گواهی PEM تنظیم کنید (server.json → tlsCertFile/tlsKeyFile).
  • فایروال را فقط برای زیرشبکهٔ محلی باز کنید.
  • اینترنت عمومی: از VPN استفاده کنید؛ سرویس برای شبکهٔ محلی است.
EOF
}

# (رفع شکاف مستندات/کد v1.7.0): دوبار کلیک EXE حالت Local بود؛ راهنما از
# کاربر «دوبار کلیک» خواسته بود که سرور را بالا نمی‌آورد. راه‌حل ریشه‌ای:
# لانچر صریح با --server-gui.
write_win_launcher() {
cat > "$1" <<'EOF'
@echo off
REM ویستورا — اجرای حالت سرور گرافیکی (همان EXE با پرچم سرور)
setlocal
set DIR=%~dp0
start "" "%DIR%VISTORA.exe" --server-gui --data "%DIR%Data"
endlocal
EOF
}

write_win_service() {
cat > "$1" <<'EOF'
@echo off
REM نصب VISTORA به‌عنوان «سرویس واقعی ویندوز»
REM (موتور پروتکل Service Control Manager را پیاده می‌کند؛ یعنی پاسخ صحیح به
REM  Start/Stop/Shutdown، خاموشی Graceful و Recovery پس از خرابی.
REM  توصیه: از داخل برنامه «مدیریت ← سرور و شبکه ← سرویس ویندوز ← نصب سرویس» —
REM  این فایل فقط برای اتوماسیون است و باید Administrator اجرا شود.)
set SRVDIR=%~dp0
set EXE=%SRVDIR%VISTORA.exe

sc create VISTORA binPath= "%EXE% --server --data %SRVDIR%Data" start= auto DisplayName= "VISTORA Server"
sc description VISTORA "VISTORA Server - local network price list & catalog (real Windows service)"
REM بازیابی خودکار پس از خرابی: ۶۰ ثانیه بعد از Stop غیرعادی، دوباره بالا بیا
sc failure VISTORA reset= 86400 actions= restart/60000/restart/60000/restart/60000

echo.
echo سرویس ساخته شد. شروع:
sc start VISTORA
echo.
echo مدیریت سرویس:
echo   توقف/شروع:   sc stop VISTORA    ^|^|    sc start VISTORA
echo   وضعیت:       sc query VISTORA
echo   حذف سرویس:   sc stop VISTORA ^&^& sc delete VISTORA
echo.
echo لاگ سرویس: Event Viewer (Application) + %SRVDIR%Data\logs\engine.log
echo نکته: حساب سرویس پیش‌فرض LocalSystem است. برای محدودکردن، از
echo       «سرویس‌ها → VISTORA → Log On» یک حساب اختصاصی با دسترسی
echo       نوشتن فقط روی %SRVDIR%Data بدهید.
pause
EOF
}

write_systemd() {
cat > "$1" <<'EOF'
# ویستورا (VISTORA) — واحد systemd (کاربر اختصاصی غیر root)
# نصب: sudo cp vistora.service /etc/systemd/system/ && sudo systemctl daemon-reload
#       sudo useradd -r -s /usr/sbin/nologin vistora
#       sudo mkdir -p /var/lib/vistora/Data && sudo chown -R vistora:vistora /var/lib/vistora
#       sudo systemctl enable --now vistora
[Unit]
Description=VISTORA Server (price list & catalog studio)
After=network.target

[Service]
Type=simple
User=vistora
WorkingDirectory=/srv/vistora
ExecStart=/srv/vistora/VISTORA --server --data /var/lib/vistora/Data
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ReadWritePaths=/var/lib/vistora

[Install]
WantedBy=multi-user.target
EOF
}

for plat in win64 linux64; do
  step "۱) بستهٔ سرور $plat"
  SRV="$DIST/VISTORA-Server-$plat"
  rm -rf "$SRV"; mkdir -p "$SRV/docs"
  if [ "$plat" = "win64" ]; then
    cp "$DIST/VISTORA-Portable-win64/VISTORA/VISTORA.exe" "$SRV/"
    write_win_launcher "$SRV/run-server.cmd"
    write_win_service "$SRV/install-service.bat"
  else
    cp "$DIST/VISTORA-Portable-linux64/VISTORA/VISTORA" "$SRV/"
    chmod +x "$SRV/VISTORA"
    write_systemd "$SRV/vistora.service"
  fi
  write_readme "$SRV/README.txt"
  cp docs/SERVER-DEPLOYMENT.md docs/NETWORK-SECURITY.md docs/AUTHENTICATION.md docs/ROLE-PERMISSIONS.md "$SRV/docs/"
  (cd "$DIST" && rm -f "VISTORA-Server-$plat-v$APPVER.zip" && zip -qr "VISTORA-Server-$plat-v$APPVER.zip" "VISTORA-Server-$plat")
  echo "OK: dist/VISTORA-Server-$plat-v$APPVER.zip"
done

step '۲) گزارش'
ls -la "$DIST"/VISTORA-Server-*-v"$APPVER".zip | awk '{print $5" bytes  "$9}'
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$DIST" && sha256sum VISTORA-Server-*-v"$APPVER".zip)
fi
echo
echo "✅ بسته‌های سرور ساخته شدند — بدون Docker/Node/دیتابیس جداگانه."
