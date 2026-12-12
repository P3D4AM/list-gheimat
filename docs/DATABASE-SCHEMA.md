# اسکیمای پایگاه داده — SQLite (نسخهٔ 1)

> محل: `Data/database/list-gheimat.db` — تولیدشده توسط `engine/store.go` (مهاجرت v1 «portable-base»).
> ابزار دسترسی از خط فرمان: هر SQLite CLI (مثلاً `sqlite3 Data/database/list-gheimat.db`).

## ۱. تنظیمات اتصال (PRAGMA)

| PRAGMA | مقدار | دلیل |
|---|---|---|
| `busy_timeout` | 5000ms | تحمل هم‌زمانی ناگهانی (نبض + ذخیره) |
| `journal_mode` | WAL | مقاومت در برابر قطع ناگهانی برق؛ خواندن بدون قفل نوشتن |
| `synchronous` | NORMAL | تعادل سرعت/ایمنی (با WAL، از دست رفتن آخرین تراکنش در خرابی سخت‌افزاری محتمل نیست) |
| `foreign_keys` | ON | یکپارچگی مرجع‌ها به‌صورت اجباری |

## ۲. جداول (v1)

### `meta` — کلید/مقدار داخلی موتور
| ستون | نوع | توضیح |
|---|---|---|
| key | TEXT PK | `state_initialized`, `migration_done`, `migration_fingerprint`, `migration_at`, `last_backup_at`, `last_restore_at`, `app_version_last` |

## اسکیمای v2 — فاز Preview Engine

- **مهاجرت v2** (`preview-engine-code`): `ALTER TABLE products ADD COLUMN code TEXT NOT NULL DEFAULT ''` — کد کالا (SKU)؛ در یک تراکنش.
- **تنظیمات جدید بدون مهاجرت ستون** (جدول key-value `settings`):
  - `template` (شناسهٔ قالب)، `format` (a4p/a4l/mobile)؛ `mobile` آینهٔ `format==='mobile'` می‌ماند (سازگاری).
  - `backgrounds` (JSON): `tplId → { a4p, a4l, mobile }` → آدرس نسبی `/files/images/custom/…`؛ تصویر Data URL هنگام ذخیره به فایل واقعی استخراج می‌شود (`imageFor` kind=`custom`، Dedup با sha256).
  - `preview` (JSON): fontScale/density/contentPad + فیلدهای نمایش + promo — با clamp دو-لایه (JS و Go).
- اعتبارسنجی Go (`validate.go`): `Settings.Template/Format/Backgrounds/Preview` و `Product.Code` — دقیقاً آینهٔ whitelist سمت UI.

### `schema_migrations` — تاریخچهٔ مهاجرت
| ستون | نوع |
|---|---|
| version (INTEGER PK) | نسخهٔ اسکیما |
| name | نام مهاجرت |
| applied_at | زمان UTC |

### `files` — رجیستری هر فایل واقعی در درخت Data
| ستون | نوع | توضیح |
|---|---|---|
| id | TEXT PK | تصادفی ۱۸-کاراکتری hex (خودموتور؛ نام کاربر هرگز استفاده نمی‌شود) |
| kind | TEXT | product / category / company / custom / description / attachment |
| rel_path | TEXT UNIQUE | **مسیر نسبی** مثل `images/products/ab12.jpg` — هرگز مسیر مطلق ذخیره نمی‌شود |
| mime | TEXT | MIME اعتبارسنجی‌شده |
| size | INTEGER | بایت |
| sha256 | TEXT | هش محتوا (پایهٔ dedup) |
| created_at | TEXT | RFC3339 |
| last_seen_at | TEXT | آخرین باری که مرجع داشته (مبنای هرس امن) |
| ref_count | INTEGER | تعداد مرجع از products/categories/company |
| orphaned | INTEGER | 1 = بی‌مرجع شناسایی‌شده (حذف نمی‌شود؛ فقط شناسایی) |

### `categories`
`id (TEXT PK)`, `name`, `sort_order`, `image_id → files(id) ON DELETE SET NULL`

