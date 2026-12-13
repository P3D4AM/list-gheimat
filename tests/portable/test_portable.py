#!/usr/bin/env python3
"""تست یکپارچگی بستهٔ Portable — سناریوی اجباری جابه‌جایی پوشه (فاز ۲ مأموریت، بخش ۸).

اجرا (پیش‌نیاز: tools/build_portable.sh اجرا شده باشد):
    python3 tests/portable/test_portable.py

سناریو (روی باینری لینوکسی — همان کد Go که به ListGheimat.exe ویندوزی کامپایل می‌شود):
  الف) نصب در «مسیر A» → اجرا → دادهٔ نمونه + افزودن محصول با عکس از UI واقعی
      → پشتیبان ZIP → توقف تمیز → ساختار Data بررسی می‌شود.
  ب) جابه‌جایی «کل پوشه» به «مسیر B» (متفاوت: عمق/نام/یونیکد) → اجرا از B
      → داده‌ها کامل، عکس‌ها سرو می‌شوند، افزودن محصول جدید، خروجی PDF/XLSX/PPTX،
      پشتیبان دوم از دکمهٔ UI → ری‌استارت → ماندگاری.
  ج) مهاجرت LocalStorage → SQLite از مرورگر واقعی (پیشنهاد، تأیید، عدم حذف بدون اجازه، حذف دستی).
  د) خراب‌کردن دیتابیس → موتور امتناع می‌کند (بدون بازنویسی) → بازیابی از خط فرمان --restore.
  هـ) خروج خودکار پس از قطع نبض UI.
  و) تک‌نمونه بودن: اجرای دوم فقط مرورگر همان نمونهٔ زنده را باز می‌کند.

توجه: مسیرهای واقعی ویندوز (C:\\… / D:\\…) در این محیط لینوکسی قابل اجرا نیست؛
این تست همان منطق را روی دو مسیر لینوکسی متفاوت (با فاصله و حروف فارسی) اثبات می‌کند.
نتیجهٔ واقعی ویندوز در docs/TEST-RESULTS.md جداگانه گزارش شده است.
"""
import json
import os
import shutil
import signal
import subprocess
import sys
import time
import urllib.request
import urllib.error
import zipfile
from pathlib import Path
from queue import Queue, Empty
from threading import Thread

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
BIN = Path(os.environ.get('LG_PORTABLE_BIN',
                          REPO / 'dist' / 'ListGheimat-Portable-linux64' / 'ListGheimat' / 'ListGheimat'))
FIX = REPO / 'tests' / 'fixtures'
BASE = Path(os.environ.get('LG_PORTABLE_TEST_BASE', '/tmp/lg-portable-test'))
PATH_A = BASE / 'فروشگاه نمونه — نسخهٔ اصلی' / 'ListGheimat'
PATH_B = BASE / 'درایو دیگر' / 'پروژهٔ انتقال‌یافته' / 'ListGheimat'
PATH_C = BASE / 'مسیر سوم — مهاجرت' / 'ListGheimat'

PNG_1PX = ('data:image/png;base64,'
           'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==')

passed, failed = [], []


def ok(cond, name):
    (passed if cond else failed).append(name)
    print(('  PASS | ' if cond else '  ✗ FAIL | ') + name)


def api(port, method, path, body=None, timeout=15):
    req = urllib.request.Request(f'http://127.0.0.1:{port}{path}', method=method,
                                 data=None if body is None else json.dumps(body).encode(),
                                 headers={'Content-Type': 'application/json'} if body is not None else {})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            data = r.read()
            return r.status, json.loads(data) if data else None
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b'null')
    except Exception as e:
        return 0, {'error': str(e)}


def api_raw(port, path):
    try:
        with urllib.request.urlopen(f'http://127.0.0.1:{port}{path}', timeout=15) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()
    except Exception as e:
        return 0, str(e).encode()


def bin_in(folder):
    """باینری داخل پوشهٔ کپی‌شده — تست باید از همان اجرا کند (نه از dist).
    این همان چیزی است که کاربر با جابه‌جایی پوشه تجربه می‌کند."""
    return str(Path(folder) / 'ListGheimat')


