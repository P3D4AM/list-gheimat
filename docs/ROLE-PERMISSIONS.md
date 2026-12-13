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

## ۳. قواعد حفاظتی (مأموریت اصلاح v1.6.0)

- **ایجاد اولین فضای کاری مشترک** (اولین ذخیرهٔ State یا مهاجرت روی Data تازه) فقط برای مدیر کل یا دارندهٔ مجوز صریح `workspace.initialize` است؛ کاربر عادی با PUT اولیه نمی‌تواند کل اطلاعات شرکت/محصولات/تنظیمات را بسازد (مأموریت ۲.۱).
- آخرین مدیر کل فعال قابل حذف/تنزل/غیرفعال‌سازی نیست — شرط داخل خودِ DELETE/UPDATE سنجیده می‌شود و در برابر دو درخواست هم‌زمان هم برقرار است (مأموریت ۶.۷).
- تغییر چند فیلد کاربر، تغییر مجوزهای فردی (Override) و تغییر مجوزهای نقش، همگی «تراکنشی» هستند؛ شکست هر مرحله → بازگشت کامل و پاسخ خطا (مأموریت ۶).
- تغییر نقش/وضعیت/مجوز → نشست‌های قبلی آن کاربر باطل می‌شوند.
- تغییر/ایجاد مدیر کل فقط به‌دست مدیر کل.
- نقش سیستمی قابل حذف نیست؛ نقش سفارشیِ در حال استفاده قابل حذف نیست.
- کاربر نمی‌تواند حساب خود را غیرفعال/حذف کند.
- رمز موقتِ بازنشانی فقط در پاسخ همان درخواست مدیریت نمایش داده می‌شود و در هیچ لاگی ثبت نمی‌شود.
- هیچ Hash رمز یا توکن نشستی در API یا Audit Log نمایش داده نمی‌شود.

- آخرین مدیر کل فعال قابل حذف/تنزل/غیرفعال‌سازی نیست.
- تغییر/ایجاد مدیر کل فقط به‌دست مدیر کل.
- نقش سیستمی قابل حذف نیست؛ نقش سفارشیِ در حال استفاده قابل حذف نیست.
- کاربر نمی‌تواند حساب خود را غیرفعال/حذف کند.
- رمز موقتِ بازنشانی فقط در پاسخ همان درخواست مدیریت نمایش داده می‌شود و در هیچ لاگی ثبت نمی‌شود.

## ۴. کاتالوگ مجوزها (۴۳ مجوز مستقل — بخش ۵.۲ مأموریت + workspace.initialize)

### فضای کاری مشترک (مأموریت ۲.۱)
`workspace.initialize` — ایجاد اولین State مشترک (اولین ذخیره/مهاجرت روی Data تازه)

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

## ۶. ماتریس واقعی API و مجوزها (مأموریت ۲.۴)

جدول کامل Routeها؛ «ورود» = نشست معتبر لازم است. ممیزی در Audit Log برای عملیات مهم ثبت می‌شود (auth.login، state.save، backup.*، user.*، role.*، server.settings، perm.denied و…).

| مسیر | متد | ورود | مجوز لازم | توضیح/خروجی |
|---|---|---|---|---|
| `/` | GET | — | — | UI (حالت سرور بدون نشست = صفحه ورود) |
| `/login`، `/setup` | GET | — | — | صفحات ورود/راه‌اندازی |
| `/api/health` | GET | — (شمارش‌ها فقط با ورود) | — | وضعیت عمومی بدون دادهٔ حساس؛ `revision` فقط برای کاربر واردشده |
| `/api/auth/login` | POST | — | — | Rate Limit دو-بعدی (IP + حساب) |
| `/api/auth/logout` | POST | ورود | — | باطل‌کردن نشست جاری |
| `/api/auth/me` | GET | ورود | — | کاربر + مجوزهای مؤثر |
| `/api/auth/password` | POST | ورود | — | تغییر رمز خود؛ سایر نشست‌ها باطل |
| `/api/auth/sessions` | GET | ورود | — | نشست‌های خود کاربر |
| `/api/auth/logout-all` | POST | ورود | — | خروج از همهٔ دستگاه‌ها |
| `/api/setup` | POST | — | توکن یک‌بارمصرف (اتمیک) | فقط تا وقتی مدیر کل وجود ندارد |
| `/api/state` | GET | ورود | هرکدام از `products.view`/`pricelists.view`/`company.view` | State مشترک + revision |
| `/api/state` | PUT | ورود | بر اساس تفاوت واقعی بخش‌ها (§۵) + `workspace.initialize` برای اولین ذخیره | 409 = تعارض revision |
| `/api/prefs` | GET/PUT | ورود | PUT در حالت سرور ممنوع | وضعیت/تنظیم موتور محلی |
| `/api/migration/status` | GET | ورود | `products.view` | وضعیت مهاجرت |
| `/api/migrate` | POST | ورود | `products.import` + `workspace.initialize` (روی Data تازه) | اتمیک با Revision |
| `/api/export/json` | GET | ورود | `products.export` | JSON با عکس درون‌سازی‌شده |
| `/api/backup` | POST | ورود | `backup.create` | ZIP کامل (فرمت ۲) |
| `/api/backups/` | GET | ورود | `backup.view` | فهرست پشتیبان‌ها |
| `/api/backups/<name>` | GET | ورود | `backup.download` | دانلود ZIP |
| `/api/restore` | POST | ورود | `backup.restore` | Maintenance Lock؛ نشست‌ها باطل |
| `/api/files/orphans` | GET | ورود | `products.view` | فایل‌های بی‌مرجع |
| `/api/files/prune` | POST | ورود | `products.images` | حذف بی‌مرجع‌های قدیمی |
| `/api/shutdown` | POST | ورود + توکن X-LG-Token قفل | — | فقط فرایند مالک موتور |
| `/api/heartbeat` | POST | ورود | — | نبض UI (فقط پایش) |
| `/files/<rel>` | GET | ورود | بر اساس بخش: products→`products.view`، categories→`categories.view`، company→`company.view`، custom→`pricelists.view`، documents→`products.view` | Path/Symlink مسدود |
| `/api/admin/users` | GET/POST | ورود | `users.view` / `users.create` | ایجاد کاربر (مدیر کل‌سازی فقط توسط مدیر کل) |
| `/api/admin/users/<id>` | PATCH/DELETE | ورود | `users.update` (حذف) / `users.reset` (reset-password) / `sessions.revoke` (revoke-sessions) | تراکنشی + حفاظت آخرین مدیر کل |
| `/api/admin/roles` | GET/POST | ورود | `roles.view` / `roles.create` | تراکنشی |
| `/api/admin/roles/<id>` | PATCH/DELETE | ورود | `roles.update` / `roles.delete` | نقش سیستمی/در حال استفاده رد |
| `/api/admin/sessions` | GET | ورود | `sessions.view` | نشست‌های فعال همه |
| `/api/admin/sessions/<id>` | DELETE | ورود | `sessions.revoke` | خاتمهٔ نشست |
| `/api/admin/audit` | GET | ورود | `audit.view` | گزارش فعالیت |
| `/api/admin/server` | GET/PATCH | ورود | `server.status` / `network.manage` | تنظیمات با Validate-on-Copy؛ CIDR سختگیرانه |
| `/api/admin/permissions` | GET | ورود | `roles.view` | کاتالوگ مجوزها |

