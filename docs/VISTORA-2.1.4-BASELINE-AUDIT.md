# VISTORA 2.1.4 — ممیزی خط پایه (قبل از هر تغییر کد)

> تاریخ: ۸ دی ۱۴۰۵ (2026-12-29) · شاخه: `develop/professional-foundation` @ `27e0346`
> مأموریت: رفع قطعی ناهماهنگی Local/Server + ممیزی تعهدات قبلی
> روش: بررسی مستقیم سورس + بازتولید رفتار با باینری واقعی (لینوکس) + اجرای تست‌های موجود؛
> گزارش‌های قبلی فقط «مدرک اولیه» در نظر گرفته شدند، نه مدرک قطعی.

---

## ۰) وضعیت مخزن در شروع

| مورد | مقدار |
|---|---|
| HEAD شاخهٔ توسعه | `27e034630c6e11b11c7a2e33cad6a72087526437` («عنوان Release ۲.۱.۳») — برابر origin |
| Working Tree | پاک |
| نسخهٔ واقعی کد | `EngineVersion = 2.1.3` · `AppVersion = 2.1.3` · `APIVersion = 1` (`engine/main.go:51-53`) |
| آخرین تگ | `v2.1.3` (منتشرشده؛ فقط `VISTORA-Setup-win64-v2.1.3.exe` + `CHECKSUMS-SHA256.txt`) |
| شاخهٔ `main` | `1929ff6` — دست‌نخورده |
| اسکیمای دیتابیس | v6 (بدون تغییر در ۲.۱.۴ — هیچ Migration جدیدی لازم نیست) |

## ۰.۱) وضعیت مشاهده‌شدهٔ کاربر (§۱.۱ مأموریت)

- `GET /api/health` در حالت Server: `mode=server, loginRequired=true, setupPending=false` ✓
- ورود موفق ✓
- `/api/local/server-mode` و `/api/local/activate-server` در Server → **404**؛ بدون کوکی → **401**
- **تفسیر:** این مسیرها فقط روی mux حالت Local ثبت شده‌اند (`server.go:47-48`)؛ در حالت سرور
  `mux.Handle("/api/", a.authz(authed))` آن‌ها را می‌بلعد: بی‌نشست → 401 (Middleware سالم)،
  با نشست → 404 پیش‌فرض ServeMux (بدون بدنهٔ JSON). رفتار «کنترل‌شده» است اما نه «تفکیک‌شده»
  — عملِ تغییر حالت در وضعیت فعلی باید **409** باشد نه 404 خام (اصلاح F-3).
- گارد UI کارت فعال‌سازی (`Store.serverMode`) از 2.1.1 موجود است (`ui.js:1373`) — اما
  مقدار `serverMode` **فقط یک‌بار در detect()** ست می‌شود و در Polling تازه نمی‌شود (G-1).

---

## ۱) عیوب اثبات‌شده با بازتولید (رگرسیون واقعی، نیازمند اصلاح)

### BUG-1 (بحرانی) — بازگشت به حالت Local: هیچ موتوری بالا نمی‌آید

**بازتولید با باینری واقعی** (`scripts/repro_switch_local2.py`): سرور `--server` →
SuperAdmin → Login → `POST /api/admin/server/switch-local` → 200 OK → مشاهدهٔ ۱۵ ثانیه:

- سرور قدیمی تمیز خاموش می‌شود ✓
- فرایند spawn شده (`--data … --wait-parent <pid>`) **فوراً خارج می‌شود** (فرایند زامبی `<defunct>`)
- **هیچ موتور Local آغاز نمی‌شود؛ برنامهٔ کاربر کاملاً خاموش می‌ماند**

**علت ریشه‌ای:** `handleAdminSwitchLocal` فرزند را بدون `--serve` اجرا می‌کند تا ناظر
(Supervisor) شود؛ اما `runSupervisor` ابتدا `reuseRunningEngine` را صدا می‌زند که سرورِ
در حال خروجِ هنوز زنده را پیدا می‌کند (`/api/health` → 200) → «READY reuse» → خروج 0.
پرچم `--wait-parent` فقط در `runServerCore` (مسیر سرور) معنا دارد و در `runSupervisor`
**اصلاً بررسی نمی‌شود**.