### `products`
| ستون | نوع | توضیح |
|---|---|---|
| id | TEXT PK | |
| category_id | TEXT FK → categories ON DELETE SET NULL | دستهٔ حذف‌شده = دسته‌نامه، محصول می‌ماند |
| name | TEXT NOT NULL | |
| price / old_price | REAL (nullable) | قیمت/قیمت قبل از تخفیف |
| unit, brand, warranty | TEXT | |
| available | INTEGER | 1/0 |
| description | TEXT | |
| image_id | TEXT FK → files ON DELETE SET NULL | |
| sort_order | INTEGER | ترتیب چیدمان کاربر |

### `company` — ردیف یگانه
`id=1` (CHECK), فیلدهای متنی + `logo_image_id → files(id) ON DELETE SET NULL`

### `settings` — key/value
کلیدها: `currency`, `layout`, `docTitle`, `mobile`, `template`, `format`,
`backgrounds` (JSON)، `preview` (JSON)، `themeConfig` (JSON — v3/v1.3.0:
پیکربندی مستقل هر تم × هر قالب‌بندی؛ سقف ۴۰ تم × ۳ قالب‌بندی و ۲۵۶KB)،
`meta.seeded`, `meta.demoDismissed`

> v1.3.0: کلیدهای مردهٔ `season`/`style` (تم فصلی قدیمی حذف‌شده) دیگر نوشته/خوانده
> نمی‌شوند؛ ردیف‌های قدیمی اگر در دیتابیس‌های موجود باشند، نادیده گرفته می‌شوند.

## ۳. قواعد یکپارچگی

1. **همهٔ عملیات state در یک تراکنش** (`SaveState`): sync کامل دسته‌ها/محصولات
   (insert/update/delete) + شمارش مرجع + پرچم orphan؛ خطا → rollback کامل.
2. **FK اجباری**: مقدار عکس/دستهٔ ناموجود وارد نمی‌شود؛ حذف مرجع → `SET NULL` نه آبشار حذف.
3. **Dedup عکس**: هش یکسان در یک kind → یک فایل، چند مرجع (صرفه‌جویی حجم + یکنواختی).
4. **نوشتن فایل اتمیک**: `.tmp` سپس `rename` — قطع برق هیچ فایل نیمه‌ساخته نمی‌گذارد.
5. **هیچ بازنویسیِ دیتابیس خراب**: بازکردنِ ناموفق = خطای صریح + کد خروج 2
   (فایل دست‌نخورده می‌ماند) — بازیابی فقط با دستور صریح کاربر.

## ۴. سیستم مهاجرت (نسخه‌دار)

- جداول در `migrations` (store.go) به‌ترتیبِ نسخه اعمال می‌شوند؛ هر مهاجرت در **یک تراکنش** + ثبت سطر در `schema_migrations`.
- `migrate()` ابتدا `schema_migrations` را با `IF NOT EXISTS` می‌سازد؛ اسکیمای v1 شامل ساخت آن نیست (درس آموخته از تست: تضاد «already exists»).
- بازکردن مجدد = idempotent (نسخهٔ اعمال‌شده دوباره اجرا نمی‌شود).
- نسخهٔ فعلی: **1**. مهاجرت v2 در آینده = افزودن عنصر به آرایه؛ هیچ `ALTER` دستی لازم نیست.
- هنگام بازیابی ZIP قدیمی‌تر از اسکیمای فعلی: بعد از تعویض، `reopen()` مهاجرت‌های جدیدتر را روی همان دیتابیس اعمال می‌کند (upgrade خودکار داده‌های قدیمی).

## ۵. نگاشت state ↔ جداول

`stateio.go`: state مرورگر (همان اسکیمای JSON نسخه‌های قبل) ↔ جداول.
عکس‌ها در مسیر PUT: Data URL → استخراج به فایل + سطر `files`؛
`/files/…` → نگاشت به سطر موجود (ناموجود = حذف مقدار، نه کل رکورد).
در GET: عکس = آدرس نسبی `/files/<rel_path>` (هیچ Data URL بزرگ در پاسخ نیست).
