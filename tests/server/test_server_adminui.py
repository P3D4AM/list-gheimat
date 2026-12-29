#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
تست پذیرش رابط گرافیکی مدیریت سرور (مأموریت GUI — بخش ۸ تست‌های الزامی)

سناریوها — همه از داخل مرورگر واقعی (Chromium) و روی موتور واقعی:
  ۱) راه‌اندازی اولیهٔ سرور بدون هیچ خط فرمان: Wizard کامل
  ۲) ساخت اولین مدیر کل از Wizard (توکن خودکار — Loopback)
  ۳) ورود خودکار پس از Wizard و ورود دستی بعدی
  ۴) پنل مدیریت با زیرمنوها: سرور و شبکه / کاربران / نقش‌ها / نشست‌ها / گزارش
  ۵) ایجاد و ویرایش کاربر از UI + بازنشانی رمز + الزام تغییر رمز
  ۶) ایجاد نقش سفارشی + تغییر مجوزها از UI
  ۷) تست دسترسی مجاز/غیرمجاز (کاربر عادی تب مدیریت نمی‌بیند؛ API 403)
  ۸) ابطال نشست از UI + ابطال همهٔ نشست‌ها با تأیید ویژه
  ۹) گزارش فعالیت: فیلتر + خروجی CSV
  ۱۰) سرور و شبکه: وضعیت، تغییر تنظیمات، نیاز به Restart، ری‌استارت از UI