**پوشش تست موجود: صفر.** هیچ تستی مسیر Server→Local را نمی‌پوشاند (grep `switch-local`
در `tests/` → خالی). جهت Local→Server پوشش دارد (`test_local_activation.py`).

### BUG-2 (بحرانی) — کرش موتورِ پایدار → پانیک ناظر

در `runSupervisor`، مسیر کرش پس از پایداری ≥ ۲ دقیقه: `bi = 0` → خط بعدی
`supervisorBackoffs[bi-1]` یعنی **اندیس -1 → پانیک Go** → مرگ کل ناظر بدون بازیابی و
بدون گزارش. تست‌های چرخهٔ حیات موجود همیشه زیر پنجرهٔ ۲ دقیقه کرش می‌کنند و مسیر پنهان
مانده. (اثبات: تحلیل مستقیم کد + تست رگرسیون واحد `TestCrashBackoffIndex`.)

### G-1 — مقدار `serverMode` در Polling تازه نمی‌شود (§۱.۲-۲)

`storage.js`: `st.serverMode` فقط در `detect()` ست می‌شود؛ در `ensureEnginePoll.poll()`
فقط `st.engineInfo` به‌روز می‌شود. اگر موتور در حین عمر صفحه حالتش عوض کند، UI با مقدار
کهنه تصمیم می‌گیرد (کارت فعال‌سازی، مسیر 401→login، `can()` و …).

### G-2 — وضعیت‌های اجرا ناقص (§۱.۲-۳)

`engineStatus` فقط `connected/disconnected` دارد؛ حالت اولیه بدون نتیجهٔ اولین نبض
«connected» فرض می‌شود. Connecting (قبل از اولین پاسخ) تفکیک ندارد؛ «Restarting» فقط در
مودال‌های تغییر حالت موجود است.

### G-3 — تفکیک خطای HTTP در UI (§۱.۵)

- `doActivateServer`: خطا خام «HTTP 404» نمایش داده می‌شود؛ هیچ Pre-flight وضعیت قبل از ارسال
  انجام نمی‌شود.
- `adminui.js` در نقاط catch فقط `e.message` نشان می‌دهد؛ نگاشت متمرکز فارسی
  401/403/404/409/5xx/Network وجود ندارد.

### G-4 — پاسخ موتور به `/api/local/*` در حالت سرور (§۱.۵)

404 خام ServeMux (بدون JSON)؛ درخواست تکراری/کهنهٔ فعال‌سازی پاسخ «کنترل‌شده» اما
غیرتفکیک‌شده می‌گیرد. باید: `activate-server` → **409** با پیام روشن؛ `server-mode` →
وضعیت صادقانه.

### G-5 — مصرف Intent پیش از موفقیت اجرای مجدد (§۱.۴)

`takeLocalRestartIntent` فایل نیت را **قبل از** spawn نمونهٔ سرور حذف می‌کند؛ اگر
`spawnDetachedProcess` شکست بخورد، نیت از دست رفته و ناظر بدون هیچ نمونه‌ای خارج می‌شود.
همچنین نیتِ مانده از فعال‌سازی ناتمام، با اولین «خروج تمیز» بعدی (حتی روز بعد از ترِی)
غافلگیرانه اجرا می‌شود — مهلت تازگی لازم است.

---

## ۲) وضعیت تعهدات قبلی (خلاصهٔ ممیزی § اصل اول + فاز ۳)

برچسب‌ها: **DONE** (پیاده‌سازی + تست قابل استناد) · **PARTIAL** · **MISSING** · **NOT TESTED**
(نیازمند ویندوز/سخت‌افزار واقعی). برای DONEها فقط نقص/رگرسیون جدید اصلاح می‌شود.

### هویت و نصب (2.0.0 / 2.1.1)

