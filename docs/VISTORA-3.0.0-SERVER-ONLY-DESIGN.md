# VISTORA 3.0.0 — طراحی معماری Server-Only

- **مبنا:** ممیزی `VISTORA-3.0.0-SERVER-ONLY-AUDIT.md`
- **نسخهٔ هدف:** `3.0.0` (تغییر معماری شکستن‌ده → Major)
- **اصل:** VISTORA فقط روی یک رایانهٔ مرکزی نصب می‌شود؛ همهٔ کاربران — از جمله کاربرِ خودِ سرور — از مرورگر و با `http://<IP-سرور>:<پورت>` متصل می‌شوند.

---

## D-1 — مدل اجرا (جایگزینی حالت پیش‌فرض)

| اجرا | امروز (2.1.4) | ۳.۰.0 |
|---|---|---|
| بدون پرچم | Supervisor + موتور Local + Tray | **سرور کنسولی** (چسبیده به کنسول، خروجی زنده در stdout، همان `runServerCore`) |
| `--server` | سرور | سرور (حفظ می‌شود — ImagePath سرویس‌های نصب‌شدهٔ موجود) |
| `--server-gui` | سرور + Tray + مرورگر | حذف؛ در صورت حضور در خط فرمان → پاک‌سازی خودکار کلید Run کهن + ادامه به‌عنوان سرور کنسولی |
| `--serve` | موتور فرزند Local | حذف |
| سرویس ویندوز | `--server` زیر SCM | بدون تغییر (SCM واقعی، StartAutomatic، Recovery 3×restart@60s) |
| `--open-ui` | — | **جدید**: خواندن `server.json` → انتخاب URL (IP خصوصی اول اگر Enabled و غیر-Loopback، وگرنه 127.0.0.1) → باز کردن مرورگر → خروج |

- **حذف:** `supervisor.go`، `localserver.go`، `modeswitch_test.go`، `tray_windows.go`/`tray_other.go`، `runEngine`/`listenStable`/`preferredPortFromPrefs`/`reuseRunningEngine`، ماشین‌کاری beat/heartbeat، پرچم‌های `--serve --port --idle-timeout --autostarted --restarts --no-browser`، ثابت‌های `PreferredPort/NoBrowserLifetime/UIGrace/ExitCodeRequested/DefaultIdleTimeout`، autostart مبتنی بر Run-key (`setAutostart`, `setServerAutostart`, `autostartStatus`, `autostartValue`).
- **ماندن حیاتی:** `--wait-parent`/`restartChildMode`، `reexecServerSelf`، `spawnDetachedProcess`، `acquireDataGuard(Wait)`، `writeLock`/`--exit` (توقف نمونهٔ کنسولی برای اسکریپت/Installer)، `gateUpgradeInProgress`، همهٔ one-shot ها.
- `App.ServerMode` همیشه `true` می‌شود؛ شاخه‌های مردهٔ `!ServerMode` در هندلرها حذف می‌شوند.
- **تک‌نمونه:** همان guard فایل + `engine.lock`؛ اجرای دوم → پیام «نمونهٔ دیگری فعال است» + خروج.

## D-2 — نقاط پایانی جدید فاز Setup (پیش از مدیرکل، فقط Loopback)

الگوی گیت یکسان با `handleSetupToken`: `remoteLoopback(r) && countActiveSuperAdmins()==0` + Audit. تا وقتی سرور فقط Loopback است، کل Wizard ذاتاً از خود سرور اجرا می‌شود؛ توکن setup هم که فقط Loopback صادر می‌شود — پس مدل تهدید بسته است.

| مسیر | متد | کار |
|---|---|---|
| `/api/setup/network/interfaces` | GET | کارت‌های شبکهٔ فعال + IPها + پرچم خصوصی + تنظیم فعلی (listen/port/enabled) |
| `/api/setup/network` | POST | ذخیرهٔ `server.json` (enabled/listen/port/allowedCidrs) با همان اعتبارسنجی PATCH ادمین + **بررسی اشغال پورت** (bind آزمایشی روی 0.0.0.0:port اگر ≠ پورت جاری) → پاسخ + Restart تأخیری (الگوی `requestRestartWithRoot`) |
| `/api/setup/network/firewall` | POST | ساخت/حذف قاعدهٔ فایروال پورت انتخابی از طریق Elevop (UAC روی خود سرور) + Poll نتیجهٔ واقعی |
| `/api/setup/status` (گسترش) | GET | + `diskFree`، `serviceInstalled/running/startup`، `schemaVersion` |

