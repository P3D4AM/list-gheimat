#!/usr/bin/env python3
"""تست دودبین چندمرورگری محصول اصلی — کروم و فایرفاکس (Edge هم‌خانوادهٔ کروم است).

(۳.۰ Server-Only) به‌جای webroot+localStorage: موتور واقعی با هارنس مشترک
tests/server/e2e_harness.py — هر مرورگر با نشست مدیر کل باز می‌شود.

اجرا: GO_BIN=/home/z/goroot/go/bin/go python3 tests/e2e/test_browsers.py
هر مرورگر: بارگذاری اپ، بدون خطای JS، محتوای کلیدی حاضر، دکمه‌های خروجی فعال.
فایرفاکس: اگر در محیط نصب نباشد، گزارش SKIP داده می‌شود (نه FAIL).

توجه: لندینگ یلدا از جریان تست محصول اصلی جدا شده است (فاز ۲ — بخش ۹).
"""
import os
import sys
from pathlib import Path

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'server'))
from e2e_harness import Engine  # noqa: E402

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]

passed, failed = [], []


def ok(cond, name):
    (passed if cond else failed).append(name)
    print(('  PASS | ' if cond else '  ✗ FAIL | ') + name)


def open_ctx(browser, eng, **opts):
    """زمینهٔ Playwright با نشست مدیر کل (کوکی lg_session)."""
    ctx = browser.new_context(**opts)
    ctx.add_cookies([{'name': 'lg_session',
                     'value': eng.cookie.split('=', 1)[1],
                     'url': eng.base}])
    return ctx


def smoke(browser_type, p, eng):
    print(f'== {browser_type} ==')
    browser = p.chromium.launch() if browser_type == 'chromium' else p.firefox.launch()
    try:
        ctx = open_ctx(browser, eng, viewport={'width': 1360, 'height': 900}, accept_downloads=True)
        page = ctx.new_page()
        errors = []
        page.on('pageerror', lambda e: errors.append(str(e)))

        # اپ
        page.goto(eng.base + '/?no-onboarding', wait_until='networkidle')
        page.wait_for_timeout(2600)
        ok(page.evaluate('state && state.products.length > 0'), f'[{browser_type}] اپ: داده بارگذاری')
        ok(page.evaluate("typeof PriceValidate === 'object'"), f'[{browser_type}] اپ: ماژول اعتبارسنجی حاضر')
        ok(page.evaluate("typeof PdfMini === 'object' && typeof XlsxMini === 'object'"), f'[{browser_type}] اپ: مولدها حاضر')
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(1600)
        ok(page.evaluate('document.querySelectorAll("#docRoot .page").length > 0'), f'[{browser_type}] اپ: سند رندر شد')
        for btn in ['#btnPDF', '#btnExcel', '#btnPPT']:
            ok(page.locator(btn).is_enabled(), f'[{browser_type}] اپ: {btn} فعال')

        # خروجی XLSX در این مرورگر
        with page.expect_download() as dl:
            page.click('#btnExcel')
        x = dl.value.path()
        ok(Path(x).stat().st_size > 5000, f'[{browser_type}] XLSX واقعی ساخته شد')

        real = [e for e in errors if 'ResizeObserver' not in e]
        ok(not real, f'[{browser_type}] بدون خطای JS ({len(real)})')
    finally:
        browser.close()


def run():
    eng = Engine().start()
    try:
        eng.setup_admin()
        # آموزش اولین اجرا: ترجیح سروری — از همان ابتدا «دیده‌شده» می‌کنیم
        eng.api('PUT', '/api/ui-prefs', {'onboarding': True})

        with sync_playwright() as p:
            smoke('chromium', p, eng)
            # فایرفاکس: اگر در محیط نصب نباشد، SKIP (نه FAIL) — کد برای محیط‌های کامل حفظ شده است
            try:
                p.firefox.launch().close()
            except Exception as e:
                print(f'\n== firefox ==\n  SKIP | فایرفاکس در این محیط در دسترس نیست: {str(e)[:100]}')
            else:
                smoke('firefox', p, eng)
    finally:
        eng.stop()

    print()
    print(f'======== چندمرورگری: {len(passed)} PASS / {len(failed)} FAIL ========')
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(run())
