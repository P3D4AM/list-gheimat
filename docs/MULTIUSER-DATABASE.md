# دیتابیس چندکاربره (Multiuser Database)

مرجع پیاده‌سازی: `engine/store.go` (Migration v3)، `engine/api.go` (Revision)، `engine/statediff.go`، `engine/auth.go` (نشست‌ها).

## ۱. مدل داده — Migration v3 (نسخه‌دار، idempotent، قابل تکرار)

جداول موجودیت کسب‌وکار (`products`, `categories`, `company`, `files`, `settings`, `meta`) دست‌نخورده مانده‌اند. جداول تازه:

```text
roles(id, name UNIQUE, is_system, description, created_at)
users(id, username UNIQUE COLLATE NOCASE, display_name, password_hash,
      role_id → roles, is_active, must_change_password,
      created_at, updated_at, created_by, last_login_at)
permissions(key PK, description)
role_permissions(role_id, permission) PK(role_id, permission)
user_permission_overrides(user_id, permission, allowed) PK(user_id, permission)
sessions(id, user_id, token_hash UNIQUE, created_at, last_seen_at,
         expires_at, revoked_at, ip, user_agent)
audit_logs(id AUTOINCREMENT, user_id, username, action, entity, entity_id,
           at, ip, result, details)
system_settings(key, value)
schema_migrations(version PK, name, applied_at)  ← از v1
```

- اجرای مهاجرت‌ها تراکنشی و بر پایهٔ `MAX(version)` تکرارپذیر است؛ دیتابیس‌های قدیمی (v1/v2) در اولین اجرا بدون دست‌زدن به داده‌ها ارتقا می‌یابند.
- شناسهٔ کاربر همیشه سمت سرور ساخته می‌شود و از کلاینت پذیرفته نمی‌شود.
- داده‌های کسب‌وکار ایجادشده پیش از سیستم کاربری، با `created_by='legacy-system'` علامت می‌خورند و به مدیر کل تازه نسبت داده نمی‌شوند.
- مجوزهای نقش سیستمی مدیر کل در هر اجرا با کاتالوگ هم‌گام می‌شوند (idempotent).

## ۲. SQLite و پایداری

- SQLite فقط روی **دیسک محلی خود سرور** (قرار دادن روی SMB/Share ممنوع — بخش ۳.۳ مأموریت).
- DSN ثابت همهٔ اتصال‌ها: `busy_timeout(5000)` + `journal_mode(WAL)` + `synchronous(NORMAL)` + `foreign_keys(ON)`.
- همهٔ تغییرات مهم در **Transaction** (SaveState تراکنشی است؛ شکست = Rollback کامل).
- کنترل تعداد اتصال: یک `sql.DB` مشترک با محدودیت داخلی درایور modernc (خالص Go؛ بدون CGO).
- صحت‌سنجی مستقل: `--verify-data` با `PRAGMA integrity_check` در حالت فقط-خواندنی (`query_only`) — توسط نصاب بعد از مهاجرت/ارتقا استفاده می‌شود.
- Backup سازگار با دیتابیس در حال اجرا (ZIP شامل دیتابیس + Manifest + Hash فایل‌ها — `engine/backup.go`).

## ۳. کنترل هم‌زمانی (بخش ۷.۲ — جلوگیری از Lost Update)

چون UI با «کل State» کار می‌کند، دو سازوکار مکمل:

1. **Revision (Optimistic Concurrency):**
   - هر ذخیرهٔ موفق، `meta.state_revision` را یک واحد بالا می‌برد.
   - `GET /api/state` همیشه `revision` فعلی را برمی‌گرداند؛ UI آن را نگه می‌دارد.
   - در حالت سرور، `PUT /api/state` **بدون revision رد** می‌شود و با revision کهنه **409 Conflict** + آخرین revision برمی‌گرداند.
   - UI دیالوگ «بارگذاری آخرین نسخه / ذخیرهٔ دوباره» نشان می‌دهد؛ هیچ ذخیرهٔ کورکورانه‌ای تغییرات دیگری را بازنویسی نمی‌کند.

2. **مجوز تفاضلی:** ذخیرهٔ کامل فقط بخش‌هایی را می‌پذیرد که کاربر مجوزش را دارد (ببین `docs/ROLE-PERMISSIONS.md` §۵).

هر دو سمت سرور اعمال می‌شوند؛ تست‌ها در `engine/server_test.go` (تعارض نسخه، مجوز تفاضلی) این رفتار را قفل کرده‌اند.

## ۴. ظرفیت و هم‌زمانی (بخش ۱۲)

- هدف نسخه: **۱۰ کاربر هم‌زمان** روی شبکهٔ محلی + تست فشار ۲۵ کاربر مجازی.
- HTTP سرور با `ReadHeaderTimeout`؛ هر درخواست در goroutine خودش (مدل استاندارد net/http).
- عملیات سنگین خروجی (PDF/PNG/PPTX) در **مرورگر کلاینت** اجرا می‌شود و بار سرور را نمی‌گیرد؛ خروجی‌های سمت سرور (JSON/Backup) سبک و تراکنشی‌اند.
- WAL Mode اجازهٔ خواندن‌های موازی حین نوشتن را می‌دهد؛ Busy Timeout ۵ ثانیه ناسازگاری‌های گذرا را حل می‌کند.

## ۵. گزارش فعالیت (Audit Log)

۱۷+ نوع رخداد ثبت می‌شود: ورود موفق/ناموفق/قفل، خروج، تغییر رمز، ساخت/ویرایش/حذف کاربر، تغییر نقش/مجوز، غیرفعال‌سازی، بازنشانی رمز، ساخت مدیر کل، ذخیرهٔ State، مجوز ردشده، خاتمهٔ نشست، تغییر تنظیمات سرور.
هر رکورد: کاربر/نام کاربری/عملیات/موجودیت/زمان/IP/نتیجه/خلاصهٔ غیرحساس. رمز، توکن و Cookie هرگز ثبت نمی‌شوند. Audit فقط از مسیر مدیریتی با مجوز `audit.view` قابل مشاهده است.