- Wizard با دریافت `restartNeeded` چرخهٔ Restart را می‌چرخاند (§D-4) و سپس سلامت را روی آدرس جدید بررسی می‌کند.
- مسیرهای حذف‌شده: `/api/local/*` (هر دو)، `/api/admin/server/switch-local`، `/api/heartbeat`، `PUT /api/prefs` (خودکار-اجرای Local).

## D-3 — معماری داده و مالکیت (تثبیت وضع موجود)

- همهٔ داده‌ها (DB + فایل‌ها + قالب‌ها + تنظیمات + بکاپ‌ها) در `<Data>` سرور؛ مرورگر فقط حالت UI جزئی (فیلترها/بازبودن پنل‌ها) را نگه می‌دارد.
- Data پیش‌فرض همان `{app}\Data` است (پیوستار ارتقا و سیاست Uninstall آزموده). Wizard گام ۲: اعتبارسنجی مسیر (نوشتن/خواندن)، فضای دیسک، ساخت ساختار، رد مسیرهای خطرناک (داخل پوشهٔ EXE، دایرکتوری‌های سیستم).
- LocalStorage تجاری: حذف شاخهٔ standalone؛ مسیر مهاجرت کنترل‌شدهٔ همان-مبدا با `POST /api/migrate` (idempotent با fingerprint) + **درون‌ریزی فایل JSON پشتیبان** از UI (مجوز `products.import`) — پوشش کاربران فایل استندالون قدیمی.

## D-4 — Wizard جدید ۷ گامی (بازطراحی `adminui.js`)

| گام | محتوا | نقاط پایانی |
|---|---|---|
| ۱. معرفی | معرفی VISTORA Server + نسخهٔ برنامه/Engine + «این رایانه میزبان اطلاعات مرکزی است» | `GET api/setup/status` |
| ۲. داده‌ها | مسیر فعلی، تغییر مسیر، آزمون نوشتن، فضای دیسک، ساخت ساختار، هشدار مسیرهای ناامن ارتقا | `GET status`, `POST data-folder` + چرخهٔ بازگشت سرور |
| ۳. شبکه | کارت‌ها/IPها، انتخاب Listen (IP یا همه)، پورت با **بررسی اشغال**، پیش‌نمایش URL نهایی، اجباری‌نبودن HTTPS، **هشدار HTTP** | `GET/POST api/setup/network` |
| ۴. فایروال | وضعیت قاعدهٔ پورت، ساخت با UAC در صورت نیاز، محدودهٔ خصوصی، نمایش نتیجهٔ واقعی | `POST api/setup/network/firewall` (+Poll) |
| ۵. مدیرکل | توکن → ساخت SuperAdmin با رمز قوی (Argon2id، حداقل ۱۲ نویسه) + ورود خودکار | `POST api/setup/token` → `POST api/setup` → `api/auth/login` |
| ۶. راه‌اندازی | تأیید DB/Migration، وضعیت سرویس (نصب/اجرا/Startup) + پیشنهاد نصب در صورت نبود، خودآزمایی TCP روی IP انتخابی | `GET status`, `POST api/admin/network/test`, `api/admin/server/service-op` (authed) |
| ۷. پایان | IP/پورت/URL، وضعیت سرویس/فایروال/DB، نام مدیرکل، دکمهٔ «بازکردن ویستورا» | تجمیع وضعیت‌ها |

- **چرخهٔ Restart (الزام مأموریت فاز ۵):** پس از اعمال شبکه: نمایش «در حال اعمال…» → درخواست ذخیره → انتظار توقف (poll با catch بی‌صدا) → poll سلامت روی آدرس جدید (حداکثر ۶۰ث) → تأیید API → ادامه/Retry. هیچ موفقیتی صرفاً از موفقیتِ «ارسال درخواست» اعلام نمی‌شود؛ ملاک، سلامتِ پس از بازگشت است.
- **مدیریت خطا (رفع «Failed to fetch»):** تمام fetchهای Wizard صاحب `.catch` می‌شوند و همهٔ پیام‌ها از `U.httpErrText` می‌گذرند؛ تفکیک: شبکه/اتصال («سرور در دسترس نیست»)، 401 (نشست منقضی → ورود)، 403 (مجوز)، 404 (مسیر)، 409 (تعارض)، 400 (اعتبارسنجی)، 5xx (خطای داخلی). سه نقطهٔ بدون catch فعلی: `adminui.js:1008, 1059, 1091` و نمایش‌های خام `914, 1000, 1053`.

## D-5 — کلاینت Server-Only

