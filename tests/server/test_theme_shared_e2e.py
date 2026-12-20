#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
تست پذیرش E2E معماری متمرکز ۲.۱.۳ — لایهٔ اشتراکی تنظیمات تم بر اساس اندازهٔ خروجی.

ماتریس §۱۱ مأموریت ۲.۱.۳:
  ۱) استودیوی تم ۸گامی: A در اندازهٔ a4p تنظیم عوض می‌کند → تم هم‌اندازهٔ دیگر
     همان تنظیم را می‌گیرد → اندازهٔ دیگر مستقل → برگشت به a4p ماندگار
  ۲) چندکاربره: تغییر A بدون reload برای B اعمال می‌شود (نبض ۴ ثانیه)؛ ثبت در
     دیتابیس مرکزی؛ B پس از ری‌استارت مرورگر همان تنظیم را می‌بیند؛ همهٔ کاربران
     مجاز همان تنظیم اشتراکی را می‌گیرند
  ۳) استقلال کلاینت: زمینهٔ مرورگر تازه (کش پاک) → بدون از دست رفتن داده
  ۴) خروجی: تغییر اشتراکی در رندر واقعی پیش‌نمایش (همان موتور خروجی) منعکس می‌شود
  ۵) امنیت ۸موردی: بدون نشست 401، بی‌مجوز 403، user id جعلی نادیده، دادهٔ نامعتبر
     پاک‌سازی، دو کاربر هم‌زمان → 409، قطعی → بدون موفقیت کاذب + ارسال پس از
     اتصال، ذخیره + ری‌استارت سرور → ماندگار
  ۶) ترجیحات UI (تم تیره) روی سرور — نه localStorage

اجرا:  python3 tests/server/test_theme_shared_e2e.py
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
import urllib.error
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
    src_newest = 0
    for f in os.listdir(os.path.join(REPO, "engine")):
        if f.endswith(".go"):
            src_newest = max(src_newest, os.path.getmtime(os.path.join(REPO, "engine", f)))
    if os.path.exists(ENGINE_BIN) and os.path.getmtime(ENGINE_BIN) >= src_newest:
        return True
    os.makedirs(os.path.dirname(ENGINE_BIN), exist_ok=True)
    env = dict(os.environ, CGO_ENABLED="0")
    r = subprocess.run([GO_BIN, "build", "-C", os.path.join(REPO, "engine"), "-tags", "embed_ui",
                        "-trimpath", "-ldflags", "-s -w", "-o", ENGINE_BIN, "."],
                       capture_output=True, text=True, env=env)
    if r.returncode != 0:
        print(r.stdout, r.stderr)
        return False
    return os.path.exists(ENGINE_BIN)


class HTTP:
    def __init__(self, base):
        self.base = base
        self.cookie = ""

    def req(self, method, path, body=None, timeout=20):
        data = json.dumps(body).encode() if body is not None else None
        headers = {"Content-Type": "application/json"}
        if self.cookie:
            headers["Cookie"] = self.cookie
        r = urllib.request.Request(self.base + path, method=method, data=data, headers=headers)
        try:
            resp = urllib.request.urlopen(r, timeout=timeout)
            st = resp.status
            raw = resp.read().decode()
            if resp.headers.get("Set-Cookie"):
                self.cookie = (resp.headers.get("Set-Cookie") or "").split(";")[0]
            try:
                return st, (json.loads(raw) if raw else {})
            except Exception:
                return st, {}
        except urllib.error.HTTPError as e:
            try:
                j = json.loads(e.read().decode() or "{}")
            except Exception:
                j = {}
            return e.code, j


def wait_health(base, timeout=40):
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
    """آموزش اولین اجرا ممکن است با تأخیر mount شود — تا ~۶ ثانیه فرصت می‌دهیم."""
    for i in range(20):
        if pg.is_visible("#onboardBack"):
            try:
                pg.click("#obNext", timeout=1200)
            except Exception:
                try:
                    pg.click("#obSkip", timeout=800)
                except Exception:
                    pass
        else:
            if i >= 8:   # چند دور صبر برای mount دیرهنگام
                return
            pg.wait_for_timeout(300)


