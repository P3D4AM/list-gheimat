# گزارش نهایی مأموریت VISTORA — v2.1.0

> تاریخ: ۲۶ آذر ۱۴۰۵ (2026-12-17) · شاخه: `develop/professional-foundation`
> مطابق ساختار ۱۶-بندی مأموریت (الگوی v2.0.0) + برچسب‌گذاری صادقانه.

## ۱) کامیت شروع

`c650192` — یک کامیت بعد از تگ v2.0.0 (`7092dae`؛ شاخهٔ `main` = `1929ff6` دست‌نخورده).

## ۲) کامیت نهایی و تگ

`d543259` + برچسب انتشار `v2.1.0` — **۱۲ کامیت مأموریت** روی `develop/professional-foundation`؛ بدون Force Push؛ بدون تغییر `main`؛ تاریخ تگ‌های تاریخی محفوظ.

## ۳) فهرست فایل‌های تغییر یافتهٔ مهم

| حوزه | فایل‌ها |
|---|---|
| ماشین حالت Elevated | `engine/elevop.go` (جدید: وضعیت‌ها، شناسهٔ درخواست، اتمیک، watchdog)، `engine/svc_mgmt_windows.go` (ShellExecuteExW + سه مسیر + راستی‌آزمایی netsh/SCM + PID + set-startup)، `engine/svc_mgmt_other.go`، `engine/servermgmt.go`، `engine/main.go` |
| نقش‌ها | `engine/adminapi.go` (تغییرنام/حذف همه + تراکنش + tombstone)، `engine/store.go` (seed بر مبنای id + مهاجرت v4)، `engine/rbac.go` (seed گارد + مجوزهای whatsapp)، `engine/servermode.go` (بازسازی نقش مدیر کل در ویزارد)، `src/app/modules/multiuser.js` |
| WhatsApp | `engine/whatsapp.go`، `engine/whatsapp_sched.go`، `engine/whatsappapi.go`، `engine/whatsapp_test.go` (همه جدید)، `src/app/modules/whatsapp.js` (جدید)، `tools/build_app.py` |
| UI | `src/app/modules/adminui.js` (ماشین حالت + کارت زندهٔ سرویس + نوع شروع)، `src/app/modules/core.js` |
| تست | `engine/elevop_test.go` (جدید)، `engine/elevop_windows_test.go` (جدید)، `engine/server_test.go`، `engine/engine_test.go`، `tests/server/test_server_adminui.py` |
| CI/انتشار | `.github/workflows/vistora-setup.yml`، `.github/workflows/vistora-release.yml` (فیکس LNK + متن انتشار)، `tools/build_inno.sh`، `tools/build_portable.sh` |
| مستندات | `docs/VISTORA-2.1.0-BASELINE-AUDIT.md`، `docs/WHATSAPP-ENGINE-EVALUATION.md`، `docs/VISTORA-SECURITY-AUDIT.md`، `docs/VISTORA-2.1.0-FULL-AUDIT.md`، `docs/RELEASE-NOTES.md` |

## ۴) معماری عملیات Elevated (فازهای ۱ و ۲)

```
UI (adminui.js) ──POST {action}──▶ API ──▶ beginServiceOp/beginFirewallOp
                                          │  (شناسهٔ یکتا + watchdog ۱۵۰s)
        سه مسیر اجرا:                    ▼
        A) موتور Elevated غیرسرویسی → انجام مستقیم در فرایند
        B) موتور در بستر سرویس (SYSTEM) → helper بدون UAC (توقف سرویس جریان را نمی‌کشد)
        C) کاربر عادی → ShellExecuteExW runas → پنجرهٔ واقعی UAC → انتظار + کد خروج
                                          │
        والد پس از پایان helper: ادغام نتیجه + «راستی‌آزمایی مستقل»
        (netsh: کد خروج + تطبیق پورت — مستقل از زبان / SCM: گذار وضعیت)
                                          ▼
UI: GET service-op?id=<شناسه> → نمایش pending→uac→running→نتیجهٔ نهایی
```

