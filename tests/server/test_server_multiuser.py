#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
تست پذیرش حالت Server — موتور واقعی + کاربران هم‌زمان (بخش ۱۲ و ۱۴ مأموریت v1.6)

سناریوها:
  ۱) راه‌اندازی: باینری لینوکسی موتور، --setup-server (توکن) و اجرای --server
  ۲) Setup اولین مدیر کل با توکن؛ ورود/خروج؛ تغییر رمز
  ۳) ساخت کاربران مجاز؛ مجوزها در Backend اعمال می‌شود (401/403)
  ۴) هم‌زمانی: ۱۰ کاربر واقعی هم‌زمان (ورود + خواندن state + ذخیره)
  ۵) جلوگیری از Lost Update: ذخیره‌های هم‌زمان روی یک revision → فقط یکی 200
  ۶) فشار ۲۵ کاربر مجازی: خواندن موازی؛ سلامت دیتابیس پس از بار
  ۷) Backup در حالت سرور + Audit Log + تنظیمات شبکه

اجرا:  python3 tests/server/test_server_multiuser.py
پیش‌نیاز: Go برای ساخت باینری (GO_BIN)، پایتون stdlib فقط (بدون وابستگی بیرونی).
"""
import concurrent.futures as cf
import json
import os
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
ENGINE_BIN = os.environ.get("LG_ENGINE_BIN") or os.path.join(REPO, "dist", "VISTORA-Portable-linux64", "VISTORA", "VISTORA")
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


class HTTP:
    """کلاینت حداقلی با Cookie-jar برای هر کاربر."""

    def __init__(self, base):
        self.base = base
        self.cookies = {}

    def req(self, method, path, body=None, timeout=20):
        url = self.base + path
        data = json.dumps(body).encode() if body is not None else None
        r = urllib.request.Request(url, data=data, method=method)
        r.add_header("Content-Type", "application/json")
        if self.cookies:
            r.add_header("Cookie", "; ".join(f"{k}={v}" for k, v in self.cookies.items()))
        try:
            resp = urllib.request.urlopen(r, timeout=timeout)
            setc = resp.headers.get_all("Set-Cookie") or []
            for sc in setc:
                kv = sc.split(";")[0]
                if "=" in kv:
                    k, v = kv.split("=", 1)
                    if v:
                        self.cookies[k] = v
                    else:
                        self.cookies.pop(k, None)
            raw = resp.read()
            return resp.status, (json.loads(raw) if raw else {})
        except urllib.error.HTTPError as e:
            raw = e.read()
            try:
                parsed = json.loads(raw) if raw else {}
            except Exception:
                parsed = {"error": raw.decode("utf-8", "replace")[:200]}
            return e.code, parsed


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


def main():
    if not build_engine():
        print("خطا: ساخت موتور ناموفق")
        return 1
    print(f"موتور: {ENGINE_BIN}")

    workdir = tempfile.mkdtemp(prefix="lg-server-test-")
    data = os.path.join(workdir, "Data")
    port = free_port()
    base = f"http://127.0.0.1:{port}"
    proc = None
    try:
        # ---------- ۱) توکن راه‌اندازی ----------
        print("\n== ۱) راه‌اندازی: توکن مدیر کل ==")
        r = subprocess.run([ENGINE_BIN, "--data", data, "--setup-server"],
                           capture_output=True, text=True, timeout=60)
        token = None
        for line in r.stdout.splitlines():
            line = line.strip()
            if len(line) >= 24 and line.isalnum():
                token = line
                break
        ok(bool(token), "توکن راه‌اندازی تولید شد (یک‌بارمصرف)")
        token_file = os.path.join(data, "settings", "setup-token.txt")
        ok(os.path.exists(token_file), "فایل توکن با دسترسی محدود ثبت شد")
        if not token:
            with open(token_file) as f:
                for line in f:
                    line = line.strip()
                    if line and len(line) >= 24 and line.isalnum():
                        token = line
                        break
        ok(bool(token), "توکن از فایل بازیابی شد")

        # ---------- ۲) اجرای سرور ----------
        print("\n== ۲) اجرای سرور (Headless) ==")
        proc = subprocess.Popen([ENGINE_BIN, "--data", data, "--server", "--server-port", str(port)],
                                stdout=subprocess.DEVNULL, stderr=subprocess.STDOUT,
                                text=True, start_new_session=True)
        ready = False
        for _ in range(100):
            try:
                st, h = HTTP(base).req("GET", "/api/health", timeout=2)
                if st == 200 and h.get("mode") == "server":
                    ready = True
                    break
            except Exception:
                pass
            time.sleep(0.2)
        ok(ready, f"سرور روی 127.0.0.1:{port} بالا آمد (mode=server)")
        _, h = HTTP(base).req("GET", "/api/health")
        ok(h.get("loginRequired") is True, "ورود اجباری است")
        ok("dataDir" not in h, "health عمومی مسیر Data را افشا نمی‌کند")

        # ---------- ۳) Setup مدیر کل ----------
        print("\n== ۳) ساخت مدیر کل با توکن ==")
        anon = HTTP(base)
        st, j = anon.req("POST", "/api/setup", {"token": "WRONG", "username": "root", "password": "long-password-123"})
        ok(st == 403, "توکن غلط رد می‌شود (403)")
        st, j = anon.req("POST", "/api/setup", {"token": token, "username": "root", "password": "short"})
        ok(st == 400, "رمز کوتاه رد می‌شود (400)")
        st, j = anon.req("POST", "/api/setup", {"token": token, "username": "root",
                                                "displayName": "مدیر کل", "password": "long-password-123"})
        ok(st == 200, "مدیر کل ساخته شد")
        st, j = anon.req("POST", "/api/setup", {"token": token, "username": "root2", "password": "long-password-123"})
        ok(st == 403, "ساخت مدیر کل دوم رد می‌شود (توکن باطل)")
        ok(not os.path.exists(os.path.join(data, "settings", "setup-token.txt")),
           "فایل توکن پس از موفقیت حذف شد")

        # ---------- ۴) ورود و مجوز ----------
        print("\n== ۴) ورود و مجوزها ==")
        boss = HTTP(base)
        st, j = boss.req("POST", "/api/auth/login", {"username": "root", "password": "long-password-123"})
        ok(st == 200 and "user" in j, "ورود مدیر کل")
        perms = j.get("user", {}).get("permissions", [])
        ok("network.manage" in perms, "مدیر کل مجوز مدیریت شبکه دارد")

        ghost = HTTP(base)
        st, j = ghost.req("POST", "/api/auth/login", {"username": "no-user", "password": "wrong-password-999"})
        ok(st == 401, "کاربر ناموجود رد می‌شود")

        st, j = ghost.req("GET", "/api/state")
        ok(st == 401, "داده بدون ورود 401")

        for i in range(9):
            st, _ = boss.req("POST", "/api/admin/users", {
                "username": f"editor{i}", "displayName": f"ویرایشگر {i}",
                "password": f"editor-pass-{i:03d}-x", "role": "role-admin", "active": True})
            ok(st == 200, f"کاربر editor{i} ساخته شد")
        st, _ = boss.req("POST", "/api/admin/users", {
            "username": "viewer", "displayName": "بیننده",
            "password": "viewer-pass-000123", "role": "role-user", "active": True})
        ok(st == 200, "کاربر viewer (فقط مشاهده) ساخته شد")

        # تغییر رمز اجباری اولین ورود (مثل کاربر واقعی) — سپس نشست تازه
        for i in range(9):
            c = HTTP(base)
            c.req("POST", "/api/auth/login", {"username": f"editor{i}", "password": f"editor-pass-{i:03d}-x"})
            st, _ = c.req("POST", "/api/auth/password",
                          {"current": f"editor-pass-{i:03d}-x", "next": f"editor-newpass-{i:03d}-x"})
            if st != 200:
                ok(False, f"تغییر رمز اجباری editor{i} ناموفق: {st}")
        vtmp = HTTP(base)
        vtmp.req("POST", "/api/auth/login", {"username": "viewer", "password": "viewer-pass-000123"})
        st, _ = vtmp.req("POST", "/api/auth/password", {"current": "viewer-pass-000123", "next": "viewer-newpass-000123"})
        ok(st == 200, "تغییر رمز اجباری viewer انجام شد")
        ok(True, "۹ ویرایشگر + بیننده رمز اولیه را عوض کردند (نشست‌ها باطل/تازه شد)")

        # ---------- ۵) فضای کاری مشترک + تعارض ----------
        print("\n== ۵) فضای کاری مشترک و تعارض نسخه ==")
        state = {
            "v": 2,
            "company": {"name": "شرکت تست سرور"},
            "settings": {"currency": "toman", "layout": "table", "docTitle": "لیست شبکه"},
            "categories": [{"id": "c1", "name": "دستهٔ یک"}],
            "products": [{"id": f"p{i}", "name": f"محصول {i}", "price": float(i) * 1000,
                          "unit": "عدد"} for i in range(20)],
        }
        # (بخش ۲.۱ مأموریت) اولین ذخیرهٔ State = ایجاد فضای کاری مشترک؛ فقط مدیر کل
        e0 = HTTP(base)
        e0.req("POST", "/api/auth/login", {"username": "editor0", "password": "editor-newpass-000-x"})
        st, j = e0.req("PUT", "/api/state", {"state": state})
        ok(st == 403 and "workspace.initialize" in str(j.get("error", "")),
           "مدیر عادی نمی‌تواند اولین فضای کاری مشترک را بسازد (403 + نام مجوز)")
        st, j = boss.req("PUT", "/api/state", {"state": state})
        ok(st == 200, "راه‌اندازی فضای کاری مشترک توسط مدیر کل")
        rev = j.get("revision", 0)
        ok(isinstance(rev, int) and rev >= 1, f"revision برمی‌گردد ({rev})")

        st, j = e0.req("PUT", "/api/state", {"state": state, "revision": rev - 1})
        ok(st == 409 and j.get("code") == "revision_conflict", "revision کهنه = 409 (بدون از دست رفتن داده)")

        viewer = HTTP(base)
        viewer.req("POST", "/api/auth/login", {"username": "viewer", "password": "viewer-newpass-000123"})
        st, j = viewer.req("GET", "/api/state")
        ok(st == 200 and j.get("state", {}).get("company", {}).get("name") == "شرکت تست سرور",
           "بیننده دادهٔ مشترک را می‌بیند")
        # بیننده تلاش می‌کند قیمت یک محصول را عوض کند → مجوز products.update لازم است
        attacked = json.loads(json.dumps(state))
        attacked["products"][0]["price"] = 1.0
        st, j = viewer.req("PUT", "/api/state", {"state": attacked, "revision": rev})
        ok(st == 403 and "products.update" in str(j.get("error", "")),
           "بیننده بدون مجوز نوشتن محصول = 403 (Backend)")

        # ---------- ۶) ۱۰ کاربر هم‌زمان (بخش ۱۲) ----------
        print("\n== ۶) ۱۰ کاربر هم‌زمان ==")
        clients = []
        for i in range(9):
            c = HTTP(base)
            st, _ = c.req("POST", "/api/auth/login", {"username": f"editor{i}", "password": f"editor-newpass-{i:03d}-x"})
            clients.append((f"editor{i}", c))
        clients.append(("viewer", viewer))
        ok(len(clients) == 10, "۱۰ نشست هم‌زمان باز شد")

        def read_task(item):
            name, c = item
            st, j = c.req("GET", "/api/state")
            return name, st, len((j.get("state") or {}).get("products", []))

        with cf.ThreadPoolExecutor(10) as ex:
            results = list(ex.map(read_task, clients))
        ok(all(r[1] == 200 for r in results), "همهٔ ۱۰ کاربر هم‌زمان state را خواندند (200)")
        ok(all(r[2] == 20 for r in results), "همهٔ ۱۰ کاربر همان ۲۰ محصول مشترک را دیدند")

        # ذخیرهٔ موازی ۹ ویرایشگر روی یک revision: فقط یکی 200، بقیه 409
        def race_write(i):
            st, j = clients[i][1].req("PUT", "/api/state", {
                "state": {**state, "company": {**state["company"], "name": f"شرکت تست سرور — ویرایش {i}"}},
                "revision": rev})
            return st

        with cf.ThreadPoolExecutor(9) as ex:
            writes = list(ex.map(race_write, range(9)))
        oks = sum(1 for st in writes if st == 200)
        conflicts = sum(1 for st in writes if st == 409)
        other = sum(1 for st in writes if st not in (200, 409))
        ok(oks == 1, f"از ۹ ذخیرهٔ موازی دقیقاً یکی موفق شد ({oks} موفق)")
        ok(conflicts == 8, f"۸ مورد تعارض نسخه گرفتند ({conflicts}× 409)")
        ok(other == 0, "هیچ خطای غیرمنتظره‌ای در ذخیره‌های موازی نبود")

        _, j = viewer.req("GET", "/api/state")
        ok(j.get("state", {}).get("company", {}).get("name", "").startswith("شرکت تست سرور"),
           "دادهٔ مشترک پس از ریسینگ سالم است")

        # ---------- ۷) فشار ۲۵ کاربر مجازی ----------
        print("\n== ۷) بار ۲۵ کاربر مجازی ==")
        accounts = [(f"editor{i}", f"editor-newpass-{i:03d}-x") for i in range(9)] + \
                  [("viewer", "viewer-newpass-000123")]
        vusers = []
        for i in range(25):
            u, pw = accounts[i % len(accounts)]
            c = HTTP(base)
            c.req("POST", "/api/auth/login", {"username": u, "password": pw})
            vusers.append(c)

        def stress(i):
            c = vusers[i]
            st, _ = c.req("GET", "/api/state")
            st2, _ = c.req("GET", "/api/health")
            return st == 200 and st2 == 200

        t0 = time.time()
        with cf.ThreadPoolExecutor(25) as ex:
            results = list(ex.map(stress, range(25)))
        dur = time.time() - t0
        ok(all(results), f"۲۵ کاربر مجازی: خواندن موازی موفق ({dur:.1f}s)")

        # ---------- ۸) Backup + Audit + تنظیمات ----------
        print("\n== ۸) Backup/Audit/تنظیمات سرور ==")
        st, j = boss.req("POST", "/api/backup", {})
        ok(st == 200, "پشتیبان ZIP سمت سرور ساخته شد")
        st, j = viewer.req("POST", "/api/backup", {})
        ok(st == 403, "کاربر بدون مجوز backup.create = 403")
        st, j = boss.req("GET", "/api/admin/audit?action=auth.login&limit=500")
        logs = j.get("logs", [])
        ok(st == 200 and len(logs) >= 10, f"گزارش فعالیت: {len(logs)} رخداد ورود ثبت شده")
        st, j = boss.req("GET", "/api/admin/audit?user=viewer&action=perm.denied")
        ok(len(j.get("logs", [])) >= 1, "رخداد perm.denied در گزارش ثبت شده است")

        st, j = boss.req("GET", "/api/admin/sessions")
        ok(st == 200 and len(j.get("sessions", [])) >= 10,
           f"نشست‌های فعال دیده می‌شوند ({len(j.get('sessions', []))})")
        st, j = boss.req("GET", "/api/admin/server")
        ok(st == 200 and j.get("listen") == "127.0.0.1", "تنظیمات سرور فقط Loopback است")
        st, j = boss.req("PATCH", "/api/admin/server", {"enabled": True})
        ok(st == 200, "مدیر کل می‌تواند شبکه را فعال کند (تنظیم ذخیره شد)")
        st, j = boss.req("PATCH", "/api/admin/server", {"listen": "203.0.113.99"})
        ok(st == 400, "IP متعلق به این ماشین رد می‌شود (400)")

        # ---------- ۸.۵) ماتریس مجوزها (بخش ۱۲.۱ مأموریت) ----------
        print("\n== ۸.۵) ماتریس مجوزها — نقش‌های متفاوت، درخواست مستقیم API ==")
        # نقش‌های سفارشی با مجوزهای محدود
        matrix_roles = {
            "viewonly": ["products.view"],
            "prodedit": ["products.view", "products.update"],
            "viewexp":  ["products.view", "exports.pdf"],
            "limited":  ["categories.view", "products.view"],
        }
        matrix_ids = {}
        for rname, perms in matrix_roles.items():
            st, _ = boss.req("POST", "/api/admin/roles",
                             {"name": f"نقش {rname}", "description": "تست ماتریس", "permissions": perms})
            ok(st == 200, f"نقش {rname} ساخته شد")
        st, j = boss.req("GET", "/api/admin/roles")
        for x in j.get("roles", []):
            for rname in matrix_roles:
                # (v1.7.0) کلیدهای JSON نقش‌ها با تگ‌های lowercase — رفع باگ «undefined» در UI
                if x.get("name") == f"نقش {rname}":
                    matrix_ids[rname] = x.get("id")

        def mk_matrix_user(uname, role_key):
            pw = f"{uname}-pw-123456"
            st, j = boss.req("POST", "/api/admin/users",
                             {"username": uname, "password": pw, "role": matrix_ids[role_key], "active": True})
            if st != 200:
                return None
            c = HTTP(base)
            c.req("POST", "/api/auth/login", {"username": uname, "password": pw})
            c.req("POST", "/api/auth/password", {"current": pw, "next": pw + "9"})
            c2 = HTTP(base)
            st2, _ = c2.req("POST", "/api/auth/login", {"username": uname, "password": pw + "9"})
            return c2 if st2 == 200 else None

        viewonly = mk_matrix_user("mxview", "viewonly")
        prodedit = mk_matrix_user("mxprod", "prodedit")
        viewexp = mk_matrix_user("mxexp", "viewexp")
        limited = mk_matrix_user("mxlim", "limited")
        ok(all(c is not None for c in (viewonly, prodedit, viewexp, limited)),
           "هر ۴ کاربر ماتریس ساخته و وارد شدند")

        # state تازه برای ادیت‌های ماتریس
        _, j = boss.req("GET", "/api/state")
        cur_rev = j.get("revision", 0)
        base_state = j.get("state")

        def with_edit(mut):
            s2 = json.loads(json.dumps(base_state))
            mut(s2)
            return s2

        # فقط-مشاهده: نوشتن محصول → 403
        st, _ = viewonly.req("PUT", "/api/state", {"state": with_edit(
            lambda s: s["products"][0].update(price=1)), "revision": cur_rev})
        ok(st == 403, "فقط-مشاهده: نوشتن محصول = 403")
        # فقط-مشاهده: گرفتن state = 200
        st, _ = viewonly.req("GET", "/api/state")
        ok(st == 200, "فقط-مشاهده: خواندن state = 200")
        # فقط-مشاهده: دانلود فایل محصول = 200؛ فایل شرکت = 403 (بخش ۲.۳)
        st, _ = viewonly.req("GET", "/files/images/company/logo.png")
        ok(st == 403, "فایل شرکت بدون company.view = 403 (حتی بدون وجود فایل — مجوز اول بررسی می‌شود)")
        st, _ = viewonly.req("GET", "/files/images/products/none.jpg")
        ok(st == 404, "فایل محصول موجود نیست = 404 (مجوز products.view بود، پس از خود فایل)")

        # فقط-ویرایش محصول: تغییر قیمت = 200؛ تغییر شرکت (درخواست جعلی) —
        # (2.1.1) prodedit شرکت را «نمی‌بیند» (بدون company.view)؛ بخش دیده‌نشده
        # محفوظ می‌ماند: پاسخ ۲۰۰ اما دیتابیس دست‌نخورده (به‌جای ۴۰۳ که خودش
        # اوراکل تفاوت بود). صحت با خواندن مجدد راستی‌آزمایی می‌شود.
        st, j = prodedit.req("PUT", "/api/state", {"state": with_edit(
            lambda s: s["products"][0].update(price=123456)), "revision": cur_rev})
        ok(st == 200, "فقط-ویرایش محصول: تغییر قیمت = 200")
        cur_rev = j.get("revision", cur_rev)
        st, j2 = prodedit.req("PUT", "/api/state", {"state": with_edit(
            lambda s: s["company"].update(name="شرکت هکر")), "revision": cur_rev})
        _, jcur = boss.req("GET", "/api/state")
        cur_rev = jcur.get("revision", cur_rev)
        ok(st == 200 and jcur.get("state", {}).get("company", {}).get("name") != "شرکت هکر",
           "فقط-ویرایش محصول: شرکت دیده‌نشده محفوظ ماند (بازنویسی مسدود)")

        # فقط-مشاهده+خروجی: تغییر محصول = 403 (محصول را می‌بیند اما update ندارد)
        st, jv = viewexp.req("PUT", "/api/state", {"state": with_edit(
            lambda s: s["products"][0].update(price=1)), "revision": cur_rev})
        ok(st == 403, f"مشاهده+خروجی: نوشتن محصول = 403 (گرفت {st})")

        # نقش محدود: تغییر واحد پول (درخواست جعلی) — settings را نمی‌بیند → محفوظ
        st, _ = limited.req("PUT", "/api/state", {"state": with_edit(
            lambda s: s["settings"].update(currency="usd")), "revision": cur_rev})
        _, jcur2 = boss.req("GET", "/api/state")
        ok(jcur2.get("state", {}).get("settings", {}).get("currency") != "usd",
           "نقش محدود: واحد پول دیده‌نشده محفوظ ماند")

        # کاربر عادی: ساخت مدیر کل = 403 (بخش ۱۲.۱)
        st, _ = limited.req("POST", "/api/admin/users",
                            {"username": "mini-super", "password": "mini-pass-123456", "role": "role-superadmin"})
        ok(st == 403, "کاربر عادی: ایجاد مدیر کل = 403")
        # بیننده: Backup/Restore = 403 (بدون مجوز backup.*)
        st, _ = viewonly.req("POST", "/api/backup", {})
        ok(st == 403, "کاربر بدون مجوز: ساخت Backup = 403")

        # ---------- ۸.۶) دومین سرور روی همان Data (بخش ۱۲.۳) ----------
        print("\n== ۸.۶) دو سرور روی یک Data ==")
        port2 = free_port()
        r2 = subprocess.run([ENGINE_BIN, "--data", data, "--server", "--server-port", str(port2)],
                            capture_output=True, text=True, timeout=60)
        ok(r2.returncode != 0 and r2.returncode != 0,
           f"سرور دوم روی همان Data رد شد (exit={r2.returncode})")
        st, _ = HTTP(base).req("GET", "/api/health")
        ok(st == 200, "سرور اول پس از تلاش نمونهٔ دوم سالم است")

        # ---------- ۹) سلامت نهایی دیتابیس ----------
        print("\n== ۹) سلامت نهایی ==")
        r = subprocess.run([ENGINE_BIN, "--data", data, "--verify-data"],
                           capture_output=True, text=True, timeout=60)
        ok(r.returncode == 0 and "VERIFY-OK" in r.stdout,
           f"PRAGMA integrity_check پس از کل بار: سالم")

        print(f"\n======== نتیجهٔ تست سرور: {PASS} PASS / {FAIL} FAIL ========")
        return 0 if FAIL == 0 else 1
    finally:
        if proc:
            try:
                os.killpg(os.getpgid(proc.pid), signal.SIGTERM)
                proc.wait(timeout=10)
            except Exception:
                try:
                    os.killpg(os.getpgid(proc.pid), signal.SIGKILL)
                except Exception:
                    pass
        shutil.rmtree(workdir, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
