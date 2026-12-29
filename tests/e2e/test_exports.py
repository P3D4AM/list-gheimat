#!/usr/bin/env python3
"""تست سرتاسری خروجی‌ها — فایل‌های واقعی تولیدشده در مرورگر بررسی می‌شوند.

(۳.۰ Server-Only) به‌جای webroot+localStorage: موتور واقعی با هارنس مشترک
tests/server/e2e_harness.py — دادهٔ نمونه seed خودکار + ذخیره روی سرور؛
بخش ذخیره/بازیابی از state سرور + دکمه‌های پشتیبان JSON استفاده می‌کند.

اجرا:
    GO_BIN=/home/z/goroot/go/bin/go python3 tests/e2e/test_exports.py

«صرفاً موفق‌شدن اجرای تابع، تست موفق تلقی نمی‌شود»: هر خروجی واقعاً باز می‌شود —
PDF با pdfinfo/pdftoppm، XLSX با openpyxl، PPTX با unzip و بررسی XML اسلایدها.
همچنین: رفت‌وبرگشت ذخیره/بازیابی، کارایی با ۳۰۰ محصول.
"""
import json
import os
import re
import subprocess
import sys
import time
import zipfile
from pathlib import Path

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'server'))
from e2e_harness import Engine  # noqa: E402

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
OUT = Path(os.environ.get('LG_TEST_OUT', REPO / '.testout'))
OUT.mkdir(parents=True, exist_ok=True)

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


