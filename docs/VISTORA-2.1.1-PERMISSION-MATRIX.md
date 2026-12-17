# VISTORA 2.1.1 — ماتریس کامل مجوزها

> مرجع: `engine/rbac.go` (کاتالوگ) · `engine/api.go` (فیلتر State و مجوز تفاضلی)
> · `engine/adminapi.go` (پنل مدیریت) · `src/app/modules/multiuser.js` (پنهان‌سازی UI)
> تاریخ: ۲۶ آذر ۱۴۰۵ · مأموریت 2.1.1 فاز ۱ + فاز ۲

## ۱. اصول

1. **Deny by Default** — بدون مجوز صریح هیچ عملی مجاز نیست.
2. **Backend مرجع است** — پنهان‌سازی UI فقط تجربهٔ کاربری است؛ هر Endpoint
   مجوز خودش را الزام می‌کند (`requirePerm`/`permGate`/بررسی درون‌هندلر).
3. **نمایش ≠ عملیات** — نمایش تب (`tabs.*`) و نمایش ردیف (`*.view` /
   `settings.output.view` / `data.demo.view` / …) از عملیات همان بخش مستقل‌اند.
4. **دیده‌نشده = محفوظ** — بخشی از State که کاربر مجوز دیدنش را ندارد در
   `GET /api/state` فیلتر می‌شود و در `PUT` به مقدار جاری بازگردانده می‌شود؛
   یعنی نه افشا می‌شود و نه ذخیرهٔ کامل State می‌تواند آن را بازنویسی کند.
5. **پنهان‌سازی، نه Disabled** — ردیف/گزینهٔ بدون مجوز دید اصلاً رندر
   نمی‌شود؛ Disabled فقط برای حالت «مشاهدهٔ بدون ویرایش» به کار می‌رود.

## ۲. جدول مجوزهای نمایش تب‌ها (فاز ۱)

| تب | مجوز نمایش | مجوز دید محتوا (GET state) | مجوز‌های عملیات نمونه |
|---|---|---|---|
| شرکت و تنظیمات | `tabs.company` | `company.view` + `settings.output.view` | `company.update` · `settings.output.update` · `data.demo.manage` · `backup.create` |
| دسته‌بندی‌ها | `tabs.categories` | `categories.view` | `categories.create/update/delete` |
| محصولات | `tabs.products` | `products.view` | `products.create/update/delete/images` |
| پیش‌نمایش و خروجی | `tabs.preview` | `pricelists.view` (قالب/تنظیمات قالب) | `pricelists.format` · `pricelists.publish` · `exports.*` |
| مدیریت | `tabs.admin` | — (هر زیربخش مجوز خودش) | به جدول §۵ |

- تب مدیریت فقط با `tabs.admin` **و** دست‌کم یک زیربخش مجاز نمایش داده می‌شود.
- `switchTab` بدون مجوز تب را رد می‌کند (`LG_AUTH.tabAllowed`) — دست‌کاری DOM
  پنل خالی می‌سازد؛ محتوا به‌هرحال از API با 403/فیلتر نمی‌آید.

## ۳. جدول ردیف‌های تب «شرکت و تنظیمات» (فاز ۲)

| کارت / ردیف | مجوز دید | مجوز عملیات | Backend |
|---|---|---|---|
| مشخصات شرکت (۱۰ فیلد + لوگو) | `company.view` | `company.update` | PUT تفاضلی: تغییر بخش شرکت ← `company.update` |
| تنظیمات خروجی — واحد پول و عنوان سند | `settings.output.view` | `settings.output.update` | PUT تفاضلی ریز: تغییر currency/docTitle ← `settings.output.update` |
| داده‌های نمونه — وضعیت | `data.demo.view` | — | — |
| داده‌های نمونه — «بازگرداندن دادهٔ نمونه» / «شروع از صفر» | `data.demo.view` | `data.demo.manage` | تغییر `meta.seeded` ← `data.demo.manage` (به‌علاوهٔ مجوز‌های محتوایی تفاضلی) |
| داده‌های پرتابل — کارت وضعیت | `data.portable.view` | — | — |
| پرتابل — «پشتیبان کامل (ZIP)» | `data.portable.view` | `backup.create` | `POST /api/backup` ← `backup.create` |
| پرتابل — «بازیابی کامل» | `data.portable.view` | `backup.restore` | `POST /api/restore` ← `backup.restore` (Maintenance Lock) |
| پرتابل — «حذف نسخهٔ مرورگری» | `data.portable.view` | `backup.restore` | حذف LocalStorage مرورگر خود کاربر (سمت کلاینت) |
| اجرای خودکار با ویندوز (کلید) | فقط حالت Local | `engine.autostart` | `PUT /api/prefs` در حالت سرور ممنوع است (مستقل از مجوز) |
| سرور و شبکه — «فعال‌سازی حالت سرور» | فقط حالت Local | `server.activation` | `POST /api/local/activate-server` فقط Loopback |