### مجوز وابسته به بخشِ تغییر‌یافته (PUT /api/state)

UI کل State را می‌فرستد؛ سرور تفاوت واقعی با نسخهٔ جاری را حساب می‌کند و مجوز بخشِ دست‌خورته را الزام می‌کند: محصولات→`products.update`، دسته‌ها→`categories.update`، شرکت→`company.update`، تنظیمات/قالب→`pricelists.format`. یعنی کاربری که فقط مجوز ویرایش محصول دارد، نمی‌تواند با ارسال State کامل، اطلاعات شرکت یا تنظیمات لیست را بازنویسی کند (بررسی حذف/افزودن/تغییر ID و تغییر مقادیر داخلی هم پوشش داده شده است).

---

## مدیریت از رابط گرافیکی (v1.7.0)

- **مدیریت ← نقش‌ها و دسترسی‌ها**: ساخت نقش سفارشی با نام، توضیح و ماتریس
  مجوزها (دسته‌بندی‌شده بر اساس امکانات واقعی برنامه)؛ ویرایش نام/توضیح/مجوزها؛
  حذف نقش‌های غیرسیستمیِ بدون کاربر؛ فهرست کاربران هر نقش.
- **مدیریت ← کاربران**: انتساب نقش، فعال/غیرفعال، الزام تغییر رمز، و «دسترسی
  اختصاصی» (استثنای مجازهٔ مجاز/ممنوع روی نقش — سه حالته: تابع نقش/اجازه/ممنوع).
- تغییر مجوزهای نقش پس از ذخیره، در ورود بعدی کاربران آن نقش اعمال می‌شود
  (نشست‌های قدیمی باطل می‌شوند)؛ Backend مرجع نهایی است و UI صرفاً تجربه است.

## مسیرهای API تازه (v1.7.0)

| مسیر | مجوز | توضیح |
|---|---|---|
| `GET /api/admin/server` | `server.status` | وضعیت کامل: IPهای محلی، نشانی کلاینت‌ها، نشست‌ها، سرویس، فایروال، نیاز به Restart |
| `POST /api/admin/server/restart` | `network.manage` | راه‌اندازی مجدد کنترل‌شده |
| `POST /api/admin/server/stop` | `network.manage` | توقف تمیز سرور |
| `GET/PUT /api/admin/server/autostart` | `server.status` / `network.manage` | اجرای خودکار با ورود ویندوز |
| `POST /api/admin/server/service` | `network.manage` | نصب/حذف/شروع/توقف/بازیابی سرویس ویندوز (Elevated) |
| `GET /api/admin/network/interfaces` | `server.status` | کارت‌های شبکه و IPهای محلی |
| `POST /api/admin/network/test` | `server.status` | خودآزمایی اتصال + وضعیت فایروال |
| `GET /api/setup/status` | — (عمومی، بدون دادهٔ حساس) | وضعیت راه‌اندازی برای Wizard |
| `POST /api/setup/token` | — (فقط Loopback) | تولید توکن یک‌بارمصرف Wizard |
| `POST /api/setup/data-folder` | — (فقط Loopback) | تغییر مسیر Data در راه‌اندازی اولیه |
| `DELETE /api/admin/sessions` | `sessions.revoke` | ابطال همهٔ نشست‌ها |
| `GET /api/admin/audit?format=csv` | `audit.view` | خروجی CSV گزارش فعالیت |