def run():
    eng = Engine().start()
    try:
        eng.setup_admin()
        # آموزش اولین اجرا: ترجیح سروری — از همان ابتدا «دیده‌شده» می‌کنیم
        eng.api('PUT', '/api/ui-prefs', {'onboarding': True})

        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = open_ctx(browser, eng, viewport={'width': 1400, 'height': 950}, accept_downloads=True)
            page = ctx.new_page()
            errors = []
            page.on('pageerror', lambda e: errors.append(str(e)))

            page.goto(eng.base + '/?no-onboarding', wait_until='networkidle')
            page.wait_for_timeout(2500)  # بار اول: seed دادهٔ نمونه + ذخیره روی سرور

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
            page.wait_for_timeout(900)  # persist (debounce) روی سرور
            n = page.evaluate('state.products.length')
            ok(n == 20, f'محصول آزمون اضافه شد ({n} محصول)')

            # درج تأیید درصد تخفیف در پیش‌نمایش
            page.click('.tab-btn[data-tab=preview]')
            page.wait_for_timeout(1500)
            off_txt = page.evaluate("(() => { const m = [...document.querySelectorAll('.off2,.toff')].map(x=>x.textContent).join('|'); return m; })()")
            ok('۲۵٪' in off_txt, f'پیش‌نمایش: درصد تخفیف ۲۵٪ نمایش داده شد ({off_txt[:40]})')

            # v1.4.0: لیست جدید به‌صورت پیش‌فرض موبایل 9:19.5 + تم فصل جاری است
            # (Section ۵ مأموریت) — این تست سناریوی A4 عمودی را صریح انتخاب می‌کند
            dfmt = page.evaluate("state.settings.format")
            ok(dfmt == 'mobile95', f'لیست جدید با فرمت پیش‌فرض موبایل 9:19.5 شروع شد ({dfmt})')
            dtpl = page.evaluate("state.settings.template")
            seasonal = page.evaluate("PriceUtils.seasonalTemplateId(window.LGTemplates.get)")
            ok(dtpl == seasonal, f'لیست جدید با تم فصل جاری شروع شد ({dtpl} = {seasonal})')
            page.evaluate("()=>{state.settings.format='a4p'; state.settings.mobile=false; renderDoc();}")
            page.wait_for_timeout(500)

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
            sz = [l for l in info.splitlines() if l.startswith('Page size:')][0]
            ok('595' in sz and '841' in sz, f'ابعاد دقیق PDF = A4 عمودی ({sz.strip()})')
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

            # ---------- PowerPoint: فاصلهٔ مستقل H/V کارت‌ها (فاز ۴ VISTORA §۱۲) ----------
            # cardGapH=30px, cardGapV=20px (چگالی=۱) → gH=0.3125in, gV=0.20833in
            # هندسهٔ مورد انتظار (a4l، کارتی): CW=(10-0.52-0.3125)/2، xR=10-0.26-CW، xL=0.26
            import re as _re
            page.evaluate("""()=>{
                  state.settings.format='a4l'; state.settings.mobile=false; state.settings.layout='cards';
                  LGThemeShared.setPath('a4l', 'surface.cardGapH', 30);
                  LGThemeShared.setPath('a4l', 'surface.cardGapV', 20);
                  renderDoc();
                }""")
            page.wait_for_timeout(800)  # لایهٔ اشتراکی روی سرور ذخیره شود (debounce)
            with page.expect_download(timeout=120_000) as dl:
                page.click('#btnPPT')
            pptx_g = OUT / 'e2e-export-gaps.pptx'
            dl.value.save_as(str(pptx_g))
            zg = zipfile.ZipFile(pptx_g)
            card_slides = sorted([x for x in zg.namelist() if x.startswith('ppt/slides/slide') and x.endswith('.xml')])
            sx = zg.read(card_slides[1]).decode('utf-8', 'ignore')  # اولین اسلاید کارتی (بعد از جلد)
            shapes = [(round(int(x) / 914400, 4), round(int(y) / 914400, 4), round(int(cx) / 914400, 4))
                      for x, y, cx in _re.findall(r'<a:off x="(\d+)" y="(\d+)"/><a:ext cx="(\d+)" cy="\d+"/>', sx)]
            gH, gV = 30 / 96, 20 / 96
            expW = round((10 - 0.52 - gH) / 2, 4)
            expH = round(((5.625 - 0.72 - 0.185) - gV) / 2, 4)
            expXR = round(10 - 0.26 - expW, 4)
            expY2 = round(0.72 + expH + gV, 4)
            cards = [s for s in shapes if abs(s[2] - expW) < 0.02]
            ok(len(cards) >= 2, f'PPTX فاصله‌محور: ≥۲ کارت با عرض (فضا − فاصلهٔ H)/۲ = {expW} (یافت {[s[2] for s in shapes][:6]}…)')
            ok(any(abs(c[0] - expXR) < 0.02 and abs(c[1] - 0.72) < 0.02 for c in cards),
               f'کارت اول بالا-راست: x≈{expXR}, y≈0.72 (RTL حفظ شد) — {cards[:4]}')
            ok(any(abs(c[0] - 0.26) < 0.02 and abs(c[1] - 0.72) < 0.02 for c in cards),
               f'کارت دوم بالا-چپ: x≈0.26 — {cards[:4]}')
            ok(any(abs(c[1] - expY2) < 0.02 for c in cards),
               f'ردیف دوم با فاصلهٔ V: y≈{expY2} — {cards[:4]}')
            # بازگردانی به پیش‌فرض برای ادامهٔ تست‌ها
            page.evaluate("""()=>{
                  LGThemeCfg.resetFormat(state, state.settings.template, 'a4l'); LGThemeShared.resetLayer('a4l');
                  renderDoc();
                }""")
            page.wait_for_timeout(800)

            # ---------- PNG: ابعاد کامل قالب‌بندی ----------
            print('== PNG (ابعاد رندر کامل) ==')
            def png_size(path):
                with open(path, 'rb') as f:
                    head = f.read(24)
                assert head[:8] == b'\x89PNG\r\n\x1a\n', 'not png'
                return int.from_bytes(head[16:20], 'big'), int.from_bytes(head[20:24], 'big')

            page.evaluate("()=>{state.settings.format='a4p'; state.settings.mobile=false; renderDoc();}")
            page.wait_for_timeout(400)
            with page.expect_download(timeout=120_000) as dl:
                page.click('#btnPNG')
            png1 = OUT / 'e2e-export-png-a4p.png'
            dl.value.save_as(str(png1))
            w, h = png_size(png1)
            ok((w, h) == (2480, 3508), f'PNG در رزولوشن کامل A4 عمودی ({w}×{h})')

            page.evaluate("()=>{state.settings.format='mobile'; state.settings.mobile=true; renderDoc();}")
            page.wait_for_timeout(400)
            with page.expect_download(timeout=120_000) as dl:
                page.click('#btnPNG')
            png2 = OUT / 'e2e-export-png-mobile.png'
            dl.value.save_as(str(png2))
            w2, h2 = png_size(png2)
            ok((w2, h2) == (1440, 2560), f'PNG در رزولوشن کامل موبایل ۹:۱۶ ({w2}×{h2})')

            # ---------- ZIP تصاویر: همهٔ صفحات ----------
            print('== ZIP تصاویر (همهٔ صفحات PNG) ==')
            page.evaluate("()=>{state.settings.format='a4l'; state.settings.mobile=false; renderDoc();}")
            page.wait_for_timeout(400)
            zip_pages = page.evaluate('document.querySelectorAll("#docRoot .page").length')
            with page.expect_download(timeout=300_000) as dl:
                page.evaluate('exportZIP()')
            zpath = OUT / 'e2e-export-zip.zip'
            dl.value.save_as(str(zpath))
            zf = zipfile.ZipFile(zpath)
            ok(zf.testzip() is None, 'ZIP سالم است (CRC همهٔ اعضا)')
            members = [m for m in zf.namelist() if m.endswith('.png')]
            ok(len(members) == zip_pages, f'ZIP شامل همهٔ {zip_pages} صفحه است ({len(members)})')
            first = [m for m in members if m.endswith('صفحه-1.png') or m.endswith('1.png')]
            if first:
                data = zf.read(first[0])
                wf = int.from_bytes(data[16:20], 'big')
                hf = int.from_bytes(data[20:24], 'big')
                ok((wf, hf) == (3508, 2480), f'صفحهٔ ۱ ZIP با رزولوشن A4 افقی ({wf}×{hf})')
            else:
                ok(False, 'عضو صفحهٔ ۱ در ZIP پیدا نشد: ' + str(members[:4]))

            # ---------- PDF موبایل: ابعاد دقیق ----------
            print('== PDF موبایل (ابعاد ۳۲۴×۵۷۶ pt) ==')
            page.evaluate("()=>{state.settings.format='mobile'; state.settings.mobile=true; renderDoc();}")
            page.wait_for_timeout(400)
            with page.expect_download(timeout=180_000) as dl:
                page.evaluate('exportPDF()')
            pdfm = OUT / 'e2e-export-mobile.pdf'
            dl.value.save_as(str(pdfm))
            infom = subprocess.run(['pdfinfo', str(pdfm)], capture_output=True, text=True).stdout
            szm = [l for l in infom.splitlines() if l.startswith('Page size:')][0]
            ok('324' in szm and '576' in szm, f'PDF موبایل با ابعاد ۹:۱۶ ({szm.strip()})')

            # ---------- v1.4.0: PDF موبایل 9:19.5 — فرمت مستقل جدید ----------
            print('== PDF موبایل 9:19.5 (ابعاد ۳۲۴×۷۰۲ pt) ==')
            page.evaluate("()=>{state.settings.format='mobile95'; state.settings.mobile=true; renderDoc();}")
            page.wait_for_timeout(400)
            d95 = page.evaluate("""() => {
                  const pg = document.querySelector('#docRoot .page');
                  return { fmt: document.getElementById('docRoot').dataset.format,
                           w: pg.offsetWidth, h: pg.offsetHeight, pages: +document.getElementById('docRoot').dataset.pages };
                }""")
            ok(d95['fmt'] == 'mobile95' and (d95['w'], d95['h']) == (432, 936),
               f"پیش‌نمایش 9:19.5: {d95['w']}×{d95['h']} (نسبت دقیق، بدون کشیدگی)")
            with page.expect_download(timeout=180_000) as dl:
                page.evaluate('exportPDF()')
            pdf95 = OUT / 'e2e-export-mobile95.pdf'
            dl.value.save_as(str(pdf95))
            info95 = subprocess.run(['pdfinfo', str(pdf95)], capture_output=True, text=True).stdout
            sz95 = [l for l in info95.splitlines() if l.startswith('Page size:')][0]
            ok('324' in sz95 and '702' in sz95, f'PDF موبایل 9:19.5 با ابعاد دقیق ({sz95.strip()})')
            np95 = int([l for l in info95.splitlines() if l.startswith('Pages:')][0].split(':')[1])
            ok(np95 == d95['pages'], f'تعداد صفحات PDF 9:19.5 = صفحات سند ({np95} = {d95["pages"]})')
            # PPTX 9:19.5: اسلاید ۵×۱۰٫۸۳ اینچ
            with page.expect_download(timeout=180_000) as dl:
                page.evaluate('exportPPTX()')
            ppt95 = OUT / 'e2e-export-mobile95.pptx'
            dl.value.save_as(str(ppt95))
            z95 = zipfile.ZipFile(ppt95)
            pres95 = z95.read('ppt/presentation.xml').decode('utf-8', 'ignore')
            m95 = re.search(r'<p:sldSz cx="(\d+)" cy="(\d+)"', pres95)
            ok(m95 and int(m95.group(1)) < int(m95.group(2)) and abs(int(m95.group(2)) / int(m95.group(1)) - 19.5 / 9) < 0.02,
               f'PPTX 9:19.5: اسلاید با نسبت ۹:۱۹٫۵ (cx={m95 and m95.group(1)}, cy={m95 and m95.group(2)})')
            # PNG 9:19.5: رزولوشن کامل 1440×3120
            with page.expect_download(timeout=180_000) as dl:
                page.click('#btnPNG')
            png95 = OUT / 'e2e-export-png-mobile95.png'
            dl.value.save_as(str(png95))
            w95, h95 = png_size(png95)
            ok((w95, h95) == (1440, 3120), f'PNG موبایل 9:19.5 در رزولوشن کامل ({w95}×{h95})')

            # ---------- PPTX: ابعاد اسلاید مطابق قالب‌بندی ----------
            print('== PPTX (ابعاد اسلاید) ==')
            page.evaluate("()=>{state.settings.format='a4p'; state.settings.mobile=false; renderDoc();}")
            page.wait_for_timeout(400)
            with page.expect_download(timeout=180_000) as dl:
                page.evaluate('exportPPTX()')
            pptx_p = OUT / 'e2e-export-portrait.pptx'
            dl.value.save_as(str(pptx_p))
            zp = zipfile.ZipFile(pptx_p)
            pres = zp.read('ppt/presentation.xml').decode('utf-8', 'ignore')
            import re as _re
            m_ = _re.search(r'<p:sldSz cx="(\d+)" cy="(\d+)"', pres)
            ok(m_ and int(m_.group(1)) < int(m_.group(2)), 'اسلاید PPTX عمودی برای قالب‌بندی A4 عمودی (cx<cy)')
            ok('محصول آزمون تخفیف' in ' '.join(
                zp.read(s).decode('utf-8', 'ignore') for s in zp.namelist()
                if s.startswith('ppt/slides/slide') and s.endswith('.xml')), 'محصول آزمون در اسلایدهای عمودی هست')

            # ---------- پیش‌نمایش = خروجی (یک رندر مشترک) ----------
            print('== هم‌ارزی پیش‌نمایش و خروجی ==')
            page.evaluate("()=>{state.settings.format='a4p'; state.settings.layout='table'; renderDoc();}")
            page.wait_for_timeout(500)
            doc_pages2 = page.evaluate('document.querySelectorAll("#docRoot .page").length')
            with page.expect_download(timeout=180_000) as dl:
                page.evaluate('exportPDF()')
            pdfq = OUT / 'e2e-export-final.pdf'
            dl.value.save_as(str(pdfq))
            infoq = subprocess.run(['pdfinfo', str(pdfq)], capture_output=True, text=True).stdout
            pages_q = int([l for l in infoq.splitlines() if l.startswith('Pages:')][0].split(':')[1])
            ok(pages_q == doc_pages2, f'PDF همان صفحه‌بندی پیش‌نمایش را دارد ({pages_q} = {doc_pages2})')

            # ---------- ذخیره/بازیابی: state سرور + پشتیبان JSON ----------
            print('== ذخیره و بازیابی داده‌ها (سرور + پشتیبان JSON) ==')
            # (۳.۰) ذخیره = PUT /api/state؛ پس از reload داده‌ها روی سرور مانده‌اند
            page.reload(wait_until='networkidle')
            page.wait_for_timeout(2400)
            n2 = page.evaluate('state.products.length')
            nm = page.evaluate("state.products.some(p=>p.name==='محصول آزمون تخفیف')")
            ok(n2 == 20 and nm, f'پس از reload داده‌ها روی سرور ماند ({n2} محصول، مورد آزمون موجود)')

            # رفت‌وبرگشت پشتیبان JSON از طریق دکمه‌ها (backupJSON / restoreFile)
            page.click('.tab-btn[data-tab=company]')
            page.wait_for_timeout(300)
            with page.expect_download() as dl:
                page.evaluate('backupJSON()')
            backup_path = OUT / 'e2e-roundtrip.json'
            dl.value.save_as(str(backup_path))
            payload = json.loads(backup_path.read_text(encoding='utf-8'))
            ok(payload['app'] == 'pricelist-fa' and payload['v'] == 1, 'پشتیبان JSON سرور: app/v درست')
            n_before = len(payload['state']['products'])
            page.set_input_files('#restoreFile', str(backup_path))
            page.wait_for_timeout(800)
            page.click('#confirmBack .btn-ok')
            page.wait_for_timeout(1500)
            n_after = page.evaluate('state.products.length')
            nm2 = page.evaluate("state.products.some(p=>p.name==='محصول آزمون تخفیف')")
            ok(n_before == n_after == 20 and nm2, f'رفت‌وبرگشت کامل پشتیبان JSON: {n_before}→{n_after} محصول')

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
            # (۳.۰) معادل seed مستقیم: جایگزینی state روی سرور با PUT /api/state + revision
            rev = eng.state()['revision']
            r = eng.api('PUT', '/api/state', {'state': big, 'revision': rev})
            ok(bool(r and r.get('ok')), 'state ۳۰۰ محصولی روی سرور جایگزین شد (PUT /api/state)')
            page.reload(wait_until='networkidle')
            page.wait_for_timeout(1500)
            t0 = time.time()
            page.evaluate('renderDoc()')
            page.wait_for_timeout(100)
            elapsed = time.time() - t0
            big_pages = page.evaluate('document.querySelectorAll("#docRoot .page").length')
            ok(page.evaluate('state.products.length') == 300, '۳۰۰ محصول بارگذاری شد')
            ok(big_pages >= 15, f'صفحه‌بندی ۳۰۰ محصولی انجام شد ({big_pages} صفحه)')
            ok(elapsed < 8, f'رندر سند ۳۰۰ محصولی سریع بود ({elapsed:.2f}s)')
            row_overflow = page.evaluate(
                "(() => { const bad = [...document.querySelectorAll('.ptable')].filter(t=>t.scrollWidth > document.querySelector('.rg-content').clientWidth + 2); return bad.length; })()")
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
    finally:
        eng.stop()

    print()
    print(f'======== نتیجهٔ تست خروجی‌ها: {len(passed)} PASS / {len(failed)} FAIL ========')
    for x in failed:
        print('  FAILED:', x)
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(run())
