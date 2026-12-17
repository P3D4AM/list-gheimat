#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
تست پذیرش E2E معماری Client/Server (مأموریت 2.1.1 فاز ۵)

سناریوی ده‌مرحله‌ای مأموریت با «دو کلاینت واقعی» (دو زمینهٔ مستقل مرورگر =
دو دستگاه) روی موتور سرور واقعی با SQLite مرکزی:

  ۱) سرور روی Data واقعی فعال (مدیر کل + کاربر دوم با مجوز ویرایش محصول)
  ۲) کلاینت A (مرورگر ۱) و کلاینت B (مرورگر ۲) مستقل وارد می‌شوند
  ۳) A از UI محصول جدید ثبت می‌کند (فرم واقعی، نه API خام)
  ۴) ثبت در دیتابیس مرکزی SQLite راستی‌آزمایی می‌شود (خواندن مستقیم DB)
  ۵) B پس از Refresh همان محصول را می‌بیند
  ۶) B قیمت محصول را از UI تغییر می‌دهد
  ۷) A پس از Refresh قیمت جدید را می‌بیند
  ۸) قطع شبکه (توقف سرور با SIGSTOP) → ذخیرهٔ B نباید به دیتابیس محلی
     کلاینت منحرف شود؛ LocalStorage کلاینت عاری از دادهٔ عملیاتی می‌ماند
  ۹) فرم نیمه‌کاره از بین نمی‌رود (محتوا پیش از قطع حفظ شده)
  ۱۰) اتصال مجدد (SIGCONT) → ذخیرهٔ معلق به دیتابیس مرکزی می‌رسد؛ تعارض
      نسخه (در صورت تغییر موازی) با 409 مشخص می‌شود

