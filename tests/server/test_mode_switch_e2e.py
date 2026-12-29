#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
تست پذیرش E2E مأموریت 2.1.4 — چرخهٔ تغییر حالت Local↔Server + ماتریس وضعیت UI.

ماتریس §۴ مأموریت:
  چرخهٔ تغییر حالت (۱۰ مورد):
    ۱) Local→Server (فعال‌سازی)          ۶) شکست Supervisor (واحد Go — مستند)
    ۲) Server→Local (بازگشت)             ۷) نیت ناقص/خراب
    ۳) Local→Server→Local کامل           ۸) قطع موتور در میانهٔ فعال‌سازی (نیت معلق)
    ۴) درخواست تکراری → 409              ۹) دو اجرای EXE روی یک Data Root (reuse)
    ۵) قطع سرور هنگام بازگشت به Local   ۱۰) حفظ کامل داده‌ها در تمام چرخه

  احراز هویت: ورود موفق/ناموفق، نشست معتبر/منقضی، بدون کوکی→401،
  کاربر بی‌مجوز→403، API ناموجود در سرور→404، /api/local/* در سرور→409.

  ماتریس وضعیت UI: کارت فعال‌سازی (Local=نمایش / Server=مخفی)، کنترل‌های مدیریتی
  فقط مجاز، بنر قطع، کلاینت دوم.

اجرا:  python3 tests/server/test_mode_switch_e2e.py
پیش‌نیاز: Go (GO_BIN) + playwright (chromium) + sqlite3 (ماژول پایتون)

NOT TESTED: تست فیزیکی LAN دو دستگاه واقعی (بدون سخت‌افزار).
NOT TESTED: پنجرهٔ UAC فیزیکی (ویژهٔ ویندوز).
"""
import json
import os
import shutil
import signal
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
UI_EMBED = os.path.join(REPO, "engine", "ui_embed", "app.html")

PASS, FAIL = 0, 0
SERVER_DEFAULT_PORT = 47700


def ok(cond, msg):
    global PASS, FAIL
    if cond:
        PASS += 1
        print(f"  PASS | {msg}")
    else:
        FAIL += 1
        print(f"  ✗ FAIL | {msg}")


def build_engine():
    srcs = [os.path.join(REPO, "engine", f) for f in os.listdir(os.path.join(REPO, "engine")) if f.endswith(".go")]
    srcs += [UI_EMBED]
    src_newest = max((os.path.getmtime(s) for s in srcs if os.path.exists(s)), default=0)
    if os.path.exists(ENGINE_BIN) and os.path.getmtime(ENGINE_BIN) >= src_newest:
        return True
    ui_srcs = [os.path.join(REPO, "src", "app", "modules", f)
               for f in os.listdir(os.path.join(REPO, "src", "app", "modules")) if f.endswith(".js")]
    if not os.path.exists(UI_EMBED) or os.path.getmtime(UI_EMBED) < max(os.path.getmtime(s) for s in ui_srcs):
        r = subprocess.run([sys.executable, os.path.join(REPO, "tools", "build_app.py"),
                            "--mode", "engine", UI_EMBED], capture_output=True, text=True)
        if r.returncode != 0:
            print(r.stdout, r.stderr)
            return False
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
        except Exception as e:
            return 0, {"neterr": str(e)}


def health(base, timeout=2):
    try:
        with urllib.request.urlopen(base + "/api/health", timeout=timeout) as r:
            if r.status == 200:
                return json.loads(r.read().decode())
    except Exception:
        return None
    return None


def wait_health(base, timeout=40, mode=None):
    deadline = time.time() + timeout
    while time.time() < deadline:
        h = health(base)
        if h and (mode is None or h.get("mode") == mode):
            return h
        time.sleep(0.4)
    return None


def wait_dead(base, timeout=30):
    deadline = time.time() + timeout
    while time.time() < deadline:
        if health(base, timeout=1.5) is None:
            return True
        time.sleep(0.4)
    return False


def read_lock(root):
    try:
        with open(os.path.join(root, "engine.lock"), encoding="utf-8") as f:
            return json.load(f)
    except Exception:
        return {}


def lock_port(root):
    return read_lock(root).get("port")


def lock_token(root):
    return read_lock(root).get("token") or ""


def procs_matching(root, *needles):
    """پروسه‌های موتور روی این Data که cmdline همهٔ needles را دارد.
    نکته: الگو با -- جدا می‌شود وگرنه pgrep آن را آپشن می‌پندارد (کشف 2.1.4)."""
    out = []
    r = subprocess.run(["pgrep", "-af", "--", f"--data {root}"], capture_output=True, text=True)
    for line in r.stdout.splitlines():
        parts = line.split(None, 1)
        if len(parts) != 2:
            continue
        pid, cmdline = parts
        if cmdline.startswith("pgrep") or "pgrep" in cmdline[:16]:
            continue
        if all(n in cmdline for n in needles):
            out.append((int(pid), cmdline))
    return out


def kill_matching(root, *needles):
    for pid, _ in procs_matching(root, *needles):
        try:
            os.kill(pid, signal.SIGKILL)
        except Exception:
            pass


def wait_no_procs(root, *needles, timeout=25):
    deadline = time.time() + timeout
    while time.time() < deadline:
        if not procs_matching(root, *needles):
            return True
        time.sleep(0.4)
    return False


def start_local(root):
    """اجرای EXE به‌صورت عادی = ناظر + موتور فرزند Local (بدون مرورگر)."""
    subprocess.Popen([ENGINE_BIN, "--data", root, "--no-browser"],
                     stdout=subprocess.DEVNULL, stderr=subprocess.STDOUT,
                     text=True, start_new_session=True)
    deadline = time.time() + 40
    while time.time() < deadline:
        p = lock_port(root)
        if p and health(f"http://127.0.0.1:{p}"):
            return f"http://127.0.0.1:{p}"
        time.sleep(0.4)
    return None


def local_api(root, method, path, body=None, token=None):
    port = lock_port(root)
    if not port:
        return 0, {"error": "no-lock"}
    headers = {}
    if token:
        headers["X-LG-Token"] = token
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(f"http://127.0.0.1:{port}{path}", method=method,
                                 data=data, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            raw = r.read().decode()
            return r.status, (json.loads(raw) if raw else {})
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.loads(e.read().decode() or "{}")
        except Exception:
            return e.code, {}
    except Exception as e:
        return 0, {"neterr": str(e)}


def wait_local_engine(root, timeout=60):
    """صبر تا موتور Local (ناظر+فرزند) واقعاً بالا بیاید؛ خروجی: health یا None."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        p = lock_port(root)
        if p:
            h = health(f"http://127.0.0.1:{p}")
            if h and h.get("mode") == "engine":
                return h
        time.sleep(0.5)
    return None


def dismiss_onboarding(pg):
    for i in range(12):
        if pg.is_visible("#onboardBack"):
            try:
                pg.click("#obNext", timeout=1000)
            except Exception:
                try:
                    pg.click("#obSkip", timeout=700)
                except Exception:
                    pass
        else:
            if i >= 5:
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


def goto_settings_tab(pg):
    pg.wait_for_selector('button.tab-btn[data-tab="company"]:not([hidden])', timeout=15000)
    pg.click('button.tab-btn[data-tab="company"]')
    pg.wait_for_timeout(500)


def setup_token(root):
    r = subprocess.run([ENGINE_BIN, "--data", root, "--setup-server"],
                       capture_output=True, text=True, timeout=60)
    for line in r.stdout.splitlines():
        line = line.strip()
        if len(line) >= 24 and line.isalnum():
            return line
    return None


def write_intent(root, mode="server-gui", age_minutes=0):
    at = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - age_minutes * 60))
    with open(os.path.join(root, "settings", "local-restart.json"), "w", encoding="utf-8") as f:
        json.dump({"mode": mode, "at": at}, f)


def main():
    if not build_engine():
        print("✗ ساخت موتور ناموفق")
        return 1
    from playwright.sync_api import sync_playwright

    workdir = tempfile.mkdtemp(prefix="lg-msw-")
    root = os.path.join(workdir, "Data")
    os.makedirs(os.path.join(root, "settings"), exist_ok=True)
    rc = 0
    try:
        print("\n== آماده‌سازی ==")
        ok(setup_token(root) is not None, "توکن راه‌اندازی تولید شد")

        # ================= ۱) Local → Server =================
        print("\n== ۱) Local → Server (فعال‌سازی) ==")
        local_base = start_local(root)
        ok(local_base is not None, "موتور Local (ناظر+فرزند) روی پورت پایدار بالا آمد")
        h = health(local_base)
        ok(h and h.get("mode") == "engine", "health: mode=engine (Local)")
        local_port = lock_port(root)

        st, j = local_api(root, "GET", "/api/local/server-mode")
        ok(st == 200 and j.get("mode") == "local" and j.get("multiuser") is True,
           "GET /api/local/server-mode در Local → وضعیت محلی")

        st, j = local_api(root, "PUT", "/api/state", {"state": {
            "v": 3, "company": {"name": "شرکت آزمون ۲۱۴"},
            "settings": {"currency": "toman", "docTitle": "لیست قیمت", "template": "nowruz", "format": "a4p"},
            "categories": [{"id": "c1", "name": "دستهٔ الف"}],
            "products": [{"id": "p1", "name": "محصول ماندگار", "price": 250000}]}})
        ok(st == 200, f"دادهٔ اولیه در Local ثبت شد ({st})")

        with sync_playwright() as pw:
            browser = pw.chromium.launch()
            pageA = browser.new_context(viewport={"width": 1600, "height": 1000}).new_page()

            # ---------- ماتریس UI: Local ----------
            print("\n== ۲) ماتریس وضعیت UI — Local ==")
            pageA.goto(local_base + "/", wait_until="networkidle")
            dismiss_onboarding(pageA)
            goto_settings_tab(pageA)
            ok(pageA.eval_on_selector("#localServerCard", "el => el.hidden") is False,
               "کارت فعال‌سازی سرور در Local نمایش داده می‌شود")
            chip = pageA.eval_on_selector("#modeBadge", "el => el.textContent")
            ok("پرتابل" in (chip or ""), f"نشانگر وضعیت Local ({chip})")

            # ---------- فعال‌سازی ----------
            print("\n== ۳) فعال‌سازی سرور ==")
            st, j = local_api(root, "POST", "/api/local/activate-server", {})
            ok(st == 200 and j.get("ok") is True, "POST activate-server → ok")
            ok(isinstance(j.get("serverUrl"), str) and ":" in j["serverUrl"],
               f"پاسخ شامل نشانی سرور آینده ({j.get('serverUrl')})")
            try:
                pageA.wait_for_selector("#engineBanner:not([hidden])", timeout=25000)
                ok(True, "پنجرهٔ محلی بازمانده: بنر قطع ارتباط واضح شد (Disconnected)")
            except Exception:
                ok(False, "پنجرهٔ محلی بازمانده: بنر قطع ارتباط واضح شد (Disconnected)")

            server_base = f"http://127.0.0.1:{SERVER_DEFAULT_PORT}"
            ok(wait_health(server_base, timeout=45, mode="server") is not None,
               "ناظر نیت را مصرف کرد و سرور بالا آمد")
            ok(wait_dead(local_base, 30), "موتور Local قدیمی تمیز خاموش شد")
            ok(not os.path.exists(os.path.join(root, "settings", "local-restart.json")),
               "نیت‌فایل پس از مصرف حذف شد")

            anon = HTTP(server_base)
            st, j = anon.req("POST", "/api/setup", {"token": setup_token(root), "username": "root",
                                                    "displayName": "مدیر", "password": "long-password-123"})
            ok(st == 200 and j.get("ok"), f"مدیر کل از توکن ساخته شد ({st})")

            # ---------- ماتریس UI: Server + دو کلاینت ----------
            print("\n== ۴) ماتریس وضعیت UI — Server (دو کلاینت) ==")
            rootc = HTTP(server_base)
            rootc.req("POST", "/api/auth/login", {"username": "root", "password": "long-password-123"})

            db = sqlite3.connect(os.path.join(root, "database", "list-gheimat.db"))
            db.execute("INSERT OR IGNORE INTO roles(id,name,is_system,description,created_at) "
                       "VALUES('role-plain','کاربر ساده',0,'','2025-01-01T00:00:00Z')")
            db.execute("INSERT OR IGNORE INTO role_permissions(role_id,permission) VALUES('role-plain','tabs.preview')")
            db.commit()
            db.close()
            rootc.req("POST", "/api/admin/users", {"username": "plainuser", "password": "user-pass-123",
                                                   "displayName": "ساده", "role": "role-plain",
                                                   "active": True, "mustChangePassword": False})

            pageS = browser.new_context(viewport={"width": 1600, "height": 1000}).new_page()
            login_page(pageS, server_base, "root", "long-password-123")
            goto_settings_tab(pageS)
            ok(pageS.eval_on_selector("#localServerCard", "el => el.hidden"),
               "SuperAdmin در Server: کارت فعال‌سازی مخفی است")
            pageS.click('button.tab-btn[data-tab="admin"]')
            pageS.wait_for_timeout(1200)
            ok(pageS.is_visible("#snSwitchLocal"),
               "SuperAdmin: «بازگشت به حالت تک‌کاربره» در مدیریت دیده می‌شود")

            pageP = browser.new_context(viewport={"width": 1600, "height": 1000}).new_page()
            login_page(pageP, server_base, "plainuser", "user-pass-123")
            # کاربر ساده: تب شرکت به‌کلی پنهان است (مجوز tabs.company ندارد)
            company_btn = pageP.query_selector('button.tab-btn[data-tab="company"]')
            ok(company_btn is None or not company_btn.is_visible(),
               "کلاینت دوم (کاربر عادی): تب شرکت پنهان است")
            # کارت فعال‌سازی در DOM موجود اما مخفی (وضعیت سرور)
            card_hidden = pageP.eval_on_selector("#localServerCard", "el => el.hidden")
            ok(card_hidden is True,
               "کلاینت دوم (کاربر عادی): کارت فعال‌سازی سرور مخفی است")
            admin_btn = pageP.query_selector('button.tab-btn[data-tab="admin"]')
            ok(admin_btn is None or not admin_btn.is_visible(),
               "کلاینت دوم (کاربر عادی): تب مدیریت دیده نمی‌شود")

            # ---------- احراز هویت و تفکیک خطا ----------
            print("\n== ۵) احراز هویت و تفکیک خطا (API) ==")
            st, j = HTTP(server_base).req("GET", "/api/state")
            ok(st == 401, f"بدون کوکی → 401 ({st})")
            st, j = HTTP(server_base).req("POST", "/api/auth/login",
                                          {"username": "root", "password": "wrong-pass"})
            ok(st == 401 or st == 429, f"ورود ناموفق → 401/محدودشده ({st})")

            plain = HTTP(server_base)
            plain.req("POST", "/api/auth/login", {"username": "plainuser", "password": "user-pass-123"})
            st, j = plain.req("GET", "/api/state")
            ok(st == 403, f"کاربر بدون مجوز دید داده → 403 ({st})")
            st, j = plain.req("POST", "/api/admin/server/switch-local", {})
            ok(st == 403, f"switch-local بدون network.manage → 403 ({st})")

            st, j = rootc.req("GET", "/api/this/does/not/exist")
            ok(st == 404, f"API ناموجود در Server → 404 کنترل‌شده ({st})")
            st, j = rootc.req("POST", "/api/local/activate-server", {})
            ok(st == 409 and "حالت سرور" in (j.get("error") or ""),
               f"activate-server روی سرور → 409 تفکیک‌شده ({st})")
            st, j = rootc.req("GET", "/api/local/server-mode")
            ok(st == 200 and j.get("mode") == "server", "server-mode روی سرور → وضعیت صادقانه")

            # نشست منقضی → 401
            db = sqlite3.connect(os.path.join(root, "database", "list-gheimat.db"))
            db.execute("UPDATE sessions SET expires_at='2020-01-01T00:00:00Z'")
            db.commit()
            db.close()
            st, j = rootc.req("GET", "/api/state")
            ok(st == 401, f"نشست منقضی → 401 ({st})")

            # داده‌ها روی سرور (Data مشترک)
            rootc2 = HTTP(server_base)
            rootc2.req("POST", "/api/auth/login", {"username": "root", "password": "long-password-123"})
            st, j = rootc2.req("GET", "/api/state")
            prods = ((j.get("state") or {}).get("products") or [])
            ok(len(prods) == 1 and prods[0].get("name") == "محصول ماندگار",
               "دادهٔ Local روی سرور سالم است (Data مشترک)")

            # ---------- Server → Local (رفع BUG-1) ----------
            print("\n== ۶) Server → Local (بازگشت — رگرسیون BUG-1) ==")
            st, j = rootc2.req("POST", "/api/admin/server/switch-local", {})
            ok(st == 200, f"switch-local → 200 ({st})")
            st2, j2 = rootc2.req("POST", "/api/admin/server/switch-local", {})
            ok(st2 == 409 or st2 == 0, f"درخواست تکراری → 409/قطع کنترل‌شده ({st2})")

            hl = wait_local_engine(root, timeout=70)
            ok(hl is not None, "موتور Local پس از بازگشت واقعاً بالا آمد (رفع BUG-1)")
            ok(lock_port(root) == local_port, f"همان پورت پایدار ({local_port} → {lock_port(root)})")
            ok(wait_dead(server_base, 30), "سرور قدیمی تمیز خاموش شد")

            st, j = local_api(root, "GET", "/api/local/server-mode")
            ok(st == 200 and j.get("mode") == "local", "حالت واقعی Local بازگشت")

            st, j = local_api(root, "GET", "/api/state")
            prods = ((j.get("state") or {}).get("products") or [])
            ok(len(prods) == 1 and prods[0].get("name") == "محصول ماندگار",
               "چرخهٔ کامل: محصولات حفظ شدند")
            db = sqlite3.connect(os.path.join(root, "database", "list-gheimat.db"))
            n_users = db.execute("SELECT COUNT(*) FROM users").fetchone()[0]
            db.close()
            ok(n_users >= 2, f"چرخهٔ کامل: کاربران حفظ شدند ({n_users})")

            browser.close()

        # ---------- ۷) نیت خراب ----------
        print("\n== ۷) نیت ناقص/خراب — بدون اجرای سرور ==")
        with open(os.path.join(root, "settings", "local-restart.json"), "w", encoding="utf-8") as f:
            f.write("{garbage json")
        st, j = local_api(root, "POST", "/api/shutdown", None, token=lock_token(root))
        ok(st == 200, f"خروج تمیز موتور با نیت خراب روی دیسک ({st})")
        ok(wait_no_procs(root, timeout=25), "ناظر با نیت خراب تمیز بسته شد (بدون spawn سرور)")
        ok(health(f"http://127.0.0.1:{SERVER_DEFAULT_PORT}", 2) is None,
           "هیچ سروری اجرا نشد")
        local_base = start_local(root)
        ok(local_base is not None, "موتور Local برای فاز بعد دوباره بالا آمد")

        # ---------- ۸) نیت معلق + قطع موتور در میانهٔ فعال‌سازی ----------
        print("\n== ۸) قطع موتور (kill) در میانهٔ فعال‌سازی — نیت معلق ==")
        write_intent(root)  # مثل همان‌لحظهٔ POST فعال‌سازی
        kill_matching(root, "--serve --data")  # فقط موتور (نه ناظر) — کرش، نه خروج تمیز
        time.sleep(1.5)
        hl = wait_local_engine(root, timeout=45)
        ok(hl is not None, "ناظر پس از کرش موتور، Local را بازیابی کرد")
        ok(health(f"http://127.0.0.1:{SERVER_DEFAULT_PORT}", 2) is None,
           "در مسیر کرش، نیت خودکار اجرا نشد (فقط با خروج تمیز مصرف می‌شود)")
        # مصرف سالم نیتِ معلق با اولین خروج تمیز
        st, j = local_api(root, "POST", "/api/shutdown", None, token=lock_token(root))
        ok(st == 200, "خروج تمیز با نیت معلقِ تازه")
        ok(wait_health(f"http://127.0.0.1:{SERVER_DEFAULT_PORT}", timeout=45, mode="server") is not None,
           "نیت معلق تازه با خروج تمیز به‌درستی مصرف شد (سرور بالا آمد)")
        ok(wait_no_procs(root, "--serve --data", timeout=20), "موتور Local قدیمی بسته شد")

        # بازگشت به Local برای فازهای بعد
        sv = HTTP(f"http://127.0.0.1:{SERVER_DEFAULT_PORT}")
        sv.req("POST", "/api/auth/login", {"username": "root", "password": "long-password-123"})
        st, j = sv.req("POST", "/api/admin/server/switch-local", {})
        ok(st == 200, f"بازگشت به Local برای فازهای بعد ({st})")
        hl = wait_local_engine(root, timeout=70)
        ok(hl is not None, "Local برای فازهای بعد بالا آمد")

        # ---------- ۹) تک‌نمونه ----------
        print("\n== ۹) تک‌نمونه — دو اجرای EXE روی یک Data Root ==")
        r = subprocess.run([ENGINE_BIN, "--data", root, "--no-browser"],
                           capture_output=True, text=True, timeout=30)
        ok("READY reuse" in r.stdout, "اجرای دوم → READY reuse (بدون موتور دوم)")
        serve_procs = procs_matching(root, "--serve --data")
        ok(len(serve_procs) == 1, f"فقط یک موتور روی Data فعال است ({len(serve_procs)})")
        st, j = local_api(root, "GET", "/api/local/server-mode")
        ok(st == 200 and j.get("mode") == "local", "موتور اصلی همچنان Local فعال است")

        # ---------- ۱۰) قطع سرور هنگام بازگشت ----------
        print("\n== ۱۰) قطع سرور (kill) هنگام بازگشت به Local ==")
        st, j = local_api(root, "POST", "/api/local/activate-server", {})
        ok(st == 200, "فعال‌سازی سرور برای آزمون بازگشت سخت")
        ok(wait_health(f"http://127.0.0.1:{SERVER_DEFAULT_PORT}", timeout=45, mode="server") is not None,
           "سرور بالا آمد")
        sv2 = HTTP(f"http://127.0.0.1:{SERVER_DEFAULT_PORT}")
        sv2.req("POST", "/api/auth/login", {"username": "root", "password": "long-password-123"})
        st, j = sv2.req("POST", "/api/admin/server/switch-local", {})
        ok(st == 200, f"switch-local درخواست شد ({st})")
        kill_matching(root, "server-gui")  # سرور والد را سخت می‌کشیم (نه فرزند تازه)
        hl = wait_local_engine(root, timeout=70)
        ok(hl is not None, "پس از kill سرور در میانهٔ بازگشت، موتور Local بالا آمد")
        st, j = local_api(root, "GET", "/api/state")
        prods = ((j.get("state") or {}).get("products") or [])
        ok(len(prods) == 1, "داده پس از سخت‌ترین سناریو سالم است")

        print("\n" + "=" * 58)
        print(f"نتیجهٔ ماتریس تغییر حالت: {PASS} PASS / {FAIL} FAIL")
        print("NOT TESTED: تست فیزیکی LAN دو دستگاه واقعی (بدون سخت‌افزار)")
        print("NOT TESTED: شکست spawn سرور در ناظر (پوشش واحد Go) + UAC فیزیکی (ویندوز)")
        rc = 1 if FAIL else 0
    finally:
        try:
            kill_matching(root)
        except Exception:
            pass
        shutil.rmtree(workdir, ignore_errors=True)
    return rc


if __name__ == "__main__":
    sys.exit(main())
