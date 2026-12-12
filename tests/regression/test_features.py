#!/usr/bin/env python3
"""تست ویژگی‌ها — موتور پیش‌نمایش حرفه‌ای (فاز Professional Preview Engine):
قالب‌بندی‌های مستقل (A4 عمودی/افقی، موبایل ۹:۱۶)، سه موتور چیدمان،
رجیستری ۲۰+۱ قالب، مناطق امن، پس‌زمینه‌های کاربر/جایگزین امن، صفحه‌بندی هوشمند،
تنظیمات محتوا و ناوبری صفحات.

اجرا (پیش‌نیاز: webroot روی :8099 — tests/run_all.sh خودش راه می‌اندازد):
    python3 tests/regression/test_features.py
"""
import os
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
URL = os.environ.get('LG_APP_URL', 'http://localhost:8099/app.html')
OUT = Path(os.environ.get('LG_TEST_OUT', REPO / '.testout'))
OUT.mkdir(parents=True, exist_ok=True)
errors = []

# دادهٔ نمونهٔ قابل‌تنظیم (بدون تزریق به رندرر واقعی — فقط state کاربر)
STATE_JS = """
localStorage.setItem('pricelist_fa_v1', JSON.stringify({
  v: 1,
  company: { name: 'کلینیک زیبایی آرام', tagline: 'واردات تجهیزات پزشکی', logo: '',
             phone: '021-12345678', mobile: '09121234567', email: 'info@arman.ir', website: '',
             instagram: '@arman', telegram: '', address: 'تهران، خیابان ولیعصر' },
  settings: { currency: 'toman', season: 'auto', layout: 'cards', style: 'modern',
              docTitle: 'لیست قیمت محصولات', mobile: false,
              template: 'modern-geometric', format: 'a4p', backgrounds: {},
              preview: { fontScale: 1, density: 1, contentPad: 1, showBrand: true, showWarranty: true,
                         showUnit: true, showCode: false, showImages: true, showDate: true,
                         currencyWord: true, promo: '' } },
  categories: [{ id: 'c1', name: 'لیزر و IPL' }, { id: 'c2', name: 'جوانسازی' }],
  products: [],
  meta: { seeded: '', demoDismissed: true },
}));
"""

