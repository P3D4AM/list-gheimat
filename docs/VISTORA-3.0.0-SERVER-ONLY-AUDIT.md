# VISTORA 3.0.0 — ممیزی جامع معماری پیش از مهاجرت به Server-Only

- **تاریخ:** 1405/10/08 (2026-12-29)
- **مبنا:** `develop/professional-foundation` @ `db1690f` (v2.1.4 — آخرین انتشار عمومی)
- **دامنه:** کل مخزن — موتور Go، کلاینت JS، Installer، CI/CD، داده و امنیت
- **روش:** کاوش مستقیم کد (ارجاع فایل:خط در سراسر سند)، اجرای بررسی‌های خودکار، مطالعهٔ مستندات موجود

این سند طبق مأموریت، **پیش از هر تغییری** وضعیت هر قابلیت را ثبت می‌کند و مشخص می‌کند چه چیزی قابل استفادهٔ مجدد است و چه چیزی بازطراحی یا حذف می‌شود.

---

## ۰. جمع‌بندی اجرایی

معماری فعلی یک **باینری دوحالته** است: حالت Local (موتور تک‌کاربرهٔ پرتابل با Supervisor و Tray) و حالت Server (چندکاربره با احراز هویت). مأموریت ۳.۰.۰ حالت Local را به‌طور واقعی حذف می‌کند؛ **~۹۰٪ زیرساخت سرور، احراز هویت، RBAC، Backup و Installer از قبل آمادهٔ استفادهٔ مجدد است** و حجم اصلی کار در ۵ ناحیه است: (۱) حذف مسیرهای Local، (۲) بازطراحی Wizard با ترتیب جدید و نقاط پایانی setup-scoped، (۳) رفع ریشه‌ای «Failed to fetch»، (۴) نصب سرویس توسط Installer، (۵) سخت‌سازی Migration.

---

## ۱. ساختار Engine و نحوهٔ اجرا — **DONE (بازطراحی حالت پیش‌فرض)**

- نقطهٔ ورود: `engine/main.go:226` — پرچم‌ها: `--port --data --no-browser --idle-timeout --serve --exit --autostarted --restarts --version --restore --import-data --purge-data --yes --verify-data --server --server-gui --setup-server --server-port --service-op --firewall-op --op-id --start-type --fw-port --fw-cidrs --wait-parent`
- اجرای بدون پرچم = `runSupervisor` (`supervisor.go:89`): Tray + فرزند `--serve` داخل Job Object + چرخهٔ Backoff خرابی (1s/2s/5s/10s/30s، پنجرهٔ پایداری ۲ دقیقه).
- حالت سرور: `--server` / `--server-gui` → `runServer` (`servermode.go:187`) → `runServerCore` (شنیدن روی `server.json`، پیش‌فرض 127.0.0.1:47700).
- سرویس ویندوز: `svc_windows.go:37` — سرویس **واقعی SCM** (`svc.Run`, AcceptStop/Shutdown) با ImagePath `--server --data <root>`.
- Resolves داده: `resolveDataRoot` (`main.go:636`) — پرچم `--data` → `install.marker` (نسبی یا **مطلق**) → پیش‌فرض `<exeDir>/Data`.
- **قضاوت:** زیرساخت کامل است؛ حالت پیش‌فرض (بدون پرچم) باید از Supervisor→Local به «سرور کنسولی» تغییر کند. Supervisor/Tray/`--serve` حذف می‌شوند؛ `--server` برای سازگاری ImagePath سرویس‌های نصب‌شدهٔ موجود حفظ می‌شود.

## ۲. Local Mode — **DONE (هدف حذف)**