class Engine:
    """اجرای موتور پرتابل + خواندن READY {port} از stdout."""

    def __init__(self, folder, extra=()):
        self.folder = Path(folder)
        self.extra = list(extra)
        self.proc = None
        self.port = None
        self.out = None

    def __enter__(self):
        self.proc = subprocess.Popen(
            [bin_in(self.folder), '--no-browser', *self.extra],
            cwd=str(self.folder), stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
            text=True, bufsize=1)
        q = Queue()

        def reader():
            for line in self.proc.stdout:
                q.put(line.rstrip('\n'))
                if line.startswith('READY'):
                    break
        t = Thread(target=reader, daemon=True)
        t.start()
        deadline = time.time() + 20
        line = None
        while time.time() < deadline:
            try:
                line = q.get(timeout=20)
                print('    engine>', line)
                if line.startswith('READY'):
                    self.port = int(json.loads(line[6:])['port'])
                    self.out = q
                    return self
            except Empty:
                break
        raise RuntimeError(f'موتور READY نشد (آخرین خط: {line!r}) در {self.folder}')

    def __exit__(self, *exc):
        self.stop()

    def stop(self, timeout=10):
        if not self.proc:
            return None
        if self.proc.poll() is None:
            self.proc.send_signal(signal.SIGTERM)
            try:
                self.proc.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                self.proc.kill()
        rc = self.proc.returncode
        self.proc = None
        return rc


def fresh_folder(path):
    path = Path(path)
    if path.parent.exists():
        shutil.rmtree(path.parent, ignore_errors=True)
    path.parent.mkdir(parents=True, exist_ok=True)
    shutil.copytree(BIN.parent, path)
    return path


def wait_lock_gone(folder, timeout=10):
    p = Path(folder) / 'Data' / 'engine.lock'
    t0 = time.time()
    while time.time() - t0 < timeout:
        if not p.exists():
            return True
        time.sleep(0.3)
    return False


def add_product_ui(page, name, price, photo=None):
    page.click('.tab-btn[data-tab=products]')
    page.wait_for_timeout(400)
    page.click('#prodNew')
    page.wait_for_timeout(300)
    page.fill('#p-name', name)
    page.fill('#p-price', price)
    if photo:
        page.set_input_files('#p-photoFile', str(photo))
        page.wait_for_timeout(700)
    page.click('#p-save')
    page.wait_for_timeout(700)


# ───────────────────────── الف) نصب و داده در مسیر A ─────────────────────────
def wait_health(port, want_products, timeout=25):
    """انتظار تطبیقی: seed دمو عکس‌های درون‌سازی‌شده دارد و کمی طول می‌کشد."""
    t0 = time.time()
    last = None
    while time.time() - t0 < timeout:
        st, h = api(port, 'GET', '/api/health')
        if st == 200 and h.get('counts', {}).get('products', -1) >= want_products:
            return h
        last = h
        time.sleep(0.8)
    raise RuntimeError(f'health به {want_products}+ محصول نرسید: {last}')


