#!/usr/bin/env python3
"""تست سرتاسری امنیت — تلاش واقعی برای تزریق از مسیرهای ورودی، در مرورگر.

اجرا (پیش‌نیاز: build/webroot روی :8099 و لندینگ ساخته‌شده در download/):
    python3 tests/e2e/test_security.py

پوشش:
  اپ اصلی:
    - فایل پشتیبان مخرب (XSS در نام/لوگو/عکس، scheme خطرناک، ساختار بی‌ربط)
    - state فعلی دست‌نخورده می‌ماند؛ کناری XSS اجرا نمی‌شود
    - ذخیرهٔ آلوده در localStorage → پاک‌سازی در بارگذاری بعدی
  لندینگ یلدا:
    - ctaUrl مخرب → مسدود/بازگشت به پیش‌فرض
    - عکس آیتم مخرب (خروج از صفت) → حذف؛ SVG پیش‌فرض می‌ماند
    - bought آلوده → پاک‌سازی
"""
import json
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

APP = 'http://localhost:8099/app.html'
LANDING = 'file:///home/z/my-project/download/لندینگ-شب-یلدا.html'
OUT = Path('/home/z/my-project/build/test')
OUT.mkdir(parents=True, exist_ok=True)

passed, failed = [], []


def ok(cond, name):
    (passed if cond else failed).append(name)
    print(('  PASS | ' if cond else '  ✗ FAIL | ') + name)


