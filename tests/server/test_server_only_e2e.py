#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
(۳.۰ Server-Only) تست پذیرش معماری سرور-محور — ماتریس مأموریت ۳.۰

پوشش (مأموریت §۱۴ در حد امکان خودکار):
  A. سلامت همیشه mode=server؛ حذف واقعی مسیرهای Local؛ بدون dataDir
  B. Wizard هفت‌گامی: معرفی → داده → شبکه (تغییر پورت واقعی + چرخهٔ Restart) →
     فایروال → مدیر کل → راه‌اندازی → پایان
  C. ماتریس خطاها: 401/403/404/409/400/500/شبکه — پیام فارسی تفکیک‌شده
  D. مهاجرت: idempotency (fingerprint) + 409 دادهٔ متفاوت + پشتیبان پیش از مهاجرت
  E. اشغال پورت → 409 فارسی
  F. محدودسازی نرخ: (واحد Go پوشش رفتار را دارد؛ این‌جا نبض loopback آزاد است)
  G. چندکاربره: دسترسی بدون ورود 401؛ فایل بدون مجوز 403

اجرا:  python3 tests/server/test_server_only_e2e.py
پیش‌نیاز: GO_BIN + Node (برای ساخت UI) + playwright chromium.
"""
import json
import os
import sys
import time
import urllib.request
import urllib.error

sys.path.insert(0, os.path.dirname(__file__))
from e2e_harness import Engine, free_port  # noqa: E402

PASS, FAIL = 0, 0


def ok(cond, msg):
    global PASS, FAIL
    if cond:
        PASS += 1
        print(f"  PASS | {msg}")
    else:
        FAIL += 1
        print(f"  ✗ FAIL | {msg}")


def req(base, method, path, body=None, headers=None):
    """درخواست خام با برگرداندن (status, json_or_text)."""
    r = urllib.request.Request(base + path, method=method)
    data = None
    if body is not None:
        r.add_header("Content-Type", "application/json; charset=utf-8")
        data = json.dumps(body).encode()
    for k, v in (headers or {}).items():
        r.add_header(k, v)
    try:
        with urllib.request.urlopen(r, data=data, timeout=20) as resp:
            raw = resp.read()
            try:
                return resp.status, json.loads(raw) if raw else None
            except Exception:
                return resp.status, raw.decode(errors="replace")
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw) if raw else None
        except Exception:
            return e.code, raw.decode(errors="replace")
    except urllib.error.URLError:
        return 0, None  # اتصال برقرار نیست (پنجرهٔ Restart) — نه خطای تست


def main():
    print("== ۳.۰ Server-Only: ماتریس پذیرش ==")

    # ---------- A) سلامت + حذف مسیرهای Local ----------
    print("== A) سلامت و حذف معماری Local ==")
    eng = Engine().start()
    try:
        code, h = req(eng.base, "GET", "/api/health")
        ok(code == 200 and h.get("mode") == "server", "health همیشه mode=server است")
        ok("dataDir" not in h and "uiConnected" not in h and "restarts" not in h,
           "health بدون فیلدهای مفهوم حذف‌شدهٔ Local")
        ok(h.get("setupPending") is True, "روی Data تازه setupPending=true")
        ok(h.get("loginRequired") is True, "ورود همیشه اجباری است")

        for method, path in [("GET", "/api/local/server-mode"), ("POST", "/api/local/activate-server"),
                             ("POST", "/api/admin/server/switch-local"), ("GET", "/api/prefs"),
                             ("POST", "/api/heartbeat")]:
            code, _ = req(eng.base, method, path)
            ok(code == 401, f"مسیر حذف‌شدهٔ Local → پیش از ورود 401 (authz): {path}")

        code, j = req(eng.base, "GET", "/api/state")
        ok(code == 401, "state بدون ورود → 401 (نه 403 نه redirect)")

        # ---------- G) فایل بدون مجوز ----------
        code, _ = req(eng.base, "GET", "/files/images/products/x.jpg")
        ok(code == 401, "فایل بدون ورود → 401")

        # ---------- C) ماتریس خطا (پیام فارسی) ----------
        print("== C) ماتریس خطاها ==")
        code, j = req(eng.base, "POST", "/api/auth/login", {"username": "ghost", "password": "wrong-wrong-1"})
        ok(code == 401 and isinstance(j, dict) and j.get("error"), "401 ورود با پیام فارسی")
        code, j = req(eng.base, "GET", "/api/setup/status")
        ok(code == 200 and "disk" in j and "service" in j and "schemaVersion" in j,
           "setup/status شامل دیسک/سرویس/اسکیما (۳.۰)")
        code, j = req(eng.base, "POST", "/api/setup/network", {"enabled": True, "listen": "8.8.8.8", "port": 47700})
        ok(code == 400 and "error" in j, "Listen بیرونی → 400 فارسی")
        code, j = req(eng.base, "POST", "/api/setup/network", {"enabled": True, "listen": "0.0.0.0", "port": 80})
        ok(code == 400, "پورت زیر ۱۰۲۴ → 400")
        code, j = req(eng.base, "GET", "/api/setup/network/interfaces")
        ok(code == 200 and "interfaces" in j, "interfaces در فاز setup (Loopback) در دسترس است")

        # ---------- E) اشغال پورت ----------
        import socket
        blocker = socket.socket()
        blocker.bind(("127.0.0.1", 0))
        blocker.listen(1)
        busy_port = blocker.getsockname()[1]
        code, j = req(eng.base, "POST", "/api/setup/network",
                      {"enabled": False, "listen": "127.0.0.1", "port": busy_port})
        ok(code == 409 and "اشغال" in str(j.get("error", "")), f"پورت اشغال → 409 با پیام فارسی ({busy_port})")
        blocker.close()

        # گیت فایروال setup: پیش از مدیرکل + loopback → قبول ثبت (در لینوکس خطای صادقانه)
        code, j = req(eng.base, "POST", "/api/setup/network/firewall", {"action": "add"})
        ok(code in (200, 500) and (code == 200 or "error" in j),
           "firewall در فاز setup: قبول درخواست یا خطای صادقانهٔ محیط")

        # ---------- D) مهاجرت idempotent + پشتیبان ----------
        print("== D) مهاجرت idempotent + پشتیبان پیش از مهاجرت ==")
        eng.setup_admin()
        state = {
            "v": 3, "company": {"name": "شرکت تست"},
            "settings": {"template": "nowruz", "format": "a4p"},
            "categories": [{"id": "c1", "name": "دسته"}],
            "products": [],
        }
        r1 = eng.seed(state)
        ok(r1.get("imported", {}).get("categories", 0) >= 1, "مهاجرت اول موفق")
        r2 = eng.seed(state)
        ok(r2.get("alreadyDone") is True, "مهاجرت دوم → alreadyDone (idempotent)")
        other = dict(state)
        other["company"] = {"name": "شرکت دیگر"}
        code, j = req(eng.base, "POST", "/api/migrate", {"state": other}, {"Cookie": eng.cookie})
        ok(code == 409, "مهاجرت دادهٔ متفاوت → 409")
        backup_dir = os.path.join(eng.data_dir, "backups")
        snaps = [f for f in os.listdir(backup_dir) if f.startswith("pre-migration-")] if os.path.isdir(backup_dir) else []
        ok(len(snaps) >= 1, "پشتیبان خام پیش از مهاجرت نوشته شد")

        # با نشست مدیر: مسیرهای حذف‌شدهٔ Local → 404 واقعی
        for method, path in [("GET", "/api/local/server-mode"), ("POST", "/api/local/activate-server"),
                             ("POST", "/api/admin/server/switch-local"), ("GET", "/api/prefs"),
                             ("POST", "/api/heartbeat")]:
            code, _ = req(eng.base, method, path, None, {"Cookie": eng.cookie})
            ok(code == 404, f"مسیر حذف‌شدهٔ Local با نشست → 404: {path}")
    finally:
        eng.stop()

    # ---------- B) Wizard هفت‌گامی با تغییر پورت واقعی ----------
    print("== B) Wizard با تغییر پورت + چرخهٔ Restart ==")
    eng = Engine().start()
    new_port = free_port()
    try:
        # گام‌های setup-scoped همان‌طور که Wizard می‌کشد:
        code, s = req(eng.base, "GET", "/api/setup/status")
        ok(s.get("setupPending") is True and s.get("dbOk") is True, "گام ۱/۲: وضعیت + dbOk")
        ok(s.get("disk", {}).get("ok") is True, "گام ۲: فضای دیسک گزارش می‌شود")

        # گام ۳: اعمال شبکه با پورت جدید → Restart واقعی
        t0 = time.time()
        code, j = req(eng.base, "POST", "/api/setup/network",
                      {"enabled": True, "listen": "0.0.0.0", "port": new_port})
        ok(code == 200 and j.get("restartNeeded") is True, "اعمال شبکه: پاسخ صادقانه restartNeeded")
        ok(j.get("transportWarning"), "هشدار HTTP در پاسخ اعمال شبکه هست")
        new_base = f"http://127.0.0.1:{new_port}"
        deadline = time.time() + 60
        up = False
        while time.time() < deadline:
            code, _ = req(new_base, "GET", "/api/health")
            if code == 200:
                up = True
                break
            time.sleep(1)
        ok(up, f"سرور پس از Restart روی پورت جدید بالا آمد ({new_port}) — چرخهٔ Restart واقعی")
        code, _ = req(eng.base, "GET", "/api/health")
        ok(code == 0, "پورت قدیمی پس از اعمال، آزاد شده است (شنود واقعی جابه‌جا شد)")

        # پس از Restart: مسیر setup همچنان باز (مدیر کل هنوز ساخته نشده)
        if not up:
            print(f"  ⚠️ سرور روی پورت جدید بالا نیامد؛ ادامهٔ گام‌های B متوقف شد")
            eng.stop()
            print(f"\nنتیجه: {PASS} PASS / {FAIL} FAIL")
            return 1 if FAIL else 0
        code, s = req(new_base, "GET", "/api/setup/status")
        ok(s and s.get("port") == new_port, "پیکربندی جدید روی دیسک ماندگار است")
        ok(s.get("networkEnabled") is True, "شبکه روشن گزارش می‌شود")

        # گام ۵: مدیر کل (توکن روی مبدأ جدید — همچنان Loopback)
        eng.base = new_base
        eng.setup_admin()
        code, s = req(new_base, "GET", "/api/setup/status")
        ok(s.get("superAdmin") is True, "مدیر کل ساخته شد؛ setup دیگر pending نیست")

        # پس از مدیر کل، گیت setup شبکه بسته است:
        code, j = req(new_base, "POST", "/api/setup/network",
                      {"enabled": True, "listen": "0.0.0.0", "port": new_port})
        ok(code == 403, "پس از مدیر کل، نقاط پایانی setup → 403 (مسیر ادمین authed مرجع است)")

        # گام ۶: خودآزمایی با نشست مدیر
        code, j = req(new_base, "POST", "/api/admin/network/test", {}, {"Cookie": eng.cookie})
        ok(code == 200 and "selfTests" in j, "خودآزمایی شبکه با نشست مدیر کار می‌کند")
    finally:
        eng.stop()

    print(f"\nنتیجه: {PASS} PASS / {FAIL} FAIL")
    return 1 if FAIL else 0


if __name__ == "__main__":
    sys.exit(main())
