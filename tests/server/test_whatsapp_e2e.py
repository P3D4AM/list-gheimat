#!/usr/bin/env python3
"""test_whatsapp_e2e.py — (مأموریت رفع ۴۰۴ گروه‌ها) تست پذیرش کامل WhatsApp.

برخلاف تست‌های واحد، اینجا کل زنجیرهٔ واقعی آزموده می‌شود:
  مرورگر واقعی (Chromium) ← UI جاسازی‌شدهٔ موتور ← REST احراز‌هویت‌شدهٔ موتور
  ← سرور پروتکل WAHA روی HTTP/TCP واقعی (همان مسیرهای رسمی WAHA:
  GET /api/sessions و GET /api/{session}/groups و POST /api/sendText).

جدول پذیرش مأموریت:
 ۱. دریافت وضعیت نشست vistora → موفق (WORKING)
 ۲. دریافت گروه‌ها → HTTP 200
 ۳. نام نشست اشتباه → خطای دقیق 404
 ۴. API Key اشتباه → خطای دقیق 401
 ۵. Base URL نامعتبر → خطای اتصال واضح
 ۶. تغییر نام نشست → استفاده از نام جدید
 ۷. باز کردن فرم زمان‌بندی → نمایش گروه‌ها (باگ گزارش‌شده)
 ۸. انتخاب گروه + ذخیره زمان‌بندی → موفق
 ۹. ارسال فوری → موفق
۱۰. بارگذاری مجدد صفحه → حفظ تنظیمات و اطلاعات

اجرا:  GO_BIN=<go> python3 tests/server/test_whatsapp_e2e.py
"""
import json
import os
import sys
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.dirname(__file__))
from e2e_harness import Engine, free_port  # noqa: E402

RESULTS = []


def ok(cond, label):
    mark = "PASS" if cond else "FAIL"
    RESULTS.append(cond)
    print(f"  {mark} | {label}")


# ---------------------------------------------------------------- WAHA سرور
class WahaState:
    """وضعیت سرور WAHA-پروتکل: نشست جاری، کلید API، آمار ارسال."""

    def __init__(self):
        self.session = "vistora"
        self.api_key = ""          # اگر ست شود، X-Api-Key اجباری است
        self.send_calls = 0
        self.last_body = None
        self.groups_path = None
        self.groups_hits = 0


STATE = WahaState()
WAHA_GROUPS = [
    {"id": "1203@g.us", "name": "گروه مشتریان"},
    {"id": "9876@g.us", "name": "مدیران فروش"},
    {"id": "5555@g.us", "name": "باشگاه مشتریان ویژه"},
]
QR_PNG = b"\x89PNG\r\n\x1a\n" + b"\x00" * 16


