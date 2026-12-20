# VISTORA 2.1.3 — طراحی معماری (مرحلهٔ ۲ از ۴)

> ورودی: `VISTORA-2.1.3-BASELINE-AUDIT.md` · خروجی این سند: مدل داده، API، روش ادغام، همگام‌سازی، کنترل تعارض و طرح مهاجرت — **پیش از پیاده‌سازی**.
> اصل حاکم: سرور = تنها منبع حقیقت (Single Source of Truth) برای تمام بخش‌های نرم‌افزار.

---

## ۱) مدل داده — لایهٔ اشتراکی تنظیمات تم بر اساس اندازهٔ خروجی

### ۱.۱ — جدول جدید: `shared_theme_settings`

```sql
CREATE TABLE shared_theme_settings (
  width     INTEGER NOT NULL,             -- عرض خروجی (رزولوشن رندر، پیکسل)
  height    INTEGER NOT NULL,             -- ارتفاع خروجی
  settings  TEXT    NOT NULL DEFAULT '{}',-- JSON لایهٔ اشتراکی (فقط مسیرهای مجاز §۱.۲)
  version   INTEGER NOT NULL DEFAULT 1,   -- کنترل هم‌زمانی خوش‌بینانهٔ این لایه
  updated_at TEXT   NOT NULL,
  updated_by TEXT   NOT NULL,             -- شناسهٔ کاربر احراز‌شده (از نشست) یا 'system-migration'
  PRIMARY KEY (width, height)
);
```

- **کلید اندازه = رزولوشن رندر خروجی** (`FORMATS[key].rw × rh`): `a4p→2480×3508`، `a4l→3508×2480`، `mobile95→1440×3120`، `mobile→1440×2560`. چون کلید «اندازهٔ واقعی» است نه شناسهٔ قالب‌بندی، هر دو قالب‌بندی آینده با اندازهٔ مشترک، خودکار همان لایه را به اشتراک می‌گذارند — دقیقاً مطابق §۲ («۴ تم ۱۰۸۰×۱۹۲۰»).
- **نسخه‌ی هر لایه مستقل است**: ویرایش a4p نسخهٔ a4l را لمس نمی‌کند → دو کاربر که دو اندازه را ویرایش می‌کنند، هرگز بی‌دلیل تضاد نمی‌گیرند (§۵).

### ۱.۲ — تقسیم مسیرها: اشتراکی (بر اساس اندازه) در برابر مستقل (بر اساس تم)

| لایه | مسیرها | دلیل |
|---|---|---|
| **اشتراکی بر اساس اندازه** (۴۰ مسیر) | `bg.opacity` · `surface.fill/fillAlpha/headFill/headText/text/line/lineW/vlines/zebra/zebraFill/radius/rowGap/rowH/padX/cardGapH/cardGapV` · `table.cols/widths/alignH/alignV/wrap` · `table.price.highlight/color/showOld/showOff/separator` · `fonts.family/lh/title/head/product/price/desc/foot/colorTitle/colorText/colorPrice/align` · `region(x,y,w,h)` | سلیقهٔ کاربر دربارهٔ چیدمان/خوانایی/ساختار برای «هر خروجی در آن اندازه» — دقیقاً فهرست §۲ (رنگ/شفافیت زمینه، فونت/اندازه، فاصلهٔ خط/سطر، فاصلهٔ کارت، استایل قیمت، جای بلوک محتوا، جدول، تصویر، نمایش تخفیف). رنگ‌ها هم اشتراکی‌اند چون §۲ صریحاً «رنگ زمینه» و «استایل قیمت» را اشتراکی فهرست کرده؛ پیش‌فرض‌های رنگ از پالت هر تم می‌آید، فقط «تغییر کاربر» به‌اشتراک می‌رود |
| **مستقل بر اساس تم** (۴ مسیر + تصویر) | `bg.zoom/fit/x/y` · تصویر پس‌زمینهٔ سفارشی (`settings.backgrounds[tplId][fmt]`) | **مستند**: این مسیرها به ترکیب پیکسلی «همان تصویرِ تم» وابسته‌اند؛ جابه‌جایی/بزرگ‌نمایی یک تصویر خاص روی تصویر دیگر معنا ندارد. تصویر سفارشی نیز هویت همان تم است |

