#!/usr/bin/env python3
"""تست سرتاسری خروجی‌ها — فایل‌های واقعی تولیدشده در مرورگر بررسی می‌شوند.

اجرا (پیش‌نیاز: build/webroot روی :8099):
    python3 tests/e2e/test_exports.py

«صرفاً موفق‌شدن اجرای تابع، تست موفق تلقی نمی‌شود»: هر خروجی واقعاً باز می‌شود —
PDF با pdfinfo/pdftoppm، XLSX با openpyxl، PPTX با unzip و بررسی XML اسلایدها.
همچنین: رفت‌وبرگشت ذخیره/بازیابی، کارایی با ۳۰۰ محصول.
"""
import json
import os
import subprocess
import sys
import time
import zipfile
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
APP = os.environ.get('LG_APP_URL', 'http://localhost:8099/app.html')
OUT = Path(os.environ.get('LG_TEST_OUT', REPO / '.testout'))
OUT.mkdir(parents=True, exist_ok=True)

passed, failed = [], []


def ok(cond, name):
    (passed if cond else failed).append(name)
    print(('  PASS | ' if cond else '  ✗ FAIL | ') + name)


def run():
    with sync_playwright() as p:
        browser = p.chromium.launch()
        ctx = browser.new_context(viewport={'width': 1400, 'height': 950}, accept_downloads=True)
        page = ctx.new_page()
        errors = []
        page.on('pageerror', lambda e: errors.append(str(e)))

        page.goto(APP, wait_until='networkidle')
        page.wait_for_timeout(1500)
        page.evaluate('localStorage.clear()')
        page.goto(APP, wait_until='networkidle')
        page.wait_for_timeout(2600)

        # محصول با تخفیف مشخص برای محاسبهٔ درصد
        page.click('.tab-btn[data-tab=products]')
        page.click('#prodNew')
        page.wait_for_timeout(300)
        page.fill('#p-name', 'محصول آزمون تخفیف')
        page.select_option('#p-cat', 'c3')
        page.fill('#p-price', '150000')
        page.fill('#p-oldPrice', '200000')
        page.fill('#p-unit', 'سرویس')
        page.fill('#p-desc', 'برای اطمینان از صحت درصد تخفیف')
        page.click('#p-save')
        page.wait_for_timeout(600)
        n = page.evaluate('state.products.length')
        ok(n == 20, f'محصول آزمون اضافه شد ({n} محصول)')

        # درج تأیید درصد تخفیف در پیش‌نمایش
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(1500)
        off_txt = page.evaluate("(() => { const m = [...document.querySelectorAll('.off2,.toff')].map(x=>x.textContent).join('|'); return m; })()")
        ok('۲۵٪' in off_txt, f'پیش‌نمایش: درصد تخفیف ۲۵٪ نمایش داده شد ({off_txt[:40]})')

        # ---------- PDF تصویری ----------
        print('== PDF (تصویری — PdfMini) ==')
        doc_pages = page.evaluate('document.querySelectorAll("#docRoot .page").length')
        with page.expect_download() as dl:
            page.click('#btnPDF')
        pdf_path = OUT / 'e2e-export.pdf'
        dl.value.save_as(str(pdf_path))
        size = pdf_path.stat().st_size
        ok(size > 100_000, f'PDF دانلود شد ({size // 1024} KB)')
        info = subprocess.run(['pdfinfo', str(pdf_path)], capture_output=True, text=True).stdout
        ok('Pages:' in info, 'pdfinfo فایل را باز کرد')
        pages_n = int([l for l in info.splitlines() if l.startswith('Pages:')][0].split(':')[1])
        ok(pages_n == doc_pages, f'تعداد صفحات PDF = صفحات سند ({pages_n} = {doc_pages})')
        # رندر صفحهٔ اول → نباید سفید/خالی باشد
        png = OUT / 'e2e-pdf-p1'
        subprocess.run(['pdftoppm', '-r', '40', '-jpeg', '-f', '1', '-l', '1',
                        str(pdf_path), str(png)], check=True)
        p1 = next(OUT.glob('e2e-pdf-p1*.jpg'))
        nonwhite = subprocess.run(
            ['python3', '-c',
             "from PIL import Image; import sys\n"
             "im = Image.open(r'%s').convert('L')\n"
             "px = list(im.getdata()); nz = sum(1 for v in px if v < 245)\n"
             "print(nz / len(px) * 100)" % p1],
            capture_output=True, text=True).stdout.strip()
        ok(float(nonwhite) > 3.0, f'صفحهٔ ۱ PDF رندر شد و خالی نیست ({nonwhite[:5]}٪ محتوا)')

        # ---------- چاپ/ذخیرهٔ PDF برداری ----------
        print('== چاپ (PDF برداری) ==')
        rule = page.evaluate("document.getElementById('printPageRule').textContent")
        ok('@media print' in rule and ('A4' in rule or 'mm' in rule), '@page size هم‌اندازهٔ سند تنظیم شد')

        # ---------- Excel ----------
        print('== Excel (XlsxMini) ==')
        with page.expect_download() as dl:
            page.click('#btnExcel')
        xlsx_path = OUT / 'e2e-export.xlsx'
        dl.value.save_as(str(xlsx_path))
        ok(xlsx_path.stat().st_size > 5000, f'XLSX دانلود شد ({xlsx_path.stat().st_size // 1024} KB)')
        res = subprocess.run(['python3', '-c', f'''
import openpyxl
wb = openpyxl.load_workbook(r"{xlsx_path}")
ws = wb.active
hdr = [ws.cell(row=5, column=c).value for c in range(1, 12)]
assert hdr[0] == 'ردیف' and hdr[1] == 'نام محصول', hdr
names = [ws.cell(row=r, column=2).value for r in range(6, ws.max_row + 1)]
assert 'محصول آزمون تخفیف' in names, names[-3:]
for r in range(6, ws.max_row + 1):
    if ws.cell(row=r, column=2).value == 'محصول آزمون تخفیف':
        assert ws.cell(row=r, column=5).value == 150000, 'قیمت'
        assert ws.cell(row=r, column=6).value == 200000, 'قیمت قبلی'
        assert ws.cell(row=r, column=7).value == 25, 'درصد تخفیف'
        break
print('XLSX-OK')
'''], capture_output=True, text=True)
        ok(res.stdout.strip() == 'XLSX-OK', 'محتوای XLSX: قیمت ۱۵۰۰۰۰/۲۰۰۰۰۰ و تخفیف ۲۵٪ درست')
        if res.returncode != 0:
            print('   stderr:', res.stderr[:300])

        # ---------- PowerPoint ----------
        print('== PowerPoint (pptxgenjs) ==')
        with page.expect_download() as dl:
            page.click('#btnPPT')
        pptx_path = OUT / 'e2e-export.pptx'
        dl.value.save_as(str(pptx_path))
        ok(pptx_path.stat().st_size > 20_000, f'PPTX دانلود شد ({pptx_path.stat().st_size // 1024} KB)')
        z = zipfile.ZipFile(pptx_path)
        names = z.namelist()
        slides = [x for x in names if x.startswith('ppt/slides/slide') and x.endswith('.xml')]
        ok(len(slides) >= 3, f'PPTX دارای {len(slides)} اسلاید (جلد + محصولات + پایان)')
        all_xml = ' '.join(z.read(s).decode('utf-8', 'ignore') for s in slides)
        ok('محصول آزمون تخفیف' in all_xml, 'نام محصول آزمون در اسلایدها هست')
        has_price = ('۱۵۰٬۰۰۰' in all_xml) or ('150,000' in all_xml) or ('۱۵۰' in all_xml)
        ok(has_price, 'قیمت محصول در اسلایدها هست')
        ok('[Content_Types].xml' in names and 'ppt/presentation.xml' in names, 'ساختار OOXML کامل')

        # ---------- ذخیره/بازیابی localStorage ----------
        print('== ذخیره و بازیابی داده‌ها ==')
        page.evaluate("state.products[0].name")
        page.reload(wait_until='networkidle')
        page.wait_for_timeout(2400)
        n2 = page.evaluate('state.products.length')
        nm = page.evaluate("state.products.some(p=>p.name==='محصول آزمون تخفیف')")
        ok(n2 == 20 and nm, f'پس از reload داده‌ها ماند ({n2} محصول، مورد آزمون موجود)')

        # ---------- کارایی: ۳۰۰ محصول ----------
        print('== کارایی: ۳۰۰ محصول ==')
        big = {
            'v': 1,
            'company': {'name': 'کارایی‌سنجی', 'phone': '021'},
            'settings': {'currency': 'toman', 'season': 'winter', 'style': 'modern', 'layout': 'table', 'docTitle': 'بنچمارک', 'mobile': False},
            'categories': [{'id': 'c%d' % i, 'name': 'دستهٔ %d' % i} for i in range(1, 11)],
            'products': [
                {'id': 'p%d' % i, 'name': 'محصول شمارهٔ %d' % i, 'catId': 'c%d' % (i % 10 + 1),
                 'price': 10000 + i * 100, 'oldPrice': (15000 + i * 100) if i % 3 == 0 else None,
                 'unit': 'عدد', 'available': True, 'desc': 'توضیح %d' % i}
                for i in range(1, 301)
            ],
            'meta': {'seeded': 'user'},
        }
        page.evaluate('(s) => localStorage.setItem("pricelist_fa_v1", JSON.stringify(s))', big)
        page.goto(APP, wait_until='networkidle')
        page.wait_for_timeout(1200)
        t0 = time.time()
        page.evaluate('renderDoc()')
        page.wait_for_timeout(100)
        elapsed = time.time() - t0
        big_pages = page.evaluate('document.querySelectorAll("#docRoot .page").length')
        ok(page.evaluate('state.products.length') == 300, '۳۰۰ محصول بارگذاری شد')
        ok(big_pages >= 15, f'صفحه‌بندی ۳۰۰ محصولی انجام شد ({big_pages} صفحه)')
        ok(elapsed < 8, f'رندر سند ۳۰۰ محصولی سریع بود ({elapsed:.2f}s)')
        row_overflow = page.evaluate(
            "(() => { const bad = [...document.querySelectorAll('.ptable')].filter(t=>t.scrollWidth > document.querySelector('.p-content').clientWidth + 2); return bad.length; })()")
        ok(row_overflow == 0, 'هیچ جدولی سرریز افقی ندارد')

        # خروجی PDF با ۳۰۰ محصول هم باید سالم باشد (چند ثانیه بیشتر طول می‌کشد)
        with page.expect_download(timeout=180_000) as dl:
            page.evaluate('exportPDF()')
        pdf_big = OUT / 'e2e-big.pdf'
        dl.value.save_as(str(pdf_big))
        info_big = subprocess.run(['pdfinfo', str(pdf_big)], capture_output=True, text=True).stdout
        pages_big = int([l for l in info_big.splitlines() if l.startswith('Pages:')][0].split(':')[1])
        ok(pages_big == big_pages, f'PDF بزرگ سالم ({pages_big} صفحه = سند)')

        real_errors = [e for e in errors if 'ResizeObserver' not in e]
        ok(not real_errors, 'بدون خطای JS در همهٔ مراحل: ' + str(real_errors[:2]))
        browser.close()

    print()
    print(f'======== نتیجهٔ تست خروجی‌ها: {len(passed)} PASS / {len(failed)} FAIL ========')
    for x in failed:
        print('  FAILED:', x)
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(run())