| الزام | وضعیت | مدرک |
|---|---|---|
| نام VISTORA در تمام بخش‌ها | DONE | `installer-inno/vistora.iss:58,68,78`، UI، ترِی، سرویس |
| آیکون در Installer/EXE/Shortcut/پنجره | DONE | `SetupIconFile=..\assets\brand\vistora.ico`؛ CI سبز |
| Installer حرفه‌ای + انتخاب مسیر | DONE | `vistora.iss` (per-user، بدون Administrator) |
| Shortcut دسکتاپ + Start Menu | DONE | DefaultGroupName + Tasks در iss |
| ثبت در Add/Remove Programs | DONE | UninstallDisplayName=VISTORA |
| Uninstaller | DONE | بخش Uninstall iss + تست CI (legacy-uninstaller-e2e سبز) |
| حفظ Data در Upgrade/Uninstall عادی | DONE | تست‌های CI ویندوز نصب/ارتقا/حذف سبز |
| جلوگیری از Downgrade | DONE | گیت ارتقا در iss + مستند 2.1.1-INSTALLER-UPGRADE |
| بکاپ/Rollback در شکست ارتقا | DONE | ۲۷ ارجاع rollback/backup در iss؛ CI ویندوز A تا G سبز |
| توقف کنترل‌شده موتور/سرویس هنگام نصب | DONE | iss + تست‌های CI |

### معماری Local و Server

| الزام | وضعیت | مدرک / یادداشت |
|---|---|---|
| یک محصول واحد | DONE | همان EXE؛ `--server/--server-gui` فقط پرچم |
| فعال‌سازی Server از Local | DONE | `/api/local/activate-server` + تست ۹/۰ |
| بازگشت به Local | **PARTIAL → BUG-1** | هندلر هست، اجرای مجدد شکست می‌خورد؛ **بدون تست** |
| Data مشترک (بدون دیتابیس دوم) | DONE | همان Root؛ قفل انحصاری Data (`acquireDataGuard`) |
| Wizard راه‌اندازی | DONE | `/api/setup/*` + تست adminui ۶۰/۰ |
| SuperAdmin/پورت/شبکه/کاربران/نقش‌ها/مجوزها/نشست‌ها/Audit | DONE | `servermode.go`, `adminapi.go`, `auth.go` + تست‌های ۶۷/۰ و perm_matrix |
| سلامت `GET /api/health` | DONE | بدون دادهٔ حساس در حالت عمومی |
| **NOT TESTED (فیزیکی)** | تست واقعی LAN دو دستگاه | شبیه‌سازی مرورگر انجام شده؛ سخت‌افزار در دسترس نیست |

### حساب‌ها و نقش‌ها (2.1.1)

| الزام | وضعیت | مدرک |
|---|---|---|
| تغییر نام حساب‌های سیستمی | DONE | `adminapi.go` PATCH user + تست multiuser |
| تغییر نقش حساب‌ها | DONE | شرط اتمیک تنزل آخرین مدیر کل (`adminapi.go:289-298`) |
| حذف حساب‌های غیرضروری | DONE | DELETE شرطی آخرین مدیر کل (`adminapi.go:384-396`) |
| تغییر نام/حذف نقش‌های سیستمی + tombstone | DONE | `adminapi.go:661,762-797`؛ seed دوباره فعال می‌شود |
| نقش سفارشی + جایگزینی نقش پیش‌فرض | DONE | INSERT is_system=0 (`adminapi.go:635`) + perm_matrix_test |
| حفظ شناسه‌های داخلی | DONE | id پایدار؛ تغییر فقط name |
| حذف آخرین SuperAdmin ناممکن | DONE | سه محافظ اتمیک (تغییر نقش/غیرفعال/حذف) |

### فاصلهٔ کارت‌ها (2.1.3)

| الزام | وضعیت | مدرک |
|---|---|---|
| فاصلهٔ H/V مستقل + پیش‌نمایش زنده + ماندگاری + اعمال روی خروجی | DONE | تست features: «دو اسلایدر مستقل…» — ۸۴/۰ |
| عدم اشتباه اندازه‌ها | DONE | لایهٔ اشتراکی per-size؛ E2E ماتریس §۱۱: ۳۴/۰ |

