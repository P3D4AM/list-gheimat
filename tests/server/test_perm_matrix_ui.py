#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
تست پذیرش UI ماتریس مجوزهای ۲.۱.۱ (فاز ۱+۲) — مرورگر واقعی روی موتور واقعی

سناریوها:
  ۱) نقش سفارشی «بدون تب شرکت»: تب شرکت مخفی؛ سایر تب‌ها سالم؛ دادهٔ شرکت
     از API هم فیلتر شده (نه فقط پنهان‌سازی JS).
  ۲) نقش «فقط خواندن خروجی»: کارت تنظیمات خروجی دیده می‌شود ولی فیلدها
     غیرفعال‌اند؛ کارت دادهٔ نمونه پنهان است (نه دکمه‌های Disabled).
  ۳) کاربر بدون tabs.admin تب مدیریت را نمی‌بیند؛ با دست‌کاری DOM
     (حذف hidden) هم پنل خالی می‌ماند — محتوا از API نمی‌آید.
  ۴) نقش با tabs.admin اما فقط users.view: فقط زیربخش کاربران.
  ۵) تغییر مجوز نقش → ابطال نشست → پس از ورود مجدد، پنهان‌سازی تازه.
  ۶) کاربر بدون products.view کارت داده‌های سرور را نمی‌بیند.

اجرا:  python3 tests/server/test_perm_matrix_ui.py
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
    if os.path.exists(ENGINE_BIN) and os.path.getmtime(ENGINE_BIN) >= os.path.getmtime(os.path.join(REPO, 'engine', 'help_topics.json')):
        return True
    os.makedirs(os.path.dirname(ENGINE_BIN), exist_ok=True)
    env = dict(os.environ)
    r = subprocess.run([GO_BIN, "build", "-C", os.path.join(REPO, "engine"),
                        "-tags", "embed_ui", "-o", ENGINE_BIN, "."], env=env)
    return r.returncode == 0


