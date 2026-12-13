#!/usr/bin/env python3
"""تست پروتکل file:// روی خروجی تک‌فایلی HTML — همهٔ قابلیت‌ها بدون هیچ سرور.

اجرا:
    python3 tests/regression/test_file_protocol.py <مسیر فایل HTML>
(مسیر پیش‌فرض: list-gheimat.html در ریشهٔ مخزن)
"""
import os
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
OUT = Path(os.environ.get('LG_TEST_OUT', REPO / '.testout'))
OUT.mkdir(parents=True, exist_ok=True)
HTML = Path(sys.argv[1] if len(sys.argv) > 1 else REPO / 'list-gheimat.html').resolve()

with sync_playwright() as p:
    b = p.chromium.launch()
    ctx = b.new_context(viewport={'width': 1440, 'height': 950})
    page = ctx.new_page()
    errs = []
    page.on('pageerror', lambda e: errs.append(str(e)))
    page.on('console', lambda m: errs.append('console: ' + m.text) if m.type == 'error' else None)
    page.goto(HTML.as_uri() + '?no-onboarding', wait_until='networkidle')
    page.wait_for_timeout(1500)

    print('title:', page.title())
    print('demo products:', page.evaluate('state.products.length'))
    # موبایل پیش‌فرض روشن
    print('format default:', page.evaluate("document.getElementById('docRoot').dataset.format"))
    # تعویض سبک به سالن و رندر
    page.evaluate("state.settings.style='lux'; state.settings.layout='table'; renderDoc()")
    page.wait_for_timeout(700)
    print('lux/table pages:', page.evaluate("document.querySelectorAll('#docRoot .page').length"),
          '| dataset:', page.evaluate("document.getElementById('docRoot').dataset.style"))
    # حالت تیرهٔ برنامه
    page.click('#btnDark')
    page.wait_for_timeout(300)
    print('dark on:', page.evaluate("document.body.classList.contains('dark')"),
          '| saved:', page.evaluate("localStorage.getItem('pricelist_dark_v1')"))
    page.click('#btnDark')
    page.wait_for_timeout(200)
    print('dark off:', page.evaluate("document.body.classList.contains('dark')"))
    # تعویض سبک به ویترین + کارتی
    page.evaluate("state.settings.style='dark'; state.settings.layout='cards'; renderDoc()")
    page.wait_for_timeout(600)
    print('dark/cards pages:', page.evaluate("document.querySelectorAll('#docRoot .page').length"))
    # خروجی PDF مستقیم (دانلود)
    page.evaluate("state.settings.style='modern'; renderDoc()")
    page.wait_for_timeout(400)
    with page.expect_download(timeout=180000) as dl:
        page.evaluate("document.getElementById('btnPDF').click()")
    d = dl.value
    d.save_as(str(OUT / 'file-protocol.pdf'))
    print('PDF via file://:', d.suggested_filename, '→', (OUT / 'file-protocol.pdf').stat().st_size // 1024, 'KB')
    # برگشت به حالت نمونه
    page.evaluate("persist()")
    print('errors:', errs if errs else '(none)')
    b.close()
    if errs:
        sys.exit(1)
print('ALL OK')