def phase_a():
    print('\n== الف) نصب در مسیر A + دادهٔ واقعی از UI ==')
    fresh_folder(PATH_A)
    ok((PATH_A / 'ListGheimat').exists(), 'باینری در مسیر A کپی شد')
    with Engine(PATH_A) as eng:
        st, h = api(eng.port, 'GET', '/api/health')
        ok(st == 200 and h.get('mode') == 'engine' and h.get('schemaVersion') == 3,
           'health: mode=engine, schema=3 (Multiuser core)')
        ok((PATH_A / 'Data' / 'database' / 'list-gheimat.db').exists(), 'دیتابیس در اولین اجرا ساخته شد')
        ok((PATH_A / 'Data' / 'settings' / 'preferences.json').exists(), 'settings/preferences.json ساخته شد')

        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1440, 'height': 900}, accept_downloads=True)
            page = ctx.new_page()
            errors = []
            page.on('console', lambda m: errors.append(m.text) if m.type == 'error' else None)
            page.goto(f'http://127.0.0.1:{eng.port}/?no-onboarding')
            page.wait_for_timeout(1200)
            ok(page.is_visible('#modeBadge'), 'نشانگر «پرتابل» در حالت engine نمایان است')
            ok(page.is_visible('#portableCard'), 'کارت «داده‌های پرتابل» نمایان است')
            h = wait_health(eng.port, 1)
            counts0 = h['counts']
            ok(counts0['products'] > 0, f"دادهٔ نمونه در SQLite seed شد ({counts0['products']} محصول)")

            add_product_ui(page, 'محصول تست مسیر A', '4850000', FIX / 'sample-photo.jpg')
            st, h = api(eng.port, 'GET', '/api/health')
            ok(h['counts']['products'] == counts0['products'] + 1, 'محصول جدید از UI ذخیره شد')
            ok(h['counts']['files'] > 0, f"عکس به فایل واقعی تبدیل شد ({h['counts']['files']} فایل)")

            st, s = api(eng.port, 'GET', '/api/state')
            prod = [x for x in s['state']['products'] if x['name'] == 'محصول تست مسیر A'][0]
            ok(str(prod.get('photo', '')).startswith('/files/'),
               f"عکس محصول در SQLite مسیر نسبی است: {str(prod.get('photo', ''))[:48]}…")
            st, img = api_raw(eng.port, prod['photo'])
            ok(st == 200 and img[:3] == b'\xff\xd8\xff' and len(img) > 3000,
               f'سرو عکس سالم (JPEG، {len(img) // 1024} KB) — UI قبل از ذخیره بهینه می‌کند')
            ok(not any('C:\\' in str(x) or 'C:/' in str(x) for x in s['state']['products']),
               'هیچ مسیر مطلق ویندوزی در state نیست')

            page.click('.tab-btn[data-tab=preview]')
            try:
                page.wait_for_function(
                    """() => { const i = document.querySelectorAll('#docRoot img');
                                  return i.length && [...i].some(x => x.naturalWidth > 0); }""",
                    timeout=15000)
                ok(True, 'پیش‌نمایش با عکس‌ها رندر شد')
            except Exception:
                ok(False, 'پیش‌نمایش با عکس‌ها رندر نشد')
            ok(not errors, f'بدون خطای JS ({len(errors)} مورد)')
            browser.close()

        st, b = api(eng.port, 'POST', '/api/backup', {})
        ok(st == 200 and b.get('ok'), f"پشتیبان ZIP ساخته شد: {b.get('name')}")
        zpath = PATH_A / 'Data' / 'backups' / b['name']
        ok(zpath.exists() and zpath.stat().st_size > 1000, 'فایل ZIP در Data/backups وجود دارد')
        with zipfile.ZipFile(zpath) as z:
            names = z.namelist()
            mf = json.loads(z.read('manifest.json'))
            ok('manifest.json' in names and mf['format'] >= 1 and mf['format'] <= 2 and mf['schemaVersion'] == 3,
               'manifest.json نسخه‌دار داخل ZIP (فرمت پشتیبان مجاز، schema v3)')
            ok(any(n.startswith('images/products/') for n in names), 'عکس‌ها داخل ZIP هستند')
            ok(mf['counts']['products'] == counts0['products'] + 1, 'شمارش manifest درست است')
    ok(wait_lock_gone(PATH_A), 'قفل engine.lock پس از توقف تمیز حذف شد')
    return counts0['products'] + 1


