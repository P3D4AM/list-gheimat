#!/usr/bin/env python3
"""capture_help_shots.py — گرفتن تصاویر واقعی مرکز راهنما از خود برنامه (بخش ۶ v1.5.0).

خروجی: assets/help-shots/*.jpg — تصاویر فشرده از UI واقعیِ نسخهٔ engine
(دادهٔ نمونهٔ داخلی) که tools/build_app.py در Build تعبیه می‌کند.

پیش‌نیازها:
    python3 tools/build_app.py --mode engine engine/ui_embed/app.html
    GO_BIN=... go build -C engine -tags embed_ui -o dist/… (لینوکس)
    سپس: python3 tools/capture_help_shots.py [مسیر-باینری] [پورت]
"""
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'assets' / 'help-shots'
ENGINE_HTML = ROOT / 'engine' / 'ui_embed' / 'app.html'
PORT = int(sys.argv[2]) if len(sys.argv) > 2 else 47699
BIN = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT / 'dist' / 'ListGheimat-Portable-linux64' / 'ListGheimat' / 'ListGheimat'
MAXW = 880
QUALITY = 66


def http_json(path):
    with urllib.request.urlopen(f'http://127.0.0.1:{PORT}{path}', timeout=15) as r:
        import json
        return json.loads(r.read() or b'null')


def main():
    from playwright.sync_api import sync_playwright

    if not BIN.exists():
        raise SystemExit(f'باینری موتور پیدا نشد: {BIN}')
    if not ENGINE_HTML.exists():
        raise SystemExit(f'UI موتور ساخته نشده: {ENGINE_HTML} — ابتدا Build بگیرید')
    OUT.mkdir(parents=True, exist_ok=True)

    proc = subprocess.Popen([str(BIN), '--no-browser', '--port', str(PORT), '--data', '/tmp/lg-shots-data'],
                            stdout=subprocess.PIPE, text=True)
    try:
        line = proc.stdout.readline()
        while line and not line.startswith('READY'):
            print('   engine>', line.strip())
            line = proc.stdout.readline()
        if not line.startswith('READY'):
            raise RuntimeError('موتور READY نشد')
        print('   engine>', line.strip())
        # دادهٔ نمونه seed شود
        t0 = time.time()
        while time.time() - t0 < 40:
            try:
                h = http_json('/api/health')
                if h.get('counts', {}).get('products', 0) >= 5:
                    break
            except Exception:
                pass
            time.sleep(0.8)

        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1440, 'height': 900})
            page = ctx.new_page()
            page.goto(f'http://127.0.0.1:{PORT}/')
            page.wait_for_timeout(2500)

            # بستن آموزش اولین اجرا (در تصاویر UI تمیز دیده شود) — با JS مستقیم
            try:
                page.wait_for_timeout(800)
                page.evaluate(
                    "var b=document.getElementById('onboardBack');"
                    "if(b && b.classList.contains('open')){"
                    " var s=document.getElementById('obSkip'); if(s){s.click();}"
                    " b.classList.remove('open');}"
                )
                page.wait_for_timeout(400)
            except Exception:
                pass

            def shot(el, name, extra_wait=500):
                page.wait_for_timeout(extra_wait)
                loc = page.locator(el)
                png = loc.screenshot()
                from PIL import Image
                import io as _io
                img = Image.open(_io.BytesIO(png)).convert('RGB')
                if img.width > MAXW:
                    h = int(img.height * MAXW / img.width)
                    img = img.resize((MAXW, h), Image.LANCZOS)
                buf = _io.BytesIO()
                img.save(buf, 'JPEG', quality=QUALITY, optimize=True, progressive=True)
                (OUT / f'{name}.jpg').write_bytes(buf.getvalue())
                print(f'OK — {name}.jpg ({img.width}x{img.height}, {(OUT / f"{name}.jpg").stat().st_size // 1024} KB)')

            # ۱) تب شرکت (لوگو/فرم‌ها)
            page.click('.tab-btn[data-tab=company]')
            shot('#tab-company', 'company')

            # ۲) تب محصولات (جدول واقعی دادهٔ نمونه)
            page.click('.tab-btn[data-tab=products]')
            shot('#tab-products', 'products')

            # ۳) گالری تم‌ها (بخشی از تب پیش‌نمایش)
            page.click('.tab-btn[data-tab=preview]')
            page.wait_for_timeout(1800)
            shot('#tplGallery', 'gallery')

            # ۴) ناوبری صفحات: موبایل + کارتی → چندصفحه‌ای واقعی
            page.click('#formatSeg [data-format=mobile95]')
            page.click('#layoutSeg [data-layout=cards]')
            page.wait_for_timeout(2500)
            shot('#pageNav', 'pagenav')

            # ۵) پیش‌نمایش زنده — نمای کل صفحه (نوار برنامه + سند پیش‌نمایش)
            page.wait_for_timeout(900)
            png = page.screenshot(clip={'x': 0, 'y': 0, 'width': 1440, 'height': 860})
            from PIL import Image
            import io as _io
            img = Image.open(_io.BytesIO(png)).convert('RGB')
            if img.width > MAXW:
                h = int(img.height * MAXW / img.width)
                img = img.resize((MAXW, h), Image.LANCZOS)
            buf = _io.BytesIO()
            img.save(buf, 'JPEG', quality=QUALITY, optimize=True, progressive=True)
            (OUT / 'preview.jpg').write_bytes(buf.getvalue())
            print(f'OK — preview.jpg (viewport, {(OUT / "preview.jpg").stat().st_size // 1024} KB)')

            # ۶) پنل کناری/استودیو کنار پیش‌نمایش
            page.click('#advToggle')
            page.wait_for_timeout(700)
            shot('#studioPanel', 'studio')
            # بستن پنل تا تب بعدی قابل‌کلیک باشد
            try:
                page.evaluate("var x=document.getElementById('panelClose'); if(x){x.click();}")
                page.wait_for_timeout(500)
            except Exception:
                pass

            # ۷) کارت داده‌های پرتابل (فقط حالت engine)
            page.click('.tab-btn[data-tab=company]')
            shot('#portableCard', 'backup')

            browser.close()
    finally:
        try:
            subprocess.run([str(BIN), '--exit', '--data', '/tmp/lg-shots-data'],
                           capture_output=True, timeout=20)
        except Exception:
            proc.terminate()
        try:
            proc.wait(timeout=8)
        except Exception:
            proc.kill()
        print('تمام — موتور بسته شد.')


if __name__ == '__main__':
    main()