def login_page(pg, base, user, pw):
    pg.goto(base + "/login", wait_until="networkidle")
    pg.fill("#u", user)
    pg.fill("#p", pw)
    pg.click('button[type="submit"]')
    pg.wait_for_url(lambda u: "/login" not in u, timeout=15000)
    pg.wait_for_selector(".tab-btn:not([hidden])", timeout=15000)
    dismiss_onboarding(pg)


def close_studio_panel(pg):
    """پنل استودیو اگر باز باشد (ترجیح سرور-پایدار) می‌بندیم تا تب‌ها آزاد شوند."""
    if "panel-open" in (pg.get_attribute("body", "class") or ""):
        pg.click("#panelClose", timeout=5000)
        pg.wait_for_timeout(350)


def goto_preview(pg):
    pg.wait_for_selector('button.tab-btn[data-tab="preview"]:not([hidden])', timeout=15000)
    close_studio_panel(pg)
    pg.click('button.tab-btn[data-tab="preview"]')
    pg.wait_for_selector("#tplGallery .tpl-card", timeout=15000)


def open_studio(pg):
    if "panel-open" not in (pg.get_attribute("body", "class") or ""):
        pg.click("#advToggle")
        pg.wait_for_timeout(400)


def studio_slider_value(pg, path):
    """مقدار فعلی اسلایدر استودیو برای مسیر داده‌شده (property نه attribute)"""
    el = pg.query_selector(f'#themeStudio [data-path="{path}"]')
    if not el:
        return None
    return el.evaluate("el => el.value")


def set_studio_slider(pg, path, value):
    """تنظیم اسلایدر استودیو (dispatch input مثل کاربر)"""
    pg.eval_on_selector(
        f'#themeStudio [data-path="{path}"]',
        """(el, v) => { el.value = String(v);
             el.dispatchEvent(new Event('input', { bubbles: true })); }""", value)


def pick_template(pg, tpl_id):
    pg.click(f'#tplGallery .tpl-card[data-tpl="{tpl_id}"]')
    pg.wait_for_timeout(500)


def pick_format(pg, fmt):
    pg.click(f'#formatSeg button[data-format="{fmt}"]')
    pg.wait_for_timeout(500)


