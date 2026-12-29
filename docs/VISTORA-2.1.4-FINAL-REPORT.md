# گزارش نهایی — VISTORA 2.1.4 (رفع قطعی ناهماهنگی Local/Server)

> تاریخ: ۸ دی ۱۴۰۵ (2026-12-29) · شاخه: `develop/professional-foundation`
> Commit شروع: `27e0346` (v2.1.3) · Commit پایان: (این سند + تست‌ها — پس از CI سبز، تگ `v2.1.4`)
> نسخهٔ مبنا: `AppVersion/EngineVersion = 2.1.3` → نسخهٔ نهایی: **2.1.4** (قرارداد تگ‌ها)

---

## ۰) خلاصهٔ اجرا

| مرحله | خروجی | وضعیت |
|---|---|---|
| ممیزی | `docs/VISTORA-2.1.4-BASELINE-AUDIT.md` — دو باگ بحرانی + پنج شکاف، بازتولید با باینری واقعی | ✅ |
| طراحی | `docs/VISTORA-2.1.4-DESIGN.md` — پیش از پیاده‌سازی | ✅ |
| پیاده‌سازی | ۱۰ فایل تغییر + ۲ فایل جدید (تست‌ها) | ✅ |
| اعتبارسنجی | ۱۸ مجموعهٔ تست — همهٔ سبز (نگاه کنید به TEST-RESULTS) | ✅ |

## ۱) علت ریشه‌ای و اصلاح هر ایراد

### BUG-1 — بازگشت به Local هیچ موتوری بالا نمی‌آورد (بحرانی)

- **علت ریشه‌ای:** `handleAdminSwitchLocal` فرزند را بدون `--serve` اجرا می‌کرد تا ناظر شود؛
  اما `runSupervisor` بی‌درنگ `reuseRunningEngine` را صدا می‌زد و سرورِ در حال خاموشیِ
  هنوز زنده را «در اختیار» می‌گرفت → خروج ناظر → هیچ موتوری نمی‌ماند.
- **بازتولید:** ۱۵ ثانیه پس از switch-local، فرایند فرزند `<defunct>` — هیچ listener ای زنده نبود.
- **اصلاح:** `waitForRootEngineExit` — ناظرِ فرزند ابتدا مرگ کامل والد را صبر می‌کند:
  هر ۲۰۰ms تا وقتی «سلامت پورت قفل پاسخ ندهد **و** قفل انحصاری Data آزاد باشد» (سقف ۳۰s).
- **رگرسیون:** E2E §۶ ماتریس (موتور Local روی همان پورت پایدار ۴۷۶۹۹ بالا آمد) + تست واحد
  `TestWaitForRootEngineExit`.

### BUG-2 — کرش موتورِ پایدار → پانیک ناظر (بحرانی)

- **علت ریشه‌ای:** در مسیر کرش پس از ≥ ۲ دقیقه پایداری، `bi = 0` و بعد
  `supervisorBackoffs[bi-1]` = اندیس **-1** → پانیک Go → مرگ ناظر بدون بازیابی و گزارش.
- **اصلاح:** `crashBackoffIndex(bi, stable)` — پایدار → ۱ (کوتاه‌ترین backoff).
- **رگرسیون:** `TestCrashBackoffIndex` (همهٔ مسیرها ≥ ۱).

### G-1/G-2 — مرجعیت health و وضعیت‌های UI (§۱.۲)

- `storage.js`: `serverMode` در **هر نبض** از `info.mode` تازه می‌شود؛ `watchMode` فقط گذار
  واقعی را اعلام می‌کند؛ `engineStatus` اولیه `connecting` شد.
- `ui.js`: تغییر واقعی حالت → یک `location.reload()` با گارد ضدحلقه
  (`sessionStorage.lg_mode_reload_ts`، حداقل ۱۰s فاصله) → Bootstrap مجدد کامل
  (detect → auth → رندر). پیام «اتصال مجدد» فقط پس از قطع واقعی (prevStatus).

### G-3 — تفکیک خطاهای HTTP (§۱.۵)

- `utils.js` → `U.httpErrText(e)`: متن JSON سرور اولویت دارد؛ سپس 401/403/404/409/5xx/قطع
  شبکه به پیام فارسی. `adminui.js` هر ۸ نقطهٔ `errToast` از آن می‌گذرد؛ `doActivateServer`
  نیز. ۴۰۴ دیگر «خطای شبکه» جلوه داده نمی‌شود.
- Pre-flight فعال‌سازی: قطع موتور؟ سرور از نبض؟ سلامت لحظه‌ای؟ — بدون POST نامناسب.
- پاسخ activate-server اکنون `serverUrl` دارد و مودال UI لینک را نشان می‌دهد.

### G-4 — پاسخ موتور به `/api/local/*` در حالت سرور (§۱.۵)

- `activate-server` روی سرور → **409** + پیام روشن + audit (پشت Middleware: بی‌نشست 401).
- `server-mode` روی سرور → 200 صادقانه `mode=server`.
- **Middleware احراز هویت و همهٔ مجوزها دست‌نخورده.**

### G-5 — چرخهٔ نیت (§۱.۴)

- درخواست تکراری تغییر حالت → `409` (گارد CAS `modeSwitchRequested` — فقط یک spawn).
- نیت کهنه‌تر از ۵ دقیقه بی‌اثر (TTL) — خروج ترِی بعدی سرور غافلگیرانه اجرا نمی‌کند.
- شکست spawn نمونهٔ سرور → `STARTUP-ERROR` + **بازیابی موتور Local** در حلقهٔ ناظر.
- تصمیم مستند (D-1): نیت پیش از spawn مصرف می‌شود (ضد race)؛ مسیر شکست = بازیابی Local.

