#!/usr/bin/env python3
"""رگرسیون کامل اپ اصلی (نسخهٔ درون‌مخزنی test_app.py) — جریان کاربر واقعی در مرورگر.

اجرا (پیش‌نیاز: webroot روی :8099 — tests/run_all.sh خودش راه می‌اندازد):
    python3 tests/regression/test_app_full.py

پوشش: بارگذاری دادهٔ نمونه، افزودن محصول با عکس واقعی، رندر کارتی/جدولی،
دانلود هر ۳ خروجی + پشتیبان JSON، کارت «دادهٔ نمونه / شروع از صفر» و حفظ تنظیم کاربر.
"""
import os
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
URL = os.environ.get('LG_APP_URL', 'http://localhost:8099/app.html')
URL += '?no-onboarding'  # v1.5.0: آموزش اولین اجرا در تست‌ها باز نشود
OUT = Path(os.environ.get('LG_TEST_OUT', REPO / '.testout'))
FIX = REPO / 'tests' / 'fixtures'
OUT.mkdir(parents=True, exist_ok=True)

errors = []


def run():
    with sync_playwright() as p:
        browser = p.chromium.launch()
        ctx = browser.new_context(viewport={'width': 1440, 'height': 900}, accept_downloads=True)
        page = ctx.new_page()
        page.on('console', lambda m: errors.append(f'console.{m.type}: {m.text}') if m.type == 'error' else None)
        page.on('pageerror', lambda e: errors.append(f'pageerror: {e}'))

        # ۱) بارگذاری صفحهٔ اصلی
        page.goto(URL, wait_until='networkidle')
        page.wait_for_timeout(1200)
        page.screenshot(path=str(OUT / 'shot-1-company.png'), full_page=False)
        print('tab company loaded, title:', page.title())

        # بررسی داده نمونه
        print('products in demo (before switching):', page.evaluate('state.products.length'))

        # ۲) تب محصولات
        page.click('.tab-btn[data-tab=products]')
        page.wait_for_timeout(400)
        page.screenshot(path=str(OUT / 'shot-2-products.png'))
        print('product rows:', page.locator('.prod-row').count())

        # ۳) افزودن محصول با فایل عکس واقعی
        page.click('#prodNew')
        page.wait_for_timeout(300)
        page.fill('#p-name', 'تست کیک هویج')
        page.select_option('#p-cat', 'c3')
        page.fill('#p-price', '150000')
        page.fill('#p-oldPrice', '175000')
        page.fill('#p-unit', 'برش')
        page.fill('#p-desc', 'کیک هویج تازه با گردوی خرد شده و خامه')
        page.set_input_files('#p-photoFile', str(FIX / 'sample-photo.jpg'))
        page.wait_for_timeout(600)
        page.screenshot(path=str(OUT / 'shot-3-modal.png'))
        page.click('#p-save')
        page.wait_for_timeout(500)
        print('products after add:', page.evaluate('state.products.length'))

        # ۴) تب پیش‌نمایش + خروجی‌ها
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(900)
        page.screenshot(path=str(OUT / 'shot-4-preview.png'))
        print('doc pages (cards):', page.evaluate('document.querySelectorAll("#docRoot .page").length'))

        # چیدمان جدولی
        page.click('.seg button[data-layout=table]')
        page.wait_for_timeout(700)
        page.screenshot(path=str(OUT / 'shot-5-table.png'))
        print('doc pages (table):', page.evaluate('document.querySelectorAll("#docRoot .page").length'))
        page.click('.seg button[data-layout=cards]')
        page.wait_for_timeout(500)

        # ۵) دانلود PDF (dom-to-image + PdfMini)
        with page.expect_download(timeout=120000) as dl:
            page.click('#btnPDF')
        d = dl.value
        d.save_as(str(OUT / 'dl-test.pdf'))
        print('PDF downloaded:', (OUT / 'dl-test.pdf').stat().st_size, 'bytes')

        # ۶) دانلود Excel
        with page.expect_download(timeout=60000) as dl:
            page.click('#btnExcel')
        d = dl.value
        d.save_as(str(OUT / 'dl-test.xlsx'))
        print('XLSX downloaded:', (OUT / 'dl-test.xlsx').stat().st_size, 'bytes')

        # ۷) دانلود PowerPoint
        with page.expect_download(timeout=120000) as dl:
            page.click('#btnPPT')
        d = dl.value
        d.save_as(str(OUT / 'dl-test.pptx'))
        print('PPTX downloaded:', (OUT / 'dl-test.pptx').stat().st_size, 'bytes')

        # ۸) پشتیبان JSON
        with page.expect_download(timeout=30000) as dl:
            page.click('#btnBackup2')
        d = dl.value
        d.save_as(str(OUT / 'dl-test.json'))
        print('JSON backup downloaded:', (OUT / 'dl-test.json').stat().st_size, 'bytes')

        # ۹) کارت «داده‌های نمونه و شروع از صفر» در تنظیمات
        page.click('.tab-btn[data-tab=company]')
        page.wait_for_timeout(500)
        assert page.locator('#demoSeed').count() == 1, 'دکمهٔ بازگرداندن دادهٔ نمونه پیدا نشد'
        assert page.locator('#demoZero').count() == 1, 'دکمهٔ شروع از صفر پیدا نشد'
        st_txt = page.locator('#demoStatus').inner_text()
        print('demo status (demo active):', st_txt)
        assert 'دادهٔ نمونهٔ فعال' in st_txt, 'وضعیت باید «دادهٔ نمونهٔ فعال» باشد'
        page.screenshot(path=str(OUT / 'shot-6-demo-card.png'))

        # ۹-الف) صفر کردن
        page.click('#demoZero')
        page.wait_for_timeout(300)
        page.click('#confirmBack .btn-ok')
        page.wait_for_timeout(600)
        assert page.evaluate('state.products.length') == 0, 'بعد از صفر کردن باید محصولی نماند'
        assert page.evaluate('state.categories.length') == 0, 'بعد از صفر کردن باید دسته‌ای نماند'
        st_txt = page.locator('#demoStatus').inner_text()
        print('demo status (zeroed):', st_txt)
        assert 'بدون داده' in st_txt
        assert page.locator('#demoBar').is_hidden(), 'نوار دادهٔ نمونه نباید دوباره ظاهر شود'

        # ۹-ب) بازگرداندن نمونه (تنظیم نمایشی کاربر باید حفظ شود)
        page.click('.tab-btn[data-tab=preview]'); page.wait_for_timeout(300)
        page.click('.seg button[data-layout=table]')  # کاربر جدولی (غیرپیش‌فرض) را انتخاب می‌کند
        page.wait_for_timeout(300)
        page.click('.tab-btn[data-tab=company]')
        page.wait_for_timeout(300)
        page.click('#demoSeed')
        page.wait_for_timeout(300)
        page.click('#confirmBack .btn-ok')
        page.wait_for_timeout(1500)  # seedDemo منتظر فونت‌ها می‌ماند
        assert page.evaluate('state.products.length') == 19, 'بعد از بازگرداندن باید ۱۹ محصول نمونه باشد'
        assert page.evaluate("state.products.some(p=>p.name==='تست کیک هویج')") is False or \
               not page.evaluate("state.products.some(p=>p.name==='تست کیک هویج')"), 'محصول تستی قبلی باید حذف شده باشد'
        assert page.evaluate('state.categories.length') == 5, 'بعد از بازگرداندن باید ۵ دستهٔ نمونه باشد'
        assert page.evaluate('state.meta.seeded') == 'demo'
        assert page.evaluate('state.settings.layout') == 'table', 'تنظیم چیدمان کاربر (جدولی) باید حفظ شود'
        st_txt = page.locator('#demoStatus').inner_text()
        print('demo status (restored):', st_txt)
        assert 'دادهٔ نمونهٔ فعال' in st_txt
        assert page.evaluate("document.querySelector('#logoBox').classList.contains('has-logo')"), 'لوگوی نمونه باید برگردد'
        page.screenshot(path=str(OUT / 'shot-7-restored.png'))

        browser.close()

    print('\n--- JS errors ---')
    if errors:
        for e in errors[:20]:
            print(' !', e[:250])
        sys.exit(1)
    print(' (none)')


if __name__ == '__main__':
    run()
    print('ALL OK')