# ───────────────── ب) جابه‌جایی کل پوشه به مسیر B و ادامهٔ کار ─────────────────
def phase_b(expected_products):
    print('\n== ب) جابه‌جایی کل پوشه به مسیر B (متفاوت) ==')
    if PATH_B.parent.exists():
        shutil.rmtree(PATH_B.parent, ignore_errors=True)
    PATH_B.parent.mkdir(parents=True, exist_ok=True)
    shutil.move(str(PATH_A), str(PATH_B))
    ok(not PATH_A.exists() and (PATH_B / 'ListGheimat').exists(), 'کل پوشه به مسیر B منتقل شد')

    with Engine(PATH_B) as eng:
        st, h = api(eng.port, 'GET', '/api/health')
        ok(h['counts']['products'] == expected_products,
           f"داده‌های تاریخی از مسیر B کامل‌اند ({h['counts']['products']} محصول)")
        st, s = api(eng.port, 'GET', '/api/state')
        prod = [x for x in s['state']['products'] if x['name'] == 'محصول تست مسیر A']
        ok(len(prod) == 1 and prod[0]['photo'].startswith('/files/'), 'عکس‌ها با مسیر نسبی برمی‌گردند')
        st, img = api_raw(eng.port, prod[0]['photo'])
        ok(st == 200 and img[:3] == b'\xff\xd8\xff' and len(img) > 3000,
           f'عکس از مسیر B سرو می‌شود (JPEG، {len(img) // 1024} KB)')

        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1440, 'height': 900}, accept_downloads=True)
            page = ctx.new_page()
            errors = []
            page.on('console', lambda m: errors.append(m.text) if m.type == 'error' else None)
            page.goto(f'http://127.0.0.1:{eng.port}/?no-onboarding')
            page.wait_for_timeout(2000)
            ok(not page.is_visible('#confirmBack'), 'دوباره پیشنهاد seed/مهاجرت نیامد (داده موجود است)')

            page.click('.tab-btn[data-tab=preview]')
            try:
                page.wait_for_function(
                    """() => { const i = document.querySelectorAll('#docRoot img');
                                  return i.length && [...i].some(x => x.naturalWidth > 0); }""",
                    timeout=15000)
                ok(True, 'عکس‌ها در پیش‌نمایش از مسیر B رندر می‌شوند')
            except Exception:
                ok(False, 'عکس‌ها در پیش‌نمایش از مسیر B رندر نشدند')

            add_product_ui(page, 'محصول افزوده در مسیر B', '99000')
            st, h = api(eng.port, 'GET', '/api/health')
            ok(h['counts']['products'] == expected_products + 1, 'افزودن دادهٔ جدید در مسیر B کار می‌کند')

            page.click('.tab-btn[data-tab=preview]')
            page.wait_for_timeout(800)
            dl_dir = BASE / 'downloads'
            dl_dir.mkdir(parents=True, exist_ok=True)
            with page.expect_download(timeout=120000) as dl:
                page.click('#btnPDF')
            pdfp = dl_dir / 'portable-b.pdf'
            dl.value.save_as(str(pdfp))
            ok(pdfp.stat().st_size > 100_000, f"PDF از مسیر B ساخته شد ({pdfp.stat().st_size // 1024} KB)")
            with page.expect_download(timeout=60000) as dl:
                page.click('#btnExcel')
            xl = dl_dir / 'portable-b.xlsx'
            dl.value.save_as(str(xl))
            ok(xl.stat().st_size > 10_000, 'XLSX از مسیر B ساخته شد')
            with page.expect_download(timeout=120000) as dl:
                page.click('#btnPPT')
            pt = dl_dir / 'portable-b.pptx'
            dl.value.save_as(str(pt))
            ok(pt.stat().st_size > 50_000, 'PPTX از مسیر B ساخته شد')

            page.click('.tab-btn[data-tab=company]')
            page.wait_for_timeout(500)
            page.click('#zipBackup')
            page.wait_for_timeout(1500)
            zips = sorted((PATH_B / 'Data' / 'backups').glob('listgheimat-backup-*.zip'))
            ok(len(zips) >= 2, f'پشتیبان دوم از دکمهٔ UI ساخته شد ({len(zips)} ZIP)')
            ok(not errors, f'بدون خطای JS ({len(errors)} مورد)')
            browser.close()

    with Engine(PATH_B) as eng:
        st, h = api(eng.port, 'GET', '/api/health')
        ok(h['counts']['products'] == expected_products + 1,
           f"ماندگاری داده پس از ری‌استارت در مسیر B ({h['counts']['products']} محصول)")
    return expected_products + 1