نوار بالای برنامه:

| گزینه | مجوز | Backend |
|---|---|---|
| پشتیبان‌گیری JSON | `products.export` | `GET /api/export/json` ← `products.export` (فیلتر بخش‌های بدون دید) |
| بازیابی JSON | `products.import` | مسیر مهاجرت/بازیابی با بررسی مجوز |
| تم روشن/تیره | — (تنظیم ظاهری شخصی) | LocalStorage مرورگر |
| راهنما | عمومی برای همهٔ کاربران واردشده | فاز ۳ — `docs/VISTORA-2.1.1-HELP-PERMISSION-MAPPING.md` |

## ۴. تب پیش‌نمایش و خروجی

| قابلیت | مجوز |
|---|---|
| پیش‌نمایش (رندر) | `pricelists.preview` |
| انتخاب تم/قالب‌بندی/چیدمان/پس‌زمینه/استودیوی تم | `pricelists.format` (PUT تفاضلی settings به‌جز خروجی) |
| انتشار | `pricelists.publish` |
| خروجی PDF / PNG / ZIP / Excel / PowerPoint / چاپ | `exports.pdf` · `exports.png` · `exports.zip` · `exports.excel` · `exports.pptx` · `exports.print` (هرکدام مستقل؛ تولید سمت کلاینت از دادهٔ مجاز) |

## ۵. زیربخش‌های تب مدیریت

| زیربخش | مجوز دید زیربخش | عملیات و مجوز |
|---|---|---|
| سرور و شبکه | `server.status` | تغییر شبکه/TLS/پورت ← `network.manage`؛ ری‌استارت/توقف ← `network.manage`؛ سرویس ویندوز/فایروال ← `network.manage` (Elevated) |
| کاربران | `users.view` | ایجاد `users.create` · ویرایش/حذف `users.update` · بازنشانی رمز `users.reset` · ابطال نشست `sessions.revoke` · فعال/غیرفعال `users.disable` |
| نقش‌ها و دسترسی‌ها | `roles.view` | ایجاد `roles.create` · ویرایش `roles.update` · حذف `roles.delete` |
| WhatsApp | `whatsapp.view` | اتصال/زمان‌بندی/ارسال `whatsapp.manage` |
| نشست‌ها | `sessions.view` | خاتمهٔ نشست `sessions.revoke` |
| گزارش فعالیت | `audit.view` | فقط خواندنی (CSV هم با `audit.view`) |

هر زیربخش فقط با مجوز خودش رندر می‌شود؛ داشتن یک مجوز مدیریتی بقیه را باز نمی‌کند.

## ۶. مجوزهای فضای کاری و پشتیبان

| عمل | مجوز |
|---|---|
| اولین ذخیرهٔ State (ایجاد فضای کاری مشترک) | `workspace.initialize` (یا مدیر کل) |
| مهاجرت LocalStorage روی Data تازه | `products.import` + `workspace.initialize` |
| فهرست/دانلود پشتیبان‌ها | `backup.view` / `backup.download` |
| بازیابی ZIP | `backup.restore` (Maintenance Lock؛ ابطال همهٔ نشست‌ها) |

## ۷. کاتالوگ کامل (۵۸ مجوز — ۶ گروه + گروه‌های تازه)