- موتور Local: `runEngine` (`main.go:443`)، شنیدن فقط Loopback (`listenStable`, `main.go:586`)، پورت ترجیحی 47699 از `settings/preferences.json`.
- چرخهٔ تغییر حالت (v2.1.4): intent در `settings/local-restart.json` با TTL ۵ دقیقه (`localserver.go`)، کد خروج 86، `applyLocalRestartIntent` در Supervisor، بازگشت Server→Local با `handleAdminSwitchLocal` (`servermgmt.go:483`) + reexec جداشده.
- فعال‌سازی سرور از Local: `POST /api/local/activate-server` (Loopback) → intent `server-gui` → خروج 400ms بعد.
- **قضاوت:** این چرخه دقیقاً همان چیزی است که مأموریت حذف آن را می‌خواهد. حذف کامل: `localserver.go`، `supervisor.go`، `modeswitch_test.go`، شاخهٔ Local در `buildHandler` (`server.go:29`)، مسیرهای `/api/local/*`، `switch-local`، UI مربوطه. **اما** `--wait-parent`/`restartChildMode`، `reexecServerSelf` و `spawnDetachedProcess` متعلق به چرخهٔ Restart خودِ سرورند و **باقی می‌مانند**.

## ۳. مسیرهای API و Middleware — **DONE (تعداد کم حذف می‌شود)**

- سرور: public — `/`, `/login`, `/setup`, `/api/health`, `/api/auth/*`, `/api/setup{,/status,/token,/data-folder}`؛ authed — داده، فایل‌ها، بکاپ، ادمین، WhatsApp، شبکه، چرخهٔ حیات (`server.go:62-145`).
- گاردها: `authz` → `requirePerm` (۶۰+ مجوز) → `adminMutationGate`؛ دیوار IP با `clientAllowed` (RFC1918/ULA + CIDR) و ضد DNS-rebinding با `allowedHost`.
- **قضاوت:** معماری سالم و متمرکز؛ فقط ۳ مسیر Local حذف می‌شود (`/api/local/activate-server`, `/api/local/server-mode`, `/api/admin/server/switch-local`) و ۳ مسیر setup جدید اضافه می‌شود (شبکه/فایروال در فاز setup).

## ۴. SQLite و مدیریت دیتابیس — **DONE (بدون تغییر)**

- modernc.org/sqlite، WAL + busy_timeout=5000 + synchronous=NORMAL + foreign_keys=ON (`store.go:27`).
- مهاجرت‌های نسخه‌دار درون‌کد (v1..v6) هرکدام در یک تراکنش + جدول `schema_migrations` — idempotent.
- هم‌زمانی: بازبینی بهینه (revision) روی PUT state، تراکنش اتمی `SaveStateAtomic`، قفل نگهداشت خواندن/نوشتن برای Backup/Restore.

## ۵. تصاویر، اسناد و فایل‌ها — **DONE (بدون تغییر)**

- مسیرهای نسبی در DB (`files.rel_path`)، سرو زیر `/files/<rel>` با `safeJoin` + `relPathSafe` + `checkNoSymlink` + مجوز درختی.
- آپلود همیشه با نام تولیدی سرور؛ بدون Path Traversal شناخته‌شده.

## ۶. تنظیمات و اطلاعات برنامه — **DONE (پاک‌سازی جزئی)**

- `settings/server.json` (Listen/Port/CIDR/TLS/نشست‌ها، ذخیرهٔ 0600)، `settings/preferences.json` (پورت ترجیحی — فقط Local؛ حذف می‌شود)، `user_prefs` در DB.
- **قضاوت:** server.json محور معماری جدید می‌ماند.

## ۷. کاربران، نقش‌ها و نشست‌ها — **DONE (بدون تغییر)**

- Argon2id (19MiB/t=2/p=1) + مقایسهٔ زمان-ثابت؛ کوکی `lg_session` با HttpOnly + SameSite=Lax + Secure(در TLS).
- ابطال: logout/logout-all، تغییر رمز، ادمین (per-session/per-user/all)، پس از Restore، Janitor هر ۱۰ دقیقه.

## ۸. Windows Service و چرخهٔ عمر — **DONE به‌عنوان زیرساخت / PARTIAL به‌عنوان محصول**

- سرویس واقعی SCM با StartAutomatic + Recovery (3×restart@60s) از درون برنامه با UAC (`svc_mgmt_windows.go`).
- **شکاف‌ها:** Installer سرویس را **نصب نمی‌کند** (فقط برنامه)، Uninstall سرویس و قاعدهٔ فایروال را **حذف نمی‌کند** (only stop)، حساب سرویس LocalSystem است (بدون تأمین ACL صریح Data).
- **قضاوت:** برای ۳.۰.۰ — Installer باید سرویس را با یک UAC نصب/اجرا کند؛ Uninstall باید سرویس/فایروال را با سؤال حذف کند.