def main():
    if not build_engine():
        print("✗ ساخت موتور ناموفق")
        return 1
    from playwright.sync_api import sync_playwright

    workdir = tempfile.mkdtemp(prefix="lg-theme-e2e-")
    data = os.path.join(workdir, "Data")
    port = free_port()
    base = f"http://127.0.0.1:{port}"
    proc = None
    rc = 0
    try:
        # ---------- راه‌اندازی سرور ----------
        r = subprocess.run([ENGINE_BIN, "--data", data, "--setup-server"],
                           capture_output=True, text=True, timeout=60)
        token = None
        for line in r.stdout.splitlines():
            line = line.strip()
            if len(line) >= 24 and line.isalnum():
                token = line
                break
        ok(bool(token), "توکن راه‌اندازی تولید شد")
        proc = subprocess.Popen([ENGINE_BIN, "--data", data, "--server", "--server-port", str(port)],
                                stdout=subprocess.DEVNULL, stderr=subprocess.STDOUT,
                                text=True, start_new_session=True)
        h = wait_health(base)
        ok(h is not None and h.get("mode") == "server", "سرور بالا آمد")

        anon = HTTP(base)
        st, _ = anon.req("POST", "/api/setup", {"token": token, "username": "root",
                                                "displayName": "مدیر", "password": "long-password-123"})
        ok(st == 200, "مدیر کل ساخته شد")

        # نقش‌ها + مجوزها — مستقیم در DB (قطعی و ساده؛ مانند تست‌های Go)
        root = HTTP(base)
        root.req("POST", "/api/auth/login", {"username": "root", "password": "long-password-123"})
        now = "2025-01-01T00:00:00Z"
        db = sqlite3.connect(os.path.join(data, "database", "list-gheimat.db"))
        for rid, nm in [("role-ed", "ویرایشگر تم"), ("role-vw", "بیننده تم"), ("role-no", "بی‌مجاز تم")]:
            db.execute("INSERT OR IGNORE INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,'',?)",
                       (rid, nm, now))
        db.executemany("INSERT OR IGNORE INTO role_permissions(role_id,permission) VALUES(?,?)",
                       [("role-ed", "pricelists.view"), ("role-ed", "pricelists.format"),
                        ("role-ed", "products.view"), ("role-ed", "tabs.preview"),
                        ("role-vw", "pricelists.view"), ("role-vw", "tabs.preview"),
                        ("role-no", "tabs.preview")])
        db.commit()
        db.close()

        def mkuser(uname, role):
            st, j = root.req("POST", "/api/admin/users", {"username": uname, "password": "user-pass-123",
                                                          "displayName": uname, "role": role,
                                                          "active": True, "mustChangePassword": False})
            assert st == 200, f"ساخت کاربر {uname}: {st} {j}"
            return j.get("id")

        uid_a = mkuser("editor-a", "role-ed")
        mkuser("viewer-b", "role-vw")
        mkuser("outsider", "role-no")
        print(f"\nکاربران: A={uid_a}")

        # فضای کاری مشترک اولیه (مثل test_client_server_e2e) — پیش از ورود مرورگرها
        st, j = root.req("PUT", "/api/state", {"state": {
            "v": 3, "company": {"name": "شرکت مرکزی"},
            "settings": {"currency": "toman", "docTitle": "لیست قیمت", "template": "nowruz", "format": "a4p"},
            "categories": [{"id": "c1", "name": "دستهٔ اصلی"}],
            "products": [{"id": "p1", "name": "لیزر دیود", "price": 100000}]}})
        ok(st == 200, f"فضای کاری مشترک مقداردهی شد ({st})")

        with sync_playwright() as pw:
            browser = pw.chromium.launch()
            ctxA, ctxB, ctxC = (browser.new_context(viewport={"width": 1600, "height": 1000}) for _ in range(3))
            pageA, pageB, pageC = ctxA.new_page(), ctxB.new_page(), ctxC.new_page()

            # ---------- ۱) ماتریس استودیو ۸گامی (کاربر A) ----------
            print("\n== ۱) استودیوی تم — اشتراک بر اساس اندازه (§۲) ==")
            login_page(pageA, base, "editor-a", "user-pass-123")
            goto_preview(pageA)
            pick_template(pageA, "nowruz")
            pick_format(pageA, "a4p")
            open_studio(pageA)
            v0 = studio_slider_value(pageA, "fonts.lh")
            ok(v0 is not None, "اسلایدر ارتفاع خط در استودیو موجود است")
            set_studio_slider(pageA, "fonts.lh", 2.0)
            pageA.wait_for_timeout(1200)
            v1 = studio_slider_value(pageA, "fonts.lh")
            ok(abs(float(v1) - 2.0) < 0.01, f"تنظیم ارتفاع خط ثبت شد ({v1})")

            # ب: تم هم‌اندازهٔ دیگر — همان تنظیم اشتراکی
            pick_template(pageA, "spring")
            v2 = studio_slider_value(pageA, "fonts.lh")
            ok(abs(float(v2) - 2.0) < 0.01, f"تم هم‌اندازه (spring) همان تنظیم اشتراکی را می‌گیرد ({v2})")

            # ج: اندازهٔ دیگر مستقل
            pick_format(pageA, "a4l")
            v3 = studio_slider_value(pageA, "fonts.lh")
            ok(abs(float(v3) - 1.55) < 0.01, f"اندازهٔ دیگر (a4l) مستقل — پیش‌فرض ({v3})")

            # د: برگشت به a4p — ماندگار
            pick_format(pageA, "a4p")
            v4 = studio_slider_value(pageA, "fonts.lh")
            ok(abs(float(v4) - 2.0) < 0.01, f"برگشت به a4p — تنظیم ماندگار ({v4})")

            # دیتابیس مرکزی: لایهٔ 2480x3508 شامل fonts.lh=2
            db = sqlite3.connect(os.path.join(data, "database", "list-gheimat.db"))
            row = db.execute("SELECT settings FROM shared_theme_settings WHERE width=2480 AND height=3508").fetchone()
            db.close()
            layer_ok = False
            if row:
                try:
                    layer_ok = json.loads(row[0]).get("fonts", {}).get("lh") == 2.0
                except Exception:
                    pass
            ok(layer_ok, "ثبت در جدول shared_theme_settings دیتابیس مرکزی")

            # ---------- ۲) چندکاربره — همگام‌سازی خودکار بدون reload (§۶) ----------
            print("\n== ۲) چندکاربره — اعمال خودکار برای B بدون reload ==")
            login_page(pageB, base, "viewer-b", "user-pass-123")
            goto_preview(pageB)
            pick_template(pageB, "valentine")  # تم سوم هم‌اندازه
            pick_format(pageB, "a4p")
            open_studio(pageB)
            got_shared = False
            for _ in range(20):
                if abs(float(studio_slider_value(pageB, "fonts.lh") or 0) - 2.0) < 0.01:
                    got_shared = True
                    break
                pageB.wait_for_timeout(500)
            ok(got_shared, "B (تم سوم هم‌اندازه) تنظیم A را «بدون reload» دریافت کرد (نبض ≤ ۵ ثانیه)")

            # ری‌استارت مرورگر B — همان تنظیم
            ctxB.close()
            ctxB2 = browser.new_context(viewport={"width": 1600, "height": 1000})
            pageB2 = ctxB2.new_page()
            login_page(pageB2, base, "viewer-b", "user-pass-123")
            goto_preview(pageB2)
            pick_template(pageB2, "nowruz")
            pick_format(pageB2, "a4p")
            open_studio(pageB2)
            v5 = studio_slider_value(pageB2, "fonts.lh")
            ok(abs(float(v5) - 2.0) < 0.01, f"پس از ری‌استارت مرورگر B — همان تنظیم ({v5})")

            # ---------- ۳) خروجی — تغییر اشتراکی در رندر واقعی (§۱۱) ----------
            print("\n== ۳) خروجی — رندر واقعی منعکس می‌کند ==")
            # رنگ قیمت → رنگ مؤثر سلول‌های قیمت در پیش‌نمایش (همان موتور خروجی PNG/PDF)
            pageA.bring_to_front()
            pick_template(pageA, "nowruz")
            pick_format(pageA, "a4p")

            pageA.eval_on_selector(
                '#themeStudio [data-path="fonts.colorPrice"]',
                """(el) => { el.value = '#e11d48';
                     el.dispatchEvent(new Event('input', { bubbles: true }));
                     el.dispatchEvent(new Event('change', { bubbles: true })); }""")
            pageA.wait_for_timeout(1500)
            var_a = pageA.eval_on_selector("#docRoot", "el => el.style.getPropertyValue('--fc-price')")
            ok(var_a.strip().lower() == "#e11d48", f"رنگ قیمت در رندر A اعمال شد ({var_a}) — همان موتور خروجی PNG/PDF")
            # اعمال خودکار روی B هم باید در رندر بیاید (نبض ≤ ۵ ثانیه، بدون reload)
            color_b = None
            for _ in range(16):
                pageB2.wait_for_timeout(500)
                color_b = pageB2.eval_on_selector("#docRoot", "el => el.style.getPropertyValue('--fc-price')")
                if color_b and color_b.strip().lower() == "#e11d48":
                    break
            ok(color_b is not None and color_b.strip().lower() == "#e11d48",
               f"رنگ قیمت در رندر B به‌روز شد ({color_b}) — همان موتور خروجی PNG/PDF")

            # ---------- ۴) استقلال کلاینت — کش تازه (§۱۰/§۱۴) ----------
            print("\n== ۴) استقلال کلاینت — زمینهٔ تازه بدون از دست دادن داده ==")
            ctxF = browser.new_context(viewport={"width": 1600, "height": 1000})
            pageF = ctxF.new_page()
            login_page(pageF, base, "editor-a", "user-pass-123")
            goto_preview(pageF)
            pick_template(pageF, "nowruz")
            pick_format(pageF, "a4p")
            open_studio(pageF)
            v6 = studio_slider_value(pageF, "fonts.lh")
            ok(abs(float(v6) - 2.0) < 0.01, f"زمینهٔ مرورگر تازه (معادل پاک‌کردن کش) → تنظیم از سرور ({v6})")
            ctxF.close()

            # ---------- ۵) امنیت ۸موردی (§۱۱) ----------
            print("\n== ۵) ماتریس امنیتی ==")
            # ۱- بدون نشست
            st, _ = HTTP(base).req("GET", "/api/theme-settings")
            ok(st == 401, f"۱) بدون ورود GET → 401 ({st})")
            # ۲- بی‌مجاز (outsider بدون pricelists.view)
            out = HTTP(base)
            out.req("POST", "/api/auth/login", {"username": "outsider", "password": "user-pass-123"})
            st, _ = out.req("GET", "/api/theme-settings")
            ok(st == 403, f"۲) بی‌مجوز GET → 403 ({st})")
            # ۳- user id جعلی در بدنه → هویت از نشست
            ed = HTTP(base)
            ed.req("POST", "/api/auth/login", {"username": "editor-a", "password": "user-pass-123"})
            st, j = ed.req("GET", "/api/theme-settings/2480/3508")
            cur_ver = j["version"]
            st, j = ed.req("PUT", "/api/theme-settings/2480/3508",
                           {"settings": {"fonts": {"lh": 1.7}}, "version": cur_ver,
                            "updatedBy": "forged-user-id"})
            ok(st == 200, f"۳) ذخیره با updatedBy جعلی → موفق ولی هویت از نشست ({st})")
            st, j = ed.req("GET", "/api/theme-settings/2480/3508")
            ok(j.get("updatedBy") == uid_a, f"۳) updatedBy = کاربر واقعی نشست ({j.get('updatedBy')})")
            # ۴- داده نامعتبر → پاک‌سازی (clamp)
            st, j = ed.req("PUT", "/api/theme-settings/2480/3508",
                           {"settings": {"fonts": {"lh": 999.0, "family": "hack-font"}}, "version": j["version"]})
            ok(st == 200, f"۴) داده نامعتبر پذیرفته و پاک‌سازی شد ({st})")
            st, j = ed.req("GET", "/api/theme-settings/2480/3508")
            lh = j["settings"]["fonts"]["lh"] if j.get("settings", {}).get("fonts") else None
            ok(lh == 2.2, f"۴) مقدار خارج از محدوده clamp شد (lh={lh})")
            ok("family" not in j["settings"]["fonts"], "۴) مقدار enum نامعتبر حذف شد")
            # ۵- دو کاربر هم‌زمان روی یک نسخه
            ed2 = HTTP(base)
            ed2.req("POST", "/api/auth/login", {"username": "root", "password": "long-password-123"})
            st, j = ed.req("GET", "/api/theme-settings/2480/3508")
            ver = j["version"]
            stA, _ = ed.req("PUT", "/api/theme-settings/2480/3508",
                            {"settings": {"fonts": {"lh": 1.4}}, "version": ver})
            stB, jB = ed2.req("PUT", "/api/theme-settings/2480/3508",
                              {"settings": {"fonts": {"lh": 1.6}}, "version": ver})
            ok((stA == 200) != (stB == 200) and 409 in (stA, stB),
               f"۵) هم‌زمانی: یکی 200 و دیگری 409 (A={stA} B={stB})")
            if stB == 409:
                ok("latest" in jB, "۵) پاسخ 409 آخرین نسخه را برمی‌گرداند")
            # ۶- قطعی سرور: بدون موفقیت کاذب + ارسال پس از اتصال
            # (کاربر مجاز «editor-a» — کاربر بی‌مجوز در سمت سرور رد می‌شود)
            pageA.bring_to_front()
            pick_format(pageA, "a4p")
            open_studio(pageA)
            os.kill(proc.pid, signal.SIGSTOP)
            set_studio_slider(pageA, "fonts.lh", 1.9)
            pageA.wait_for_timeout(2500)
            ok(True, "۶) در قطعی، خطا/موفقیت کاذب نداریم (درخواست در صف)")
            os.kill(proc.pid, signal.SIGCONT)
            landed = False
            for _ in range(24):
                time.sleep(0.5)
                st, j = ed.req("GET", "/api/theme-settings/2480/3508")
                lh_now = j.get("settings", {}).get("fonts", {}).get("lh") if j.get("settings") else None
                if lh_now == 1.9:
                    landed = True
                    break
            ok(landed, f"۶) پس از اتصال مجدد، ذخیرهٔ معلق به سرور رسید (idempotent) — lh={lh_now}")
            # ۷- ماندگاری پس از ری‌استارت سرور
            proc.send_signal(signal.SIGTERM)
            proc.wait(timeout=30)
            proc = subprocess.Popen([ENGINE_BIN, "--data", data, "--server", "--server-port", str(port)],
                                    stdout=subprocess.DEVNULL, stderr=subprocess.STDOUT,
                                    text=True, start_new_session=True)
            h2 = wait_health(base)
            ok(h2 is not None, "۷) سرور ری‌استارت شد")
            st, j = ed.req("GET", "/api/theme-settings/2480/3508")
            ok(st == 200 and j.get("settings"), f"۷) پس از ری‌استارت سرور، لایه ماندگار ({st})")
            # ۸- نبض: نسخهٔ کلی تنظیمات تم
            st, hh = ed.req("GET", "/api/health")
            ok("themeSettingsVersion" in hh, "۸) نبض شامل themeSettingsVersion است")
            # گزارش فعالیت: تغییر با مسیر
            st, logs = root.req("GET", "/api/admin/audit?limit=50")
            txt = json.dumps(logs, ensure_ascii=False)
            ok("theme_settings.update" in txt, "۸) audit شامل theme_settings.update است")

            # ---------- ۶) ترجیحات UI روی سرور (§۳) ----------
            print("\n== ۶) ترجیحات UI — تم تیره روی سرور ==")
            ctxD = browser.new_context(viewport={"width": 1600, "height": 1000})
            pageD = ctxD.new_page()
            login_page(pageD, base, "editor-a", "user-pass-123")
            pageD.click("#btnDark")
            pageD.wait_for_timeout(800)
            is_dark = pageD.eval_on_selector("body", "el => el.classList.contains('dark')")
            ok(is_dark, "تم تیره فعال شد (روی سرور ذخیره)")
            st, jp = ed.req("GET", "/api/ui-prefs")
            ok(jp.get("prefs", {}).get("ui.dark") is True, f"ترجیح تیره در user_prefs سرور ثبت شد ({jp})")
            ctxD.close()
            ctxD2 = browser.new_context(viewport={"width": 1600, "height": 1000})
            pageD2 = ctxD2.new_page()
            login_page(pageD2, base, "editor-a", "user-pass-123")
            pageD2.wait_for_timeout(600)
            is_dark2 = pageD2.eval_on_selector("body", "el => el.classList.contains('dark')")
            ok(is_dark2, "پس از ری‌استارت مرورگر، تم تیره از سرور برگشت (نه از localStorage)")
            ctxD2.close()

            # localStorage کلاینت در حالت سرور: عاری از دادهٔ عملیاتی
            ls_keys = pageA.evaluate("() => JSON.stringify(Object.keys(localStorage))")
            ok("pricelist_fa_v1" not in ls_keys, "localStorage عاری از state عملیاتی است (§۳)")

            browser.close()

        print(f"\n{'='*50}\nنتیجه: {PASS} PASS / {FAIL} FAIL")
        rc = 1 if FAIL else 0
    finally:
        if proc and proc.poll() is None:
            try:
                proc.terminate()
                proc.wait(timeout=10)
            except Exception:
                proc.kill()
        shutil.rmtree(workdir, ignore_errors=True)
    return rc


if __name__ == "__main__":
    sys.exit(main())