نتیجهٔ کهنه هرگز به درخواست جدید نسبت داده نمی‌شود؛ رد UAC = «لغوشده»؛
«موفق» فقط با گذار راستی‌آزمایی‌شدهٔ واقعی.

## ۵) انتخاب فناوری WhatsApp + دلیل

**WAHA (WhatsApp HTTP API)** — سند کامل: `docs/WHATSAPP-ENGINE-EVALUATION.md`.
خلاصه: REST خالص + SDK رسمی Go (صفر وابستگی در باینری)، Groups API، نشست ماندگار،
متن‌باز بدون محدودیت پیام؛ رد whatsapp-web.js (نیازمند Node+Puppeteer در بسته و
ناپایداری فصلی مستند). بارگذاری استقرار (Docker روی سرور/NAS) در سند تصریح شده.

## ۶) معماری زمان‌بند WhatsApp (فاز ۴)

- تیک ۳۰ ثانیه؛ رخداد: روزانه=تاریخ / هفتگی=سال-هفته / ماهانه=سال-ماه.
- **Idempotency**: claim اتمیک در `whatsapp_log(key=job:occurrence)` — کرش/ری‌استارت = صفر تکرار.
- **بازیابی**: جبران عقب‌افتادگی تا GraceMinutes (پیش‌فرض ۱۲۰)؛ قدیمی‌تر = ثبت صادقانهٔ missed.
- محتوا: متن همیشه از دادهٔ زندهٔ SQLite ساخته می‌شود؛ پیوست PDF/PNG از خروجی خود برنامه.

## ۷) مدیریت Data و مهاجرت

بدون تغییر قرارداد v2.0.0 و کاملاً سازگار به عقب: همهٔ فایل‌های جدید
(`settings/elevops/`، `whatsapp/payloads/`، `settings/whatsapp.json`، جداول v4)
درون Data خودکفایند؛ پشتیبان WalkDir کل Data آنها را خودکار می‌گیرد؛
`--verify-data`، `--import-data` و مهاجرت نصاب دست‌نخورده و سبز.

## ۸) میان‌برها، نصاب و Uninstaller

ساختار Inno بدون تغییر (per-user، دسکتاپ+استارت با نام فارسی و `--data` صریح،
unins000 استاندارد، Data همیشه محفوظ). تنها تغییر CI: راستی‌آزمایی قطعی LNK
(COM روی کپی ASCII + پرچم‌های باینری) پس از شکستن تست قدیمی روی ایمیج تازهٔ Runner.

## ۹) نتایج تست‌های خودکار (این ماشین — لینوکس)

| مجموعه | نتیجه |
|---|---|
| موتور Go (شامل race در CI، ۹ تست elevop، ۷ تست WhatsApp با WAHA فیک، تست بازطراحی نقش، مهاجرت v4) | **سبز** |
| منطق نصاب Go | **سبز** |
| واحد JS | **419 PASS** |
| UI مدیریت (Chromium + موتور واقعی؛ شامل پنل WhatsApp و تغییرنام مدیر کل) | **60 PASS / 0 FAIL** |
| پذیرش چندکاربره | **67 PASS / 0 FAIL** |
| فعال‌سازی Local→Server | **9 PASS / 0 FAIL** |
| امنیت e2e (تزریق واقعی مرورگر) | **22 PASS / 0 FAIL** |
| خروجی‌های واقعی (PDF/XLSX/PPTX هندسه‌سنجی) | **42 PASS / 0 FAIL** |
| ویژگی‌های موتور قالب | **83 PASS / 0 FAIL** |
| رگرسیون کامل اپ | **ALL OK — صفر خطای JS** |

## ۱۰) نتایج تست ویندوز واقعی (GitHub Actions windows-latest)

هر سه Workflow سبز روی کد نهایی:
- **Windows (real)**: تست‌های Go روی ویندوز واقعی — شامل تست Elevated مستقیم
  فایروال با netsh واقعی (نصب/حذف قاعده + راستی‌آزمایی) و E2E سازگاری v1.x.
- **VISTORA Setup (Inno)**: E2E کامل نصب/ارتقا/حذف/مهاجرت v1.7→VISTORA + راستی‌آزمایی
  میان‌بر با روش جدید.