اجرا:  python3 tests/server/test_client_server_e2e.py
پیش‌نیاز: Go (GO_BIN) + playwright (chromium) + sqlite3
"""
import json
import os
import shutil
import signal
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.request

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
ENGINE_BIN = os.environ.get("LG_ENGINE_BIN") or os.path.join(
    REPO, "dist", "VISTORA-Portable-linux64", "VISTORA", "VISTORA")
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
        return True
    os.makedirs(os.path.dirname(ENGINE_BIN), exist_ok=True)
    return subprocess.run([GO_BIN, "build", "-C", os.path.join(REPO, "engine"),
                           "-tags", "embed_ui", "-o", ENGINE_BIN, "."]).returncode == 0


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


def dismiss_onboarding(pg):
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


def main():
    if not build_engine():
        print("✗ ساخت موتور ناموفق")
        return 1
    from playwright.sync_api import sync_playwright

    tmp = tempfile.mkdtemp(prefix="vistora-cs-e2e-")
    root = os.path.join(tmp, "Data")
    dbfile = os.path.join(root, "database", "list-gheimat.db")
    port = free_port()
    base = f"http://127.0.0.1:{port}"

    # توکن راه‌اندازی + سرور
    r = subprocess.run([ENGINE_BIN, "--data", root, "--setup-server"],
                       capture_output=True, text=True, timeout=60)
    token = None
    for line in r.stdout.splitlines():
        line = line.strip()
        if len(line) >= 24 and line.isalnum():
            token = line
            break
    ok(bool(token), "۱) توکن راه‌اندازی تولید شد")

    proc = subprocess.Popen([ENGINE_BIN, "--data", root, "--server", "--server-port", str(port)],
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        h = wait_health(base, timeout=30)
        ok(h is not None and h.get("mode") == "server", "۱) سرور روی دیتابیس مرکزی فعال شد")

        boss = HTTP(base)
        st, _ = boss.req("POST", "/api/setup", {"token": token, "username": "boss",
                                               "password": "pass-pass-pass-1"})
        ok(st == 200, "۱) مدیر کل ساخته شد")
        boss.req("POST", "/api/auth/login", {"username": "boss", "password": "pass-pass-pass-1"})
        # کاربر دوم: دید + ویرایش محصول (برای کلاینت B)
        boss.req("POST", "/api/admin/roles", {"name": "ویرایشگر محصولات",
                                               "permissions": ["tabs.products", "products.view", "products.update",
                                                               "tabs.preview", "pricelists.view", "pricelists.preview"]})
        _, jr = boss.req("GET", "/api/admin/roles")
        rid = next(x["id"] for x in jr["roles"] if x["name"] == "ویرایشگر محصولات")
        st, _ = boss.req("POST", "/api/admin/users",
                         {"username": "buser", "password": "buser-pass-12345", "role": rid,
                          "active": True, "mustChangePassword": False})
        ok(st == 200, "۱) کاربر دوم (کلاینت B) ساخته شد")
        # state اولیه (فضای کاری)
        st, _ = boss.req("PUT", "/api/state", {"state": {
            "v": 2, "company": {"name": "شرکت مرکزی"},
            "settings": {"currency": "toman", "docTitle": "لیست قیمت"},
            "categories": [{"id": "c1", "name": "دستهٔ اصلی"}], "products": []}})
        ok(st == 200, "۱) فضای کاری مشترک مقداردهی شد")

        with sync_playwright() as pw:
            browser = pw.chromium.launch()
            ctxA = browser.new_context()
            ctxB = browser.new_context()
            pageA = ctxA.new_page()
            pageB = ctxB.new_page()

            def login(pg, uname, pw_):
                pg.goto(base + "/login", wait_until="networkidle")
                pg.wait_for_timeout(400)
                pg.fill("#u", uname)
                pg.fill("#p", pw_)
                pg.click('button[type="submit"]')
                pg.wait_for_timeout(2400)
                dismiss_onboarding(pg)

            # ---------- ۲) دو کلاینت مستقل ----------
            login(pageA, "boss", "pass-pass-pass-1")
            login(pageB, "buser", "buser-pass-12345")
            ok(pageA.locator('button.tab-btn[data-tab="products"]').is_visible()
               and pageB.locator('button.tab-btn[data-tab="products"]').is_visible(),
               "۲) کلاینت A و B مستقل وارد شدند و تب محصولات را می‌بینند")

            # ---------- ۳) A محصول ثبت می‌کند (فرم واقعی UI) ----------
            pageA.click('button.tab-btn[data-tab="products"]')
            pageA.click("#prodNew")
            pageA.fill("#p-name", "لیزر دیود ۸۱۰")
            pageA.fill("#p-price", "110000")
            pageA.click("#p-save")
            pageA.wait_for_timeout(1500)
            ok("لیزر دیود ۸۱۰" in pageA.locator("#prodList").inner_text(),
               "۳) کلاینت A محصول جدید را از فرم UI ثبت کرد")

            # ---------- ۴) ثبت در دیتابیس مرکزی (راستی‌آزمایی مستقیم SQLite) ----------
            time.sleep(0.5)
            con = sqlite3.connect(f"file:{dbfile}?mode=ro", uri=True)
            rows = con.execute("SELECT name, price FROM products").fetchall()
            con.close()
            ok(any(r[0] == "لیزر دیود ۸۱۰" and r[1] == 110000 for r in rows),
               f"۴) رکورد واقعی در SQLite مرکزی ثبت شد ({dbfile}) → {rows}")

            # ---------- ۵) B پس از Refresh همان محصول را می‌بیند ----------
            pageB.reload(wait_until="networkidle")
            pageB.wait_for_timeout(1800)
            dismiss_onboarding(pageB)
            ok("لیزر دیود ۸۱۰" in pageB.locator("#prodList").inner_text(),
               "۵) کلاینت B پس از Refresh محصول A را دید (همان دیتابیس مرکزی)")

            # ---------- ۶) B قیمت را تغییر می‌دهد (فرم ویرایش UI) ----------
            pageB.click('button.tab-btn[data-tab="products"]')
            pageB.click("#prodList .prod-row .btn-icon[title='ویرایش']")
            pageB.fill("#p-price", "99000")
            pageB.click("#p-save")
            pageB.wait_for_timeout(1500)
            con = sqlite3.connect(f"file:{dbfile}?mode=ro", uri=True)
            new_price = con.execute("SELECT price FROM products WHERE name=?", ("لیزر دیود ۸۱۰",)).fetchone()
            con.close()
            ok(new_price and new_price[0] == 99000,
               f"۶) کلاینت B قیمت را در UI تغییر داد → SQLite مرکزی {new_price}")

            # ---------- ۷) A پس از Refresh قیمت جدید را می‌بیند ----------
            pageA.reload(wait_until="networkidle")
            pageA.wait_for_timeout(1800)
            dismiss_onboarding(pageA)
            txtA = pageA.locator("#prodList").inner_text()
            ok("۹۹" in txtA.replace("٬", "").replace(",", "") and "۱۱۰" not in txtA,
               "۷) کلاینت A پس از Refresh قیمت جدید (۹۹٬۰۰۰) را دید")

            # ---------- ۸) قطع شبکه: ذخیره به دیتابیس محلی کلاینت منحرف نمی‌شود ----------
            # (شبیه‌سازی قطع واقعی: پردازش سرور می‌کُشیم — درخواست‌های کلاینت
            # به‌جای آویزان‌ماندن، خطای شبکه می‌گیرند؛ سپس سرور را روی همان
            # Data دوباره بالا می‌آوریم = برگشت شبکه)
            rev_before = None
            con = sqlite3.connect(f"file:{dbfile}?mode=ro", uri=True)
            rev_before = con.execute("SELECT value FROM meta WHERE key='state_revision'").fetchone()[0]
            con.close()
            proc.kill()  # قطع شبکهٔ واقعی برای هر دو کلاینت
            proc.wait(timeout=10)
            # B فرم ویرایش را باز می‌کند و قیمت تازه می‌نویسد؛ ذخیره ناموفق می‌ماند
            pageB.click('button.tab-btn[data-tab="products"]')
            pageB.click("#prodList .prod-row .btn-icon[title='ویرایش']")
            pageB.fill("#p-price", "87000")
            pageB.click("#p-save")
            pageB.wait_for_timeout(2500)
            # (بند ۹) اطلاعات از بین نمی‌رود: تغییر در State حافظه‌ای کلاینت
            # باقی است (ذخیرهٔ معلق) و نشانگر «در انتظار موتور…» روشن است؛
            # خود فایل دیالوگ بسته می‌شود ولی داده در state ماندگار است.
            list_txt = pageB.locator("#prodList").inner_text()
            ok("۸۷" in list_txt or "87" in list_txt,
               "۹) تغییر B در قطعی از بین نرفت (State حافظه‌ای + ذخیرهٔ معلق)")
            saving = ""
            for _ in range(30):
                time.sleep(1)
                try:
                    hidden = pageB.evaluate(
                        "() => { const b = document.getElementById('engineBanner');"
                        " return !b || b.hidden; }")
                    if not hidden:
                        saving = "بنر قطعی موتور"
                        break
                except Exception:
                    pass
            ok(saving != "",
               "۹) قطع شبکه در UI کلاینت صریح اعلام شد (بنر «موتور محلی موقتاً در دسترس نیست»)")
            # ذخیرهٔ عملیاتی در «دیتابیس محلی کلاینت» نوشته نشد — کلاینت مرورگر
            # فقط LocalStorage ظاهری دارد؛ دادهٔ state نباید آن‌جا باشد
            ls_state = pageB.evaluate("""() => {
                const raw = localStorage.getItem('pricelist_fa_v1');
                return raw ? JSON.parse(raw).products ? JSON.parse(raw).products.length : -1 : null;
            }""")
            ok(ls_state is None or ls_state == 0,
               f"۸) LocalStorage کلاینت B عاری از دادهٔ عملیاتی است (محصولات={ls_state})")
            # دیتابیس مرکزی هم دست‌نخورده ماند
            con = sqlite3.connect(f"file:{dbfile}?mode=ro", uri=True)
            rev_frozen = con.execute("SELECT value FROM meta WHERE key='state_revision'").fetchone()[0]
            con.close()
            ok(rev_frozen == rev_before,
               f"۸) دیتابیس مرکزی در قطعی دست‌نخورده ماند (revision={rev_frozen})")

            # ---------- ۱۰) اتصال مجدد: ذخیرهٔ معلق به دیتابیس مرکزی می‌رسد ----------
            proc = subprocess.Popen([ENGINE_BIN, "--data", root, "--server", "--server-port", str(port)],
                                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            h2 = wait_health(base, timeout=30)
            ok(h2 is not None and h2.get("mode") == "server",
               "۱۰) سرور روی همان Data دوباره بالا آمد (برگشت شبکه)")
            deadline = time.time() + 40
            saved = False
            while time.time() < deadline:
                try:
                    con = sqlite3.connect(f"file:{dbfile}?mode=ro", uri=True)
                    p2 = con.execute("SELECT price FROM products WHERE name=?", ("لیزر دیود ۸۱۰",)).fetchone()
                    rev_now = con.execute("SELECT value FROM meta WHERE key='state_revision'").fetchone()[0]
                    con.close()
                    if p2 and p2[0] == 87000 and rev_now > rev_frozen:
                        saved = True
                        break
                except Exception:
                    pass
                time.sleep(0.6)
            ok(saved, "۱۰) پس از اتصال مجدد، ذخیرهٔ معلق به دیتابیس مرکزی رسید (بدون نوشتن محلی)")

            # تعارض هم‌زمانی: A با revision کهنه ذخیره می‌کند → 409 صریح
            conflict = pageA.evaluate("""async () => {
                const g = await fetch('api/state').then(r => r.json());
                const s = JSON.parse(JSON.stringify(g.state));
                s.products[0].name = 'دستکاری هم‌زمان';
                const r = await fetch('api/state', {
                    method: 'PUT',
                    headers: {'Content-Type': 'application/json'},
                    body: JSON.stringify({state: s, revision: g.revision - 1})
                });
                return r.status;
            }""")
            ok(conflict == 409, f"۱۰) تعارض ویرایش هم‌زمان با 409 مشخص شد (گرفت {conflict})")

            # لاگ API: درخواست/پاسخ در سرور قابل راستی‌آزمایی است (audit state.save)
            con = sqlite3.connect(f"file:{dbfile}?mode=ro", uri=True)
            saves = con.execute(
                "SELECT username, action FROM audit_logs WHERE action='state.save' ORDER BY at").fetchall()
            con.close()
            ok(len(saves) >= 3 and any(s[0] == "buser" for s in saves),
               f"۱۰) لاگ فعالیت سرور: {len(saves)} ذخیرهٔ state ثبت شد (شامل کاربر دوم)")

            browser.close()

    finally:
        if proc.poll() is None:
            proc.send_signal(signal.SIGTERM)
            try:
                proc.wait(timeout=10)
            except Exception:
                proc.kill()
        shutil.rmtree(tmp, ignore_errors=True)

    print(f"\n{'✅' if FAIL == 0 else '✗'} نتیجهٔ E2E Client/Server: {PASS} PASS / {FAIL} FAIL")
    return 0 if FAIL == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