`workspace.initialize` ·
`categories.{view,create,update,delete}` ·
`products.{view,create,update,delete,images,import,export}` ·
`pricelists.{view,create,update,delete,format,preview,publish}` ·
`exports.{pdf,png,zip,excel,pptx,print}` ·
`company.{view,update}` ·
`backup.{view,create,download,restore}` ·
`users.{view,create,update,disable,reset}` ·
`sessions.{view,revoke}` ·
`roles.{view,create,update,delete}` ·
`audit.view` ·
`server.{status,update}` · `network.manage` ·
`whatsapp.{view,manage}` ·
**(تازه 2.1.1)** `tabs.{company,categories,products,preview,admin}` ·
`settings.output.{view,update}` ·
`data.demo.{view,manage}` · `data.portable.view` ·
`engine.autostart` · `server.activation`

مدیر کل: همهٔ مجوزها به‌طور پیش‌فرض و غیرقابل‌محدودسازی.

## ۸. نقش‌های پیش‌فرض و مهاجرت از 2.1.0

- **نصب تازه**: نقش «مدیر» همهٔ مجوزهای عملیاتی + همهٔ tabs.* (به‌جز
  network.manage/server.update)؛ نقش «کاربر» تب‌های چهارگانه + دید محتوا +
  `settings.output.view` + `data.demo.view` + `data.portable.view`.
- **ارتقا از 2.1.0 (مهاجرت v5)**: هر نقش فقط مجوز تازهٔ متناظر با مجوز
  فعلی‌اش می‌گیرد (مثل `tabs.company` برای دارندگان `company.view`)؛ حذف‌های
  عمدیِ مدیر در 2.1.0 بازنمی‌گردند. seed پیش‌فرض نقش‌های سیستمی از این پس
  «یک‌بارمصرف» است (`role_defaults_seeded:<id>`) — رفع باگ بازگشتِ بی‌صدا.
- SuperAdmin در مهاجرت، همهٔ مجوزهای تازه را می‌گیرد (id نقش مرجع است؛
  تغییرنام قدرت را تغییر نمی‌دهد).

## ۹. اعمال Backend — خلاصهٔ فنی

| مسیر | رفتار |
|---|---|
| `GET /api/state` | حداقل یک مجوز دید لازم است + فیلتر بخش‌ها: شرکت بدون `company.view`، دسته‌ها بدون `categories.view`، محصولات بدون `products.view`، تنظیمات قالب بدون `pricelists.view`، واحد پول/عنوان بدون `settings.output.view` |
| `PUT /api/state` | revision اتمیک؛ بخش‌های دیده‌نشده به مقدار جاری بازگردانده می‌شوند؛ سپس مجوز تفاضلی: محصولات `products.update` · دسته‌ها `categories.update` · شرکت `company.update` · خروجی `settings.output.update` · سایر تنظیمات `pricelists.format` · دادهٔ نمونه `data.demo.manage` |
| `GET /api/export/json` | همان فیلتر GET state |
| `/files/<rel>` | مجوز بر اساس بخش فایل |
| همهٔ `/api/admin/*` | مجوز اختصاصی هر Endpoint (جدول §۵) + Maintenance Lock برای تغییردهنده‌ها |
| تغییر نقش/مجوز/وضعیت کاربر | تراکنشی + ابطال نشست‌های مربوط → اعمال مجوز تازه در ورود بعدی |

## ۱۰. تست‌های پوشش‌دهنده

- Go: `TestPermMatrixCatalogKeys` · `TestPermMatrixMigrationFromV210` ·
  `TestDefaultRolePermsSeedOnce` · `TestStateSectionFilteringByViewPerms` ·
  `TestSettingsOutputPermSplit` · `TestDemoSeedRequiresManagePerm` ·
  `TestServerDiffBasedPermissions` (به‌روزشده با راستی‌آزمایی دیتابیس)
- مرورگر واقعی: `tests/server/test_perm_matrix_ui.py` (۳۴ سنجه) — پنهان‌سازی
  تب/کارت، مقاومت به دست‌کاری DOM، فیلتر API، زیربخش‌های مستقل مدیریت،
  اعمال تازه پس از تغییر نقش.
- پذیرش چندکاربره: `tests/server/test_server_multiuser.py` (۶۷ سنجه، شامل
  ماتریس مجوز API).