### پنل مدیریت سرور (§۲ مأموریت)

| الزام | وضعیت | مدرک / یادداشت |
|---|---|---|
| Firewall/UAC: فرایند Elevated واقعی + نتیجهٔ واقعی + Timeout + پاک‌شدن Pending + عدم فرایند هم‌زمان | DONE (کد) / **NOT TESTED (فیزیکی)** | ماشین حالت `pending→uac-requested→running→نتیجه` با requestId یکتا، watchdog ۱۵۰s، verify واقعی قاعده (`svc_mgmt_windows.go`, `elevop.go`)؛ UI: `pollElevOp` با پنجرهٔ ۱۶۰s. «در انتظار UAC گیرکرده» مربوط به ساختار پیش از 2.1.0 فاز ۱ بود (F1/F2/F7) — کد فعلی رفع دارد؛ پنجرهٔ UAC فیزیکی فقط در ویندوز قابل مشاهده است. نکتهٔ باقی‌مانده: سمت کلاینت جلوی دو عملیات Elevated هم‌زمان سختگیری نداشت — اصلاح سبک UI در ۲.۱.۴. |
| Windows Service: منبع واقعی SCM + تفکیک وضعیت‌ها + بدون Cache کهنه + رفرش پس از Start/Stop + عدم دست‌کاری سرویس هم‌نام | DONE (کد) / **NOT TESTED (فیزیکی)** | `serviceStatusInfo` از `QueryServiceStatusEx(SERVICE_STATUS_PROCESS)` می‌خواند؛ تفکیک start-pending/stop-pending/paused؛ UI هر ۵s تازه می‌کند (`refreshSvcLive`)؛ نام سرویس ثابت VISTORA و سرویس قدیمی v1.x هنگام نصب حذف می‌شود |

### Release (قرارداد ثابت)

| الزام | وضعیت | مدرک |
|---|---|---|
| فقط Installer + Checksum | DONE | Release v2.1.3: دقیقاً ۲ دارایی |
| بدون ZIP/HTML عمومی؛ بدون yalda-landing | DONE | بررسی دارایی‌ها + جست‌وجوی باینری نصاب (منفی) |
| Installer مستقل (بدون Node/DB) | DONE | Go + SQLite embedded + Inno |
| تاریخچهٔ Releaseها دست‌نخورده | DONE | ۱۵ تگ تاریخی موجود |

---

## ۳) شکاف‌های تستی (پیش از ۲.۱.۴)

1. مسیر Server→Local — **صفر پوشش** (BUG-1 دقیقاً از همین نقطه رد شد).
2. مسیر «کرش پس از پایداری ≥ ۲ دقیقه» — **صفر پوشش** (BUG-2).
3. درخواست `/api/local/activate-server` روی موتور سرور — بدون پوشش.
4. ماتریس وضعیت UI (Local/Server/عادی/SuperAdmin/Disconnected/Restarting) — پراکنده؛ یکپارچه نیست.
5. تست دو کلاینت مستقل برای چرخهٔ تغییر حالت — تکرار نشده بود.

## ۴) ریسک داده‌ها و Migration

- **هیچ Migration جدیدی لازم نیست** — تغییرات ۲.۱.۴ در منطق چرخهٔ اجرا و UI است؛ اسکیما v6
  دست‌نخورده می‌ماند.
- هیچ مسیر داده‌ای تغییر نمی‌کند؛ `switch-local` همان Root را نگه می‌دارد.

## ۵) نتیجهٔ ممیزی

- دو باگ بحرانی (BUG-1 بازگشت به Local؛ BUG-2 پانیک backoff ناظر) + پنج شکاف رفتاری
  (G-1..G-5) اثبات و برای اصلاح طراحی شدند (`VISTORA-2.1.4-DESIGN.md`).
- بقیهٔ تعهدات DONE با مدرک هستند — بازنویسی نمی‌شوند.
- موارد NOT TESTED: پنجرهٔ UAC فیزیکی، SCM واقعی ویندوز، تست فیزیکی LAN — صادقانه ثبت می‌شوند.