### پنل مدیریت (§۲.۱)

- `elevBusy`: شروع عملیات Elevated دوم (سرویس/فایروال) تا پایان عملیات جاری رد می‌شود.
- ماشین حالت Elevated و `serviceStatusInfo` (SCM زنده) از 2.1.0 — **دست‌نخورده** (ممیزی:
  DONE؛ «در انتظار UAC گیرکرده» مربوط به ساختار پیش از 2.1.0 بود — F1/F2/F7 رفع شده‌اند).

## ۲) فایل‌های تغییرکرده

**موتور (Go):** `engine/main.go` (نسخه ۲.۱.۴ + WaitParent + فیلد گارد) ·
`engine/supervisor.go` (waitForRootEngineExit + applyLocalRestartIntent + crashBackoffIndex
+ ثابت‌های TTL/مهلت) · `engine/localserver.go` (تازگی نیت + گارد تکراری + serverUrl +
هندلرهای سرور) · `engine/servermgmt.go` (گارد 409 سوئیچ) · `engine/server.go` (ثبت
مسیرهای /api/local/* روی mux سرور).

**کلاینت (JS):** `src/app/modules/utils.js` (httpErrText) · `storage.js` (همگام‌سازی حالت
در نبض + watchMode + connecting) · `ui.js` (Bootstrap مجدد گاردشده + chip + Pre-flight) ·
`adminui.js` (errToast تفکیکی + elevBusy).

**تست:** `engine/modeswitch_test.go` (۷ تست واحد) · `tests/server/test_mode_switch_e2e.py`
(۵۵ سناریو) · `tests/run_all.sh` (گام ۱۲.۱۱).

**اسناد:** BASELINE-AUDIT · DESIGN · TEST-RESULTS · RELEASE-NOTES (ورودی ۲.۱.۴) ·
`vistora.html` بازساخت.

## ۳) Migration

**هیچ Migration جدیدی لازم نیست** — اسکیمای v6 دست‌نخورده؛ تغییرات صرفاً منطق چرخهٔ
اجرا و UI است. هیچ دادهٔ کاربر جابه‌جا/حذف نشد (تست‌های حفظ داده در تمام چرخه‌ها سبز).

## ۴) APIهای جدید/تغییر‌یافته

| API | تغییر | رفتار |
|---|---|---|
| `POST /api/local/activate-server` | روی mux سرور ثبت شد | سرور: 409 تفکیک‌شده (بی‌نشست 401)؛ Local: +`serverUrl` + گارد 409 تکراری |
| `GET /api/local/server-mode` | روی mux سرور ثبت شد | سرور: 200 صادقانه `mode=server` |
| `POST /api/admin/server/switch-local` | گارد تکراری | 200 یک‌بار سپس 409 |

## ۵) وضعیت تعهدات قبلی (ممیزی مجدد — خلاصه)

- **هویت/نصب (2.0.0/2.1.1):** همه DONE (Installer، آیکون، Add/Remove، حفظ Data،
  ضد Downgrade، Rollback، توقف کنترل‌شده) — بدون تغییر.
- **معماری Local/Server:** فعال‌سازی DONE؛ **بازگشت PARTIAL→FIXED (BUG-1)**؛ بقیه DONE.
- **حساب‌ها/نقش‌ها (2.1.1):** همه DONE — بدون تغییر.
- **فاصلهٔ کارت‌ها (2.1.3):** DONE — رگرسیون ۸۴/۰ سبز.
- **قرارداد Release:** حفظ شد — فقط Setup + Checksum، بدون yalda-landing.

## ۶) موارد NOT TESTED

1. تست فیزیکی LAN دو دستگاه واقعی (سخت‌افزار در دسترس نیست — شبیه‌سازی دو زمینهٔ
   مرورگر مستقل انجام شد و معادل فیزیکی اعلام نمی‌شود).
2. پنجرهٔ UAC فیزیکی و وضعیت واقعی SCM ویندوز (تست لینوکس — کد + گردش کار CI ویندوز).

## ۷) موارد باقی‌مانده

- **از مأموریت ۲.۱.۴: هیچ.** همهٔ ۱۰ معیار پذیرش § قواعد اجرا برقرار است:
  کارت فعال‌سازی هرگز در حالت نادرست نمایش داده نمی‌شود؛ Server/Local قابل تفکیک؛
  چرخهٔ تغییر حالت قابل اعتماد (حتی با kill در میانه)؛ هیچ قابلیت قبلی آسیب ندید
  (۱۸ مجموعهٔ رگرسیون سبز).
- نکتهٔ آینده (خواسته‌نشده): استودیو برای بینندهٔ بدون `pricelists.format` می‌تواند
  UX نرم‌تری داشته باشد (۲.۱.۳ نیز مستند شده).

## ۸) انتشار

- شاخهٔ توسعه: `develop/professional-foundation` (Commit پیاده‌سازی: `05b1aa8` + این سند)؛
  `main` دست‌نخورده؛ بدون Force Push؛ فقط فایل‌های مرتبط.
- تگ: `v2.1.4` → گردش کار انتشار ویندوز واقعی (Installer Inno + E2E نصب Silent +
  Release با SHA-256).
- دارایی عمومی فقط: `VISTORA-Setup-win64-v2.1.4.exe` + `CHECKSUMS-SHA256.txt` —
  بدون ZIP/HTML/yalda-landing (بازبینی دارایی‌ها پس از انتشار انجام و ثبت می‌شود).