## ۹. Wizard نصب اولیه و شبکه — **PARTIAL (بازطراحی کامل ترتیب و خطاها)**

- Wizard فعلی ۸ گامی (`adminui.js:777-1185`): وضعیت → پوشهٔ داده → سلامت DB → مدیرکل → شبکه → آدرس‌ها → فایروال → پایان.
- **بیماری‌های تأییدشده:**
  - **BROKEN — «Failed to fetch»:** سه فراخوانی بدون `.catch` (`adminui.js:1008, 1059, 1091`) → انجماد Wizard با UI کهنه؛ و ۳ جا نمایش خام `e.message` انگلیسی (`914, 1000, 1053`) در حالی که `U.httpErrText` موجود است و همین خطا را فارسی می‌کند (`utils.js:176`).
  - **PARTIAL:** `PATCH api/admin/server` فقط ذخیره می‌کند و `restartNeeded` برمی‌گرداند؛ Wizard آن را نادیده می‌گیرد → آدرس‌های گام بعدی واقعاً bind نشده‌اند.
  - **PARTIAL:** بررسی اشغال پورت قبل از اعمال وجود ندارد (فقط بازهٔ 1024-65535).
  - ترتیب گام‌ها با مأموریت نمی‌خواند (شبکه باید قبل از مدیرکل باشد؛ نیازمند نقاط پایانی setup-scoped).
- **قضاوت:** بازطراحی به ۷ گام مأموریت + نقاط پایانی `/api/setup/network/*` (Loopback + پیش از مدیرکل) + چرخهٔ Restart صادقانه با وضعیت‌های گام‌به‌گام.

## ۱۰. تنظیمات پورت، IP و Firewall — **PARTIAL**

- `bindAddr()`: Enabled=false ⇒ همیشه Loopback (`servermode.go:126`) — پیش‌فرض امن.
- PATCH اعتبارسنجی Listen (127.0.0.1/localhost/0.0.0.0/IP محلی) و پورت دارد؛ `localInterfaces()` IPهای خصوصی را می‌شناسد؛ فایروال با `netsh` محدودهٔ خصوصی/CIDR + تأیید پس از عمل.
- **شکاف:** بدون بررسی اشغال پورت پیش از Restart؛ Rule فایروال فقط درون برنامه (نه Installer).

## ۱۱. Installer و فایل‌های Release — **PARTIAL (تقویت، نه بازنویسی)**

- Inno Setup واقعی (`installer-inno/vistora.iss`, 1566 خط): AppId پایدار، per-user، ارتقای ژورنالی با گیت خروج 75، بلاک دانگرید، بکاپ ایمنی قبل ارتقا (robocopy + integrity_check)، مهاجرت v1.x، سیاست دادهٔ Uninstall (پیش‌فرض حفظ، دو تأیید برای حذف).
- Release CI (`vistora-release.yml`): تگ → EXE با UI جاسازی‌شده → `VISTORA-Setup-win64-vX.Y.Z.exe` + `CHECKSUMS-SHA256.txt` — **منطبق با مأموریت**؛ خروجی‌های Portable/Server/HTML فقط CI-داخلی‌اند اما اسکریپت‌هایشان هنوز زنده‌اند.
- **شکاف‌ها:** بدون نصب سرویس/فایروال؛ بکاپ ایمنی در مسیر ثابت `%LOCALAPPDATA%\VISTORA-Backups`؛ بدون گزینهٔ حذف سرویس در Uninstall.
- **قضاوت:** حفظ AppId و مدل per-user برای پیوستار ارتقا (دادهٔ کاربران جابه‌جا نمی‌شود)؛ افزودن تسک نصب سرویس (یک UAC)، تسک فایروال پورت پیش‌فرض، حذف سرویس/فایروال در Uninstall با سؤال، و حذف اسکریپت‌های Portable/Server ZIP.

