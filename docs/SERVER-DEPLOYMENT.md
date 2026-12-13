# استقرار سرور (Server Deployment)

راهنمای نصب List Gheimat روی یک رایانهٔ سرور در شبکهٔ محلی و اتصال کاربران از مرورگر — بدون نیاز به نصب هیچ نرم‌افزاری روی کلاینت‌ها.

> مطالعهٔ همراه: `docs/NETWORK-SECURITY.md` (امنیت شبکه/TLS/فایروال)، `docs/AUTHENTICATION.md` (ورود و حساب‌ها)، `docs/ROLE-PERMISSIONS.md` (نقش‌ها و مجوزها)

## ۱. سه حالت اجرا

| حالت | اجرا | محل داده | ورود کاربر |
|---|---|---|---|
| Portable | `ListGheimat.exe` (دوبار کلیک) | پوشهٔ `Data` کنار EXE | لازم نیست |
| Installer محلی | نصب با `ListGheimat-Setup` | `%LOCALAPPDATA%\ListGheimat\Data` | لازم نیست |
| **Server** | `ListGheimat --server` | `Data` کنار EXE سرور (یا با `--data <مسیر>`) | **اجباری** |

تغییر حالت، دادهٔ حالت‌های دیگر را حذف یا بازنویسی نمی‌کند؛ هر حالت Data خودش را می‌خواند.

## ۲. پیش‌نیازها

