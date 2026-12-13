# نقش‌ها و مجوزها (Role-Based Access Control)

مرجع پیاده‌سازی: `engine/rbac.go` (کاتالوگ و محاسبهٔ مجوز مؤثر)، `engine/adminapi.go` (پنل مدیریت)، `src/app/modules/multiuser.js` (رابط کاربری).

## ۱. اصول

- **Deny by Default**: بدون مجوز صریح، هیچ عملی مجاز نیست.
- همهٔ بررسی‌ها در **Backend** انجام می‌شود (`requirePerm`/`permGate` + بررسی‌های درون هندلرها)؛ پنهان‌کردن دکمه/منو در UI فقط تجربهٔ کاربری است.
- نقش و مجوز فقط از **نشست احراز‌هویت‌شدهٔ سمت سرور** محاسبه می‌شود (`loadSessionUser` → `computeEffectivePerms`)؛ هر داده‌ای که کلاینت بفرستد (هدر نقش، شناسهٔ کاربر و…) بی‌اثر است.
- **SuperAdmin تنها نقش با همهٔ مجوزها و غیرقابل‌محدودسازی** است.

## ۲. نقش‌های سیستمی

| نقش | شناسه | شرح |
|---|---|---|
| مدیر کل | `role-superadmin` | همهٔ اختیارات؛ مدیریت کاربران/نقش‌ها/سرور/شبکه/TLS/Audit/Restore |
| مدیر | `role-admin` | مجوزهای قابل تنظیم توسط مدیر کل (پیش‌فرض: همهٔ عملیات محتوا + مدیریت کاربران عادی؛ بدون network.manage/server.update و بدون تغییر مدیران کل) |
| کاربر | `role-user` | دسترسی محدود (پیش‌فرض: مشاهده + پیش‌نمایش/انتشار + خروجی‌های متداول) |

مدیر کل می‌تواند **نقش‌های سفارشی** بسازد (مثلاً «اپراتور محصولات»، «مسئول قیمت‌گذاری»، «فقط مشاهده‌کننده») و مجوزهای هر نقش را در ماتریس پنل مدیریت فعال/غیرفعال کند. تغییر مجوزهای نقش، نشست‌های کاربران آن نقش را برای اعمال تازه باطل می‌کند.

## ۳. قواعد حفاظتی

- آخرین مدیر کل فعال قابل حذف/تنزل/غیرفعال‌سازی نیست.
- تغییر/ایجاد مدیر کل فقط به‌دست مدیر کل.
- نقش سیستمی قابل حذف نیست؛ نقش سفارشیِ در حال استفاده قابل حذف نیست.
- کاربر نمی‌تواند حساب خود را غیرفعال/حذف کند.
- رمز موقتِ بازنشانی فقط در پاسخ همان درخواست مدیریت نمایش داده می‌شود و در هیچ لاگی ثبت نمی‌شود.

## ۴. کاتالوگ مجوزها (۴۲ مجوز مستقل — بخش ۵.۲ مأموریت)

### دسته‌بندی‌ها
`categories.view` · `categories.create` · `categories.update` · `categories.delete`

### محصولات
`products.view` · `products.create` · `products.update` · `products.delete` · `products.images` · `products.import` · `products.export`

### لیست‌های قیمت
`pricelists.view` · `pricelists.create` · `pricelists.update` · `pricelists.delete` · `pricelists.format` · `pricelists.preview` · `pricelists.publish`

### خروجی‌ها (هر کدام مستقل)
`exports.pdf` · `exports.png` · `exports.zip` · `exports.excel` · `exports.pptx` · `exports.print`

### شرکت و تنظیمات
`company.view` · `company.update`

### پشتیبان‌گیری
`backup.view` · `backup.create` · `backup.download` · `backup.restore` (پیش‌فرض فقط مدیر کل)

### مدیریت کاربران و نشست‌ها
`users.view` · `users.create` · `users.update` · `users.disable` · `users.reset` · `sessions.view` · `sessions.revoke`