- **VISTORA Release**: ساخت + انتشار خودکار پس از تگ؛ دقیقاً ۲ دارایی.

## ۱۱) نواقص خودکشف‌شده (خلاصه — کامل: FULL-AUDIT)

۱. باگ پنهان seed نقش‌ها (تصادم PK پس از تغییرنام → کرش بازگشایی DB) — رفع و تست.
۲. خودکشی جریان گزارشگر در restart سرویس — رفع با مسیر helper.
۳. قاعدهٔ فایروال با پورت کهنه (ریشه‌یابی F5) — رفع با پارامتر صریح.
۴. موفقیت کاذب از نتیجهٔ کهنه (ریشه‌یابی F2) — رفع با شناسهٔ درخواست.
۵. شکنندگی تست LNK روی ایمیج تازهٔ Runner — رفع در هر دو Workflow.
(+ ۴ باگ خودی مهارشده پیش از کامیت.)

## ۱۲) نتیجهٔ تست اتصال رایانهٔ دوم (سناریوی D)

مانند v2.0.0، در CI تک‌نمونه شبیه‌سازی شد (خودآزمایی چندکاربرهٔ واقعی سبز).
**تست فیزیکی LAN دوسطجه‌ای انجام نشد** — همان دستورالعمل v2.0.0: نصب روی یک
سیستم، فعال‌سازی سرور + قاعدهٔ فایروال، باز کردن آدرس از رایانهٔ دوم.

## ۱۳) نتیجهٔ تست ارتقا

- v2.0.0 → v2.1.0: E2E ارتقا (همان مسیر) در CI ویندوز سبز — Data حفظ شد.
- سازگاری v1.5–v1.7: مهاجرت E2E در CI سبز (قرارداد تغییر نکرد).
- ارتقا از نصب فیزیکی واقعی کاربر: مانند v2.0.0 — روی ماشین واقعی اجرا نشد.

## ۱۴) آدرس انتشار

https://github.com/P3D4AM/list-gheimat/releases/tag/v2.1.0
(دقیقاً ۲ دارایی عمومی: `VISTORA-Setup-win64-v2.1.0.exe` + `CHECKSUMS-SHA256.txt`؛
انتشارهای تاریخی دست‌نخورده.)

## ۱۵) نام و مشخصات نصاب

`VISTORA-Setup-win64-v2.1.0.exe` — **8,916,773 بایت (≈8.5 MB)** — ویندوز ۱۰/۱۱ x64، per-user بدون Administrator.

## ۱۶) SHA-256

```
eb2c14998df8388ed7be7fd26692b9305b879437ef86c7af005a42c731608b39 *VISTORA-Setup-win64-v2.1.0.exe
```

---

## موارد باقی‌مانده و تست‌نشده (شفافیت کامل)

1. **پنجرهٔ UAC تعاملی (مسیر C)** با کاربر استاندارد روی ویندوز واقعی — ساختار کامل،
   تست‌شده تا مرز سیستم‌عامل؛ نمایش پنجره نیازمند تعامل انسانی است. دستورالعمل
   تأیید: روی ویندوز با حساب عادی، «افزودن قاعدهٔ فایروال» را بزنید — باید پنجرهٔ
   UAC واقعی ظاهر شود و پس از تأیید، state در UI تا «انجام شد و راستی‌آزمایی شد» برود.
2. **اتصال واقعی WAHA→WhatsApp** (QR/گروه/ارسال با حساب واقعی) — قرارداد با WAHA
   فیک کامل تست شد؛ استقرار WAHA (docker) و جفت‌شدن حساب روی ماشین کاربر لازم است.
3. **LAN دوسطجه‌ای فیزیکی** (بند ۱۲).
4. **ارتقا از نصب فیزیکی واقعی v1.5/v1.6** (نه بیلد CI) — همان منطق مهاجرت تست‌شده.
5. **امضای دیجیتال EXE** — همچنان در حیطهٔ مالک محصول (هشدار SmartScreen محتمل).
6. **ثبت رسمی علامت تجاری/دامنه** — بر عهدهٔ مالک (مانند v2.0.0).