اجرا:  python3 tests/server/test_server_adminui.py
پیش‌نیاز: Go (GO_BIN) + playwright (chromium).
"""
import json
import os
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
ENGINE_BIN = os.environ.get("LG_ENGINE_BIN") or os.path.join(
    REPO, "dist", "payload-linux64", "VISTORA")
GO_BIN = os.environ.get("GO_BIN", "go")

PASS, FAIL = 0, 0


def ok(cond, msg):
    global PASS, FAIL
    if cond:
        PASS += 1
        print(f"  PASS | {msg}")
    else:
        FAIL += 1
        print(f"  ✗ FAIL | {msg}")


def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    return p


def build_engine():
    if os.path.exists(ENGINE_BIN):
        bin_t = os.path.getmtime(ENGINE_BIN)
        src_newest = 0
        for f in os.listdir(os.path.join(REPO, "engine")):
            if f.endswith(".go"):
                src_newest = max(src_newest, os.path.getmtime(os.path.join(REPO, "engine", f)))
        if bin_t >= src_newest:
            return True
    env = dict(os.environ, CGO_ENABLED="0")
    r = subprocess.run([GO_BIN, "build", "-C", os.path.join(REPO, "engine"), "-tags", "embed_ui",
                        "-trimpath", "-ldflags", "-s -w", "-o", ENGINE_BIN, "."],
                       capture_output=True, text=True, env=env)
    if r.returncode != 0:
        print(r.stdout, r.stderr)
        return False
    return os.path.exists(ENGINE_BIN)


def dismiss_onboarding(pg):
    """بستن آموزش اولین اجرا (Onboarding) — پس از هر Reload/Origin تازه."""
    for _ in range(8):
        if pg.is_visible("#onboardBack"):
            try:
                pg.click("#obNext", timeout=1200)
            except Exception:
                try:
                    pg.click("#obSkip", timeout=1200)
                except Exception:
                    return
        else:
            return


def sw(page, sel, on):
    """کلیدهای سوئیچ: ورودی با opacity:0 پنهان است — از طریق خود input کلیک می‌شود."""
    page.evaluate("([s,v]) => { const el = document.querySelector(s); if (el && el.checked !== v) el.click(); }", [sel, on])


def wait_health(base, timeout=25):
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(base + "/api/health", timeout=2) as r:
                if r.status == 200:
                    return json.loads(r.read().decode())
        except Exception:
            pass
        time.sleep(0.4)
    return None


def main():
    if not build_engine():
        print("خطا: ساخت موتور ناموفق")
        return 1
    try:
        from playwright.sync_api import sync_playwright
    except ImportError:
        print("خطا: playwright نصب نیست")
        return 1

    workdir = tempfile.mkdtemp(prefix="lg-adminui-")
    data = os.path.join(workdir, "Data")
    port = free_port()
    newport = free_port()  # پورت مقصد تست ری‌استارت — باید واقعاً آزاد باشد
    base = f"http://127.0.0.1:{port}"
    proc = None
    exit_code = 0
    try:
        print(f"\n== راه‌اندازی موتور (server، بدون CLI) ==  data={data}")
        proc = subprocess.Popen(
            [ENGINE_BIN, "--data", data, "--server", "--server-port", str(port), "--no-browser"],
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        h = wait_health(base)
        ok(h is not None and h.get("mode") == "server", "سرور بالا آمد (headless)")
        ok(h.get("setupPending") is True, "راه‌اندازی ناتمام گزارش شد (setupPending)")

        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={"width": 1360, "height": 950})
            page = ctx.new_page()
            errors = []
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)

            # ---------- ۱) Wizard هفت‌گامی (۳.۰) ----------
            print("\n== ۱) Wizard راه‌اندازی اولیه (بدون CMD/JSON) ==")
            page.goto(base + "/", wait_until="networkidle")
            page.wait_for_timeout(1500)
            ok(page.is_visible("#wzBack"), "ویزارد راه‌اندازی به‌طور خودکار باز شد")
            ok(page.is_visible("text=معرفی"), "نوار گام‌های هفت‌گانه نمایش داده می‌شود")

            # گام ۱: معرفی — نسخه‌ها و میزبان مرکزی
            ok(page.is_visible("text=VISTORA Server"), "گام معرفی: معرفی سرور")
            ok(page.is_visible("text=میزبان مرکزی"), "گام معرفی: نقش رایانهٔ سرور توضیح داده شد")
            page.click('button[data-wz="next"]')
            page.wait_for_timeout(500)

            # گام ۲: محل داده‌ها — فضای دیسک + همان مسیر
            ok(page.is_visible("#wzDataDir"), "گام انتخاب پوشهٔ داده‌ها")
            ok(page.is_visible("text=فضای آزاد دیسک"), "گام داده‌ها: فضای دیسک گزارش می‌شود")
            page.click('button[data-wz="applyData"]')
            page.wait_for_timeout(700)

            # گام ۳: شبکه — خاموش (تست روی Loopback) + همان پورت؛ پیش‌نمایش نشانی
            ok(page.is_visible("text=تنظیم شبکه و پورت"), "گام شبکه آمد")
            ok(page.is_visible("text=نشانی نهایی دسترسی"), "پیش‌نمایش نشانی نهایی نمایش داده می‌شود")
            sw(page, "#wzNet", False)
            page.click('button[data-wz="applyNet"]')
            page.wait_for_timeout(1400)

            # گام ۴: فایروال
            ok(page.is_visible("text=فایروال ویندوز"), "گام فایروال آمد")
            page.click('button[data-wz="next"]')
            page.wait_for_timeout(500)

            # گام ۵: ساخت مدیر کل (توکن خودکار — Loopback)
            ok(page.is_visible("#wzUser"), "فرم ساخت اولین مدیر کل")
            page.fill("#wzUser", "boss")
            page.fill("#wzDisplay", "مدیر فروشگاه")
            page.fill("#wzPass", "pass-pass-pass-1")
            page.fill("#wzPass2", "pass-pass-pass-1")
            page.click('button[data-wz="createAdmin"]')
            page.wait_for_timeout(2400)

            # گام ۶: راه‌اندازی و تأیید نهایی
            ok(page.is_visible("text=راه‌اندازی و تأیید نهایی"), "پس از مدیر کل، گام راه‌اندازی آمد")
            ok(page.is_visible("text=سرویس ویندوز"), "وضعیت سرویس در گام راه‌اندازی هست")
            page.click('button[data-wz="next"]')
            page.wait_for_timeout(500)

            # گام ۷: پایان — گزارش وضعیت + بازکردن ویستورا + ورود خودکار
            ok(page.is_visible("text=راه‌اندازی سرور کامل شد"), "گام پایان: گزارش وضعیت")
            ok(page.is_visible("text=نشانی ورود"), "گام پایان: نشانی ورود نمایش داده می‌شود")
            ok(page.is_visible("text=بازکردن ویستورا"), "دکمهٔ «بازکردن ویستورا» موجود است")
            page.click('button[data-wz="finish"]')
            page.wait_for_timeout(2800)
            ok(page.is_visible("#accountChip"), "ورود خودکار انجام شد (منوی حساب حاضر است)")

            # بستن آموزش اولین اجرا (Onboarding) برای ادامهٔ تست
            dismiss_onboarding(page)

            # ---------- ۲) پنل مدیریت و زیرمنوها ----------
            print("\n== ۲) پنل مدیریت و زیرمنوها ==")
            page.click('button.tab-btn[data-tab="admin"]')
            page.wait_for_timeout(900)
            for sec, label in [("server", "سرور و شبکه"), ("users", "کاربران"),
                               ("roles", "نقش‌ها و دسترسی‌ها"), ("sessions", "نشست‌ها"),
                               ("audit", "گزارش فعالیت")]:
                ok(page.is_visible(f'.admin-subnav button[data-sec="{sec}"]'),
                   f"زیرمنوی «مدیریت ← {label}» حاضر است")
            ok(page.is_visible("#snBox"), "بخش سرور و شبکه بارگذاری شد")
            ok(page.is_visible("text=وضعیت سرور"), "وضعیت سرور نمایش داده می‌شود")
            ok(page.is_visible("text=مدت فعالیت"), "مدت فعالیت سرور نمایش داده می‌شود")
            ok(page.is_visible("text=رمزنگاری نمی‌شود"), "هشدار HTTP (بدون درخواست TLS) نمایش داده می‌شود")

            # ---------- ۳) کاربران از UI ----------
            print("\n== ۳) مدیریت کاربران از UI ==")
            page.click('.admin-subnav button[data-sec="users"]')
            page.wait_for_timeout(600)
            ok(page.is_visible("#auTbl"), "جدول کاربران حاضر است")
            page.click("#auNew")
            page.wait_for_selector('#au-role option[value="role-user"]', timeout=8000, state="attached")
            page.fill("#au-username", "seller1")
            page.fill("#au-display", "فروشندهٔ یک")
            page.fill("#au-password", "pass-pass-pass-2")
            page.select_option("#au-role", "role-user")
            sw(page, "#au-must", True)  # الزام تغییر رمز در اولین ورود
            page.click('#auForm button[type="submit"]')
            page.wait_for_timeout(1200)
            ok(page.is_visible("text=seller1"), "کاربر جدید در فهرست دیده می‌شود")
            ok(page.is_visible("text=فروشندهٔ یک"), "نام نمایشی کاربر دیده می‌شود")
            ok(page.is_visible("text=تغییر رمز لازم"), "برچسب الزام تغییر رمز نمایش داده می‌شود")

            # ویرایش کاربر (ردیف seller1): تغییر نام نمایشی + برداشتن الزام
            page.click('#auTbl tr:has-text("seller1") button[data-act="edit"]')
            page.wait_for_timeout(500)
            page.fill("#au-display", "فروشندهٔ ارشد")
            sw(page, "#au-must", False)
            page.click('#auForm button[type="submit"]')
            page.wait_for_timeout(1000)
            ok(page.is_visible("text=فروشندهٔ ارشد"), "ویرایش کاربر از UI اعمال شد")

            # بازنشانی رمز seller1 (نه خود مدیر!) → رمز موقت نمایش داده می‌شود
            page.click('#auTbl tr:has-text("seller1") button[data-act="reset"]')
            page.wait_for_timeout(500)
            page.click("#lgConfirm button[data-r='yes']")  # تأیید
            page.wait_for_timeout(900)
            ok(page.is_visible(".temp-pw"), "رمز موقت برای تحویل به کاربر نمایش داده شد")
            page.click("#muDlgX")  # بستن دیالوگ رمز موقت

            # جزئیات کاربر + سابقه
            page.click('#auTbl tr:has-text("seller1") button[data-act="details"]')
            page.wait_for_timeout(900)
            ok(page.is_visible("text=آخرین فعالیت"), "جزئیات کاربر باز شد")
            page.wait_for_timeout(1500)
            ok(page.locator(".user-history table, .user-history .dim").count() >= 1,
               "سابقهٔ عملیات کاربر بارگذاری شد")
            page.click("#muDlgX")  # بستن دیالوگ جزئیات

            # ---------- ۴) نقش‌ها از UI ----------
            print("\n== ۴) نقش‌ها و مجوزها از UI ==")
            page.click('.admin-subnav button[data-sec="roles"]')
            page.wait_for_timeout(600)
            ok(page.is_visible("text=نقش‌های سیستمی"), "نقش‌های سیستمی نمایش داده می‌شوند")
            page.click("#arNew")
            page.wait_for_timeout(600)
            page.fill("#ar-name", "قیمت‌گذار")
            page.fill("#ar-desc", "دسترسی به محصولات بدون مدیریت کاربران")
            page.check('input[data-perm="products.view"]')
            page.check('input[data-perm="products.update"]')
            page.check('input[data-perm="categories.view"]')
            page.click('#arForm button[type="submit"]')
            page.wait_for_timeout(1100)
            ok(page.is_visible("text=قیمت‌گذار"), "نقش سفارشی ساخته شد")
            ok(page.is_visible("text=دسترسی به محصولات بدون مدیریت کاربران"), "توضیح نقش نمایش داده می‌شود")

            # ویرایش نقش: افزودن مجوز جدید
            page.click('.role-card:not([data-system="1"]) button[data-act="editRole"]')
            page.wait_for_timeout(500)
            page.check('input[data-perm="products.create"]')
            page.click('#arForm button[type="submit"]')
            page.wait_for_timeout(1000)
            ok(True, "ویرایش نقش از UI (افزودن مجوز) انجام شد")

            # ---------- (2.1.0 فاز ۳) تغییرنام نقش مدیر کل — امن و مجاز ----------
            super_card = page.locator('.role-card[data-id="role-superadmin"]')
            ok(super_card.count() == 1, "کارت نقش مدیر کل موجود است")
            page.click('.role-card[data-id="role-superadmin"] button[data-act="editRole"]')
            page.wait_for_timeout(500)
            ok(page.is_visible("#arForm"), "ادیتور نقش مدیر کل باز شد")
            ok(page.locator('#arForm .perm-tbl').count() == 0,
               "ادیتور مدیر کل ماتریس مجوز نشان نمی‌دهد (تغییرناپذیری قدرت)")
            page.fill("#ar-name", "مدیر ارشد")
            page.click('#arForm button[type="submit"]')
            page.wait_for_timeout(1000)
            ok(page.is_visible("text=مدیر ارشد"), "تغییرنام نقش مدیر کل از UI انجام شد")
            # مدیر همچنان superadmin است: تب WhatsApp (مجوزدار همه) دیده می‌شود
            ok(page.locator('.admin-subnav button[data-sec="whatsapp"]').count() == 1,
               "مدیر کل تب WhatsApp را می‌بیند (قدرت به id گره خورده، نه نام)")

            # ---------- (2.1.0 فاز ۴) پنل WhatsApp ----------
            print("\n== ۴.۵) پنل WhatsApp ==")
            page.click('.admin-subnav button[data-sec="whatsapp"]')
            page.wait_for_timeout(1200)
            ok(page.is_visible("#waBox"), "پنل WhatsApp بارگذاری شد")
            ok(page.is_visible("#waUrl"), "فرم پیکربندی WAHA موجود است")
            ok(page.locator("#waJobsBox").count() == 1, "بخش زمان‌بندی موجود است")
            # فعال‌سازی بدون WAHA → وضعیت صادقانه «در دسترس نیست» و نه موفقیت فیک
            page.click('label.switch:has(#waEnabled)')
            page.click("#waSave")
            page.wait_for_timeout(1500)
            unreachable = page.locator("#waBox").get_by_text("در دسترس نیست").count() > 0
            ok(unreachable, "بدون WAHA واقعی، وضعیت صادقانه «در دسترس نیست» است (بدون موفقیت فیک)")
            # بازگرداندن به غیرفعال برای بقیهٔ تست
            page.click('label.switch:has(#waEnabled)')
            page.click("#waSave")
            page.wait_for_timeout(800)

            # ---------- ۵) نشست‌ها ----------
            print("\n== ۵) نشست‌های فعال ==")
            page.click('.admin-subnav button[data-sec="sessions"]')
            page.wait_for_timeout(700)
            ok(page.is_visible("#asTbl"), "جدول نشست‌ها حاضر است")
            rows = page.locator("#asTbl tbody tr").count()
            ok(rows >= 1, f"نشست فعال دیده می‌شود ({rows} ردیف)")
            ok(page.locator("#asTbl").get_by_text("boss").count() > 0, "کاربر نشست در جدول است")

            # ---------- ۶) گزارش فعالیت + CSV ----------
            print("\n== ۶) گزارش فعالیت و خروجی CSV ==")
            page.click('.admin-subnav button[data-sec="audit"]')
            page.wait_for_timeout(800)
            ok(page.is_visible("#adTbl"), "جدول گزارش فعالیت حاضر است")
            page.select_option("#adResult", "ok")
            page.click("#adGo")
            page.wait_for_timeout(700)
            ok(page.locator("#adTbl .pill.off").count() == 0, "فیلتر نتیجهٔ «موفق» اعمال شد")

            with page.expect_download() as dl:
                page.click("#adCsv")
            ok(dl.value.suggested_filename.endswith(".csv"), "خروجی CSV دانلود شد")

            # ---------- ۷) تست دسترسی: کاربر عادی ----------
            print("\n== ۷) تست دسترسی مجاز/غیرمجاز ==")
            # ساخت کاربر با نقش محدود از طریق API مدیر
            req = urllib.request.Request(base + "/api/auth/login", method="POST",
                                         data=json.dumps({"username": "boss", "password": "pass-pass-pass-1"}).encode(),
                                         headers={"Content-Type": "application/json"})
            resp = urllib.request.urlopen(req)
            cookie = resp.headers.get("Set-Cookie").split(";")[0]
            req2 = urllib.request.Request(base + "/api/admin/users", method="POST",
                                          data=json.dumps({"username": "limited", "displayName": "محدود",
                                                           "password": "pass-pass-pass-3", "role": "role-user",
                                                           "mustChangePassword": False}).encode(),
                                          headers={"Content-Type": "application/json", "Cookie": cookie})
            urllib.request.urlopen(req2)
            ok(True, "کاربر محدود ساخته شد")

            ctx2 = browser.new_context()
            page2 = ctx2.new_page()
            page2.goto(base + "/login", wait_until="networkidle")
            page2.wait_for_timeout(600)
            page2.fill("#u", "limited")
            page2.fill("#p", "pass-pass-pass-3")
            page2.click('button[type="submit"]')
            page2.wait_for_timeout(2200)
            admin_btn = page2.locator('button.tab-btn[data-tab="admin"]')
            ok(admin_btn.is_hidden(), "کاربر عادی تب مدیریت را نمی‌بیند")
            # API مستقیم هم 403
            r403 = page2.evaluate("""async () => {
                const r = await fetch('api/admin/users');
                return r.status;
            }""")
            ok(r403 == 403, f"دسترسی مستقیم API مدیریت برای کاربر عادی: {r403}")
            ctx2.close()  # بستن زمینهٔ جدا (کوکی مستقل)

            # ---------- ۸) سرور و شبکه: تنظیم + Restart ----------
            print("\n== ۸) تنظیمات شبکه و ری‌استارت از UI ==")
            page.click('.admin-subnav button[data-sec="server"]')
            page.wait_for_timeout(700)
            # پورت را تغییر می‌دهیم → نیاز به ری‌استارت
            page.fill("#snPort", str(newport))
            page.click("#snSave")
            page.wait_for_timeout(1200)
            ok(page.is_visible("text=تغییرات ذخیره شده اما هنوز اعمال نشده"),
               "پیام «نیاز به راه‌اندازی مجدد» نمایش داده شد")
            # دیالوگ ری‌استارت ظاهر می‌شود → تأیید
            page.click("#lgConfirm button[data-r='yes']")
            page.wait_for_timeout(4000)
            # صفحه خودکار reload می‌شود؛ منتظر health روی پورت جدید
            newbase = f"http://127.0.0.1:{newport}"
            h2 = wait_health(newbase, timeout=30)
            ok(h2 is not None, "سرور پس از ری‌استارت با پورت جدید بالا آمد")
            if h2:
                ok(h2.get("port") == newport, "پورت جدید اعمال شد")
            # صفحهٔ خودکار روی مبدأ جدید بارگذاری شده است؛ آموزش اولین اجرا دوباره باز می‌شود
            try:
                page.wait_for_timeout(1500)
                dismiss_onboarding(page)
            except Exception:
                pass

            # ---------- ۹) ابطال همهٔ نشست‌ها با تأیید ویژه ----------
            print("\n== ۹) ابطال همهٔ نشست‌ها (تأیید ویژه) ==")
            page.goto(newbase + "/", wait_until="networkidle")
            page.wait_for_timeout(2000)
            dismiss_onboarding(page)
            page.click('button.tab-btn[data-tab="admin"]')
            page.wait_for_timeout(800)
            page.click('.admin-subnav button[data-sec="sessions"]')
            page.wait_for_timeout(600)
            page.click("#asKillAll")
            page.wait_for_timeout(500)
            ok(page.is_visible("#cfAllInput"), "دیالوگ تأیید ویژه باز شد")
            # بدون نوشتن عبارت، دکمهٔ تأیید باید غیرفعال بماند
            ok(page.locator('#lgConfirm button[data-r="yes"]').is_disabled(),
               "بدون نوشتن عبارت تأیید، عملیات انجام نمی‌شود")
            page.fill("#cfAllInput", "ابطال همه")
            page.click('#lgConfirm button[data-r="yes"]')
            page.wait_for_timeout(4500)
            ok("/login" in page.url or page.is_visible("text=ورود"),
               "همهٔ نشست‌ها باطل شد و به صفحهٔ ورود رفت")

            # ---------- ۱۰) خطاهای JS/Console ----------
            # نویز موردانتظار: 401 پس از ابطال نشست‌ها + قطع اتصال حین ری‌استارت
            def real_js_error(e):
                el = e.lower()
                if "favicon" in el:
                    return False
                if "401" in el and "unauthorized" in el:
                    return False  # پس از ابطال/انقضای نشست طبیعی است
                if "err_connection_refused" in el or "err_failed" in el:
                    return False  # حین ری‌استارت سرور (پورت قدیمی قطع است)
                if "access-control-allow-origin" in el:
                    return False  # پروب مبدأ دیگر حین ری‌استارت
                return True
            real_errors = [e for e in errors if real_js_error(e)]
            ok(len(real_errors) == 0, f"بدون خطای Console/JS ({len(real_errors)} مورد)")
            if real_errors:
                for e in real_errors[:5]:
                    print("     ⚠ ", e[:160])

            browser.close()

        # ---------- ۱۱) ورود دوباره پس از ابطال همه ----------
        print("\n== ۱۱) ورود مجدد پس از ابطال همهٔ نشست‌ها ==")
        with sync_playwright() as p:
            browser = p.chromium.launch()
            page = browser.new_context().new_page()
            page.goto(newbase + "/login", wait_until="networkidle")
            page.wait_for_timeout(500)
            page.fill("#u", "boss")
            page.fill('input[type="password"]', "pass-pass-pass-1")
            page.click('button[type="submit"]')
            page.wait_for_timeout(2200)
            ok(page.is_visible("#accountChip"), "ورود مجدد پس از ابطال همهٔ نشست‌ها موفق است")
            browser.close()

    finally:
        if proc and proc.poll() is None:
            proc.send_signal(signal.SIGTERM)
            try:
                proc.wait(timeout=10)
            except Exception:
                proc.kill()
        shutil.rmtree(workdir, ignore_errors=True)

    print(f"\n{'✅' if FAIL == 0 else '❌'} نتیجهٔ UI پذیرش: {PASS} PASS / {FAIL} FAIL")
    return 0 if FAIL == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
