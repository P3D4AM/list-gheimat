#!/usr/bin/env python3
"""3.2.0 — سناریوی واقعی مرورگر برای جلد، پاصفحه، تاریخ، شماره و خطوط عمودی.

اجرا (داده‌ها فقط روی هارنس موقت، بدون دادهٔ کاربر):
    GO_BIN=/tmp/go-toolchain/bin/go python3 tests/e2e/test_features320.py
"""
import base64
import io
import math
import os
import subprocess
import sys
from pathlib import Path

from PIL import Image, ImageChops

from playwright.sync_api import sync_playwright

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'server'))
from e2e_harness import Engine  # noqa: E402

REPO = Path(__file__).resolve().parents[2]
OUT = Path(os.environ.get('LG_TEST_OUT', REPO / '.testout'))
OUT.mkdir(parents=True, exist_ok=True)
passed, failed = [], []


def ok(cond, name):
    (passed if cond else failed).append(name)
    print(('  PASS | ' if cond else '  ✗ FAIL | ') + name)


def run():
    eng = Engine().start()
    try:
        eng.setup_admin()
        eng.api('PUT', '/api/ui-prefs', {'onboarding': True})
        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1400, 'height': 1000})
            ctx.add_cookies([{'name': 'lg_session', 'value': eng.cookie.split('=', 1)[1], 'url': eng.base}])
            page = ctx.new_page()
            errors = []
            page.on('pageerror', lambda e: errors.append(str(e)))
            page.goto(eng.base + '/?no-onboarding', wait_until='networkidle')
            page.wait_for_timeout(2300)
            page.click('.tab-btn[data-tab=preview]')
            page.evaluate("""() => {
              Object.assign(state.settings, {format:'mobile95', layout:'table'});
              Object.assign(state.settings.preview, {showCover:true, coverTitle:'فهرست زمستانی',
                coverSubtitle:'انتخاب محصولات ویژه', showPageNumbers:true, showDatePages:true});
              renderDoc();
            }""")
            page.wait_for_timeout(400)
            result = page.evaluate("""() => {
              const pages=[...document.querySelectorAll('#docRoot .page')];
              const cover=pages[0];
              return {pages:pages.length, cover:cover.classList.contains('cover-page'),
                coverNumbers:cover.querySelectorAll('.f-page').length,
                numbers:document.querySelectorAll('.page:not(.cover-page) .f-page').length,
                dates:document.querySelectorAll('.hs-date').length,
                coverTitle:cover.querySelector('.cover-title').textContent};
            }""")
            ok(result['cover'] and result['coverTitle'] == 'فهرست زمستانی', 'جلد با عنوان سفارشی اولین صفحه است')
            ok(result['coverNumbers'] == 0 and result['numbers'] == result['pages'] - 1,
               'جلد بی‌شماره است و هر صفحهٔ فهرست شماره دارد')
            ok(result['dates'] == result['pages'] - 2, 'تاریخ در سرصفحهٔ صفحات بعد تکرار شد')
            page.locator('.cover-page').screenshot(path=str(OUT / 'cover320-mobile.png'))

            nav = page.evaluate("""() => {
              gotoPage(2);
              const second=document.querySelectorAll('#docRoot .page')[1];
              const indicator=document.getElementById('pgInd').textContent;
              gotoPage(1);
              return {cover:!second.classList.contains('cover-page') && document.querySelectorAll('#docRoot .page')[0].classList.contains('cover-page'),
                text:U.enDigits(indicator),first:document.querySelectorAll('#docRoot .page')[activePageIdx-1].classList.contains('cover-page')};
            }""")
            ok(nav['cover'] and nav['first'] and str(result['pages']) in nav['text'],
               'ناوبری صفحات با جلد، شمارهٔ فیزیکی درست را نشان می‌دهد')

            page.evaluate("() => {setStudioPanel(true);syncAdvancedInputs();}")
            page.locator('label.switch:has(#a-showCover)').click()
            page.wait_for_timeout(400)
            ok(page.locator('.cover-page').count() == 0, 'کلید UI جلد، صفحهٔ جلد را حذف می‌کند')
            page.locator('label.switch:has(#a-showCover)').click()
            page.wait_for_timeout(400)
            ok(page.locator('.cover-page').count() == 1, 'کلید UI جلد، صفحهٔ جلد را برمی‌گرداند')
            page.evaluate("() => {setStudioPanel(false);}")

            page.evaluate("""() => {
              state.settings.preview.showPageNumbers=false; renderDoc();
            }""")
            ok(page.locator('.f-page').count() == 0, 'خاموش‌کردن شمارهٔ صفحه در موبایل همهٔ شماره‌ها را حذف می‌کند')
            page.evaluate("""() => {
              state.settings.preview.showPageNumbers=true;
              LGThemeShared.setPath('mobile95','footer',{x:.05,y:.90,w:.9,h:.08,lh:2.2,gap:.8});
              renderDoc();
            }""")
            foot = page.evaluate("""() => {
              const el=document.querySelector('.page:not(.cover-page) .rg-foot');
              const num=el.querySelector('.f-page').getBoundingClientRect();
              const box=el.getBoundingClientRect();
              const page=el.closest('.page').getBoundingClientRect();
              return {lh:parseFloat(getComputedStyle(el.querySelector('.p-foot')).lineHeight),gap:getComputedStyle(el.querySelector('.f-main')).gap,
                top:box.top-page.top,inside:num.left>=box.left-1 && num.right<=box.right+1 && num.top>=box.top-1 && num.bottom<=box.bottom+1,
                visible:num.width>0 && num.height>0};
            }""")
            ok(foot['lh'] > 20 and foot['gap'].startswith('9'), 'ارتفاع و فاصلهٔ خطوط پاصفحه اعمال شد')
            ok(foot['top'] > 700 and foot['inside'] and foot['visible'], 'پاصفحه جابه‌جا شد و شماره در کادر دیده شد')
            page.locator('.page:not(.cover-page)').first.screenshot(path=str(OUT / 'footer320-mobile.png'))
            page.evaluate("""() => {LGThemeShared.removePath('mobile95','footer');}""")

            page.evaluate("""() => {
              Object.assign(state.settings,{format:'a4p',layout:'table'});
              Object.assign(state.settings.preview,{showCover:false,showDatePages:false,showPageNumbers:true});
              LGThemeShared.setPath('a4p','surface.vlines',false); renderDoc();
            }""")
            off = page.evaluate("""() => getComputedStyle(document.querySelector('.ptable tbody td:nth-child(2)')).borderInlineStartWidth""")
            page.evaluate("() => {setStudioPanel(true);renderThemeStudio();}")
            page.locator('label.switch:has([data-path="surface.vlines"])').click()
            page.wait_for_timeout(400)
            page.evaluate("() => {setStudioPanel(false);}")
            border = page.evaluate("""() => {const s=getComputedStyle(document.querySelector('.ptable tbody td:nth-child(2)'));
              return {w:parseFloat(s.borderInlineStartWidth),c:s.borderInlineStartColor};}""")
            ok(off == '0px' and border['w'] > 0 and border['c'] != 'rgba(0, 0, 0, 0)',
               'کلید خطوط عمودی واقعاً border ستون‌ها را روشن/خاموش می‌کند')

            options = page.evaluate("""() => {
              renderThemeStudio();
              return [...document.querySelectorAll('#themeStudio select[data-path^="fonts.family"]')]
                .map(s=>[...s.options].some(o=>o.value==='iransans'));
            }""")
            ok(options and all(options), 'ایران‌سنس در همهٔ فونت‌های قابل انتخاب دیده می‌شود')
            page.evaluate("""() => {LGThemeShared.setPath('a4p','fonts.family','iransans');renderDoc();}""")
            ok('IRANSans' in page.evaluate("() => document.getElementById('docRoot').style.getPropertyValue('--pfont')"),
               'انتخاب ایران‌سنس به رندر اعمال شد')
            page.wait_for_timeout(1000)
            saved = page.evaluate("""async () => {
              const r=await fetch('api/theme-settings'); const j=await r.json();
              const l=j.layers['2480x3508'] || {};
              return l.settings && l.settings.fonts && l.settings.fonts.family;
            }""")
            ok(saved == 'iransans', 'انتخاب ایران‌سنس پس از ذخیرهٔ سرور باقی می‌ماند')

            page.evaluate("""() => {
              state.settings.preview.showCover=false; renderDoc();
            }""")
            images = page.evaluate("""async () => {
              const el=document.querySelector('.page:not(.cover-page)');
              return {old:await renderPageImage(el,'a4p','jpeg',0.92),
                neu:await renderPageImage(el,'a4p','jpeg',0.82)};
            }""")
            decoded = {}
            for key, uri in images.items():
                decoded[key] = Image.open(io.BytesIO(base64.b64decode(uri.split(',', 1)[1]))).convert('RGB')
            old_bytes, new_bytes = len(images['old']), len(images['neu'])
            diff = ImageChops.difference(decoded['old'], decoded['neu'])
            hist = diff.histogram()
            mse = sum((i % 256) ** 2 * n for i, n in enumerate(hist)) / (3 * decoded['old'].width * decoded['old'].height)
            psnr = 10 * math.log10(255 * 255 / mse) if mse else 99
            reduction = 100 * (1 - new_bytes / old_bytes)
            print(f'  INFO | PDF JPEG quality 0.92→0.82: PSNR={psnr:.2f}dB, size−{reduction:.1f}%')
            ok(psnr >= 36 and reduction >= 20, 'فشرده‌سازی PDF بدون افت محسوس (PSNR ≥ ۳۶dB) و با کاهش معنادار حجم')
            decoded['neu'].save(OUT / 'pdf320-quality.png')

            page.evaluate("""() => {
              LGThemeShared.removePath('a4p','fonts.family');
              Object.assign(state.settings.preview,{showCover:true,coverTitle:'فهرست زمستانی',coverSubtitle:'انتخاب محصولات ویژه'});
              renderDoc();
            }""")
            page.locator('.cover-page').screenshot(path=str(OUT / 'cover320-a4.png'))
            expected = page.locator('#docRoot .page').count()
            with page.expect_download() as dl:
                page.click('#btnPDF')
            pdf = OUT / 'cover320.pdf'
            dl.value.save_as(str(pdf))
            info = subprocess.run(['pdfinfo', str(pdf)], check=True, capture_output=True, text=True).stdout
            count = next((int(line.split(':', 1)[1]) for line in info.splitlines() if line.startswith('Pages:')), 0)
            ok(count == expected and count > 1, f'جلد در فایل PDF واقعی حفظ شد ({count} صفحه)')
            ok(not errors, 'خطای JavaScript در سناریو ثبت نشد')
            browser.close()
    finally:
        eng.stop()
    print(f'\n======== 3.2.0 browser: {len(passed)} PASS / {len(failed)} FAIL ========')
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(run())