- ساختار `settings.themeConfig` موجود باقی می‌ماند اما **فقط** میزبان مسیرهای مستقل (`bg.*` تصویرمحور) است؛ اعتبارسنجی سرور آن را به همین ۴ مسیر محدود می‌کند (دفاع در عمق).
- «تبدیل تم بدون از دست دادن تنظیمات مشترک» (§۲): لایهٔ اشتراکی به تم گره ندارد → با تغییر تم، مقدار مؤثر همان می‌ماند.

### ۱.۳ — ادغام ۳لایه — قطعی، شفاف، قابل تست

```
effective(themeId, formatKey) =
  defaultsFor(themeId, formatKey)   ← L1: پیش‌فرض تم (رجیستری، فقط‌خواندنی)
  ⊕ sharedLayer(width, height)      ← L2: تنظیمات اشتراکی کاربران برای این اندازه
  ⊕ themeOverrides(themeId, fmt)    ← L3: فقط مسیرهای مستندِ per-theme (bg.zoom/fit/x/y)
```

- ادغام فقط روی «کلیدهای مجاز هر لایه» اعمال می‌شود (whitelist مسیر-محور — همان الگوی فعلی `setVal`)؛ کلید ناشناخته در هر لایه دور ریخته می‌شود.
- اولویت L3 > L2 > L1، همیشه قطعی و مستقل از زمان/کاربر؛ در Go و JS با همان قاعده پیاده و تست می‌شود.
- `reset` دکمه‌ها: «بازگردانی تنظیمات اشتراکی این اندازه» (لایهٔ L2 برای این اندازه صفر می‌شود — با تأیید صریح چون همهٔ تم‌های هم‌اندازه را می‌گیرد) و «بازگردانی موقعیت تصویر این تم» (فقط L3 همین تم).

### ۱.۴ — جدول تاریخچه و ترجیحات کاربر

```sql
CREATE TABLE shared_theme_settings_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  width INTEGER NOT NULL, height INTEGER NOT NULL,
  settings TEXT NOT NULL, version INTEGER NOT NULL,
  user_id TEXT NOT NULL, username TEXT NOT NULL,
  at TEXT NOT NULL, source TEXT NOT NULL DEFAULT ''  -- 'save' | 'restore' | 'migrate'
);
CREATE INDEX idx_tsh_size ON shared_theme_settings_history(width, height, version);

CREATE TABLE user_prefs (              -- §۳: ظاهر UI به سرور منتقل می‌شود
  user_id TEXT NOT NULL,
  key     TEXT NOT NULL,
  value   TEXT NOT NULL,
  PRIMARY KEY (user_id, key)
);
```

- `user_prefs`: کلیدهای `ui.dark`، `ui.studioPanel`، `ui.onboarding`. در حالت سرور = کاربر نشست؛ در حالت محلی = کاربر نمادین `local` (یک کاربر واقعی وجود دارد — همان DB).
- تاریخچه: قبل از هر نوشتنِ لایه، نسخهٔ قبلی ثبت می‌شود؛ بازگردانی مجوزدار از طریق API مدیریت (§۴.۳).

---

## ۲) API — لایهٔ اشتراکی + ترجیحات

### ۲.۱ — `/api/theme-settings`

- `GET /api/theme-settings` → همهٔ لایه‌ها:
  `{ "layers": { "2480x3508": { "settings": {…}, "version": 7, "updatedAt": "…", "updatedBy": "u-…" , "updatedByName": "ali" }, … }, "globalVersion": 23 }`
  - **دسترسی**: در حالت سرور فقط با `pricelists.view` (هم‌راستا با `filterStatePerms` که themeConfig را از بی‌مجاز پنهان می‌کند).
