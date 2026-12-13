#!/usr/bin/env python3
"""تست دودبین چندمرورگری محصول اصلی — کروم و فایرفاکس (Edge هم‌خانوادهٔ کروم است).

اجرا: python3 tests/e2e/test_browsers.py
هر مرورگر: بارگذاری اپ، بدون خطای JS، محتوای کلیدی حاضر، دکمه‌های خروجی فعال.

توجه: لندینگ یلدا از جریان تست محصول اصلی جدا شده است (فاز ۲ — بخش ۹).
"""
import os
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
APP = os.environ.get('LG_APP_URL', 'http://localhost:8099/app.html')
APP += '?no-onboarding'  # v1.5.0: آموزش اولین اجرا در تست‌ها باز نشود

passed, failed = [], []


def ok(cond, name):
    (passed if cond else failed).append(name)
    print(('  PASS | ' if cond else '  ✗ FAIL | ') + name)


def smoke(browser_type, p):
    print(f'== {browser_type} ==')
    browser = p.chromium.launch() if browser_type == 'chromium' else p.firefox.launch()
    try:
        ctx = browser.new_context(viewport={'width': 1360, 'height': 900}, accept_downloads=True)
        page = ctx.new_page()
        errors = []
        page.on('pageerror', lambda e: errors.append(str(e)))

        # اپ
        page.goto(APP, wait_until='networkidle')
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
    with sync_playwright() as p:
        smoke('chromium', p)
        try:
            smoke('firefox', p)
        except Exception as e:
            ok(False, 'firefox در دسترس نیست: ' + str(e)[:100])
    print()
    print(f'======== چندمرورگری: {len(passed)} PASS / {len(failed)} FAIL ========')
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(run())