### مدیریت نقش‌ها
`roles.view` · `roles.create` · `roles.update` · `roles.delete`

### گزارش فعالیت
`audit.view`

### سرور
`server.status` · `server.update` · `network.manage` (پیش‌فرض فقط مدیر کل)

## ۵. اعمال مجوز روی ذخیرهٔ State (تفاضلی)

رابط کاربری با «کل State» کار می‌کند؛ سرور پیش از پذیرش ذخیره، **بخش‌های تغییر‌یافته** را با نسخهٔ جاری مقایسه می‌کند (`engine/statediff.go`) و برای هر بخشِ دست‌خورده مجوز متناسب را الزام می‌کند:

| تغییر | مجوز لازم |
|---|---|
| محصولات | `products.update` |
| دسته‌بندی‌ها | `categories.update` |
| اطلاعات شرکت | `company.update` |
| قالب/تم/تنظیمات ظاهری | `pricelists.format` |

بنابراین کاربری که فقط مجاز به تغییر قالب است، نمی‌تواند با یک «ذخیرهٔ کامل» اطلاعات شرکت یا محصولات دیگران را بازنویسی کند — حتی با ساخت دستی درخواست HTTP.

## ۶. نمونهٔ ماتریس پنل (بخش ۶.۳)

| بخش | مشاهده | ایجاد | ویرایش | حذف |
|---|---|---|---|---|
| محصولات | ✓ | ✓ | ✓ | ✕ |
| دسته‌بندی‌ها | ✓ | ✓ | ✓ | ✕ |
| لیست قیمت | ✓ | ✓ | ✓ | ✕ |
| تنظیمات شرکت | ✓ | ✕ | ✕ | ✕ |
| Backup | ✓ | ✕ | ✕ | ✕ |

این ماتریس در پنل مدیریت با چک‌باکس برای هر نقش قابل ویرایش است.

## ۷. APIهای مدیریتی

| عمل | متد و مسیر | مجوز |
|---|---|---|
| فهرست کاربران (جست‌وجو/فیلتر نقش/وضعیت) | `GET /api/admin/users` | `users.view` |
| ایجاد کاربر | `POST /api/admin/users` | `users.create` |
| ویرایش کاربر (نام/نقش/فعال‌سازی/مجوزهای اختصاصی) | `PATCH /api/admin/users/<id>` | `users.update` |
| حذف کاربر | `DELETE /api/admin/users/<id>` | `users.update` |
| بازنشانی رمز (رمز موقت) | `POST /api/admin/users/<id>/reset-password` | `users.reset` |
| ابطال نشست‌های کاربر | `POST /api/admin/users/<id>/revoke-sessions` | `sessions.revoke` |
| فهرست نقش‌ها + مجوزها | `GET /api/admin/roles` | `roles.view` |
| ساخت/ویرایش/حذف نقش | `POST /api/admin/roles` ، `PATCH/DELETE /api/admin/roles/<id>` | `roles.*` |
| نشست‌های فعال سرور | `GET /api/admin/sessions` | `sessions.view` |
| خاتمهٔ نشست | `DELETE /api/admin/sessions/<id>` | `sessions.revoke` |
| گزارش فعالیت (فیلتر کاربر/عملیات/زمان) | `GET /api/admin/audit` | `audit.view` |
| وضعیت/تنظیمات سرور | `GET/PATCH /api/admin/server` | `server.status` / `network.manage` |

## ۸. محدودهٔ داده‌ها (نسخهٔ فعلی)

همهٔ کاربران مجاز، یک **فضای کاری مشترک** (یک شرکت) را می‌بینند؛ کنترل سطح دسترسی به «لیست‌های خودم / همهٔ لیست‌ها» در Backend آماده است ولی در این نسخه فضای کاری مشترک است. معماری (شناسه‌های موجودیت + مجوزهای مستقل) برای افزودن چند فضای کاری در آینده آماده است.