- `PUT /api/theme-settings/{width}/{height}` بدنهٔ `{ "settings": {…}, "version": n }`
  - **دسترسی**: `pricelists.format` (همان مجوز تغییر قالب/تم فعلی — دامنهٔ مجوزها حفظ می‌شود).
  - **اعتبارسنجی سرور**: whitelist مسیر-به-مسیر (هم‌ارز `setVal` در JS): محدوده‌های عددی، رنگ hex، enumها، ساختار cols/widths/region — نامعتبر = 400 با مسیر دقیق؛ معتبر ولی خارج از whitelist = نادیده/حذف با گزارش شمارش.
  - **هم‌زمانی**: زیر قفل اتمیک؛ `version ≠ version فعلی` → `409` + بدنهٔ `{ error, code: "theme_settings_conflict", latest: { settings, version } }` (قابل فهم برای دیالوگ «بارگذاری آخرین نسخه و اعمال دوباره»).
  - **پاسخ موفق فقط بعد از commit دیتابیس**: `{ ok: true, version, updatedAt, globalVersion }`.
  - **توقف نگارش حین Maintenance**: همان `tryMaintenanceRLock` استیت.

### ۲.۲ — نبض و همگام‌سازی (§۶)

- `/api/health` (کاربر واردشده) دو فیلد جدید می‌گیرد: `"themeSettingsVersion": <globalVersion>` و همان `revision` فعلی. `globalVersion` = شمارندهٔ meta (`theme_settings_global_version`) که با هر PUT موفقِ هر لایه یک واحد زیاد می‌شود.
- کلاینت همان نبض ۴ ثانیه‌ای موجود را می‌بیند؛ با تغییر `themeSettingsVersion`:
  - **حالت عادی → اعمال خودکار**: `GET /api/theme-settings` → جایگزینی لایه‌ها → رندر مجدد؛ بدون reload/خروج/پاک‌کردن کش.
  - **اگر کاربر در همان لحظه درگ فعال یا ویرایش ذخیره‌نشدهٔ استودیو دارد → بنر** (تا پایان تعامل) سپس اعمال.
- قطعی: همان الگوی state — صف محلی + ارسال پس از اتصال؛ چون version همراه است، ارسال تکراری idempotent است (تکرار با version قدیم → 409 نه ثبت مضاعف).

### ۲.۳ — ترجیحات UI (C2/C3/C4)

- `GET /api/ui-prefs` → `{ dark: bool|null, studioPanel: bool, onboarding: bool }` (بی‌مجاز خاصی نیاز ندارد — فقط دادهٔ خودِ کاربر؛ نشست الزامی).
- `PUT /api/ui-prefs` با همان کلیدها؛ در حالت سرور برای کاربر نشست، در حالت محلی برای `local`.
- کلاینت: بوت → خواندن از سرور (بدون fallback محلی در حالت engine)؛ تغییر → PUT. Build مستقل (خارج از انتشار): همان localStorage قبلی — استثنای مستند.

### ۲.۴ — یکسان‌سازی حالت محلی/سرور (§۸)

- `PUT /api/state` در **کل حالت engine** (محلی + سرور) الزام Revision می‌گیرد (رفت امروز فقط سرور) → دو تب مرورگر هم کنترل می‌شوند؛ دیالوگ تعارض موجود در template.html در هر دو حالت کار می‌کند. مسیرهای راه‌اندازی اول (seed/migrate وقتی state_initialized نیست) همان استثنای امروز را دارند.
- `storage.js` در هر دو حالت engine شمارهٔ Revision را می‌فرستد (شرط `serverMode` حذف می‌شود).

---

## ۳) گزارش فعالیت و تاریخچه (§۷)

