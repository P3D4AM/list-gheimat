#!/usr/bin/env python3
"""تست ویژگی‌ها — تم‌های تصویری ۱۳گانه + استودیوی تم (فاز v1.3.0):
قالب‌بندی‌های مستقل (A4 عمودی/افقی، موبایل ۹:۱۶)، سه موتور چیدمان،
رجیستری ۱۳ تم تصویری (نام تم = نام فایل Background/)، شفافیت/موقعیت پس‌زمینه،
پیکربندی مستقل تم×قالب‌بندی (جدول/قیمت/فونت/بلوک محتوا)، صفحه‌بندی هوشمند،
ابزار جابه‌جایی (درگ) و ماندگاری تنظیمات.

(۳.۰ Server-Only) به‌جای webroot+localStorage: موتور واقعی با هارنس مشترک
tests/server/e2e_harness.py — state اولیه از طریق POST /api/migrate (Data تازه)
و مهاجرت دادهٔ قدیمی مرورگر از مسیر واقعی offerMigration → api/migrate.

اجرا:
    GO_BIN=/home/z/goroot/go/bin/go python3 tests/regression/test_features.py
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
errors = []

# دادهٔ نمونهٔ قابل‌تنظیم (بدون تزریق به رندرر واقعی — فقط state کاربر)
# (۳.۰) از localStorage به seed سروری از طریق /api/migrate منتقل شد
STATE = {
    'v': 3,
    'company': {'name': 'کلینیک زیبایی آرام', 'tagline': 'واردات تجهیزات پزشکی', 'logo': '',
                'phone': '021-12345678', 'mobile': '09121234567', 'email': 'info@arman.ir', 'website': '',
                'instagram': '@arman', 'telegram': '', 'address': 'تهران، خیابان ولیعصر'},
    'settings': {'currency': 'toman', 'layout': 'cards', 'docTitle': 'لیست قیمت محصولات', 'mobile': False,
                 'template': 'nowruz', 'format': 'a4p', 'backgrounds': {}, 'themeConfig': {},
                 'preview': {'fontScale': 1, 'density': 1, 'contentPad': 1, 'showBrand': True, 'showWarranty': True,
                             'showUnit': True, 'showCode': False, 'showImages': True, 'showDate': True,
                             'currencyWord': True, 'promo': ''}},
    'categories': [{'id': 'c1', 'name': 'لیزر و IPL'}, {'id': 'c2', 'name': 'جوانسازی'}],
    'products': [],
    'meta': {'seeded': '', 'demoDismissed': True},
}

# state قدیمی v1 (بدون format؛ mobile روشن؛ تم فصلی قدیمی) — از مسیر واقعی
# مهاجرت مرورگر → سرور (offerMigration → POST /api/migrate) وارد می‌شود
LEGACY_V1 = {
    'v': 1, 'company': {'name': 'قدیمی'},
    'settings': {'currency': 'toman', 'season': 'auto', 'layout': 'cards', 'style': 'modern', 'docTitle': 'x',
                 'mobile': True, 'template': 'seasonal-winter'},
    'categories': [], 'products': [], 'meta': {'seeded': '', 'demoDismissed': True},
}

TINY_PNG = ('data:image/png;base64,'
            'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKsMIQAAAABJRU5ErkJggg==')

# هر ۱۳ تم (مادهٔ ۲): ترتیب = ترتیب گالری از files.txt پوشهٔ Background
THEMES = ['black-friday', 'spring', 'summer', 'discount-festival', 'ramadan',
          'women-day', 'teacher-day', 'engineer-day', 'winter', 'yalda-night',
          'nowruz', 'valentine', 'autumn']


def make_products(n):
    long_name = 'دستگاه لیزر دیود سه‌موج با خنک‌کاری پیشرفته ' + 'ط' * 70
    prods = []
    for i in range(n):
        p = {
            'id': 'p%d' % i,
            'name': long_name if (i == 1 and n >= 5) else 'محصول شمارهٔ %d' % (i + 1),
            'catId': 'c1' if i % 2 == 0 else 'c2',
            'price': 100000 * (i + 1),
            'oldPrice': None,
            'unit': 'دستگاه', 'brand': 'UltraLift', 'warranty': '۱۸ ماه',
            'available': i != 3,
            'desc': ('توضیح بلند ' * 40) if i == 2 else 'توضیح کوتاه',
            'photo': '', 'code': 'SKU-%04d' % i,
        }
        if i % 4 == 0 and i != 3:
            p['oldPrice'] = p['price'] * 1.25
        prods.append(p)
    return prods


def open_ctx(browser, eng, **opts):
    """زمینهٔ Playwright با نشست مدیر کل (کوکی lg_session)."""
    ctx = browser.new_context(**opts)
    ctx.add_cookies([{'name': 'lg_session',
                     'value': eng.cookie.split('=', 1)[1],
                     'url': eng.base}])
    return ctx


def run():
    passed = failed = 0

    def ok(cond, name, extra=''):
        nonlocal passed, failed
        if cond:
            passed += 1
            print('  PASS | ' + name)
        else:
            failed += 1
            print('  ✗ FAIL | ' + name + ((' | ' + str(extra)) if extra else ''))

    eng = Engine().start()
    try:
        eng.setup_admin()
        # آموزش اولین اجرا: ترجیح سروری — از همان ابتدا «دیده‌شده» می‌کنیم
        eng.api('PUT', '/api/ui-prefs', {'onboarding': True})
        eng.seed(STATE)  # Data تازه → مهاجرت idempotent

        with sync_playwright() as p:
            b = p.chromium.launch()
            ctx = open_ctx(b, eng, viewport={'width': 1440, 'height': 950}, accept_downloads=True)
            page = ctx.new_page()
            page.on('pageerror', lambda e: errors.append('pageerror: ' + str(e)))
            page.on('console', lambda m: errors.append('console: ' + m.text) if m.type == 'error' else None)

            page.goto(eng.base + '/?no-onboarding', wait_until='networkidle')
            page.wait_for_timeout(1200)

            # ---------- ۱) قالب‌بندی‌های مستقل: ابعاد دقیق + تغییر با یک کلیک ----------
            page.click('.tab-btn[data-tab=preview]')
            page.wait_for_timeout(400)
            for fmt_key, (w, h) in [('a4p', (794, 1123)), ('a4l', (1123, 794)), ('mobile', (432, 768))]:
                page.click('#formatSeg button[data-format="%s"]' % fmt_key)
                page.wait_for_timeout(350)
                d = page.evaluate("""() => {
                  const pg = document.querySelector('#docRoot .page');
                  const c = document.querySelector('#docRoot .rg-content');
                  return { fmt: document.getElementById('docRoot').dataset.format,
                           w: pg.offsetWidth, h: pg.offsetHeight,
                           mirror: state.settings.mobile === (document.getElementById('docRoot').dataset.format === 'mobile'),
                           over: c ? c.scrollWidth - c.clientWidth : 0 };
                }""")
                ok(d['fmt'] == fmt_key and (d['w'], d['h']) == (w, h),
                   'قالب‌بندی %s → %d×%d (دقیق)' % (fmt_key, w, h), str(d))
                ok(d['mirror'] and d['over'] <= 1, 'قالب‌بندی %s بدون سرریز افقی + mirror موبایل' % fmt_key)

            # ---------- ۲) سه موتور چیدمان مستقل ----------
            page.evaluate("()=>{state.settings.format='a4p'; renderDoc();}")
            products = make_products(8)
            page.evaluate('(n)=>{state.products=n; state.settings.format="a4p"; renderDoc();}', products)
            page.wait_for_timeout(300)
            for lay, probe in [
                ('table', "()=>({t: document.querySelectorAll('#docRoot .ptable').length, rows: document.querySelectorAll('#docRoot .ptable tbody tr').length})"),
                ('cards', "()=>({t: document.querySelectorAll('#docRoot .cards').length, c: document.querySelectorAll('#docRoot .pcard').length})"),
                ('editorial', "()=>({t: document.querySelectorAll('#docRoot .ed-block').length, hero: document.querySelectorAll('#docRoot .ed-hero').length, duo: document.querySelectorAll('#docRoot .ed-duo').length})"),
            ]:
                page.evaluate("(l)=>{state.settings.layout=l; renderDoc();}", lay)
                page.wait_for_timeout(250)
                r = page.evaluate(probe)
                cnt = page.evaluate("()=>({p:+document.getElementById('docRoot').dataset.count, e:+document.getElementById('docRoot').dataset.expected})")
                ok(r['t'] >= 1 and cnt['p'] == cnt['e'] == 8,
                   'چیدمان %s ساخته می‌شود و هر ۸ محصول جای می‌گیرند' % lay, str(r) + str(cnt))
            # جدول موبایل = ردیف کارتی تمام‌عرض (نه جدول فشرده)
            page.evaluate("()=>{state.settings.format='mobile'; state.settings.layout='table'; renderDoc();}")
            page.wait_for_timeout(250)
            ok(page.evaluate("()=>document.querySelectorAll('#docRoot .mrow').length") == 8,
               'جدول موبایل: ۸ ردیف کارتی تمام‌عرض')

            # ---------- ۳) رجیستری تم‌ها: ۱۳ تم تصویری، نام = نام فایل ----------
            page.evaluate("()=>{state.settings.format='a4p'; state.settings.layout='cards'; renderDoc();}")
            n_cards = page.locator('.tpl-card').count()
            ok(n_cards == 13, 'گالری: ۱۳ تم تصویری (نه کمتر، نه بیشتر)', n_cards)
            tpl_ids = page.evaluate("()=>Array.from(document.querySelectorAll('.tpl-card')).map(b=>b.dataset.tpl)")
            ok(set(tpl_ids) == set(THEMES) and len(set(tpl_ids)) == 13,
               'شناسهٔ هر ۱۳ تم دقیقاً مطابق Background/')
            ok(page.evaluate("()=>window.LGTemplates.get('nowruz').name") == 'نوروز',
               'نام تم = نام فایل تصویر (نوروز)')

            # هر ۱۳ تم انتخاب‌پذیر است: تصویر واقعی + پالت + بدون سرریز (مادهٔ ۲ و ۳)
            page.evaluate("(n)=>{state.products=n; renderDoc();}", make_products(8))
            for tpl in THEMES:
                page.locator('.tpl-card[data-tpl="%s"]' % tpl).click()
                page.wait_for_timeout(200)
                r = page.evaluate("""() => ({
                  tpl: document.getElementById('docRoot').dataset.tpl,
                  img: document.querySelectorAll('#docRoot .bg-layer img.bg-img').length,
                  over: (c=>c? c.scrollWidth-c.clientWidth:0)(document.querySelector('#docRoot .rg-content')),
                  count: +document.getElementById('docRoot').dataset.count,
                })""")
                ok(r['tpl'] == tpl and r['img'] >= 1 and r['over'] <= 1 and r['count'] == 8,
                   'تم %s: تصویر اصلی رندر شد (بدون سرریز)' % tpl, str(r))
            # دو تم تیره واقعاً تیره‌اند (متن روشن)
            page.locator('.tpl-card[data-tpl="black-friday"]').click()
            page.wait_for_timeout(250)
            ok(page.evaluate("()=>document.getElementById('docRoot').style.getPropertyValue('--pd-bg')").strip() == '#101014',
               'بلک فرایدی: زمینهٔ تیره اعمال شد')
            ok(page.evaluate("()=>window.LGTemplates.get('engineer-day').dark === true",),
               'روز مهندس تیره است')

            # هر ۱۳ تم همهٔ چیدمان‌ها را پشتیبانی می‌کنند → هیچ دکمهٔ چیدمانی غیرفعال نیست
            page.evaluate("()=>{renderPreviewControls();}")
            page.wait_for_timeout(200)
            ok(page.evaluate("()=>document.querySelectorAll('#layoutSeg button[disabled]').length") == 0,
               'هر تم هر سه چیدمان را دارد → دکمه‌ای غیرفعال نیست')

            # ---------- ۴) پس‌زمینه: تصویر اصلی تم ↔ تصویر سفارشی کاربر ----------
            page.evaluate("""()=>{
                  state.settings.template='nowruz';
                  state.settings.format='a4p';
                  state.settings.layout='cards';
                  state.settings.backgrounds={};
                  renderDoc();
                }""")
            page.wait_for_timeout(250)
            ok(page.evaluate("()=>document.querySelectorAll('#docRoot .bg-layer img.bg-img').length") >= 1,
               'تصویر اصلی تم به‌طور پیش‌فرض در لایهٔ پس‌زمینه است')
            ok(page.evaluate("()=>window.LGTemplates.themeBgOf('nowruz',state,'a4p').startsWith('data:image/jpeg;base64,')"),
               'themeBgOf تصویر تعبیه‌شدهٔ تم را برمی‌گرداند')
            # تصویر سفارشی کاربر بر تصویر اصلی اولویت دارد
            page.evaluate("""()=>{
                  state.settings.backgrounds = { nowruz: { a4p: '%s' } };
                  renderDoc();
                }""" % TINY_PNG)
            page.wait_for_timeout(250)
            ok(page.evaluate("()=>document.querySelectorAll('#docRoot .bg-layer img.bg-img').length") >= 1,
               'تصویر سفارشی کاربر جای تصویر اصلی را می‌گیرد')
            ok(page.evaluate("()=>window.LGTemplates.bgOf(state,'nowruz','a4l')") == '',
               'قالب‌بندی بدون تصویر سفارشی → تصویر اصلی تم (مستقل از a4p)')
            page.evaluate("()=>{state.settings.backgrounds={}; renderDoc();}")
            page.wait_for_timeout(200)
            ok(page.evaluate("()=>document.querySelectorAll('#docRoot .bg-layer img.bg-img').length") >= 1,
               'حذف تصویر سفارشی → بازگشت به تصویر اصلی تم')
            # مناطق امن: محتوا داخل ناحیهٔ خودش است
            r = page.evaluate("""() => {
                  const c = document.querySelector('#docRoot .page .rg-content');
                  const pg = document.querySelector('#docRoot .page');
                  return { inside: c.offsetLeft >= 0 && c.offsetLeft + c.offsetWidth <= pg.offsetWidth + 1 &&
                                  c.offsetTop + c.offsetHeight <= pg.offsetHeight + 1,
                           w: c.offsetWidth, pw: pg.offsetWidth };
                }""")
            ok(r['inside'] and r['w'] < r['pw'], 'مناطق امن: محتوا داخل صفحه و جدا از لبه‌ها')

            # ---------- ۵) شفافیت پس‌زمینه (مادهٔ ۴): فقط تصویر، نه متن ----------
            page.evaluate("""()=>{
                  LGThemeShared.setPath('a4p','bg.opacity',0.35);
                  renderDoc();
                }""")
            page.wait_for_timeout(700)
            d = page.evaluate("""() => ({
                  op: document.querySelector('#docRoot .bg-layer img.bg-img').style.opacity,
                  textOp: getComputedStyle(document.querySelector('#docRoot .ptable .t-now .now') || document.querySelector('#docRoot .hf-title')).opacity,
                  eff: LGThemeCfg.effective(state,'nowruz','a4p').bg.opacity,
                })""")
            ok(abs(float(d['op'] or 1) - 0.35) < 0.01 and d['eff'] == 0.35,
               'شفافیت ۳۵٪ فقط روی تصویر اعمال شد', str(d))
            ok(d['textOp'] == '1', 'متن/قیمت هرگز شفاف نمی‌شوند', str(d))
            # استقلال قالب‌بندی: تنظیم a4p روی موبایل اثر ندارد
            page.evaluate("()=>{renderDoc();}")
            page.wait_for_timeout(200)
            d2 = page.evaluate("()=>({m: LGThemeCfg.effective(state,'nowruz','mobile').bg.opacity, a: LGThemeCfg.effective(state,'nowruz','a4p').bg.opacity})")
            ok(d2['a'] == 0.35 and abs(d2['m'] - 1) < 0.001,
               'شفافیت هر قالب‌بندی مستقل ذخیره می‌شود', str(d2))

            # ---------- ۶) موقعیت/بزرگ‌نمایی پس‌زمینه + Cover/Contain (مادهٔ ۵) ----------
            page.evaluate("""()=>{
                  LGThemeCfg.setVal(state,'nowruz','a4p','bg.zoom',2);
                  LGThemeCfg.setVal(state,'nowruz','a4p','bg.fit','contain');
                  LGThemeCfg.setVal(state,'nowruz','a4p','bg.x',0.2);
                  LGThemeCfg.setVal(state,'nowruz','a4p','bg.y',0.8);
                  renderDoc();
                }""")
            page.wait_for_timeout(250)
            d = page.evaluate("""() => {
                  const img = document.querySelector('#docRoot .bg-layer img.bg-img');
                  return { fit: img.style.objectFit, pos: img.style.objectPosition, z: img.style.transform };
                }""")
            ok(d['fit'] == 'contain' and d['pos'].startswith('20%') and 'scale(2)' in (d['z'] or ''),
               'حالت/بزرگ‌نمایی/موقعیت تصویر (نسبی) اعمال شد', str(d))
            # بازگردانی این قالب‌بندی → همهٔ پیش‌فرض
            page.evaluate("""()=>{LGThemeCfg.resetFormat(state,'nowruz','a4p'); LGThemeShared.resetLayer('a4p'); renderDoc();}""")
            page.wait_for_timeout(500)
            d = page.evaluate("()=>LGThemeCfg.effective(state,'nowruz','a4p').bg")
            ok(d['opacity'] == 1 and d['zoom'] == 1 and d['fit'] == 'cover' and d['x'] == 0.5 and d['y'] == 0.5,
               'بازگردانی قالب‌بندی → پیش‌فرض تم', str(d))

            # ---------- ۷) درگ پس‌زمینه و بلوک محتوا روی پیش‌نمایش (مادهٔ ۵) ----------
            page.evaluate("""()=>{
                  LGThemeCfg.setVal(state,'nowruz','a4p','bg.zoom',3);   /* فضا برای درگ افقی/عمودی */
                  renderDoc();
                }""")
            page.wait_for_timeout(300)
            page.click('#dragSeg button[data-drag="bg"]')
            page.wait_for_timeout(150)
            # رویدادهای اشاره‌گر مستقیم روی خود صفحهٔ پیش‌نمایش (بدون وابستگی به اسکرول/نمای مرورگر)
            before = page.evaluate("()=>LGThemeCfg.effective(state,'nowruz','a4p').bg.x")
            page.evaluate("""() => {
                  const pg = document.querySelector('#docRoot .page');
                  const r = pg.getBoundingClientRect();
                  const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
                  pg.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0, clientX: cx, clientY: cy }));
                  document.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, clientX: cx - 40, clientY: cy }));
                  document.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, clientX: cx - 80, clientY: cy - 60 }));
                  document.dispatchEvent(new PointerEvent('pointerup', { bubbles: true }));
                }""")
            page.wait_for_timeout(500)
            after_x = page.evaluate("()=>LGThemeCfg.effective(state,'nowruz','a4p').bg.x")
            after_y = page.evaluate("()=>LGThemeCfg.effective(state,'nowruz','a4p').bg.y")
            ok(after_x > before, 'درگ پس‌زمینه: موقعیت افقی تصویر تغییر کرد (%s → %s)' % (before, after_x))
            ok(after_y > 0.5, 'درگ پس‌زمینه: موقعیت عمودی هم جابه‌جا شد', str(after_y))
            # درگ بلوک محتوا
            page.click('#dragSeg button[data-drag="content"]')
            page.wait_for_timeout(150)
            before_r = page.evaluate("()=>{const c=document.querySelector('#docRoot .rg-content'); return c.offsetLeft}")
            page.evaluate("""() => {
                  const pg = document.querySelector('#docRoot .page');
                  const r = pg.getBoundingClientRect();
                  const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
                  pg.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0, clientX: cx, clientY: cy }));
                  document.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, clientX: cx - 100, clientY: cy }));
                  document.dispatchEvent(new PointerEvent('pointerup', { bubbles: true }));
                }""")
            page.wait_for_timeout(500)
            after_r = page.evaluate("()=>{const c=document.querySelector('#docRoot .rg-content'); return c.offsetLeft}")
            reg = page.evaluate("()=>LGThemeCfg.effective(state,'nowruz','a4p').region")
            ok(after_r != before_r and reg and reg['x'] < 0.058,
               'درگ بلوک محتوا: منطقهٔ محتوا جابه‌جا شد (مختصات نسبی ذخیره شد)', '%s → %s | %s' % (before_r, after_r, reg))
            page.click('#dragSeg button[data-drag="off"]')
            page.evaluate("()=>{LGThemeCfg.resetFormat(state,'nowruz','a4p'); LGThemeShared.resetLayer('a4p'); renderDoc();}")

            # ---------- ۸) فونت‌ها: خانواده/اندازه/رنگ (مادهٔ ۶) ----------
            page.evaluate("""()=>{
                  LGThemeShared.setPath('a4p','fonts.family','shabnam');
                  LGThemeShared.setPath('a4p','fonts.title',1.4);
                  LGThemeShared.setPath('a4p','fonts.price',0.8);
                  LGThemeShared.setPath('a4p','fonts.colorPrice','#b91c1c');
                  LGThemeShared.setPath('a4p','fonts.lh',1.9);
                  renderDoc();
                }""")
            page.wait_for_timeout(700)
            d = page.evaluate("""() => {
                  const cs = getComputedStyle(document.querySelector('#docRoot .hf-title'));
                  const pr = document.querySelector('#docRoot .ptable') ? document.querySelector('#docRoot .t-now .now') : document.querySelector('#docRoot .pcard-price .now');
                  return { ff: document.getElementById('docRoot').style.getPropertyValue('--pfont'),
                           t: document.getElementById('docRoot').style.getPropertyValue('--fs-title'),
                           p: document.getElementById('docRoot').style.getPropertyValue('--fs-price'),
                           c: document.getElementById('docRoot').style.getPropertyValue('--fc-price'),
                           lh: document.getElementById('docRoot').style.getPropertyValue('--fs-price') ? getComputedStyle(document.querySelector('#docRoot .rg-content')).lineHeight : '' };
                }""")
            ok('Shabnam' in d['ff'], 'خانوادهٔ فونت کاربر (شبنم) اعمال شد', str(d))
            ok(abs(float(d['t']) - 1.4) < 0.001 and abs(float(d['p']) - 0.8) < 0.001,
               'اندازهٔ مستقل عنوان/قیمت', str(d))
            ok(d['c'].strip() == '#b91c1c', 'رنگ قیمت کاربر اعمال شد', str(d))
            page.evaluate("()=>{LGThemeCfg.resetFormat(state,'nowruz','a4p'); LGThemeShared.resetLayer('a4p'); renderDoc();}")

            # ---------- ۹) جدول: ستون‌ها/عرض/ظاهر (مادهٔ ۷) ----------
            page.evaluate("(n)=>{state.products=n; state.settings.format='a4p'; state.settings.layout='table'; renderDoc();}", make_products(6))
            page.wait_for_timeout(250)
            # ستون‌های صریح + عرض نسبی
            page.evaluate("""()=>{
                  LGThemeShared.setPath('a4p','table.cols',['idx','name','unit','price']);
                  LGThemeShared.setPath('a4p','table.widths',{ name: 3, unit: 1 });
                  renderDoc();
                }""")
            page.wait_for_timeout(700)
            d = page.evaluate("""() => {
                  const t = document.querySelector('#docRoot .ptable');
                  const heads = Array.from(t.querySelectorAll('thead th')).map(th=>th.className);
                  const colName = t.querySelector('colgroup col.c-name');
                  return { heads,
                           code: t.querySelectorAll('tbody .c-code').length,
                           war: t.querySelectorAll('tbody .c-war').length,
                           wName: colName ? colName.style.width : '' };
                }""")
            ok(len(d['heads']) == 4 and d['code'] == 0 and d['war'] == 0,
               'ستون‌های صریح کاربر: فقط ۴ ستون (کد/گارانتی حذف)', str(d))
            ok('50' in d['wName'] or '40' in d['wName'] or '%' in d['wName'],
               'عرض نسبی ستون محصول (×۳) اعمال شد', str(d))
            # zebra/خطوط عمودی/تراز/بریدن
            page.evaluate("""()=>{
                  LGThemeShared.setPath('a4p','surface.zebra',false);
                  LGThemeShared.setPath('a4p','surface.vlines',true);
                  LGThemeShared.setPath('a4p','table.alignH','center');
                  LGThemeShared.setPath('a4p','table.wrap','truncate');
                  renderDoc();
                }""")
            page.wait_for_timeout(700)
            d = page.evaluate("""() => ({
                  zebra: document.getElementById('docRoot').dataset.zebra,
                  vlines: document.getElementById('docRoot').dataset.vlines,
                  align: document.getElementById('docRoot').dataset.align,
                  wrap: document.getElementById('docRoot').dataset.wrap,
                  rowBg: getComputedStyle(document.querySelector('#docRoot .ptable tbody tr:nth-child(2)')).backgroundColor,
                  tdAlign: getComputedStyle(document.querySelector('#docRoot .ptable td')).textAlign,
                })""")
            ok(d['zebra'] == 'off' and d['rowBg'] in ('rgba(0, 0, 0, 0)', 'transparent'),
               'زدن zebra: سطرهای یک‌درمیان خاموش', str(d))
            ok(d['vlines'] == 'on', 'خطوط عمودی بین ستون‌ها روشن شد')
            ok(d['align'] == 'center' and d['tdAlign'] == 'center', 'تراز افقی وسط‌چین اعمال شد')
            ok(d['wrap'] == 'truncate', 'بریدن متن‌های طولانی با سه‌نقطه فعال شد')

            # ---------- ۱۰) قیمت: برجسته/قبل‌تخفیف/درصد/جداکننده (مادهٔ ۷) ----------
            page.evaluate("""()=>{
                  state.products = [{ id:'pd1', name:'محصول تخفیف‌دار', catId:'c1', price:800000, oldPrice:1000000,
                                     unit:'دستگاه', brand:'', warranty:'', available:true, desc:'', photo:'', code:'' }];
                  LGThemeCfg.resetFormat(state,'nowruz','a4p');
                  state.settings.layout='table'; renderDoc();
                }""")
            page.wait_for_timeout(500)
            for lay in ['table', 'cards', 'editorial']:
                page.evaluate("(l)=>{state.settings.format='a4p';state.settings.layout=l;renderDoc();}", lay)
                page.wait_for_timeout(200)
                r = page.evaluate("()=>({old: document.querySelectorAll('#docRoot .old').length, off: document.querySelectorAll('#docRoot .off-badge,#docRoot .toff,#docRoot .off2').length})")
                ok(r['old'] >= 1 and r['off'] >= 1, 'چیدمان %s: قیمت قبل + نشان ٪ تخفیف' % lay, str(r))
            # خاموش‌کردن قیمت قبل + جداکنندهٔ هزارگان (همهٔ چیدمان‌ها)
            page.evaluate("""()=>{
                  LGThemeShared.setPath('a4p','table.price.showOld',false);
                  LGThemeShared.setPath('a4p','table.price.showOff',false);
                  LGThemeShared.setPath('a4p','table.price.separator',false);
                  state.settings.layout='table'; renderDoc();
                }""")
            page.wait_for_timeout(700)
            d = page.evaluate("""() => ({
                  old: document.querySelectorAll('#docRoot .old').length,
                  off: document.querySelectorAll('#docRoot .toff,#docRoot .off2').length,
                  txt: document.querySelector('#docRoot .t-now .now').textContent,
                })""")
            ok(d['old'] == 0 and d['off'] == 0, 'قیمت قبل و درصد تخفیف خاموش شدند', str(d))
            ok('٬' not in d['txt'] and d['txt'].strip() == '۸۰۰۰۰۰',
               'جداکنندهٔ هزارگان خاموش: عدد ساده (بدون رقم‌های جداشده)', str(d))

            # ---------- ۱۱) تنظیمات محتوا (پیشرفته) ----------
            page.evaluate("(n)=>{LGThemeCfg.resetFormat(state,'nowruz','a4p'); LGThemeShared.resetLayer('a4p'); state.products=n; state.settings.layout='table'; renderDoc();}", make_products(6))
            page.wait_for_timeout(500)
            page.evaluate("()=>{state.settings.layout='cards'; state.settings.preview.showImages=false; renderDoc();}")
            page.wait_for_timeout(250)
            ok(page.evaluate("()=>document.querySelectorAll('#docRoot .pcard-img').length") == 0,
               'نمایش تصاویر خاموش → کارت متنی')
            page.evaluate("()=>{state.settings.preview.showCode=true; state.settings.layout='table'; renderDoc();}")
            page.wait_for_timeout(250)
            ok(page.evaluate("()=>document.querySelectorAll('#docRoot .ptable .c-code').length") >= 6,
               'نمایش کد کالا → ستون کد در جدول')
            page.evaluate("()=>{state.settings.preview.promo='تا پایان هفته ۱۰٪ تخفیف'; renderDoc();}")
            page.wait_for_timeout(250)
            ok(page.evaluate("()=>document.querySelectorAll('#docRoot .promo-chip').length") >= 1,
               'پیام تبلیغاتی در ناحیهٔ مخصوص')
            page.evaluate("()=>{state.settings.preview.fontScale=1.25; renderDoc();}")
            page.wait_for_timeout(250)
            ok(abs(float(page.evaluate("()=>document.getElementById('docRoot').style.getPropertyValue('--pfs')").replace('px', '').strip()) - 13.5 * 1.25) < 0.6,
               'اندازهٔ متن (fontScale) روی --pfs اعمال می‌شود')

            # ---------- ۱۲) صفحه‌بندی هوشمند: ۰/۱/۵/۲۰/۵۰ بدون جاافتادگی ----------
            for n in [0, 1, 5, 20, 50]:
                page.evaluate("(n)=>{state.products=n; state.settings.layout='table'; state.settings.format='a4p'; state.settings.preview.showImages=true; renderDoc();}", make_products(n))
                page.wait_for_timeout(250)
                d = page.evaluate("""() => ({
                  count: +document.getElementById('docRoot').dataset.count,
                  expected: +document.getElementById('docRoot').dataset.expected,
                  pages: +document.getElementById('docRoot').dataset.pages,
                  empty: Array.from(document.querySelectorAll('#docRoot .page')).filter(p => !p.querySelector('.rg-content *')).length,
                })""")
                ok(d['count'] == d['expected'] == n and d['pages'] >= 1 and d['empty'] == 0,
                   'صفحه‌بندی n=%d: %d محصول جای گرفت در %d صفحه بدون صفحهٔ خالی' % (n, d['count'], d['pages']), str(d))

            # نام‌های طولانی: بدون بریدن/سرریز (wrap مجاز؛ بیرون‌زدگی نه)
            page.evaluate("(n)=>{state.products=n; renderDoc();}", make_products(20))
            page.wait_for_timeout(300)
            over = page.evaluate("""() => Array.from(document.querySelectorAll('#docRoot .rg-content')).every(c => c.scrollWidth <= c.clientWidth + 1)""")
            ok(over, 'نام‌های ۹۵ نویسه‌ای: بدون بیرون‌زدگی از ناحیهٔ محتوا')

            # عنوان دسته یتیم نمی‌ماند (عنوان همراه اولین ردیفش است)
            orphan = page.evaluate("""() => {
                  const pages = document.querySelectorAll('#docRoot .page');
                  for (const p of pages) {
                    const last = Array.from(p.querySelectorAll('.rg-content > *')).pop();
                    if (last && last.classList.contains('cat-title')) return true;
                  }
                  return false;
                }""")
            ok(not orphan, 'عنوان دسته در انتهای صفحه یتیم نمی‌ماند')

            # ---------- ۱۳) ناوبری صفحات ----------
            page.evaluate("()=>{state.settings.format='a4p'; renderDoc();}")
            page.wait_for_timeout(250)
            pages = page.evaluate("()=>+document.getElementById('docRoot').dataset.pages")
            if pages >= 2:
                before = page.inner_text('#pgInd')
                page.click('#pgNext')
                page.wait_for_timeout(150)
                after = page.inner_text('#pgInd')
                ok(before != after, 'ناوبری: دکمهٔ بعدی صفحه را عوض می‌کند', '%s → %s' % (before, after))
                page.click('#pgPrev')
                page.wait_for_timeout(150)
                ok(page.inner_text('#pgInd') == before, 'ناوبری: دکمهٔ قبلی برمی‌گرداند')
            else:
                ok(False, '۵۰ محصول باید چند صفحه بسازد (pages=%d)' % pages)

            # ---------- ۱۴) استودیوی تم (مادهٔ ۹): پنل + اسلایدر + بازگردانی ----------
            page.evaluate("()=>{state.settings.format='a4p'; state.settings.template='yalda-night'; renderAll();}")
            page.wait_for_timeout(300)
            page.click('#advToggle')
            page.wait_for_timeout(200)
            ok(page.locator('#themeStudio .st-group').count() >= 6,
               'استودیوی تم: ۶ گروه تنظیم (پس‌زمینه/سطح/ساختار/قیمت/فونت/بلوک)')
            ok(page.locator('#themeStudio input[type=range]').count() >= 15,
               'کنترل‌های اسلایدر کافی در استودیو')
            # مقدار از UI تغییر می‌کند → موتور همان لحظه اعمال می‌کند
            page.fill('#themeStudio [data-path="bg.opacity"]', '0.42') if False else None
            page.eval_on_selector('#themeStudio [data-path="bg.opacity"]',
                                  "el => { el.value = 0.42; el.dispatchEvent(new Event('input', {bubbles:true})); }")
            page.wait_for_timeout(600)
            d = page.evaluate("""() => ({
                  eff: LGThemeCfg.effective(state,'yalda-night','a4p').bg.opacity,
                  img: document.querySelector('#docRoot .bg-layer img.bg-img').style.opacity,
                })""")
            ok(abs(d['eff'] - 0.42) < 0.001 and abs(float(d['img'] or 1) - 0.42) < 0.01,
               'اسلایدر استودیو → تغییر فوری در پیش‌نمایش (موتور واحد)', str(d))
            # دکمهٔ بازگردانی کل تم
            page.click('#themeStudio [data-st="reset-theme"]')
            page.wait_for_timeout(500)
            d = page.evaluate("()=>({u: !!state.settings.themeConfig['yalda-night'], eff: LGThemeCfg.effective(state,'yalda-night','a4p').bg.opacity})")
            ok(not d['u'] and abs(d['eff'] - 0.42) < 0.001,
               '(2.1.3 §۲) «بازگردانی جای تصویر این تم»: استثناها حذف شد؛ تنظیم اشتراکی اندازه باقی ماند', str(d))
            page.click('#themeStudio [data-st="reset-fmt"]')
            page.wait_for_timeout(400)
            page.click('#confirmBack .btn-ok', timeout=4000)
            page.wait_for_timeout(900)
            d2 = page.evaluate("()=>LGThemeCfg.effective(state,'yalda-night','a4p').bg.opacity")
            ok(d2 == 1, '(2.1.3 §۲) «بازگردانی تنظیمات این اندازه» → لایهٔ اشتراکی پاک شد', str(d2))

            # ---------- ۱۴-ب) فاصلهٔ مستقل افقی/عمودی کارت‌ها (فاز ۴ VISTORA §۱۲) ----------
            page.evaluate("()=>{state.settings.format='a4p'; state.settings.layout='cards'; renderAll();}")
            page.wait_for_timeout(300)
            ok(page.locator('#themeStudio [data-path="surface.cardGapH"]').count() == 1 and
               page.locator('#themeStudio [data-path="surface.cardGapV"]').count() == 1,
               'استودیو: دو اسلایدر مستقل فاصلهٔ افقی/عمودی کارت‌ها')
            g0 = page.evaluate("""() => {
                  const r = document.querySelector('#docRoot .cards');
                  const cs = getComputedStyle(r);
                  return { colGap: cs.columnGap, rowGap: cs.rowGap, per: r.style.getPropertyValue('--pcard-per') || (getComputedStyle(r).gridTemplateColumns.split(' ').length) };
                }""")
            ok(g0['colGap'] not in ('normal', '', '0px') and g0['rowGap'] not in ('normal', '', '0px'),
               'گرید کارت‌ها فاصلهٔ واقعی دارد (پیش‌فرض)', str(g0))
            # تغییر مستقل از UI → همان لحظه در DOM اعمال می‌شود
            page.eval_on_selector('#themeStudio [data-path="surface.cardGapH"]',
                                  "el => { el.value = 30; el.dispatchEvent(new Event('input', {bubbles:true})); }")
            page.eval_on_selector('#themeStudio [data-path="surface.cardGapV"]',
                                  "el => { el.value = 6; el.dispatchEvent(new Event('input', {bubbles:true})); }")
            page.wait_for_timeout(600)
            g1 = page.evaluate("""() => {
                  const r = document.querySelector('#docRoot .cards');
                  const cs = getComputedStyle(r);
                  return { eff: LGThemeCfg.effective(state, state.settings.template, 'a4p').surface,
                           colGap: cs.columnGap, rowGap: cs.rowGap };
                }""")
            ok(abs(g1['eff']['cardGapH'] - 30) < 0.001 and abs(g1['eff']['cardGapV'] - 6) < 0.001,
               'اسلایدرها → پیکربندی مؤثر مستقل H/V', str(g1['eff']))
            ok(abs(float(g1['colGap'].replace('px', '')) - 30) < 0.6 and
               abs(float(g1['rowGap'].replace('px', '')) - 6) < 0.6,
               'فاصلهٔ مستقل H/V همان لحظه در گرید پیش‌نمایش اعمال شد', str(g1))
            # استقلال از قالب‌بندی: a4l دست‌نخورده می‌ماند
            d = page.evaluate("()=>LGThemeCfg.effective(state, state.settings.template, 'a4l').surface.cardGapH")
            ok(abs(d - 14) < 0.001, 'قالب‌بندی دیگر (a4l) مستقل ماند = پیش‌فرض', str(d))

            # ---------- ۱۵) ماندگاری تنظیمات (persist → بارگذاری مجدد) ----------
            page.evaluate("""()=>{
                  state.settings.template='winter';
                  state.settings.format='a4l';
                  state.settings.layout='editorial';
                  LGThemeShared.setPath('a4l','bg.opacity',0.55);
                  LGThemeShared.setPath('a4l','surface.cardGapH',26);
                  LGThemeShared.setPath('a4l','surface.cardGapV',9);
                  persist();
                }""")
            page.wait_for_timeout(1200)  # debounce ذخیرهٔ سرور (state + لایهٔ اشتراکی)
            page.reload(wait_until='networkidle')
            page.wait_for_timeout(1200)
            r = page.evaluate("()=>({t: state.settings.template, f: state.settings.format, l: state.settings.layout, op: LGThemeCfg.effective(state,'winter','a4l').bg.opacity, gh: LGThemeCfg.effective(state,'winter','a4l').surface.cardGapH, gv: LGThemeCfg.effective(state,'winter','a4l').surface.cardGapV})")
            ok(r['t'] == 'winter' and r['f'] == 'a4l' and r['l'] == 'editorial' and abs(r['op'] - 0.55) < 0.001
               and abs(r['gh'] - 26) < 0.001 and abs(r['gv'] - 9) < 0.001,
               'تنظیمات تم/قالب‌بندی/چیدمان + فاصلهٔ H/V کارت‌ها ذخیره و بازیابی می‌شوند', str(r))

            # مهاجرت شناسهٔ قدیمی از URL: ?template=occasion-yalda → تم واقعی yalda-night
            page.goto(eng.base + '/?template=occasion-yalda&format=a4p&layout=table', wait_until='networkidle')
            page.wait_for_timeout(1500)
            r = page.evaluate("()=>({t: state.settings.template, f: state.settings.format, l: state.settings.layout})")
            ok(r['t'] == 'yalda-night' and r['f'] == 'a4p' and r['l'] == 'table',
               'مهاجرت URL: شناسهٔ قدیمی → تم جدید (داده هرگز گم نمی‌شود)', str(r))

            page.screenshot(path=str(OUT / 'engine-features-final.png'), full_page=False)

            # ---------- ۱۶) مهاجرت state قدیمی مرورگر (v1) → سرور ----------
            # (۳.۰) مسیر واقعی: دادهٔ قدیمی در localStorage مرورگر تازه →
            # پیشنهاد مهاجرت (offerMigration) → POST /api/migrate روی Data تازه
            print('\n== مهاجرت دادهٔ قدیمی مرورگر (v1) از مسیر واقعی ==')
            eng2 = Engine().start()
            try:
                eng2.setup_admin()
                eng2.api('PUT', '/api/ui-prefs', {'onboarding': True})
                lctx = open_ctx(b, eng2, viewport={'width': 1440, 'height': 950})
                # دادهٔ قدیمی پیش از اجرای اسکریپت اپ در localStorage مرورگر گذاشته می‌شود
                lctx.add_init_script(
                    "try{localStorage.setItem('pricelist_fa_v1', JSON.stringify(%s));}catch(e){}"
                    % json.dumps(LEGACY_V1, ensure_ascii=False))
                lp = lctx.new_page()
                lp.on('pageerror', lambda e: errors.append('legacy pageerror: ' + str(e)))
                lp.goto(eng2.base + '/?no-onboarding', wait_until='networkidle')
                lp.wait_for_selector('#confirmBack.open', timeout=20000)
                lp.click('#confirmBack .btn-ok')
                lp.wait_for_timeout(3000)
                d = lp.evaluate("()=>({fmt: state.settings.format, mob: state.settings.mobile, tpl: state.settings.template, name: state.company.name})")
                ok(d['fmt'] == 'mobile' and d['mob'] is True,
                   'مهاجرت state قدیمی: موبایل روشن → قالب‌بندی موبایل ۹:۱۶', str(d))
                ok(d['tpl'] == 'winter',
                   'مهاجرت state قدیمی: تم فصلی قدیمی → تم تصویری زمستان', str(d))
                ok(d['name'] == 'قدیمی', 'مهاجرت state قدیمی: دادهٔ شرکت از مرورگر به سرور رسید', str(d))
                # دادهٔ مهاجرت‌شده واقعاً روی سرور است (نه فقط در حافظهٔ صفحه)
                srv = eng2.state()
                ok(srv.get('state') and srv['state'].get('company', {}).get('name') == 'قدیمی',
                   'مهاجرت: state در پایگاه دادهٔ سرور ثبت شد (SQLite)')
                lctx.close()
            finally:
                eng2.stop()

            b.close()
    finally:
        eng.stop()

    print()
    print('نتیجهٔ تست ویژگی‌های موتور قالب: %d PASS / %d FAIL' % (passed, failed))
    if errors:
        print('خطاهای مرورگر:')
        for e in errors[:8]:
            print('  ', e[:250])
    if failed or errors:
        raise SystemExit(1)


if __name__ == '__main__':
    run()