## ۱۲. Backup و Restore — **DONE (بدون تغییر عمده)**

- فرمت ZIP 2: manifest با SHA-256 + DB (`VACUUM INTO`) + همهٔ فایل‌ها + قالب‌ها + تنظیمات؛ ضد zip-slip/بمب/تکراری؛ بررسی integrity + FK؛ بکاپ خودکار پیش از Restore؛ تعویض اتمی درخت با Rollback واقعی؛ ابطال نشست‌ها پس از Restore.
- **یادداشت:** عدم تطابق شمار رکورد فقط هشدار است؛ ZIP رمزنگاری ندارد (قابل قبول در LAN، مستند می‌شود).

## ۱۳. Update و Upgrade — **DONE (CI-آزموده)**

- ژورنال PRECHECK→COMMITTED، گیت `gateUpgradeInProgress` (خروج 75)، بازیابی ارتقای ناتمام، بلاک دانگرید، E2E واقعی در CI (از جمله با سرویس در حال اجرا).

## ۱۴. وابستگی به LocalStorage — **PARTIAL (پاک‌سازی)**

- حالت engine/سرور **صفر دادهٔ تجاری** در مرورگر می‌نویسد؛ کلیدهای موجود: `pricelist_fa_v1` (فقط build استندالون — حذف می‌شود)، `lg_theme_shared_v1` (استندالون — حذف)، UI-stateها (`pricelist_dark_v1`, `lg_studio_panel_v1`, `pricelist_help_onboard_v1`) که همتای سروری دارند.
- **قضاوت:** حذف build استندالون + شاخه‌های محلی مربوطه؛ حفظ مسیر «مهاجرت کنترل‌شدهٔ یک‌باره» از LocalStorage همان-مبدا با `POST /api/migrate` (idempotent با fingerprint) + افزودن درون‌ریزی فایل JSON پشتیبان.

## ۱۵. ارجاعات به Portable / Local Activation / Local Engine — **PARTIAL (حذف در ۳.۰.0)**