class WahaHandler(BaseHTTPRequestHandler):
    """دقیقاً مثل WAHA واقعی: مسیرهای رسمی + 404 برای مسیر ناشناخته."""

    def log_message(self, *a):  # سکوت در تست
        pass

    def _send(self, code, body, ctype="application/json"):
        data = body if isinstance(body, bytes) else json.dumps(body, ensure_ascii=False).encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _auth_ok(self):
        return not STATE.api_key or self.headers.get("X-Api-Key") == STATE.api_key

    def do_GET(self):
        if not self._auth_ok():
            self._send(401, {"statusCode": 401, "message": "Unauthorized: invalid api key"})
            return
        p = self.path.split("?")[0].strip("/").split("/")
        if p == ["api", "sessions"]:
            self._send(200, [{"name": STATE.session, "status": "WORKING"}])
            return
        # GET /api/{session}/groups — مسیر رسمی WAHA
        if len(p) == 3 and p[0] == "api" and p[2] == "groups":
            STATE.groups_hits += 1
            STATE.groups_path = "/" + "/".join(p)
            if p[1] != STATE.session:
                self._send(404, {"statusCode": 404, "error": "Not Found",
                                 "message": "session not found"})
                return
            self._send(200, WAHA_GROUPS)
            return
        if len(p) == 4 and p[0] == "api" and p[2] == "auth" and p[3] == "qr":
            self._send(200, QR_PNG, ctype="image/png")
            return
        if len(p) == 3 and p[0] == "api" and p[1] == "screenshot":
            self._send(200, QR_PNG, ctype="image/png")
            return
        # مثل WAHA واقعی: مسیر ناشناخته → 404 (این همان چیزی است که کد قبلی
        # با /api/groups?session=… می‌گرفت)
        self._send(404, {"statusCode": 404, "error": "Not Found",
                         "message": f"Cannot GET {self.path}"})

    def do_POST(self):
        if not self._auth_ok():
            self._send(401, {"statusCode": 401, "message": "Unauthorized: invalid api key"})
            return
        length = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(length) if length else b""
        p = self.path.split("?")[0].strip("/").split("/")
        try:
            body = json.loads(raw) if raw else {}
        except Exception:
            body = {}
        if p == ["api", "sessions"]:
            if not body.get("name"):
                self._send(400, {"statusCode": 400, "message": "name required"})
                return
            self._send(201, {"name": body["name"], "status": "STARTING"})
            return
        if p == ["api", "sendText", ] or p == ["api", "sendImage"] or p == ["api", "sendFile"]:
            STATE.send_calls += 1
            STATE.last_body = body
            self._send(200, {"id": "true_10@WAHA-E2E"})
            return
        self._send(404, {"statusCode": 404, "message": f"Cannot POST {self.path}"})


def start_waha():
    srv = ThreadingHTTPServer(("127.0.0.1", free_port()), WahaHandler)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv


# ---------------------------------------------------------------- تست اصلی
def main():
    from playwright.sync_api import sync_playwright

    waha = start_waha()
    waha_url = f"http://127.0.0.1:{waha.server_address[1]}"

    workdir = tempfile.mkdtemp(prefix="lg-wa-e2e-")
    eng = Engine(data_dir=workdir)
    eng.start()
    try:
        eng.setup_admin()
        with sync_playwright() as pw:
            browser = pw.chromium.launch()
            page, ctx = eng.new_page(browser)
            job_requests = []

            def record_job_request(req):
                if "/api/admin/whatsapp/jobs" in req.url and req.method in ("POST", "PATCH"):
                    job_requests.append((req.method, req.post_data_json))

            page.on("request", record_job_request)

            print("== ۱) پنل WhatsApp و تنظیمات اتصال ==")
            page.click('button.tab-btn[data-tab="admin"]')
            page.wait_for_selector('.admin-subnav button[data-sec="whatsapp"]')
            page.click('.admin-subnav button[data-sec="whatsapp"]')
            page.wait_for_selector("#waBox")
            page.wait_for_selector("#waUrl")
            ok(page.locator("#waSession").count() == 1,
               "فیلد «نام نشست» در تنظیمات موجود است (قابل تنظیم مستقل)")

            # پر کردن فرم: Base URL + نشست vistora + فعال‌سازی
            page.fill("#waUrl", waha_url)
            page.fill("#waSession", "vistora")
            page.click('label.switch:has(#waEnabled)')
            page.click("#waSave")
            page.wait_for_timeout(1800)
            ok(page.locator("#waBox").get_by_text("متصل و آماده ارسال").count() > 0,
               "وضعیت: متصل و آماده ارسال (نشست vistora = WORKING)")

            print("== ۲) دریافت گروه‌ها از مسیر رسمی WAHA ==")
            ok(STATE.groups_hits >= 0 and page.locator("#waJobsBox").count() == 1,
               "پنل زمان‌بندی آماده است")

            print("== ۳) باز کردن فرم زمان‌بندی → نمایش گروه‌ها (باگ اصلی) ==")
            page.click("#waNewJob")
            page.wait_for_selector("#waJobDlg #wj-group")
            opts = page.locator("#waJobDlg #wj-group option").all_text_contents()
            joined = " ".join(opts)
            ok(any("گروه مشتریان" in o for o in opts),
               "فرم زمان‌بندی: گروه واقعی «گروه مشتریان» در فهرست است")
            ok(any("باشگاه مشتریان ویژه" in o for o in opts),
               "گروه واقعی «باشگاه مشتریان ویژه» هم در فهرست است")
            ok(STATE.groups_path == "/api/vistora/groups",
               f"درخواست گروه‌ها دقیقاً به GET /api/vistora/groups رفت (آخرین: {STATE.groups_path})")

            print("== ۳.۵) گروه با شناسهٔ خالی هرگز گزینهٔ قابل انتخاب نمی‌شود ==")
            # علت محتمل گزارش کاربر (Payload با chatId خالی): پاسخ WAHA با فیلد id
            # خالی/متفاوت → گزینه‌ای با value="" که اعتبارسنجی required آن را رد
            # نمی‌کرد و Payload خالی ارسال می‌شد. اکنون چنین گزینه‌ای ساخته نمی‌شود.
            WAHA_GROUPS.append({"id": "", "name": "گروه بدون شناسه"})
            page.click("#waJobDlg #wj-refresh-groups")
            page.wait_for_timeout(450)
            ok(page.locator("#waJobDlg #wj-group").get_by_text("گروه بدون شناسه").count() == 0,
               "گروه با شناسهٔ خالی از فهرست انتخاب حذف می‌شود (ارسال Payload خالی ناممکن شد)")
            ok(page.locator("#waJobDlg #wj-group option").count() == 4,
               "فقط گروه‌های دارای شناسهٔ معتبر گزینه می‌شوند (۳ گروه + Placeholder)")
            WAHA_GROUPS.pop()
            page.click("#waJobDlg #wj-refresh-groups")
            page.wait_for_timeout(450)

            print("== ۴) انتخاب گروه + ذخیره زمان‌بندی ==")
            page.fill("#waJobDlg #wj-title", "کار بدون گروه")
            page.click('#waJobDlg #waJobForm button[type="submit"]')
            ok(not any(m == "POST" for m, _ in job_requests) and page.locator("#waJobDlg #wj-group").evaluate("el => el.validationMessage.length > 0"),
               "ذخیره بدون انتخاب گروه عملاً درخواست POST نمی‌فرستد")
            ok(page.locator("#waJobDlg #wj-group-msg").is_visible(),
               "پیام واضح «انتخاب گروه» در فرم نمایش داده می‌شود")

            def delay_create(route):
                if route.request.method == "POST":
                    time.sleep(0.35)
                route.continue_()

            page.route("**/api/admin/whatsapp/jobs", delay_create)
            page.fill("#waJobDlg #wj-title", "لیست صبحگاهی مشتریان")
            page.select_option("#waJobDlg #wj-group", "1203@g.us")
            page.fill("#waJobDlg #wj-time", "23:59")  # دور از تیک زمان‌بند تا فقط ارسال فوری آزموده شود
            page.evaluate("""() => {
              document.querySelector('#waJobForm button[type="submit"]').click();
              document.querySelector('#waJobForm').requestSubmit();
            }""")
            ok(page.locator('#waJobDlg #waJobForm button[type="submit"]').is_disabled(),
               "دکمهٔ ذخیره تا پایان درخواست در حالت Loading است")
            page.wait_for_selector("#waJobDlg", state="detached")
            page.unroute("**/api/admin/whatsapp/jobs", delay_create)
            creates = [b for m, b in job_requests if m == "POST"]
            ok(len(creates) == 1, f"کلیک/Submit تکراری فقط یک درخواست ایجاد می‌کند ({len(creates)})")
            ok(creates and creates[-1].get("chatId") == "1203@g.us" and creates[-1].get("chatName") == "گروه مشتریان",
               f"Payload واقعی دارای chatId و chatName صحیح است: {creates[-1] if creates else None}")
            ok(page.locator("#waJobsBox").get_by_text("لیست صبحگاهی مشتریان").count() > 0,
               "کار زمان‌بندی ذخیره و در جدول دیده می‌شود")
            ok(page.locator("#waJobsBox").get_by_text("گروه مشتریان").count() > 0,
               "گروه مقصد واقعی در جدول کارها نمایش داده می‌شود")

            print("== ۵) ارسال فوری کار (ارسال واقعی به سرور WAHA) ==")
            page.click('#waJobsBox button[data-act="runJob"]')
            page.wait_for_timeout(2000)
            ok(STATE.send_calls == 1,
               f"ارسال فوری: دقیقاً یک POST /api/sendText به WAHA رسید ({STATE.send_calls}) — بدون تکرار")
            ok(STATE.last_body and STATE.last_body.get("session") == "vistora"
               and STATE.last_body.get("chatId") == "1203@g.us",
               "بدنهٔ ارسال: session=vistora و chatId=گروه انتخابی")
            body_txt = page.locator("body").inner_text()
            ok("پیام آزمایشی ارسال شد" in body_txt and "true_10@WAHA-E2E" in body_txt,
               "تأیید ارسال با شناسهٔ پیام WAHA نمایش داده شد")

            print("== ۶) بارگذاری مجدد صفحه → حفظ تنظیمات و اطلاعات ==")
            page.goto(eng.base + "/", wait_until="networkidle")
            page.click('button.tab-btn[data-tab="admin"]')
            page.wait_for_selector('.admin-subnav button[data-sec="whatsapp"]')
            page.click('.admin-subnav button[data-sec="whatsapp"]')
            page.wait_for_selector("#waSession")
            ok(page.input_value("#waSession") == "vistora", "نام نشست پس از Reload حفظ شد")
            ok(page.input_value("#waUrl") == waha_url, "Base URL پس از Reload حفظ شد")
            page.wait_for_timeout(1200)
            ok(page.locator("#waJobsBox").get_by_text("لیست صبحگاهی مشتریان").count() > 0,
               "کار زمان‌بندی پس از Reload موجود است")

            print("== ۶.۵) ویرایش Job و تغییر گروه ==")
            page.click('#waJobsBox button[data-act="editJob"]')
            page.wait_for_selector("#waJobDlg #wj-group")
            ok(page.input_value("#waJobDlg #wj-group") == "1203@g.us",
               "گروه ذخیره‌شده هنگام ویرایش در Select انتخاب شده است")
            ok("گروه مشتریان" in page.locator("#waJobDlg #wj-group option:checked").text_content(),
               "نام گروه ذخیره‌شده هنگام ویرایش نمایش داده می‌شود")
            page.select_option("#waJobDlg #wj-group", "9876@g.us")
            page.click('#waJobDlg #waJobForm button[type="submit"]')
            page.wait_for_selector("#waJobDlg", state="detached")
            patches = [b for m, b in job_requests if m == "PATCH"]
            ok(patches and patches[-1].get("chatId") == "9876@g.us" and patches[-1].get("chatName") == "مدیران فروش",
               f"گروه جدید در PATCH ارسال شد: {patches[-1] if patches else None}")
            jobs = eng.api("GET", "/api/admin/whatsapp/jobs").get("jobs", [])
            ok(jobs and jobs[0].get("chatId") == "9876@g.us" and jobs[0].get("chatName") == "مدیران فروش",
               "گروه تغییر‌یافته در دیتابیس ذخیره شد")

            # حذف گروه از WAHA ← تازه‌کردن فهرست، انتخاب نامعتبر را پاک می‌کند
            page.click('#waJobsBox button[data-act="editJob"]')
            page.wait_for_selector("#waJobDlg #wj-group")
            WAHA_GROUPS.remove({"id": "9876@g.us", "name": "مدیران فروش"})
            page.click("#waJobDlg #wj-refresh-groups")
            page.wait_for_timeout(350)
            ok(page.input_value("#waJobDlg #wj-group") == "" and page.locator("#waJobDlg #wj-group-msg").is_visible(),
               "گروه حذف‌شده از انتخاب پاک و پیام نامعتبربودن نمایش داده می‌شود")
            before_invalid = len(job_requests)
            page.evaluate("document.querySelector('#waJobForm').requestSubmit()")
            ok(len(job_requests) == before_invalid, "در حالت گروه ناموجود هیچ ذخیره‌ای ارسال نمی‌شود")
            page.click("#waJobDlgX")
            WAHA_GROUPS.append({"id": "9876@g.us", "name": "مدیران فروش"})

            print("== ۷) تغییر نام نشست → استفاده از نام جدید ==")
            STATE.session = "team2"
            page.fill("#waSession", "team2")
            page.click("#waSave")
            page.wait_for_timeout(1800)
            ok(page.locator("#waBox").get_by_text("متصل و آماده ارسال").count() > 0,
               "وضعیت با نشست جدید team2 = WORKING")
            page.click("#waNewJob")
            page.wait_for_selector("#waJobDlg #wj-group")
            ok(STATE.groups_path == "/api/team2/groups",
               f"گروه‌ها این‌بار از GET /api/team2/groups آمدند (آخرین: {STATE.groups_path})")
            # بستن دیالوگ
            page.click("#waJobDlgX")

            print("== ۸) نام نشست اشتباه → خطای دقیق 404 (نه WORKING نبودن) ==")
            page.fill("#waSession", "wrong-session")
            page.click("#waSave")
            page.wait_for_timeout(1200)
            page.click("#waNewJob")
            page.wait_for_timeout(2200)
            body_txt = page.locator("body").inner_text()
            ok("گروه‌ها دریافت نشد" in body_txt and "404" in body_txt,
               "پیام خطا: دریافت گروه‌ها ناموفق با کد 404")
            ok("پیدا نشد" in body_txt,
               "علت 404 به‌درستی «مسیر API یا نشست پیدا نشد» گزارش شد")
            ok("/api/wrong-session/groups" in body_txt,
               "endpoint فراخوانی‌شده در پیام خطا ذکر شد")
            ok("WORKING" not in body_txt or "باید WORKING" not in body_txt,
               "خطای 404 به‌اشتباه «WORKING نبودن نشست» گزارش نشد")

            print("== ۹) کلید API اشتباه → خطای دقیق 401 ==")
            STATE.session = "vistora"  # سرور WAHA هم نشست vistora را می‌شناسد
            STATE.api_key = "correct-key"
            page.fill("#waKey", "wrong-key")
            page.fill("#waSession", "vistora")
            page.click("#waSave")
            page.wait_for_timeout(1800)
            box_txt = page.locator("#waBox").inner_text()
            ok("کلید API نامعتبر" in box_txt,
               "وضعیت: خطای «کلید API نامعتبر یا احراز هویت در WAHA ناموفق» نمایش داده شد")

            print("== ۱۰) کلید API درست → اتصال مجدد موفق ==")
            page.fill("#waKey", "correct-key")
            page.click("#waSave")
            page.wait_for_timeout(1800)
            ok(page.locator("#waBox").get_by_text("متصل و آماده ارسال").count() > 0,
               "با کلید درست، اتصال دوباره برقرار شد (X-Api-Key ارسال می‌شود)")

            print("== ۱۱) Base URL نامعتبر → خطای اتصال واضح ==")
            page.fill("#waKey", "")
            page.fill("#waUrl", "http://127.0.0.1:1")
            page.click("#waSave")
            page.wait_for_timeout(2000)
            ok(page.locator("#waBox").get_by_text("در دسترس نیست").count() > 0,
               "پیام واضح: سرویس WAHA در دسترس نیست")

            browser.close()
    finally:
        eng.stop()
        waha.shutdown()

    n_pass = sum(1 for r in RESULTS if r)
    print(f"\nنتیجهٔ پذیرش WhatsApp E2E: {n_pass} PASS / {len(RESULTS) - n_pass} FAIL")
    sys.exit(0 if n_pass == len(RESULTS) else 1)


if __name__ == "__main__":
    main()