# ───────────────────── ج) مهاجرت LocalStorage → SQLite ─────────────────────
def phase_c():
    print('\n== ج) مهاجرت دادهٔ مرورگر (LocalStorage → SQLite) ==')
    fresh_folder(PATH_C)
    legacy = {
        'v': 1,
        'company': {'name': 'شرکت قدیمی', 'phone': '021-1234'},
        'settings': {'currency': 'toman', 'layout': 'cards', 'style': 'modern'},
        'categories': [{'id': 'c1', 'name': 'دستهٔ قدیمی'}],
        'products': [{'id': 'p1', 'catId': 'c1', 'name': 'محصول قدیمی', 'price': 123000,
                      'photo': PNG_1PX}],
    }
    with Engine(PATH_C) as eng:
        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1440, 'height': 900})
            ctx.add_init_script(
                f"localStorage.setItem('pricelist_fa_v1', {json.dumps(json.dumps(legacy, ensure_ascii=False))});")
            page = ctx.new_page()
            page.goto(f'http://127.0.0.1:{eng.port}/?no-onboarding')
            page.wait_for_timeout(1500)
            ok(page.is_visible('#confirmBack'), 'پیشنهاد مهاجرت قبل از seed نمایش داده شد')
            ok('انتقال اطلاعات' in (page.locator('#confirmBack .m-title').text_content() or ''),
               'عنوان دیالوگ مهاجرت درست است')
            page.click('#confirmBack .btn-ok')
            page.wait_for_timeout(1800)
            st, h = api(eng.port, 'GET', '/api/health')
            ok(h['counts']['products'] == 1 and h['counts']['categories'] == 1 and h['counts']['files'] >= 1,
               'دادهٔ مرورگری به SQLite منتقل شد (عکس هم فایل شد)')
            st, ms = api(eng.port, 'GET', '/api/migration/status')
            ok(ms.get('done') is True, 'پرچم migration_done ست شد')
            snaps = list((PATH_C / 'Data' / 'backups').glob('pre-migration-*.json'))
            ok(len(snaps) == 1, 'پشتیبان موقت مهاجرت نوشته شد')
            key = page.evaluate("localStorage.getItem('pricelist_fa_v1')")
            ok(key is not None, 'نسخهٔ مرورگری تا تصمیم صریح کاربر حذف نشده است')
            page.reload()
            page.wait_for_timeout(1500)
            ok(not page.is_visible('#confirmBack'), 'پس از مهاجرت، دوباره پیشنهاد داده نمی‌شود (idempotent UX)')
            ok(page.is_visible('#legacyWipe'), 'دکمهٔ «حذف نسخهٔ مرورگری» نمایان شد')
            page.click('#legacyWipe')
            page.wait_for_timeout(300)
            page.click('#confirmBack .btn-ok')
            page.wait_for_timeout(600)
            key = page.evaluate("localStorage.getItem('pricelist_fa_v1')")
            ok(key is None, 'با تصمیم کاربر، نسخهٔ مرورگری حذف شد')
            st, h = api(eng.port, 'GET', '/api/health')
            ok(h['counts']['products'] == 1, 'دادهٔ SQLite بعد از حذف نسخهٔ مرورگری سالم است')
            browser.close()