def run():
    with sync_playwright() as p:
        browser = p.chromium.launch()
        ctx = browser.new_context(viewport={'width': 1360, 'height': 900})
        page = ctx.new_page()
        errors = []
        page.on('pageerror', lambda e: errors.append(str(e)))

        # ---------- اپ اصلی: تزریق از فایل پشتیبان ----------
        print('== اپ اصلی: بازیابی فایل پشتیبان مخرب ==')
        page.goto(APP, wait_until='networkidle')
        page.wait_for_timeout(1500)
        page.evaluate('localStorage.clear()')
        page.goto(APP, wait_until='networkidle')
        page.wait_for_timeout(2500)
        before_n = page.evaluate('state.products.length')
        before_names = page.evaluate('state.products.slice(0,3).map(p=>p.name)')
        ok(before_n > 0, f'دادهٔ نمونه بارگذاری شد ({before_n} محصول)')

        # پشتیبان مخرب: XSS در نام، خروج از صفت در لوگو/عکس، scheme در وب‌سایت
        evil = {
            'app': 'pricelist-fa', 'v': 1, 'exportedAt': '2026-12-12T00:00:00Z',
            'state': {
                'company': {
                    'name': 'شرکت <img src=x onerror="window.__xss1=1">',
                    'logo': '" onerror="window.__xss2=1',
                    'website': 'javascript:window.__xss3=1',
                    'evilKey': 'x',
                },
                'settings': {'currency': 'hacker'},
                'categories': [{'id': 'c1', 'name': 'دسته <b>تست</b>'}],
                'products': [
                    {'id': 'p1', 'name': 'محصول <script>window.__xss4=1</script>',
                     'catId': 'c1', 'price': 1000, 'oldPrice': 2000,
                     'photo': '" onerror="window.__xss5=1',
                     'available': True, 'desc': 'ok'},
                    {'id': 'p2', 'name': 'sane', 'price': 5, 'hack': {'a': 1}},
                    'junk-string',
                ],
                'meta': {'seeded': 'demo'},
            },
        }
        f = OUT / 'evil-backup.json'
        f.write_text(json.dumps(evil, ensure_ascii=False), encoding='utf-8')

        # فایل JSON خراب (نه JSON)
        (OUT / 'corrupt.json').write_text('این اصلاً JSON نیست', encoding='utf-8')
        page.set_input_files('#restoreFile', str(OUT / 'corrupt.json'))
        page.wait_for_timeout(900)
        toast_txt = page.evaluate("document.querySelector('#toasts').textContent")
        ok('معتبر نیست' in toast_txt, 'فایل غیرJSON → پیام «معتبر نیست» (state دست‌نخورده)')
        ok(page.evaluate('state.products.length') == before_n, 'تعداد محصول پس از فایل خراب تغییری نکرد')

        # پشتیبان مخرب (معتبرِ ساختاری، آلوده محتوایی)
        page.set_input_files('#restoreFile', str(f))
        page.wait_for_timeout(800)
        dialog_txt = page.evaluate("document.querySelector('#confirmBack .m-msg').textContent")
        ok('۱ مورد نامعتبر' in dialog_txt or 'مورد نامعتبر' in dialog_txt,
           'دیالوگ تأیید دربارهٔ موارد نامعتبر هشدار می‌دهد')
        ok('۲ محصول' in dialog_txt, 'دیالوگ تعداد محصولات (۲) را اعلام می‌کند')
        page.click('#confirmBack .btn-ok')
        page.wait_for_timeout(1200)

        st = page.evaluate('({n: state.products.length, '
                           'logo: state.company.logo, '
                           'photo1: state.products[0].photo, '
                           'site: state.company.website, '
                           'name: state.company.name, '
                           'hack: state.products[1].hack, '
                           'cur: state.settings.currency})')
        ok(st['n'] == 2, 'فقط محصولات معتبر پذیرفته شدند (junk حذف)')
        ok(st['logo'] == '', 'لوگوی مخرب (خروج از صفت) حذف شد')
        ok(st['photo1'] == '', 'عکس مخرب محصول حذف شد')
        ok(st['cur'] == 'toman', 'واحد نامعتبر → پیش‌فرض toman')
        ok('evilKey' not in page.evaluate('JSON.stringify(state.company)'), 'کلید ناشناس شرکت ذخیره نشد')
        ok(st['hack'] is None, 'کلید ناشناس محصول ذخیره نشد')

        # بررسی DOM: هیچ img با صفت خراب؛ نام‌ها به‌صورت متن نمایش داده می‌شوند
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(1500)
        bad_imgs = page.evaluate("[...document.querySelectorAll('#docRoot img')]."
                                 "filter(i=>i.getAttribute('src') && !/^data:image\\//.test(i.getAttribute('src'))).length")
        ok(bad_imgs == 0, 'هیچ img با src خارج از Data URL در سند نیست')
        canaries = page.evaluate('({x1: window.__xss1||0, x2: window.__xss2||0, x3: window.__xss3||0, x4: window.__xss4||0, x5: window.__xss5||0})')
        ok(sum(canaries.values()) == 0, 'هیچ کاناری XSS اجرا نشد: ' + json.dumps(canaries))
        name_txt = page.evaluate("document.querySelector('#docRoot .co-name').textContent")
        ok(name_txt == 'شرکت <img src=x onerror="window.__xss1=1">', 'نام مخرب به‌صورت متن خام رندر شد (بی‌خطر)')
        cat_txt = page.evaluate("document.querySelector('#docRoot .ctext').textContent")
        ok('<b>' in cat_txt, 'نام دسته به‌صورت متن (نه HTML) نمایش داده شد')

        # ---------- اپ اصلی: localStorage آلوده ----------
        print('== اپ اصلی: ذخیرهٔ آلوده در localStorage ==')
        page.evaluate("""(() => {
            const raw = JSON.parse(localStorage.getItem('pricelist_fa_v1'));
            raw.company.logo = '" onerror="window.__xss9=1';
            raw.products[0].photo = 'javascript:alert(9)';
            raw.products[0].name = 'x"><img src=x onerror="window.__xss10=1';
            localStorage.setItem('pricelist_fa_v1', JSON.stringify(raw));
        })()""")
        page.goto(APP, wait_until='networkidle')
        page.wait_for_timeout(2500)
        st2 = page.evaluate('({logo: state.company.logo, photo: state.products[0].photo})')
        ok(st2['logo'] == '', 'لوگوی آلوده پس از reload پاک شد')
        ok(st2['photo'] == '', 'عکس آلوده پس از reload پاک شد')
        c9 = page.evaluate('window.__xss9 || 0')
        ok(c9 == 0, 'کاناری لوگوی آلوده اجرا نشد')
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(1200)
        c10 = page.evaluate('window.__xss10 || 0')
        ok(c10 == 0, 'کاناری نام آلوده در رندر اجرا نشد')

        # رفت‌وبرگشت سالم پشتیبان
        print('== اپ اصلی: رفت‌وبرگشت پشتیبان سالم ==')
        page.evaluate('localStorage.clear()')
        page.goto(APP, wait_until='networkidle')
        page.wait_for_timeout(2200)
        with page.expect_download() as dl:
            page.evaluate('backupJSON()')
        backup_path = OUT / 'roundtrip.json'
        dl.value.save_as(str(backup_path))
        payload = json.loads(backup_path.read_text(encoding='utf-8'))
        ok(payload['app'] == 'pricelist-fa' and payload['v'] == 1, 'پشتیبان: app/v درست')
        n_before = len(payload['state']['products'])
        page.evaluate('localStorage.clear()')
        page.set_input_files('#restoreFile', str(backup_path))
        page.wait_for_timeout(800)
        page.click('#confirmBack .btn-ok')
        page.wait_for_timeout(1200)
        n_after = page.evaluate('state.products.length')
        ok(n_before == n_after == 19, f'رفت‌وبرگشت کامل: {n_before}→{n_after} محصول')
        name_ok = page.evaluate("state.products.some(p=>p.name.includes('لیزر'))")
        ok(name_ok, 'محتوای پشتیبان پس از بازیابی حفظ شد')

        browser.close()

        # ---------- لندینگ یلدا ----------
        print('== لندینگ یلدا: تزریق از localStorage ==')
        browser = p.chromium.launch()
        ctx = browser.new_context(viewport={'width': 1280, 'height': 900})
        page = ctx.new_page()
        errors = []
        page.on('pageerror', lambda e: errors.append(str(e)))
        page.goto(LANDING, wait_until='networkidle')
        page.wait_for_timeout(1000)

        evil_d = {
            'texts': {'heroTitle': 'تیتر <img src=x onerror="window.__yl1=1">'},
            'ctaUrl': 'javascript:window.__yl2=1',
            'countdown': '2026-12-21T16:53',
            'images': {'hero': '" onerror="window.__yl3=1', 'logo': 'data:text/html;base64,PHNjcmlwdD4='},
            'items': [
                {'id': 'i1', 'n': 'انار <script>window.__yl4=1</script>', 'p': 100, 'old': 150,
                 'u': 'عدد', 'c': 'میوه', 'ic': 'evil-icon', 'img': '" onerror="window.__yl5=1'},
                {'id': 'i2', 'n': 'هندوانه سالم', 'p': 90, 'old': '', 'u': 'عدد', 'c': 'میوه', 'ic': 'melon'},
                {'id': 'i3', 'n': 'گردو سالم', 'p': 293, 'old': 310, 'u': 'کیلوگرم', 'c': 'آجیل', 'ic': 'walnut'},
                {'id': 'i4', 'n': '', 'p': 10},
                'junk',
            ],
            'pdf': {'hero': False},
        }
        page.evaluate('(d) => localStorage.setItem("yalda-landing-v2", JSON.stringify(d))', evil_d)
        page.evaluate('localStorage.setItem("yalda-bought-ids", JSON.stringify({"":1,"i1":true,"junk-payload":"x"}))')
        page.goto(LANDING, wait_until='networkidle')
        page.wait_for_timeout(1500)

        # XSS کاناری‌ها
        canaries = page.evaluate('({y1: window.__yl1||0, y2: window.__yl2||0, y3: window.__yl3||0, y4: window.__yl4||0, y5: window.__yl5||0})')
        ok(sum(canaries.values()) == 0, 'هیچ کاناری XSS لندینگ اجرا نشد: ' + json.dumps(canaries))

        href = page.evaluate("document.querySelector('[data-href=cta]').getAttribute('href')")
        ok(href == 'https://github.com/P3D4AM/list-gheimat', f'ctaUrl مخرب → پیش‌فرض شد ({href})')

        title = page.evaluate("document.querySelector('[data-t=heroTitle]').textContent")
        ok('<img' in title, 'تیتر مخرب به‌صورت متن خام (بی‌خطر)')

        ic0 = page.evaluate("document.querySelectorAll('.card .ic')[0].innerHTML.slice(0,60)")
        ok('<svg' in ic0 and '<img' not in ic0, 'عکس مخرب آیتم درج نشد؛ SVG آیکون ماند')
        n_cards = page.evaluate('document.querySelectorAll(".card").length')
        ok(n_cards == 3, f'آیتم‌های سالم نگه داشته شدند ({n_cards} کارت از ۳ سالم)')
        disc_shown = page.evaluate("document.querySelector('.card .offb') ? document.querySelector('.card .offb').textContent : ''")
        ok('٪ تخفیف' in disc_shown, f'تخفیف آیتم سالم محاسبه شد ({disc_shown})')

        hero_img_src = page.evaluate("document.querySelector('#heroImg').getAttribute('src')")
        ok(hero_img_src is None or hero_img_src == '', 'تصویر هیرو مخرب درج نشد')
        logo_visible = page.evaluate("getComputedStyle(document.querySelector('#navLogo svg')).display")
        ok(logo_visible != 'none', 'SVG لوگوی پیش‌فرض نمایان است')

        # ذخیرهٔ مجدد: save() باید دادهٔ پاک را بنویسد
        page.evaluate('save()')
        stored = json.loads(page.evaluate('localStorage.getItem("yalda-landing-v2")'))
        ok(stored['ctaUrl'] == 'https://github.com/P3D4AM/list-gheimat', 'پس از save، ctaUrl پاک ذخیره شد')
        ok(stored['items'][0]['img'] == '', 'پس از save، عکس مخرب ذخیره نشد')

        page.screenshot(path=str(OUT / 'sec-landing.png'), full_page=False)
        real_errors = [e for e in errors if 'ResizeObserver' not in e]
        ok(not real_errors, 'بدون خطای JS: ' + str(real_errors[:2]))
        browser.close()

    print()
    print(f'======== نتیجهٔ تست امنیت: {len(passed)} PASS / {len(failed)} FAIL ========')
    for x in failed:
        print('  FAILED:', x)
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(run())
