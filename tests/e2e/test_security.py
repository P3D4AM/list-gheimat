#!/usr/bin/env python3
"""تست سرتاسری امنیت محصول اصلی — تلاش واقعی برای تزریق از مسیرهای ورودی، در مرورگر.

(۳.۰ Server-Only) به‌جای webroot+localStorage: موتور واقعی با هارنس مشترک
tests/server/e2e_harness.py. معادل «آلوده‌سازی localStorage» در ۳.۰ آلوده‌سازی
state از طریق API است: PUT /api/state با payload مخرب → سرور پاک‌سازی می‌کند
(دفاع در عمق) → UI روی دادهٔ پاک رندر می‌شود.

اجرا:
    GO_BIN=/home/z/goroot/go/bin/go python3 tests/e2e/test_security.py

پوشش:
  اپ اصلی:
    - فایل پشتیبان مخرب (XSS در نام/لوگو/عکس، scheme خطرناک، ساختار بی‌ربط)
    - state فعلی دست‌نخورده می‌ماند؛ کناری XSS اجرا نمی‌شود
    - state آلوده از مسیر API (PUT /api/state) → پاک‌سازی سرور + رندر تمیز
    - رفت‌وبرگشت پشتیبان سالم

توجه: تست‌های مخصوص لندینگ یلدا از جریان محصول اصلی جدا شده‌اند
(فاز ۲ مأموریت — بخش ۹) و در این مجموعه اجرا نمی‌شوند.
"""
import json
import os
import sys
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
            ctx = open_ctx(browser, eng, viewport={'width': 1360, 'height': 900}, accept_downloads=True)
            page = ctx.new_page()
            errors = []
            page.on('pageerror', lambda e: errors.append(str(e)))

            # ---------- اپ اصلی: دادهٔ نمونه (بار اول = seed خودکار سمت کلاینت + ذخیره روی سرور) ----------
            page.goto(eng.base + '/?no-onboarding', wait_until='networkidle')
            page.wait_for_timeout(2500)
            before_n = page.evaluate('state.products.length')
            ok(before_n == 19, f'دادهٔ نمونه بارگذاری شد ({before_n} محصول)')

            # ---------- اپ اصلی: تزریق از فایل پشتیبان ----------
            print('== اپ اصلی: بازیابی فایل پشتیبان مخرب ==')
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
            name_txt = page.evaluate("document.querySelector('#docRoot .hf-co').textContent")
            ok(name_txt == 'شرکت <img src=x onerror="window.__xss1=1">', 'نام مخرب به‌صورت متن خام رندر شد (بی‌خطر)')
            cat_txt = page.evaluate("document.querySelector('#docRoot .ctext').textContent")
            ok('<b>' in cat_txt, 'نام دسته به‌صورت متن (نه HTML) نمایش داده شد')

            # ---------- اپ اصلی: state آلوده از مسیر API (معادل localStorage آلوده در ۳.۰) ----------
            print('== اپ اصلی: تزریق state آلوده از طریق PUT /api/state ==')
            evil_state = {
                'v': 3,
                'company': {
                    'name': 'شرکت <img src=x onerror="window.__xss1=1">',
                    'logo': '" onerror="window.__xss9=1',
                    'website': 'javascript:window.__xss3=1',
                    'evilKey': 'x',
                },
                'settings': {'currency': 'hacker'},
                'categories': [{'id': 'c1', 'name': 'دسته <b>تست</b>'}],
                'products': [
                    {'id': 'p1', 'name': 'x"><img src=x onerror="window.__xss10=1"', 'catId': 'c1',
                     'price': 1000, 'oldPrice': 2000, 'photo': 'javascript:alert(9)',
                     'available': True, 'desc': 'ok'},
                    {'id': 'p2', 'name': 'sane', 'catId': 'c1', 'price': 5, 'hack': {'a': 1}},
                    'junk-string',
                ],
                'meta': {'seeded': 'demo'},
            }
            rev = eng.state()['revision']
            r = eng.api('PUT', '/api/state', {'state': evil_state, 'revision': rev})
            ok(bool(r and r.get('ok')), 'PUT state آلوده پذیرفته شد (با شمارهٔ نسخهٔ جاری)')

            # سرور پاک‌سازی کرده است — پاسخ GET تمیز است
            srv = eng.state()['state']
            ok(srv['company']['logo'] == '', 'سرور لوگوی آلوده (خروج از صفت) را پاک کرد')
            ok(srv['products'][0]['photo'] == '', 'سرور عکس آلودهٔ محصول (javascript:) را پاک کرد')
            ok(srv['products'][0]['name'] == 'x"><img src=x onerror="window.__xss10=1"',
               'سرور نام محصول را به‌صورت متن نگه داشت (بدون اجرا)')
            ok(srv['settings']['currency'] == 'toman', 'سرور واحد نامعتبر را به toman پیش‌فرض برگرداند')
            ok('evilKey' not in json.dumps(srv['company']) and '"hack"' not in json.dumps(srv['products']),
               'سرور کلیدهای ناشناس (evilKey/hack) را نگه نداشت')
            ok(len(srv['products']) == 2, 'سرور فقط محصولات معتبر را نگه داشت (junk حذف)')

            # بارگذاری مجدد صفحه: state پاک‌سازی‌شده رندر می‌شود؛ کاناری اجرا نمی‌شود
            page.goto(eng.base + '/?no-onboarding', wait_until='networkidle')
            page.wait_for_timeout(2500)
            st2 = page.evaluate('({logo: state.company.logo, photo: state.products[0].photo})')
            ok(st2['logo'] == '', 'لوگوی آلوده پس از reload پاک است')
            ok(st2['photo'] == '', 'عکس آلوده پس از reload پاک است')
            c9 = page.evaluate('window.__xss9 || 0')
            ok(c9 == 0, 'کاناری لوگوی آلوده اجرا نشد')
            page.click('.tab-btn[data-tab=preview]')
            page.wait_for_timeout(1500)
            c10 = page.evaluate('window.__xss10 || 0')
            ok(c10 == 0, 'کاناری نام آلوده در رندر اجرا نشد')
            bad_imgs = page.evaluate("[...document.querySelectorAll('#docRoot img')]."
                                     "filter(i=>i.getAttribute('src') && !/^data:image\\//.test(i.getAttribute('src'))).length")
            ok(bad_imgs == 0, 'پس از state آلودهٔ API: هیچ img با src خارج از Data URL در سند نیست')

            # ---------- رفت‌وبرگشت سالم پشتیبان ----------
            print('== اپ اصلی: رفت‌وبرگشت پشتیبان سالم ==')
            # (۳.۰) معادل شروع تازه: بازگرداندن دادهٔ نمونه از طریق UI (ذخیره روی سرور)
            page.click('.tab-btn[data-tab=company]')
            page.wait_for_timeout(400)
            page.click('#demoSeed')
            page.wait_for_timeout(300)
            page.click('#confirmBack .btn-ok')
            page.wait_for_timeout(2200)  # seedDemo (فونت‌ها) + persist روی سرور
            ok(page.evaluate('state.products.length') == 19, 'دادهٔ نمونه از UI بازگردانده شد (۱۹ محصول)')

            with page.expect_download() as dl:
                page.evaluate('backupJSON()')
            backup_path = OUT / 'roundtrip.json'
            dl.value.save_as(str(backup_path))
            payload = json.loads(backup_path.read_text(encoding='utf-8'))
            ok(payload['app'] == 'pricelist-fa' and payload['v'] == 1, 'پشتیبان: app/v درست')
            n_before = len(payload['state']['products'])
            page.set_input_files('#restoreFile', str(backup_path))
            page.wait_for_timeout(800)
            page.click('#confirmBack .btn-ok')
            page.wait_for_timeout(1500)
            n_after = page.evaluate('state.products.length')
            ok(n_before == n_after == 19, f'رفت‌وبرگشت کامل: {n_before}→{n_after} محصول')
            name_ok = page.evaluate("state.products.some(p=>p.name.includes('لیزر'))")
            ok(name_ok, 'محتوای پشتیبان پس از بازیابی حفظ شد')

            ok(not errors, f'بدون خطای JS ({len(errors)}): ' + str(errors[:2]))
            browser.close()
    finally:
        eng.stop()

    print()
    print(f'======== نتیجهٔ تست امنیت: {len(passed)} PASS / {len(failed)} FAIL ========')
    for x in failed:
        print('  FAILED:', x)
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(run())