- `storage.js`: حذف MODE/standalone، شاخه‌های محلی load/save، `watchMode`، `startHeartbeat`؛ حفظ poll سلامت ۴ ثانیه‌ای + `engineStatus` (connecting/connected/disconnected) + 401→login. پیام قطع = «سرور VISTORA در دسترس نیست» + دکمهٔ تلاش دوباره.
- `ui.js`: حذف `applyEngineMode`, `initLocalServerCard`, `doActivateServer`, `initAutostartToggle`, `refreshPortableStatus`, `bindPortableCard`, `updateEngineChip`, بلوک reload حالت (`lg_mode_reload_ts`); چیپ → نشانگر «اتصال سرور» (متصل/در حال اتصال/قطع). حفظ `offerMigration` (مسیر کنترل‌شدهٔ مهاجرت مرورگر) و `LGUiPrefs`.
- `adminui.js`: حذف `snSwitchLocal`؛ بخش سرور/شبکه/سرویس باقی می‌ماند (تشکیل وضعیت زندهٔ ۵ ثانیه‌ای). حذف toggle خوداجرا (سرویس = خوداجرا).
- `template.html`: حذف `#modeBadge`, `#portableCard`, `#localServerCard`, `#autostartRow`; بنر قطع → «سرور در دسترس نیست».
- `themestore.js`: حذف شاخهٔ localStorage؛ فقط مسیر سروری.
- `help.js`/`help_topics.json`: بازنویسی متن‌های «نسخهٔ پرتابل» به معماری سرور-فقط.
- CSS: پاک‌سازی استایل‌های حذف‌شدگان.

## D-6 — Installer (تقویت Inno، حفظ AppId)

- **حفظ:** per-user + AppId فعلی + همهٔ ماشین‌ آلات ارتقا (ژورنال، گیت خروج 75، بلاک دانگرید، بکاپ ایمنی، مهاجرت v1.x، سیاست دادهٔ Uninstall). نام خروجی: `VISTORA-Setup-win64-v{ver}.exe` (نسخه‌دار، مطابق سابقه و CHECKSUMS).
- **افزودن:**
  - تسک «نصب Windows Service» (پیش‌فرض روشن): اجرای `VISTORA.exe --service-op install --data <Data>` با یک UAC (`ShellExecuteW runas`) از Installer؛ سپس `--service-op start`. لغو UAC ⇒ نصب سرویس حذف می‌شود (بدون شکست نصب) و Wizard گام ۶ دوباره پیشنهاد می‌دهد. تسک `firewall` برای پورت پیش‌فرض 47700 (محدودهٔ خصوصی)؛ Wizard در صورت تغییر پورت، قاعدهٔ نهایی را می‌سازد.
  - Uninstall: توقف سرویس (موجود) + **پرسش حذف سرویس** (پیش‌فرض: حذف — وگرنه سرویس یتیم می‌ماند) + پرسش قاعدهٔ فایروال + پرسش داده (موجود، پیش‌فرض حفظ). Uninstall ساکت: سرویس/فایروال حذف نمی‌شوند (محدودیت مستند)؛ داده همیشه حفظ.
  - مسیر بکاپ ایمنی از پروفایل کاربر به `Data\backups\installer-safety` داخل خود Data (قابل‌رؤیت برای سرویس/ادمین).
- **CI:** ماتریس نصب تمیز روی windows-2019/windows-2022/windows-latest؛ سناریوهای جدید: نصب سرویس از Installer، اجرای خودکار پس از بوت شبیه‌سازی‌شده (`sc qc` = AUTO_START)، سلامت 47700.

## D-7 — Migration امن (سخت‌سازی)

1. **ارث‌بری طبیعی ۲.۱.۴→۳.۰.0:** کاربر Local بدون حساب → سرویس با همان Data بالا می‌آید → setupPending → Wizard (شبکه/مدیرکل) → همهٔ داده‌ها سر جایشان. کاربر Server → سرویس با تنظیمات موجود، بدون Wizard.
2. **`--import-data` installer-grade:** اسنپ‌شات پیش از کپی (fatal در شکست) → کپی هش‌تأیید (sha256 هر فایل) → `--verify-data` → ماندن منبع + گزارش `IMPORT-RESULT.txt` + نشانگر `import-done.marker` برای idempotency → Retry امن.
3. **`POST /api/migrate`:** شکست اسنپ‌شات پیش از مهاجرت → fatal (رفع هشدار-بودن).
4. **v1.x:** مسیر Installer فعلی دست‌نخورده (هش‌درختی، گزارش، حفظ منبع با تغییر نام).
5. **پیش از v1.7:** پشتیبانی مستقیم نیست (ساختار Pre-SQLite)؛ مسیر مرحله‌ای مستند: v1.7 → ۳.۰.0.