class HTTP:
    def __init__(self, base):
        self.base = base
        self.cookie = ""

    def req(self, method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        r = urllib.request.Request(self.base + path, method=method, data=data,
                                   headers={"Content-Type": "application/json",
                                            "Cookie": self.cookie} if self.cookie else
                                   {"Content-Type": "application/json"})
        try:
            resp = urllib.request.urlopen(r)
            st = resp.status
            try:
                j = json.loads(resp.read().decode() or "{}")
            except Exception:
                j = {}
            if resp.headers.get("Set-Cookie"):
                self.cookie = resp.headers.get("Set-Cookie").split(";")[0]
            return st, j
        except urllib.error.HTTPError as e:
            try:
                j = json.loads(e.read().decode() or "{}")
            except Exception:
                j = {}
            return e.code, j


def dismiss_onboarding(pg):
    """بستن آموزش اولین اجرا (Onboarding) — پس از هر ورود تازه."""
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


def wait_health(base, timeout=30):
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(base + "/api/health", timeout=2) as r:
                if r.status == 200:
                    return json.loads(r.read().decode())
        except Exception:
            time.sleep(0.4)
    return None


def main():
    if not build_engine():
        print("✗ ساخت موتور ناموفق")
        return 1
    from playwright.sync_api import sync_playwright

    tmp = tempfile.mkdtemp(prefix="vistora-permui-")
    root = os.path.join(tmp, "Data")
    port = free_port()
    base = f"http://127.0.0.1:{port}"
    # توکن یک‌بارمصرف راه‌اندازی (قرارداد --setup-server)
    r = subprocess.run([ENGINE_BIN, "--data", root, "--setup-server"],
                       capture_output=True, text=True, timeout=60)
    token = None
    for line in r.stdout.splitlines():
        line = line.strip()
        if len(line) >= 24 and line.isalnum():
            token = line
            break
    if not token:
        tf = os.path.join(root, "settings", "setup-token.txt")
        if os.path.exists(tf):
            with open(tf) as f:
                for line in f:
                    line = line.strip()
                    if line and len(line) >= 24 and line.isalnum():
                        token = line
                        break
    ok(bool(token), "توکن راه‌اندازی تولید شد")

    proc = subprocess.Popen([ENGINE_BIN, "--data", root, "--server", "--server-port", str(port)],
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        h = wait_health(base, timeout=30)
        ok(h is not None and h.get("mode") == "server", "سرور بالا آمد (mode=server)")

        boss = HTTP(base)
        # ساخت اولین مدیر کل با توکن یک‌بارمصرف
        st, j = boss.req("POST", "/api/setup", {"token": token, "username": "boss",
                                                 "password": "pass-pass-pass-1"})
        ok(st == 200, "مدیر کل ساخته شد")
        st, _ = boss.req("POST", "/api/auth/login", {"username": "boss", "password": "pass-pass-pass-1"})
        ok(st == 200, "ورود مدیر کل")

        # state اولیه با نام شرکت مشخص
        state = {"v": 2,
                 "company": {"name": "شرکت مرجع", "phone": "021-000"},
                 "settings": {"currency": "toman", "docTitle": "لیست مرجع"},
                 "categories": [], "products": []}
        st, j = boss.req("PUT", "/api/state", {"state": state})
        ok(st == 200, "state اولیه ذخیره شد")

        # نقش‌های سفارشی برای سناریوها
        def mkrole(name, perms):
            st, j = boss.req("POST", "/api/admin/roles",
                             {"name": name, "description": "تست", "permissions": perms})
            ok(st == 200, f"نقش «{name}» ساخته شد")
            return j.get("id")

        r_noco = mkrole("بدون شرکت", ["products.view", "tabs.products", "categories.view",
                                       "tabs.categories", "pricelists.view", "tabs.preview"])
        r_viewout = mkrole("بینندهٔ خروجی", ["settings.output.view", "tabs.company",
                                              "company.view", "data.demo.view"])
        r_noadmin = mkrole("بدون مدیریت", ["products.view", "tabs.products"])
        r_adminusers = mkrole("مدیر کاربران", ["tabs.admin", "users.view", "users.create",
                                                "users.update", "users.disable"])
        r_noportable = mkrole("بدون دسترسی داده", ["tabs.company", "company.view",
                                               "settings.output.view", "data.demo.view"])

        def mkuser(uname, role):
            pw = f"{uname}-pw-123456"
            st, _ = boss.req("POST", "/api/admin/users",
                             {"username": uname, "password": pw, "role": role, "active": True,
                              "mustChangePassword": False})
            ok(st == 200, f"کاربر {uname} ساخته شد")
            return pw

        pw_noco = mkuser("noco", r_noco)
        pw_viewout = mkuser("viewout", r_viewout)
        pw_noadmin = mkuser("noadm", r_noadmin)
        pw_adminusers = mkuser("usrmgr", r_adminusers)
        pw_noportable = mkuser("noport", r_noportable)

        with sync_playwright() as pw:
            browser = pw.chromium.launch()
            ctx = browser.new_context()
            page = ctx.new_page()

            def login(page_, uname, pw_):
                page_.goto(base + "/login", wait_until="networkidle")
                page_.wait_for_timeout(400)
                page_.fill("#u", uname)
                page_.fill("#p", pw_)
                page_.click('button[type="submit"]')
                page_.wait_for_timeout(2500)
                dismiss_onboarding(page_)

            # ---------- ۱) بدون تب شرکت ----------
            print("\n== ۱) نقش بدون tabs.company ==")
            login(page, "noco", pw_noco)
            ok(page.locator('button.tab-btn[data-tab="company"]').is_hidden(),
               "تب شرکت مخفی است")
            ok(page.locator('button.tab-btn[data-tab="products"]').is_visible(),
               "تب محصولات سالم است")
            # دادهٔ شرکت از API هم فیلتر شده (نه فقط CSS)
            company_name = page.evaluate("""async () => {
                const r = await fetch('api/state');
                const j = await r.json();
                return (j.state && j.state.company && j.state.company.name) || '';
            }""")
            ok(company_name == "", f"API هم شرکت را فیلتر کرد (نام: «{company_name}»)")

            # ---------- ۲) بینندهٔ خروجی ----------
            print("\n== ۲) بینندهٔ خروجی (view بدون update) ==")
            login(page, "viewout", pw_viewout)
            ok(page.locator("#outputCard").is_visible(), "کارت تنظیمات خروجی دیده می‌شود")
            ok(page.locator("#f-currency").is_disabled(), "واحد پول فقط-خواندنی است (Disabled مجاز در view-only)")
            ok(page.locator("#demoCard").is_visible(), "کارت دادهٔ نمونه با data.demo.view دیده می‌شود")
            ok(page.locator("#demoSeed").is_hidden(), "دکمهٔ دادهٔ نمونه بدون data.demo.manage پنهان است")
            ok(page.locator("#serverDataCard").is_hidden(), "کارت داده‌های سرور بدون products.view پنهان است")

            # ---------- ۳) بدون tabs.admin + دورزدن DOM ----------
            print("\n== ۳) تب مدیریت: پنهان + مقاوم به دست‌کاری DOM ==")
            login(page, "noadm", pw_noadmin)
            ok(page.locator('button.tab-btn[data-tab="admin"]').is_hidden(),
               "بدون tabs.admin تب مدیریت مخفی است")
            page.evaluate("""() => {
                const b = document.querySelector('.tab-btn[data-tab="admin"]');
                if (b) b.hidden = false;
                switchTab('admin');
            }""")
            page.wait_for_timeout(600)
            empty = page.evaluate("""() => {
                const p = document.getElementById('tab-admin');
                return !p || p.innerHTML.trim() === '';
            }""")
            ok(empty, "دست‌کاری DOM محتوای مدیریتی نمی‌سازد (پنل خالی؛ داده از API نمی‌آید)")
            st_api = page.evaluate("async () => (await fetch('api/admin/users')).status")
            ok(st_api == 403, f"API مدیریت هم 403 (گرفت {st_api})")

            # ---------- ۴) مدیر کاربران: فقط زیربخش کاربران ----------
            print("\n== ۴) tabs.admin با users.view: فقط زیربخش کاربران ==")
            login(page, "usrmgr", pw_adminusers)
            ok(page.locator('button.tab-btn[data-tab="admin"]').is_visible(),
               "با tabs.admin تب مدیریت دیده می‌شود")
            page.click('button.tab-btn[data-tab="admin"]')
            page.wait_for_timeout(800)
            ok(page.locator('.admin-subnav button[data-sec="users"]').count() == 1,
               "زیربخش کاربران موجود است")
            others = page.evaluate("""() => Array.from(
                document.querySelectorAll('.admin-subnav button')).map(b => b.dataset.sec)""")
            ok("server" not in others and "roles" not in others and "audit" not in others,
               f"سایر زیربخش‌ها بدون مجوزشان نیستند: {others}")

            # ---------- ۵) تغییر مجوز نقش → ابطال نشست → پنهان‌سازی تازه ----------
            print("\n== ۵) تغییر مجوز نقش در زمان اجرا ==")
            st, jr = boss.req("GET", "/api/admin/roles")
            role_id = None
            for x in jr.get("roles", []):
                if x.get("name") == "بدون مدیریت":
                    role_id = x.get("id")
            perms_now = ["products.view", "tabs.products", "tabs.company", "company.view",
                        "data.demo.view", "backup.view"]
            st, _ = boss.req("PATCH", "/api/admin/roles/" + (role_id or ""),
                             {"permissions": perms_now})
            ok(st == 200, "مجوزهای نقش «بدون مدیریت» گسترده شد")
            # نشست کاربر باطل شده → ورود مجدد → تب شرکت حالا دیده می‌شود
            login(page, "noadm", pw_noadmin)
            ok(page.locator('button.tab-btn[data-tab="company"]').is_visible(),
               "پس از تغییر نقش و ورود مجدد، تب شرکت دیده می‌شود")
            ok(page.locator("#serverDataCard").is_visible(), "کارت داده‌های سرور با مجوز تازه دیده می‌شود")

            # ---------- ۶) کارت پرتابل ----------
            print("\n== ۶) کارت داده‌های سرور بدون مجوز ==")
            login(page, "noport", pw_noportable)
            ok(page.locator("#serverDataCard").is_hidden(), "کارت داده‌های سرور پنهان است")
            ok(page.locator("#outputCard").is_visible(), "کارت خروجی برای همان کارت سالم است")

            # ---------- ۷) مرکز راهنما هماهنگ با مجوزها ----------
            print("\n== ۷) مرکز راهنما (فاز ۳) ==")
            # بینندهٔ خالص: موضوعات مدیریتی/پرتابل در فهرست نیست و جست‌وجو هم پیدا نمی‌کند
            page.click("#btnHelp")
            page.wait_for_timeout(1200)
            titles = page.evaluate("""() => Array.from(document.querySelectorAll('#helpList .hp-item span'))
                .map(e => e.textContent)""")
            ok(len(titles) > 0, f"فهرست راهنما بارگذاری شد ({len(titles)} موضوع)")
            bad = [t for t in titles if "سرور" in t or "پرتابل" in t or "فایروال" in t]
            ok(not bad, f"موضوع مدیریتی/پرتابل در فهرست بیننده نیست: {bad}")
            # جست‌وجو فقط در موضوعات مجاز
            page.fill("#helpSearch", "فایروال")
            page.wait_for_timeout(600)
            res_fw = page.evaluate("""() => document.getElementById('helpContent')
                ? document.getElementById('helpContent').textContent : ''""")
            ok("فایروال" not in res_fw, "جست‌وجوی «فایروال» محتوای غیرمجاز را نشان نداد")
            # لینک مستقیم به موضوع غیرمجاز → رد (موضوع دیگری/عمومی باز می‌شود)
            page.evaluate("() => LGHelp.open('server-network')")
            page.wait_for_timeout(400)
            body_txt = page.evaluate("""() => document.getElementById('helpContent')
                ? document.getElementById('helpContent').textContent : ''""")
            ok("فایروال" not in body_txt and "CIDR" not in body_txt,
               "لینک مستقیم به موضوع غیرمجاز رد شد (محتوا افشا نشد)")
            page.click("#helpClose")
            # API هم فیلتر شده است (نه فقط JS) — با نشست همین کاربرِ محدود
            api_ids = page.evaluate("""async () => {
                const r = await fetch('api/help/catalog');
                const j = await r.json();
                return (j.topics || []).map(t => t.id);
            }""")
            ok("server-network" not in api_ids, "API راهنما هم موضوع غیرمجاز را نمی‌فرستد")
            # مدیر کل: همهٔ موضوعات (از جمله موضوعات سرور) — زمینهٔ جدا (کوکی مستقل)
            ctx2 = browser.new_context()
            page2 = ctx2.new_page()
            login(page2, "boss", "pass-pass-pass-1")
            page2.click("#btnHelp")
            page2.wait_for_timeout(1200)
            titles2 = page2.evaluate("""() => Array.from(document.querySelectorAll('#helpList .hp-item span'))
                .map(e => e.textContent)""")
            ok(any("سرور" in t or "پرتابل" in t for t in titles2),
               "مدیر کل موضوعات سرور/پرتابل را می‌بیند")
            ctx2.close()

            # ---------- ۸) (2.1.2 PHASE 5) حذف واقعی عناصر بی‌مجوز + دکمه‌های پویا ----------
            print("\n== ۸) PHASE 5: حذف (نه Disabled) + دکمه‌های پویا با مجوز مستقل ==")
            # داده با دسته/محصول (برای دکمه‌های پویای ردیف)
            st, jst = boss.req("GET", "/api/state")
            rev = jst.get("revision")
            st_data = {"v": 2,
                       "company": {"name": "شرکت مرجع", "phone": "021-000"},
                       "settings": {"currency": "toman", "docTitle": "لیست مرجع"},
                       "categories": [{"id": "c1", "name": "نوشیدنی"}, {"id": "c2", "name": "کیک"}],
                       "products": [
                           {"id": "p1", "name": "قهوه لاته", "price": 120000, "unit": "لیوان",
                            "brand": "", "warranty": "", "description": "", "catId": "c1"},
                           {"id": "p2", "name": "چیزکیک", "price": 98000, "unit": "برش",
                            "brand": "", "warranty": "", "description": "", "catId": "c2"},
                       ]}
            st, _ = boss.req("PUT", "/api/state", {"state": st_data, "revision": rev})
            ok(st == 200, "دادهٔ دسته/محصول ذخیره شد")

            r_catview = mkrole("بینندهٔ دسته", ["categories.view", "tabs.categories"])
            r_catedit = mkrole("ویرایشگر دسته", ["categories.view", "categories.update", "tabs.categories"])
            r_prodview = mkrole("بینندهٔ محصول", ["products.view", "tabs.products"])
            r_prodedit = mkrole("ویرایشگر محصول", ["products.view", "products.update", "tabs.products"])
            pw_catview = mkuser("catview", r_catview)
            pw_catedit = mkuser("catedit", r_catedit)
            pw_prodview = mkuser("prodview", r_prodview)
            pw_prodedit = mkuser("prodedit", r_prodedit)

            # ۸-الف) بینندهٔ دسته: هیچ دکمه‌ای نیست (DOM — نه فقط hidden)
            login(page, "catview", pw_catview)
            ok(page.locator("#catList .cat-row").count() == 2, "ردیف‌های دسته دیده می‌شوند")
            ok(page.locator("#catAdd").count() == 0,
               "دکمهٔ «افزودن دسته» بدون categories.create از DOM حذف شده (نه Disabled)")
            ok(page.locator("#catList .cat-row .btn-icon").count() == 0,
               "دکمه‌های پویای ردیف دسته (بالا/پایین/ویرایش/حذف) اصلاً ساخته نشدند")

            # ۸-ب) ویرایشگر دسته بدون حذف: ویرایش هست، حذف نیست
            login(page, "catedit", pw_catedit)
            ok(page.locator('#catList .cat-row button[title="ویرایش نام"]').count() == 2,
               "ویرایش دسته با categories.update دیده می‌شود")
            ok(page.locator('#catList .cat-row button[title="حذف"]').count() == 0,
               "حذف دسته بدون categories.delete در DOM نیست")

            # ۸-ج) بینندهٔ محصول: نه دکمهٔ جدید، نه دکمه‌های ردیف
            login(page, "prodview", pw_prodview)
            ok(page.locator("#prodList .prod-row").count() == 2, "ردیف‌های محصول دیده می‌شوند")
            ok(page.locator("#prodNew").count() == 0,
               "دکمهٔ «محصول جدید» بدون products.create از DOM حذف شده")
            ok(page.locator("#prodList .prod-actions .btn-icon").count() == 0,
               "دکمه‌های پویای ردیف محصول بدون update/delete اصلاً ساخته نشدند")

            # ۸-د) ویرایشگر محصول بدون عکس/حذف: ویرایش هست؛ مودال بدون دکمهٔ عکس
            login(page, "prodedit", pw_prodedit)
            ok(page.locator('#prodList .prod-actions button[title="ویرایش"]').count() == 2,
               "ویرایش محصول با products.update دیده می‌شود")
            ok(page.locator('#prodList .prod-actions button[title="حذف"]').count() == 0,
               "حذف محصول بدون products.delete در DOM نیست")
            # رندر مجدد (جست‌وجو → renderProducts): گیت پایدار می‌ماند
            page.fill("#prodSearch", "چ")
            page.wait_for_timeout(600)
            ok(page.locator('#prodList .prod-actions button[title="حذف"]').count() == 0,
               "پس از رندر مجدد هم حذفِ بی‌مجاز برنمی‌گردد")
            page.fill("#prodSearch", "")
            page.wait_for_timeout(600)
            # مودال ویرایش: دکمه‌های عکس بدون products.images حذف شده‌اند
            page.locator('#prodList .prod-actions button[title="ویرایش"]').first.click()
            page.wait_for_timeout(700)
            ok(page.locator("#p-photoPick").count() == 0,
               "دکمهٔ «انتخاب عکس» بدون products.images از DOM حذف شده")
            ok(page.locator("#p-photoRemove").count() == 0,
               "دکمهٔ «حذف عکس» بدون products.images از DOM حذف شده")
            page.keyboard.press("Escape")

            # ۸-هـ) فیلد ورودی فرم بدون Enter-Broken (catName Enter بدون دکمه بی‌صدا نادیده)
            login(page, "catview", pw_catview)
            page.fill("#catName", "دستهٔ تزریقی")
            page.keyboard.press("Enter")
            page.wait_for_timeout(500)
            ok(page.locator("#catList .cat-row").count() == 2,
               "Enter در فرم بدون دکمهٔ افزودن، دستهٔ جدید نمی‌سازد (خطای JS هم نه)")

            browser.close()
        # خاتمهٔ تمیز با SIGTERM (سرور خروج کنترل‌شده دارد؛ آزمون‌شده در
        # تست‌های قبلی — این‌جا فقط فرایند بسته می‌شود)
    finally:
        if proc.poll() is None:
            proc.send_signal(signal.SIGTERM)
            try:
                proc.wait(timeout=10)
            except Exception:
                proc.kill()
        shutil.rmtree(tmp, ignore_errors=True)

    print(f"\n{'✅' if FAIL == 0 else '✗'} نتیجهٔ UI ماتریس مجوز: {PASS} PASS / {FAIL} FAIL")
    return 0 if FAIL == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