# ──────────── د) دیتابیس خراب: امتناع + بازیابی از خط فرمان ────────────
def phase_d(expected_products):
    print('\n== د) خرابی دیتابیس → امتناع از بازنویسی → بازیابی CLI ==')
    db = PATH_B / 'Data' / 'database' / 'list-gheimat.db'
    garbage = b'THIS IS NOT A DATABASE AT ALL - CORRUPTED FOR TEST \x00\xff' * 100
    db.write_bytes(garbage)
    proc = subprocess.run([bin_in(PATH_B), '--no-browser'], cwd=str(PATH_B),
                          capture_output=True, text=True, timeout=20)
    ok(proc.returncode == 2, f'موتور با دیتابیس خراب از کار افتاد (exit={proc.returncode})')
    err_file = PATH_B / 'Data' / 'STARTUP-ERROR.txt'
    ok(err_file.exists() and 'بازیابی' in err_file.read_text(encoding='utf-8'),
       'STARTUP-ERROR.txt راهنمای بازیابی دارد')
    ok(db.read_bytes() == garbage, 'فایل خراب هرگز بازنویسی نشد')
    zips = sorted((PATH_B / 'Data' / 'backups').glob('listgheimat-backup-*.zip'))
    ok(len(zips) >= 2, 'پشتیبان‌های ZIP سر جای‌شان هستند')
    proc = subprocess.run([bin_in(PATH_B), '--restore', str(zips[-1])], cwd=str(PATH_B),
                          capture_output=True, text=True, timeout=60)
    res_file = PATH_B / 'Data' / 'RESTORE-RESULT.txt'
    ok(proc.returncode == 0 or res_file.exists(), 'بازیابی CLI انجام شد')
    if res_file.exists():
        txt = res_file.read_text(encoding='utf-8')
        ok('ناموفق' not in txt, 'RESTORE-RESULT.txt بدون خطاست')
        ok('موفق' in txt and 'محصول' in txt, 'RESTORE-RESULT.txt نتیجهٔ موفق را ثبت کرد')
    with Engine(PATH_B) as eng:
        st, h = api(eng.port, 'GET', '/api/health')
        ok(h['counts']['products'] == expected_products,
           f"بعد از بازیابی CLI داده برگشت ({h['counts']['products']} محصول)")


# ───────────────────── ز) v1.4.0: فصلی/9:19.5/استقلال — ماندگاری واقعی SQLite ─────────────────────
def phase_v14():
    print('\n== ز) v1.4.0: تم فصلی لیست جدید + فرمت 9:19.5 + ماندگاری تنظیمات در SQLite ==')
    folder = fresh_folder(BASE / 'پوشه تست v1.4.0' / 'ListGheimat')
    with Engine(folder) as eng:
        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1440, 'height': 900})
            page = ctx.new_page()
            page.goto(f'http://127.0.0.1:{eng.port}/?no-onboarding')
            page.wait_for_timeout(2000)
            # ۱) لیست جدید (اولین اجرا) → تم فصل جاری + فرمت پیش‌فرض 9:19.5
            d = page.evaluate("""() => ({
                tpl: state.settings.template, fmt: state.settings.format, mirror: state.settings.mobile,
                seasonal: PriceUtils.seasonalTemplateId(window.LGTemplates.get),
            })""")
            ok(d['tpl'] == d['seasonal'], f"اولین اجرا (لیست جدید): تم فصل جاری ({d['tpl']})")
            ok(d['fmt'] == 'mobile95' and d['mirror'] is True,
               f"اولین اجرا: فرمت پیش‌فرض 9:19.5 + mirror ({d['fmt']})")
            # ۲) انتخاب تم مناسبتی + تنظیم اختصاصی mobile95 → ذخیره از UI واقعی
            page.evaluate("""() => {
                state.settings.template = 'yalda-night';
                state.settings.format = 'mobile95';
                LGThemeCfg.setVal(state, 'yalda-night', 'mobile95', 'bg.opacity', 0.37);
                LGThemeCfg.setVal(state, 'yalda-night', 'a4p', 'bg.opacity', 0.71);
                persist();
            }""")
            page.wait_for_timeout(1200)
            browser.close()
    # ۳) ری‌استارت موتور (پایان یافتن فرآیند واقعی) → همان تم مناسبتی، همان تنظیمات
    with Engine(folder) as eng:
        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1440, 'height': 900})
            page = ctx.new_page()
            page.goto(f'http://127.0.0.1:{eng.port}/?no-onboarding')
            page.wait_for_timeout(2000)
            d = page.evaluate("""() => ({
                tpl: state.settings.template, fmt: state.settings.format,
                m95: LGThemeCfg.effective(state, 'yalda-night', 'mobile95').bg.opacity,
                a4p: LGThemeCfg.effective(state, 'yalda-night', 'a4p').bg.opacity,
            })""")
            ok(d['tpl'] == 'yalda-night', f"پس از ری‌استارت موتور: تم مناسبتی حفظ شد ({d['tpl']}) — نه تم فصل")
            ok(d['fmt'] == 'mobile95', f"پس از ری‌استارت: فرمت 9:19.5 حفظ شد ({d['fmt']})")
            ok(abs(d['m95'] - 0.37) < 0.001 and abs(d['a4p'] - 0.71) < 0.001,
               f"تنظیمات اختصاصی هر فرمت در SQLite برنگشت: mobile95={d['m95']}, a4p={d['a4p']}")
            # ۴) خروجی PDF واقعی در فرمت 9:19.5 از موتور پرتابل
            page.click('.tab-btn[data-tab=preview]')
            page.wait_for_timeout(1200)
            with page.expect_download(timeout=180_000) as dl:
                page.evaluate('exportPDF()')
            out = folder / 'Data' / 'exports' / 'v14-portable.pdf'
            out.parent.mkdir(parents=True, exist_ok=True)
            dl.value.save_as(str(out))
            import subprocess as sp
            info = sp.run(['pdfinfo', str(out)], capture_output=True, text=True).stdout
            sz = [l for l in info.splitlines() if l.startswith('Page size:')]
            ok(sz and '324' in sz[0] and '702' in sz[0], f"PDF پرتابل 9:19.5 = 324×702pt ({sz[0].strip() if sz else '—'})")
            browser.close()