## D-8 — امنیت (افزودنی‌ها)

- **Rate Limiting عمومی:** سطل توکن per-IP روی APIهای JSON (نه /files/): پایدار 180 req/min، burst 60، بدون شمارش Loopback (پیش‌بینی CI و ادمین محلی) + پاک‌سازی دوره‌ای؛ 429 با متن فارسی. محدودکنندهٔ Login فعلی دست‌نخورده.
- **هشدار HTTP:** Wizard گام ۳ (زمانی که Enabled و بدون TLS)، جعبهٔ شبکهٔ ادمین، و مستندات: «HTTP ترافیک را رمزنگاری نمی‌کند؛ فقط برای شبکهٔ خصوصی؛ برای اینترنت عمومی لایهٔ حفاظتی لازم است».
- باقی الزامات ممیزی DONE هستند و تغییر نمی‌کنند (Argon2id، نشست، RBAC، Audit، CSRFِ SameSite-Lax، اعتبارسنجی، Path Traversal، Secret، Log).

## D-9 — Build و CI

- `build_app.py`: فقط حالت engine (خروجی `engine/ui_embed/app.html`)؛ حذف حالت standalone و توکن‌هایش. حذف خروجی‌های ریشه: `vistora.html`, `new.html`, `list-gheimat.html`.
- حذف `tools/build_portable.sh` و `tools/build_server.sh`؛ نام دایرکتوری استیجینگ payload در `build_inno.sh` و workflowها: `dist/payload-win64`.
- `vistora-setup.yml`: فیلتر مسیرها به‌روز (حذف build_portable، افزودن فایل‌های جدید)؛ `vistora-release.yml`: همان دستور با مسیر جدید؛ `windows-real-tests.yml`: حفظ jobهای موتور/legacy/service.
- **Release عمومی ۳.۰.0:** فقط `VISTORA-Setup-win64-v3.0.0.exe` + `CHECKSUMS-SHA256.txt` (سفارش مأموریت؛ بدون ZIP/HTML/yalda).

## D-10 — تست‌های پذیرش

- **Go (واحد/ادغام):** حذف modeswitch؛ مهاجرت تست‌های هارنس Local به هارنس سرور؛ تست‌های جدید: گیت‌های setup/network (loopback، پیش-ادمین، اشغال پورت)، resolve URL برای `--open-ui`، Rate limiter، برچسب‌های runMode.
- **E2E جدید `tests/server/test_server_only_e2e.py`:** سلامت همیشه `mode=server`؛ 404/405 مسیرهای حذف‌شدهٔ Local؛ جریان کامل Wizard با تغییر پورت (چرخهٔ Restart واقعی)؛ ماتریس خطا (401/403/404/409/400/500/شبکه)؛ مهاجرت idempotent؛ اشغال پورت → خطای فارسی.
- **CI ویندوز:** چرخهٔ کامل نصب/سرویس/ارتقا (موجود) + سناریوهای D-6.
- **NOT TESTED صریح:** LAN دو-رایانه‌ای فیزیکی، UAC فیزیکی، Win10/11 فیزیکی، ریبوت، آنتی‌ویروس، ارتقا روی دادهٔ واقعی کاربر.

## D-11 — مستندات (۱۲ سند)

1. `SERVER-ONLY-ARCHITECTURE.md` (جدید) — 2. بازنویسی `INSTALL-WINDOWS.md` — 3. `WIZARD-GUIDE.md` — 4. `CLIENT-CONNECT-GUIDE.md` (بسیار ساده: «مرورگر را باز کنید، IP و پورت را وارد کنید، وارد شوید») — 5. `NETWORK-SETTINGS-GUIDE.md` — 6. `WINDOWS-SERVICE-GUIDE.md` — 7. `FIREWALL-GUIDE.md` — 8. به‌روزرسانی `BACKUP-RESTORE.md` — 9. به‌روزرسانی `MIGRATION-GUIDE.md` — 10. `UPGRADE-UNINSTALL-GUIDE.md` — 11. `SECURITY-HTTP.md` — 12. `VISTORA-3.0.0-TEST-RESULTS.md` + گزارش نهایی. + مدخل `RELEASE-NOTES.md`.

## D-12 — مدیریت شاخه و Commit

- فقط `develop/professional-foundation`؛ `main` دست‌نخورده؛ بدون Force Push؛ Commitهای معنادار تفکیک‌شده: (۱) ممیزی+طراحی، (۲) هستهٔ Server-Only موتور، (۳) کلاینت Server-Only + Wizard، (۴) Installer+CI، (۵) Migration/امنیت، (۶) مستندات+Release.
