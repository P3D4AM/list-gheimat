# معماری Server-Only ویستورا (۳.۰)

## خلاصه

از نسخهٔ ۳.۰، ویستورا یک نرم‌افزار **سرور-محور** است:

- **یک نصب** روی یک رایانهٔ مرکزی (سرور) — با `VISTORA-Setup-win64.exe`
- **یک موتور** — سرویس ویندوز (یا سرور کنسولی برای عیب‌یابی)
- **یک دیتابیس و یک مخزن فایل** — همهٔ داده‌ها فقط روی سرور
- **همهٔ کاربران از مرورگر** — از جمله کاربرِ خودِ رایانهٔ سرور — با `http://<IP-سرور>:<پورت>`

حالت‌های Local / Portable / تک‌فایل مستقل (v1.x–2.1.4) به‌طور کامل حذف شده‌اند: نه موتور محلی، نه Supervisor/Tray، نه فعال‌سازی سرور از UI و نه Build استندالون.

## اجزا

| جزء | نقش |
|---|---|
| `VISTORA.exe` (سرویس ویندوز) | هستهٔ سرویس‌دهی: HTTP + SQLite + فایل‌ها + احراز هویت + RBAC + بکاپ |
| `engine/ui_embed/app.html` | رابط کاربری (تک‌فایل) که موتور در `/` سرو می‌کند |
| `<Data>/database/list-gheimat.db` | دیتابیس مرکزی (SQLite، WAL، اسکیمای v7) |
| `<Data>/images, documents, templates` | فایل‌های واقعی محصولات/اسناد/قالب‌ها |
| `<Data>/settings/server.json` | تنظیمات شبکه (enabled/listen/port/CIDR/TLS) |
| `<Data>/backups` | پشتیبان‌های ZIP + اسنپ‌شات‌های مهاجرت |

## حالت‌های اجرای موتور

| اجرا | رفتار |
|---|---|
| سرویس ویندوز (استاندارد) | `--server` زیر SCM؛ StartAutomatic؛ Recovery 3×restart@60s؛ مستقل از ورود کاربر |
| کنسولی (عیب‌یابی) | اجرای مستقیم `VISTORA.exe` — همان هسته، چسبیده به کنسول |
| `--open-ui` | خواندن server.json → بازکردن مرورگر روی نشانی سرور → خروج (میان‌بر دسکتاپ) |
| `--exit` | توقف تمیز نمونهٔ کنسولیِ در حال اجرا |
| یک‌بار‌اجراها | `--setup-server` / `--restore` / `--import-data` / `--verify-data` / `--service-op` / `--firewall-op` |

پرچم‌های `--serve`، `--server-gui`، `--autostarted`، `--idle-timeout`، `--restarts`، `--port`، `--no-browser` از ۲.x **منسوخ و بی‌اثر**‌اند (فقط برای سازگاری خطوط اجرای کهنه پذیرفته می‌شوند).

## امنیت شبکه

- پیش‌فرض شنود: `127.0.0.1:47700` (فقط خودِ سرور) — انتشار روی LAN فقط با «انتخاب آگاهانهٔ مدیر» از Wizard/پنل (`enabled=true` + `listen=0.0.0.0` یا IP شبکه).
- دیوار IP: درخواست فقط از Loopback + IPهای خصوصی (پیش‌فرض) یا CIDRهای تنظیم‌شده.
- ضد DNS-rebinding (Host allowlist) + هم‌مبدأ بودن Origin برای تغییردهنده‌ها.
- احراز هویت اجباری همهٔ کاربران (Argon2id + نشست سرور-محور + ابطال) + RBAC با ~۶۰ مجوز.
- Rate limiting: ورود (per-account/per-IP) + محدودساز عمومی per-IP روی APIها (Loopback معاف).
- HTTP در LAN مجاز است اما رمزنگاری نمی‌شود — برای اینترنت عمومی TLS/VPN الزامی است.

## مسیر داده

- `--data` → `install.marker` (نسبی/مطلق — فقط نصاب می‌نویسد) → `<exeDir>/Data`.
- تک‌نمونه: قفل `engine.guard` روی Data؛ اجرای دوم با پیام روشن رد می‌شود.

## مراجع

- `docs/VISTORA-3.0.0-SERVER-ONLY-AUDIT.md` — ممیزی معماری ۲.۱.۴ پیش از مهاجرت
- `docs/VISTORA-3.0.0-SERVER-ONLY-DESIGN.md` — طراحی مهاجرت
- `DATABASE-SCHEMA.md`، `AUTHENTICATION.md`، `ROLE-PERMISSIONS.md` — جزئیات داده و امنیت