| رخداد | ثبت |
|---|---|
| `theme_settings.update` | user/username/at/ip/result + `details` = JSON: `{"size":"2480x3508","version":n→n+1,"changed":[{"path":"fonts.lh","old":1.55,"new":1.8},…]}` — مقدار قدیم/جدید مسیر-به‌مسیر؛ دادهٔ حساسی در مسیرها نیست (تنها تنظیمات نمایش) |
| `theme_settings.restore` | بازگردانی از تاریخچه (فقط با `pricelists.format`) — ثبت source=restore |
| `state.save` | جزئیات فعلی + **خلاصهٔ بخش‌های تغییر‌یافته** از `statediff.go` (مثل `products,settings.rest`) + شمارهٔ Revision |
| `perm.denied` / خطا | مثل امروز با مسیر دقیق |

- بازگردانی نسخهٔ قدیم (§۷ «در صورت امکان»): `GET /api/admin/theme-settings-history?width&height` + `POST /api/admin/theme-settings-restore {width,height,version}` — هر دو با مجوز `pricelists.format` و ثبت کامل audit؛ بازگردانی خودش نسخهٔ جدید می‌سازد (بدون رونویسی تاریخچه).

---

## ۴) مهاجرت (§۹) — تراکنشی، تکرارپذیر، با پشتیبان و گزارش

**Migration v6 (`theme-settings-shared`)** — در `store.go`، داخل همان چارچوب نسخه‌دار تراکنشی:

1. ساخت جداول §۱.۱/۱.۴.
2. خواندن `settings.themeConfig` خام؛ اگر خالی → پایان (idempotent).
3. **پشتیبان خام**: کل JSON فعلی در `meta` کلید `themeconfig_v2.1.2_backup` (بازیابی‌پذیر، هرگز بازنویسی نمی‌شود).
4. برای هر `(theme, fmt)` با override:
   - مسیرهای **اشتراکی** → گروه‌بندی بر اساس `size(fmt)`؛
   - **تعیین تکلیف تعارض**: برای هر (size, path) با مقادیر متعدد بین تم‌ها:
     - اگر همه برابر → همان مقدار.
     - اگر متفاوت → **قاعدهٔ قطعی**: مقدارِ تمِ فعالِ فعلی (`settings.template` اگر در همان fmt تعریف دارد) وگرنه مقدارِ تمِ اول بر اساس ترتیب مرتب‌شدهٔ id تم‌ها؛ هر تعارض در گزارش ثبت می‌شود (تم‌ها + مقادیر + برنده).
   - مسیرهای **مستقل** (`bg.zoom/fit/x/y`) → در همان ساختار themeConfig (تم×قالب) باقی می‌ماند.
5. نوشتن لایه‌ها با `version=1`، `updated_by='system-migration'` + ثبت رخداد در تاریخچه با source=migrate.
6. بازنویسی `settings.themeConfig` = فقط مسیرهای مستقل؛ افزایش `state_revision` و `theme_settings_global_version` در همان تراکنش.
7. **گزارش مهاجرت** → `meta` کلید `theme_settings_migration_report` = JSON: تعداد تم/قالب پردازش‌شده، تعداد لایه ساخته‌شده، فهرست تعارض‌ها و برندهٔ هرکدام، شمار مسیرهای منتقل‌شده/دورریخته.
8. همه در **یک تراکنش**؛ شکست → Rollback کامل (الگوی v1–v5). تکرار اجرا با نشانگر `theme_settings_migrated` بی‌اثر است.

**مهاجرت ترجیحات UI (C2/C3/C4)**: سرور هیچ دادهٔ محلی ندارد؛ کلاینت در اولین اجرای نسخهٔ جدید مقدار localStorage را یک‌بار به `PUT /api/ui-prefs` می‌فرستد (فقط اگر سرور خالی برگرداند) و پس از تأیید، کلید محلی حذف می‌شود — دیگر هیچ خواندنی از localStorage در حالت engine باقی نمی‌ماند. حذف کلیدهای محلی فقط بعد از تأیید سرور.