# ───────────────────── هـ) خروج خودکار پس از قطع نبض ─────────────────────
def phase_e():
    print('\n== هـ) نبض UI و خروج تمیز ==')
    folder = fresh_folder(BASE / 'مسیر تست نبض' / 'ListGheimat')
    proc = subprocess.Popen([bin_in(folder), '--no-browser', '--idle-timeout', '5'],
                            cwd=str(folder), stdout=subprocess.PIPE, text=True)
    line = proc.stdout.readline()
    port = int(json.loads(line[6:])['port'])
    alive = True
    t0 = time.time()
    while time.time() - t0 < 10:
        st, _ = api(port, 'POST', '/api/heartbeat', {})
        if st != 204:
            alive = False
            break
        time.sleep(1.2)
    if alive:
        time.sleep(0.1)
        ok(proc.poll() is None, 'تا وقتی نبض هست موتور زنده می‌ماند')
    else:
        ok(False, f'heartbeat پاسخ ۲۰۴ نداد ({st})')
    try:
        rc = proc.wait(timeout=12)
        ok(True, f'پس از قطع نبض، موتور خودکار و تمیز بسته شد (exit={rc})')
    except subprocess.TimeoutExpired:
        proc.kill()
        ok(False, 'موتور پس از قطع نبض بسته نشد')
    ok(wait_lock_gone(folder), 'قفل پس از خروج خودکار حذف شد')


# ───────────────────── و) تک‌نمونه بودن روی همان Data ─────────────────────
def phase_f():
    print('\n== و) تک‌نمونه بودن ==')
    with Engine(PATH_B) as first:
        second = subprocess.Popen([bin_in(PATH_B), '--no-browser'], cwd=str(PATH_B),
                                  stdout=subprocess.PIPE, text=True)
        line = second.stdout.readline()
        ok(line.startswith('READY reuse'), f'نمونهٔ دوم همان موتور زنده را بازمی‌گرداند: {line.strip()}')
        second.wait(timeout=15)
        ok(first.proc.poll() is None, 'نمونهٔ اول همچنان زنده است')
        ok((PATH_B / 'Data' / 'engine.lock').exists(), 'قفل نمونهٔ اول سر جایش است')


def main():
    if not BIN.exists():
        print(f'باینری پرتابل پیدا نشد: {BIN}\nابتدا: bash tools/build_portable.sh')
        sys.exit(1)
    if BASE.exists():
        shutil.rmtree(BASE)
    BASE.mkdir(parents=True)
    t0 = time.time()
    n = phase_a()
    n = phase_b(n)
    phase_c()
    phase_d(n)
    phase_v14()
    phase_e()
    phase_f()
    print(f'\n======== نتیجهٔ تست پرتابل: {len(passed)} PASS / {len(failed)} FAIL '
          f'({time.time() - t0:.0f}s) ========')
    if failed:
        print('خطاها:')
        for f in failed:
            print(' -', f)
        sys.exit(1)
    print('ALL OK')


if __name__ == '__main__':
    main()
