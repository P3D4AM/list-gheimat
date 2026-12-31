#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
e2e_harness.py — (۳.۰ Server-Only) زیرساخت مشترک تست‌های E2E

کارها:
  - Build موتور با UI جاسازی‌شده (embed_ui) — بدون کش، در صورت تغییر سورس
  - اجرای سرور واقعی روی پورت آزاد + پوشهٔ Data موقت
  - ساخت اولین مدیر کل (توکن Loopback → /api/setup) و نشست ورود
  - بازکردن اپ در مرورگر Playwright با نشست آماده (storage_state)
  - seed داده از طریق POST /api/migrate (به‌جای localStorage نسخهٔ قدیمی)

استفاده:
    from e2e_harness import Engine
    eng = Engine().start()
    page = eng.new_page(browser)      # playwright browser instance
    eng.seed(state_dict)
    ...
    eng.stop()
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
# باینری موتور: در CI ویندوز هم همین هارنس اجرا می‌شود (نام/پسوند صحیح هر پلتفرم)
if os.name == "nt":
    ENGINE_BIN = os.environ.get("LG_ENGINE_BIN") or os.path.join(
        REPO, "dist", "payload-win64", "VISTORA.exe")
else:
    ENGINE_BIN = os.environ.get("LG_ENGINE_BIN") or os.path.join(
        REPO, "dist", "payload-linux64", "VISTORA")
UI_EMBED = os.path.join(REPO, "engine", "ui_embed", "app.html")
GO_BIN = os.environ.get("GO_BIN", "go")


def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    return p


def build_engine():
    """موتور را با UI جاسازی‌شده می‌سازد (embed_ui)."""
    if os.path.exists(ENGINE_BIN):
        bin_t = os.path.getmtime(ENGINE_BIN)
        src_newest = 0
        engine_dir = os.path.join(REPO, "engine")
        for f in os.listdir(engine_dir):
            if f.endswith(".go"):
                src_newest = max(src_newest, os.path.getmtime(os.path.join(engine_dir, f)))
        if os.path.exists(UI_EMBED):
            src_newest = max(src_newest, os.path.getmtime(UI_EMBED))
        topics = os.path.join(REPO, "engine", "help_topics.json")
        if os.path.exists(topics):
            src_newest = max(src_newest, os.path.getmtime(topics))
        if bin_t >= src_newest:
            return True
    # Checkout تازهٔ CI پوشهٔ خروجی را ندارد؛ go build پدرِ -o را نمی‌سازد
    os.makedirs(os.path.dirname(ENGINE_BIN), exist_ok=True)
    env = dict(os.environ, CGO_ENABLED="0")
    r = subprocess.run([GO_BIN, "build", "-C", os.path.join(REPO, "engine"), "-tags", "embed_ui",
                        "-trimpath", "-ldflags", "-s -w", "-o", ENGINE_BIN, "."],
                       capture_output=True, text=True, env=env)
    if r.returncode != 0:
        print(r.stdout, r.stderr)
        return False
    return os.path.exists(ENGINE_BIN)


class Engine:
    """یک نمونهٔ سرور واقعی + مدیر کل + نشست ورود."""

    def __init__(self, data_dir=None, port=None):
        self.data_dir = data_dir or tempfile.mkdtemp(prefix="vistora-e2e-")
        self.port = port or free_port()
        self.base = f"http://127.0.0.1:{self.port}"
        self.proc = None
        self.owns_data = data_dir is None
        self.admin = {"username": "e2e-admin", "password": "e2e-password-12345"}
        self.cookie = None

    # ---------- چرخهٔ حیات ----------
    def start(self):
        if not build_engine():
            raise RuntimeError("build engine failed")
        self.proc = subprocess.Popen(
            [ENGINE_BIN, "--server", "--server-port", str(self.port), "--data", self.data_dir],
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        deadline = time.time() + 30
        while time.time() < deadline:
            try:
                with urllib.request.urlopen(self.base + "/api/health", timeout=2) as r:
                    if r.status == 200:
                        break
            except Exception:
                time.sleep(0.25)
        else:
            self.stop()
            raise RuntimeError("engine did not start")
        return self

    def stop(self):
        if self.proc:
            try:
                self.proc.send_signal(signal.SIGTERM)
                self.proc.wait(timeout=10)
            except Exception:
                try:
                    self.proc.kill()
                except Exception:
                    pass
            self.proc = None
        if self.owns_data and self.data_dir and os.path.isdir(self.data_dir):
            shutil.rmtree(self.data_dir, ignore_errors=True)

    # ---------- API ----------
    def api(self, method, path, body=None, with_auth=True):
        req = urllib.request.Request(self.base + path, method=method)
        if body is not None:
            req.add_header("Content-Type", "application/json; charset=utf-8")
            req.data = json.dumps(body).encode()
        if with_auth and self.cookie:
            req.add_header("Cookie", self.cookie)
        with urllib.request.urlopen(req, timeout=30) as r:
            raw = r.read()
            return json.loads(raw) if raw else None

    def setup_admin(self):
        """ساخت اولین مدیر کل (توکن Loopback) + ورود؛ کوکی نشست برمی‌گرداند."""
        tok = self.api("POST", "/api/setup/token", with_auth=False)["token"]
        self.api("POST", "/api/setup", {"token": tok, "username": self.admin["username"],
                                         "displayName": "E2E Admin", "password": self.admin["password"]},
                  with_auth=False)
        return self.login()

    def login(self, username=None, password=None):
        body = json.dumps({"username": username or self.admin["username"],
                           "password": password or self.admin["password"]}).encode()
        req = urllib.request.Request(self.base + "/api/auth/login", data=body, method="POST")
        req.add_header("Content-Type", "application/json; charset=utf-8")
        with urllib.request.urlopen(req, timeout=15) as r:
            setc = r.headers.get("Set-Cookie", "")
        self.cookie = setc.split(";")[0] if setc else ""
        return self.cookie

    def seed(self, state):
        """دادهٔ state را از طریق مهاجرت سرور وارد می‌کند (فقط روی Data تازه)."""
        return self.api("POST", "/api/migrate", {"state": state})

    def state(self):
        return self.api("GET", "/api/state")

    # ---------- Playwright ----------
    def new_page(self, browser):
        """صفحهٔ Playwright با نشست مدیر کل (cookie) + بستن آموزش اولین اجرا."""
        ctx = browser.new_context(storage_state=None)
        # self.cookie = «lg_session=<token>» — برای add_cookies فقط مقدار توکن لازم است
        ctx.add_cookies([{"name": "lg_session",
                          "value": self.cookie.split("=", 1)[1] if "=" in self.cookie else self.cookie,
                          "url": self.base}])
        page = ctx.new_page()
        page.goto(self.base + "/", wait_until="networkidle")
        dismiss_onboarding(page)
        return page, ctx


def dismiss_onboarding(pg):
    """بستن آموزش اولین اجرا (Onboarding) — پس از هر Reload/Origin تازه."""
    for _ in range(8):
        if pg.is_visible("#onboardBack"):
            try:
                pg.click("#obSkip", timeout=1200)
            except Exception:
                return
            try:
                pg.wait_for_selector("#onboardBack", state="hidden", timeout=2500)
            except Exception:
                return
        else:
            return