TINY_PNG = ('data:image/png;base64,'
            'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKsMIQAAAABJRU5ErkJggg==')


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

    with sync_playwright() as p:
        b = p.chromium.launch()
        ctx = b.new_context(viewport={'width': 1440, 'height': 950}, accept_downloads=True)
        page = ctx.new_page()
        page.on('pageerror', lambda e: errors.append('pageerror: ' + str(e)))
        page.on('console', lambda m: errors.append('console: ' + m.text) if m.type == 'error' else None)

        page.goto(URL)
        page.evaluate(STATE_JS)
        page.reload()
        page.wait_for_timeout(1000)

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

        # ---------- ۳) رجیستری قالب‌ها: ۲۰ کاتالوگ + ۱ مرجع مجله‌ای ----------
        page.evaluate("()=>{state.settings.format='a4p'; state.settings.layout='cards'; renderDoc();}")
        n_cards = page.locator('.tpl-card').count()
        ok(n_cards == 21, 'گالری: ۲۱ قالب (۲۰ کاتالوگ + ۱ مجله‌ای مرجع)', n_cards)
        tpl_ids = page.evaluate("()=>Array.from(document.querySelectorAll('.tpl-card')).map(b=>b.dataset.tpl)")
        ok(len(set(tpl_ids)) == 21 and 'editorial-magazine' in tpl_ids, 'شناسه‌های قالب یکتا')

        # هر قالب انتخاب‌پذیر است و پالت خودش را اعمال می‌کند (بدون شکستن رندر)
        for tpl in ['classic-formal', 'editorial-magazine', 'luxury-gold', 'seasonal-spring', 'occasion-yalda']:
            page.locator('.tpl-card[data-tpl="%s"]' % tpl).click()
            page.wait_for_timeout(250)
            r = page.evaluate("""() => ({
              tpl: document.getElementById('docRoot').dataset.tpl,
              pd: document.getElementById('docRoot').style.getPropertyValue('--pd'),
              bg: document.querySelectorAll('#docRoot .bg-layer').length,
              over: (c=>c? c.scrollWidth-c.clientWidth:0)(document.querySelector('#docRoot .rg-content')),
              count: +document.getElementById('docRoot').dataset.count,
            })""")
            ok(r['tpl'] == tpl and r['bg'] >= 1 and r['over'] <= 1 and r['count'] == 8,
               'قالب %s اعمال شد (پالت/پس‌زمینه/بدون سرریز)' % tpl, str(r))
        # قالب تیره واقعاً تیره است
        page.locator('.tpl-card[data-tpl="luxury-gold"]').click()
        page.wait_for_timeout(250)
        ok(page.evaluate("()=>document.getElementById('docRoot').style.getPropertyValue('--pd-bg')").strip() == '#101014',
           'قالب لوکس مشکی: زمینهٔ تیره اعمال شد')

        # چیدمان پشتیبانی‌نشده روی قالب → سقوط امن به چیدمان ترجیحی (نه خطا)
        page.evaluate("""()=>{
          state.settings.template='minimal-white';
          state.settings.layout='editorial';
          renderDoc();
          renderPreviewControls();
        }""")
        page.wait_for_timeout(250)
        ok(page.evaluate("()=>document.getElementById('docRoot').dataset.layout") == 'table',
           'چیدمان ناموجود برای قالب → چیدمان ترجیحی (سقوط امن)')
        ok(page.evaluate("()=>document.querySelectorAll('#layoutSeg button[disabled]').length") >= 1,
           'دکمهٔ چیدمان ناموجود در رابط کاربری غیرفعال می‌شود')

        # ---------- ۴) پس‌زمینه‌ها: جایگزین امن ↔ دارایی کاربر ----------
        page.evaluate("""()=>{
          state.settings.template='modern-geometric';
          state.settings.format='a4p';
          state.settings.layout='cards';
          state.settings.backgrounds={};
          renderDoc();
        }""")
        page.wait_for_timeout(250)
        ok(page.evaluate("()=>document.querySelectorAll('#docRoot .bg-layer.fallback').length") >= 1,
           'پس‌زمینهٔ ناموجود → جایگزین امن (قالب نمی‌شکند)')
        page.evaluate("""()=>{
          state.settings.backgrounds = { 'modern-geometric': { a4p: '%s' } };
          renderDoc();
        }""" % TINY_PNG)
        page.wait_for_timeout(250)
        ok(page.evaluate("()=>document.querySelectorAll('#docRoot .bg-layer.user img').length") >= 1,
           'دارایی کاربر در لایهٔ پس‌زمینه قرار می‌گیرد')
        ok(page.evaluate("()=>window.LGTemplates.bgOf(state,'modern-geometric','a4l')") == '',
           'قالب‌بندی بدون پس‌زمینه → خالی (جایگزین امن)')
        # مناطق امن: محتوا داخل ناحیهٔ خودش است (content region موجود و مقید)
        r = page.evaluate("""() => {
          const c = document.querySelector('#docRoot .page .rg-content');
          const pg = document.querySelector('#docRoot .page');
          return { inside: c.offsetLeft >= 0 && c.offsetLeft + c.offsetWidth <= pg.offsetWidth + 1 &&
                          c.offsetTop + c.offsetHeight <= pg.offsetHeight + 1,
                   w: c.offsetWidth, pw: pg.offsetWidth };
        }""")
        ok(r['inside'] and r['w'] < r['pw'], 'مناطق امن: محتوا داخل صفحه و جدا از لبه‌ها')

        # ---------- ۵) تخفیف و قیمت ----------
        page.evaluate("""()=>{
          state.settings.backgrounds={};
          state.products = [{ id:'pd1', name:'محصول تخفیف‌دار', catId:'c1', price:800000, oldPrice:1000000,
                             unit:'دستگاه', brand:'', warranty:'', available:true, desc:'', photo:'', code:'' }];
          renderDoc();
        }""")
        for lay in ['table', 'cards', 'editorial']:
            page.evaluate("(l)=>{state.settings.format='a4p';state.settings.layout=l;renderDoc();}", lay)
            page.wait_for_timeout(200)
            r = page.evaluate("()=>({old: document.querySelectorAll('#docRoot .old').length, off: document.querySelectorAll('#docRoot .off-badge,#docRoot .toff,#docRoot .off2').length})")
            ok(r['old'] >= 1 and r['off'] >= 1, 'چیدمان %s: قیمت قبل + نشان ٪ تخفیف' % lay, str(r))

        # ---------- ۶) تنظیمات محتوا (پیشرفته) ----------
        page.evaluate("(n)=>{state.products=n; state.settings.layout='table'; renderDoc();}", make_products(6))
        page.wait_for_timeout(250)
        ok(page.evaluate("()=>document.querySelectorAll('#docRoot .pcard-img').length") == 0
           or page.evaluate("()=>state.settings.layout") != 'table', 'پیش‌شرط')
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

        # ---------- ۷) صفحه‌بندی هوشمند: ۰/۱/۵/۲۰/۵۰ بدون جاافتادگی ----------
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

        # ---------- ۸) ناوبری صفحات ----------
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
            ok(page.evaluate("()=>document.getElementById('pgNext').disabled") is False
               or pages == 1, 'ناوبری: وضعیت دکمه‌ها فعال')
        else:
            ok(False, '۵۰ محصول باید چند صفحه بسازد (pages=%d)' % pages)

        # ---------- ۹) ماندگاری تنظیمات (persist → بارگذاری مجدد) ----------
        page.evaluate("""()=>{
          state.settings.template='editorial-magazine';
          state.settings.format='a4l';
          state.settings.layout='editorial';
          persist();
        }""")
        page.wait_for_timeout(700)
        page.reload()
        page.wait_for_timeout(900)
        r = page.evaluate("()=>({t: state.settings.template, f: state.settings.format, l: state.settings.layout})")
        ok(r == {'t': 'editorial-magazine', 'f': 'a4l', 'l': 'editorial'},
           'تنظیمات قالب/قالب‌بندی/چیدمان ذخیره و بازیابی می‌شوند', str(r))

        # legacy: state قدیمی بدون format → mobile=true یعنی فرمت موبایل
        page.evaluate("""()=>{
          localStorage.setItem('pricelist_fa_v1', JSON.stringify({
            v: 1, company: { name: 'قدیمی' },
            settings: { currency: 'toman', season: 'auto', layout: 'cards', style: 'modern', docTitle: 'x', mobile: true },
            categories: [], products: [], meta: { seeded: '', demoDismissed: true },
          }));
        }""")
        page.reload()
        page.wait_for_timeout(900)
        ok(page.evaluate("()=>state.settings.format") == 'mobile' and page.evaluate("()=>state.settings.mobile") is True,
           'مهاجرت state قدیمی: موبایل روشن → قالب‌بندی موبایل ۹:۱۶')

        page.screenshot(path=str(OUT / 'engine-features-final.png'), full_page=False)
        b.close()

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