- ویندوز ۱۰/۱۱ x64 یا لینوکس x64 (باینری خودبسنده؛ **Node.js / Docker / دیتابیس جداگانه لازم نیست**)
- یک پوشهٔ قابل‌نوشتن برای برنامه + Data (مثلاً `D:\ListGheimat\` یا `/srv/listgheimat`)
- (اختیاری) گواهی TLS برای HTTPS

## ۳. نصب و راه‌اندازی گام‌به‌گام

### ۳.۱. آماده‌سازی پوشه

```text
D:\ListGheimat\
    ListGheimat.exe        ← از بستهٔ سرور (فایل واحد)
    Data\                  ← خودکار در اولین اجرا ساخته می‌شود
```

### ۳.۲. ساخت اولین مدیر کل (یک‌بارمصرف)

روی خود سرور:

```text
ListGheimat.exe --setup-server
```

یک **توکن راه‌اندازی یک‌بارمصرف** چاپ (و در `Data\settings\setup-token.txt` ذخیره) می‌شود. سپس:

1. سرور را اجرا کنید: `ListGheimat.exe --server`
2. در مرورگر (روی سرور): `http://127.0.0.1:47700/setup`
3. توکن + نام کاربری + رمز (حداقل ۱۲ کاراکتر) را وارد کنید.
4. مدیر کل ساخته می‌شود؛ توکن و فایل آن بلافاصله باطل می‌شوند.

> حساب پیش‌فرض (admin/admin) وجود ندارد و ساخت مدیر کل از بیرون شبکه بدون توکن ممکن نیست.

### ۳.۳. اجرای سرور

```text
ListGheimat.exe --server
```

سرور Headless اجرا می‌شود (بدون مرورگر/ترِی). پیش‌فرض فقط روی `127.0.0.1` گوش می‌دهد؛ برای دسترسی کاربران شبکه، مدیر کل باید **حالت شبکه را فعال** کند (بخش ۶).

### ۳.۴. فعال‌سازی دسترسی شبکه (مدیر کل)

از پنل «مدیریت ← وضعیت و تنظیمات سرور» (یا `PATCH /api/admin/server`):

- کلید «فعال‌سازی دسترسی شبکه» را روشن کنید و ذخیره کنید.
- سرور را ری‌استارت کنید (شنود `0.0.0.0:47700` = همهٔ کارت‌های شبکه).
- نشانی کلاینت‌ها: `http://<آدرس-IP-سرور>:47700` — مثلاً `http://192.168.1.220:47700`

پورت با `Data\settings\server.json` (کلید `port`) یا آرگومان `--server-port` قابل تغییر است.

### ۳.۵. اتصال کاربران

کاربر فقط در مرورگر نشانی سرور را باز می‌کند، صفحهٔ ورود می‌بیند و پس از ورود، رابط کامل برنامه با مجوزهای همان کاربر بارگذاری می‌شود. نصب جداگانه روی کلاینت‌ها لازم نیست.

## ۴. اجرای دائمی (Service)

### ویندوز — Windows Service

```bat
sc create ListGheimat binPath= "D:\ListGheimat\ListGheimat.exe --server --data D:\ListGheimat\Data" start= auto DisplayName= "List Gheimat Server"
sc description ListGheimat "سرور لیست قیمت‌ساز — فقط شبکهٔ محلی"
sc failure ListGheimat reset= 86400 actions= restart/60000/restart/60000/restart/60000
```

- سرویس با حساب `LocalService` (محدود) اجرا می‌شود؛ فقط مطمئن شوید مجوز خواندن/نوشتن روی `D:\ListGheimat\Data` را دارد (یا از `icacls` برای اعطای دسترسی استفاده کنید).
- بازیابی پس از Crash با `sc failure` (بالا) تنظیم می‌شود.
- مدیریت: `sc stop ListGheimat` / `sc start ListGheimat` / حذف: `sc delete ListGheimat`
- برای اجرای خودکار با ورود ویندوز (به‌جای سرویس) می‌توانید میان‌بر در پوشهٔ Startup با آرگومان `--server` بگذارید.

### لینوکس — systemd

فایل `/etc/systemd/system/listgheimat.service`:

```ini
[Unit]
Description=List Gheimat Server
After=network.target

[Service]
Type=simple
User=listgheimat                      # کاربر اختصاصی غیر root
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
```

```bash
sudo useradd -r -s /usr/sbin/nologin listgheimat
sudo mkdir -p /var/lib/listgheimat/Data && sudo chown -R listgheimat:listgheimat /var/lib/listgheimat
sudo systemctl daemon-reload && sudo systemctl enable --now listgheimat
systemctl status listgheimat        # وضعیت
journalctl -u listgheimat -f        # لاگ (لاگ کامل در Data/logs/engine.log)
```

## ۵. محل داده‌های سرور

- پیش‌فرض: `Data` کنار EXE. برای جداکردن داده از برنامه (پیشنهادی):

  ```text
  ListGheimat.exe --server --data "C:\ProgramData\ListGheimat\Data"     (ویندوز)
  ListGheimat --server --data /var/lib/listgheimat/Data                 (لینوکس)
  ```

- پیکربندی سرور: `<Data>/settings/server.json`
- لاگ: `<Data>/logs/engine.log`
- پشتیبان‌ها: `<Data>/backups/`

> SQLite فقط روی دیسک محلی خود سرور نگه داشته می‌شود. قرار دادن پوشهٔ Data روی SMB/Network Share پشتیبانی نمی‌شود و ممنوع است.

## ۶. انتقال دادهٔ Portable به سرور

1. در نسخهٔ پرتابل، «پشتیبان کامل (ZIP)» بگیرید.
2. روی سرور با مدیر کل وارد شوید → «پشتیبان‌گیری» → «بازیابی کامل» و فایل ZIP را بدهید.
   (یا از خط فرمان: `ListGheimat --server --restore "<فایل.zip>"`)
3. بازیابی فقط روی فضای کاری خالی انجام می‌شود؛ Overwrite خودکار نمی‌شود و گزارش نتیجه داده می‌شود.

## ۷. عیب‌یابی

| نشانه | راه‌حل |
|---|---|
| کلاینت‌ها صفحه را نمی‌بینند | حالت شبکه فعال نیست؛ فایروال پورت را بسته؛ IP اشتباه |
| «راه‌اندازی ناقص» در مرورگر | هنوز مدیر کل ساخته نشده: `--setup-server` روی سرور |
| ورود با توکن رد می‌شود | توکن یک‌بارمصرف است؛ دوباره `--setup-server` (فقط وقتی مدیر کلی وجود ندارد) |
| پورت اشغال است | `server.json` → `port` را عوض و ری‌استارت کنید |
| نشست‌ها زود منقضی می‌شوند | `sessionIdleMinutes` / `sessionMaxHours` در `server.json` |

## سرویس واقعی ویندوز (مأموریت ۸ — v1.6.0)

از این نسخه، موتور **پروتکل Service Control Manager را پیاده می‌کند** (`golang.org/x/sys/windows/svc`):

- تشخیص اجرای سرویس از اجرای عادی (`--server` زیر `sc create` به‌طور خودکار حالت سرویس را می‌گیرد).
- پاسخ صحیح به **Start / Stop / Shutdown**؛ توقف = همان خاموشی تمیز مشترک (Signal / API Shutdown).
- **بازیابی پس از Crash**: با `sc failure` تنظیم Restart Policy کنید (اسکریپت `install-service.bat` این را از قبل انجام می‌دهد).
- گزارش‌ها در **Event Viewer (Application)** + `Data/logs/engine.log`.
- خاموشی Graceful با مهلت مشخص؛ دیتابیس فقط پس از پایان درخواست‌های در حال اجرا بسته می‌شود.

```text
نصب:    install-service.bat      (نیازمند Administrator)
شروع/توقف:  sc start ListGheimat   /   sc stop ListGheimat
وضعیت:  sc query ListGheimat
حذف:    sc stop ListGheimat && sc delete ListGheimat
```

> وضعیت تست: کامپایل و Build ویندوز ×64 تأیید شده؛ اجرای واقعی سرویس روی ویندوز در این نسخه **NOT VERIFIED** است (تست‌های خودکار این محیط لینوکسی است) — طبق چرخهٔ rc، پیش از پایدار روی ماشین ویندوزی واقعی بررسی شود.

## چرخهٔ عمر سرور (مأموریت ۸.۱)

- سه منبع خاموشی (سیگنال، API Shutdown با توکن قفل، خطای Listener) همه از یک گذرگاه مشترک (`requestExit` — یک‌بار) می‌گذرند؛ بسته‌شدن دوبارهٔ channel ناممکن است.
- خطای Serve → خروج واقعی فرایند (exit≠0)؛ نه انتظار بی‌پایان روی سیگنال. زیر SCM، خروج غیرصفر سیاست Restart را فعال می‌کند.
- **قفل انحصاری Data**: دومین سرور روی همان Data، حتی با پورت متفاوت، با خطا رد می‌شود (exit=3)؛ قفل با مرگ فرایند خودکار آزاد می‌شود.
- سقف‌های HTTP: Read 10m / Header 20s / Write 15m / Idle 2m / MaxHeader 32KB (فایل‌های بزرگ داخل ZIP با LimitReader محدودند).

## Backup / Restore در حالت سرور (مأموریت ۷)

- Backup فرمت ۲: دیتابیس + همهٔ فایل‌های مرجع‌دار + قالب‌های سفارشی + تنظیمات فایل‌محور (بدون فایل‌های حساس).
- Restore زیر **Maintenance Lock** انحصاری؛ درخواست‌های تغییردهندهٔ هم‌زمان `503` روشن می‌گیرند. پس از بازیابی همهٔ نشست‌ها باطل می‌شوند (ورود دوباره لازم است).
- شکست هر مرحله → بازگشت کامل وضعیت قبلی؛ پشتیبان «پیش از بازیابی» در `Data/backups` نگه داشته می‌شود.