---

## ۵) امنیت و کنترل دسترسی (§۴)

- تمام endpointهای جدید پشت میان‌افزار نشست (حالت سرور)؛ هویت فقط از کوکی نشست (`userFrom`) — هر فیلد user_id در بدنهٔ درخواست نادیده گرفته می‌شود.
- GET لایه‌ها = `pricelists.view`؛ PUT/بازگردانی = `pricelists.format`؛ تاریخچه = `pricelists.format`. بی‌مجازی → 403 + `audit(perm.denied)` (الگوی موجود).
- اعتبارسنجی کامل سمت سرور (whitelist §۲.۱) → دادهٔ نامعتبر هرگز وارد DB نمی‌شود؛ پاسخ 400 با مسیر دقیق خطا.
- درخواست مستقیم API بدون نشست → 401 توسط میان‌افزار (همین امروز برای سایر APIها تست‌شده است؛ برای endpointهای جدید همین ماتریس تکرار می‌شود).

---

## ۶) سناریوهای مرزی — پاسخ طراحی

| سناریو | رفتار |
|---|---|
| دو کاربر هم‌زمان یک اندازه | دومی 409 + آخرین لایه → دیالوگ: «بارگذاری آخرین نسخه و اعمال دوباره» یا «نگه‌داشتن نسخهٔ من» (بعد از اعمال دوباره) |
| دو کاربر دو اندازهٔ متفاوت | بدون تضاد (نسخه‌های مستقل لایه) |
| قطعی حین ذخیرهٔ لایه | وضعیت قطع صریح؛ درخواست در صف؛ ارسال مجدد idempotent با version |
| پاک‌کردن کش/مرورگر | هیچ دادهٔ تنظیمات از بین نمی‌رود (همه در DB سرور) |
| تغییر تم | لایهٔ اشتراکی دست‌نخورده (§۲) |
| خروجی PDF/PNG/PPTX/Excel | همه از `effective()` واحد می‌خوانند → خودکار منعکس‌کنندهٔ تغییرات اشتراکی |
| Build مستقل تک‌فایل | خارج از انتشار؛ همان رفتار قبلی (استثنای مستند در ممیزی) |

---

## ۷) نقشهٔ پیاده‌سازی (ورودی مرحلهٔ ۳)

**موتور (Go)**: `store.go` (v6 + جداول + seed نگه‌دار) · `themesettings.go` جدید (مدل/اعتبارسنجی مسیر-محور/خواندن-نوشتن لایه + تاریخچه + مهاجرت) · `api.go`/`server.go` (endpointها + فیلتر مجوز + Revision در حالت محلی) · `server.go` health دو فیلد جدید · `statediff` خلاصهٔ audit · تست‌های واحد Go.
**UI (JS)**: `theme-config.js` (ادغام ۳لایه + whitelist دوبخشی + بازنویسی setVal/reset) · `ui.js` استودیو (مسیر یابی لایه بر اساس مسیر + دکمه‌های reset جدید + حذف localStorage) · `storage.js` (Revision در هر دو حالت engine + کلاینت API لایه + ui-prefs + همگام‌سازی خودکار) · `multiuser.js` (گسترش watchSharedData به themeSettingsVersion + دیالوگ 409 لایه) · `help.js` (onboarding از سرور).
**تست‌ها**: واحد JS (ادغام/اشتراکی/استثنا/مهاجرت سمت کلاینت) · واحد Go (اعتبارسنجی/مهاجرت/تعارض/مجوز) · سرور E2E (دو کاربر، sync خودکار، 409، آفلاین) · مرورگر E2E (۸گامی استودیو، خروجی‌ها) · ماتریس امنیتی ۸موردی.
**انتشار**: bump نسخه ۲.۱.۳ + RELEASE-NOTES + ROADMAP → commit/push به `develop/professional-foundation` → tag `v2.1.3` → تأیید CI/Release/Checksum/عدم حضور yalda-landing.