- کد: `localserver.go`, `supervisor.go`, شاخه‌های Local در `main.go/server.go/servermgmt.go/api.go/autostart_windows.go`.
- UI: `#modeBadge` («پرتابل»), `#portableCard` (بکاپ ZIP پرتابل), `#localServerCard` (#btnActivateServer), `#autostartRow`, `snSwitchLocal`, متن راهنمای «نسخهٔ پرتابل» (`help.js:278`), `applyEngineMode`/`doActivateServer` در `ui.js:1352-1450`.
- Build: `tools/build_portable.sh`, `tools/build_server.sh`, خروجی‌های ریشهٔ مخزن (`vistora.html`, `new.html`, `list-gheimat.html`), حالت standalone در `build_app.py`.

## ۱۶. امنیت در برابر حداقل‌های مأموریت — **PARTIAL (Rate Limiting)**

| الزام | وضعیت | مکان |
|---|---|---|
| Argon2id | DONE | `auth.go:41` |
| نشست امن + ابطال | DONE | `auth.go`, `adminapi.go:818` |
| Rate Limiting | **PARTIAL** — فقط Login (per-account 5/15min + per-IP 20) | `auth.go:255`؛ سایر API بدون محدودیت |
| RBAC سمت سرور | DONE | `rbac.go`, `server.go:199` |
| Audit Log | DONE | 17+ رویداد |
| CSRF متناسب | DONE (SameSite=Lax + same-origin + Host allowlist، بدون توکن) | `server.go:311` |
| اعتبارسنجی ورودی | DONE | `validate.go` + سقف بدنه |
| Path Traversal | DONE (لایه‌ای) | `server.go:563-668` |
| محدودسازی Listen | DONE | `bindAddr`, `clientAllowed` |
| محافظت Secret | DONE (توکن setup فقط hash؛ 0600) | `servermode.go:438` |
| Log بدون دادهٔ حساس | DONE | `server.go:335` |
| هشدار HTTP در UI/مستندات | **MISSING** | — باید اضافه شود |

## ۱۷. Migration نسخه‌های قبلی — **PARTIAL (سخت‌سازی `--import-data`)**

| مسیر | Idempotent | بکاپ اول | تأیید شمار/هش | Retry |
|---|---|---|---|---|
| LocalStorage → `POST /api/migrate` | بله (fingerprint) | هشداری (نه fatal) | شمارش بله | بله |
| پوشهٔ Data → `--import-data` | خیر (فقط رد اگر مقصد پر) | **خیر** | **خیر** | **خیر** |
| v1.x Installer (datamigrate) | بله | بله | بله (هش‌درختی) | بله |
| Schema v1..v6 | بله | — (DDL تراکنشی) | بله | ایمن |

- سناریوی ارتقای واقعی ۲.۱.۴→۳.۰.0 (کاربر Local بدون حساب کاربری): DB همان v6 است؛ گیت setup فقط «مدیرکلی نیست»؛ Wizard اجرا می‌شود و **داده‌ها سر جای خود می‌مانند** — بدون نیاز به جابه‌جایی.
- **قضاوت:** اسنپپیش از مهاجرت باید fatal شود؛ `--import-data` به الگوی installer-grade ارتقا می‌یابد (اسنپ‌شات → کپی هش‌تأیید → `--verify-data` → ماندن منبع + نشانگر idempotency + retry).

## ۱۸. تست‌ها — **PARTIAL (تغییر مجموعه‌ها)**

- سبز فعلی: Go با `-race`، 427 واحد JS، ماتریس 55 سناریویی تغییر حالت، 18 مجموعهٔ E2E در `tests/run_all.sh`.
- حذف‌شده‌ها: `modeswitch_test.go`، `test_mode_switch_e2e.py`، `test_local_activation.py`، هارنس `newTestApp` (8+3 تست باید به هارنس سرور مهاجرت کنند).
- جدید: E2E سرور-فقط (سلامت، حذف مسیرهای Local، Wizard ۷ گامی با چرخهٔ Restart، ماتریس خطاها، اشغال پورت، idempotency مهاجرت).

---

## ۱۹. جدول تصمیم: استفادهٔ مجدد / بازطراحی / حذف

| جزء | تصمیم |
|---|---|
| runServerCore, SCM, guard, authz, RBAC, Backup, Upgrade-gate, Elevop | **استفادهٔ مجدد دست‌نخورده** |
| `--server` (سازگاری ImagePath), `--wait-parent`, reexec, restart machinery | **استفادهٔ مجدد** |
| Supervisor, Tray, `--serve`, localserver, mode-switch, autostart Run-key, `--server-gui`, `--idle-timeout`, `--restarts` | **حذف** |
| build standalone, root HTMLها, build_portable.sh, build_server.sh | **حذف** |
| Wizard | **بازطراحی** (۷ گام + نقاط پایانی setup + مدیریت خطا/Restart) |
| Installer | **تقویت** (نصب سرویس/فایروال + حذف در Uninstall) |
| `--import-data`, pre-migration snapshot | **سخت‌سازی** |
| Rate Limiting عمومی, هشدار HTTP | **افزودن** |
| installer/ (legacy v1.x), E2E-C, legacy uninstaller job | **حفظ** (مسیر مهاجرت واقعی کاربران قدیمی) |

## ۲۰. موارد NOT TESTED (واقعی و صریح)

- دسترسی فیزیکی دو رایانه در LAN واقعی (CI فقط Loopback را می‌بیند؛ خودآزمایی TCP داخل همان ماشین است).
- UAC تعاملی روی ویندوز واقعی استاندارد (CI روی runner اجرا می‌کند).
- Windows 10 / Windows 11 کلاینت‌های فیزیکی x64 (CI فقط Windows Server دارد).
- ریبوت ویندوز، آنتی‌ویروس/SmartScreen.
- Upgrade روی دادهٔ کاربر واقعی (CI از canary استفاده می‌کند).

این فهرست در گزارش نهایی ۳.۰.0 هم تکرار می‌شود؛ هیچ‌کدام به‌عنوان تست واقعی LAN گزارش نخواهند شد.
