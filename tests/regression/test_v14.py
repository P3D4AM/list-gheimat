#!/usr/bin/env python3
"""تست‌های پذیرش نسخهٔ v1.4.0 — طبق مأموریت «مرحلهٔ بعدی توسعه»:

A) پنل کناری «تنظیمات محتوا و استودیوی تم» (باز/بسته، پیش‌نمایش هم‌زمان، اسکرول مستقل، موبایل Drawer)
B) ناوبری صفحات: حداکثر ۲۰ شماره + بازهٔ قبلی/بعدی + اول/آخر + ورود مستقیم
   (بدون محدودکردن صفحات واقعی — خروجی PDF همهٔ صفحات را دارد)
C) دو فرمت موبایل مستقل: 9:19.5 (پیش‌فرض، 1440×3120) و 9:16 (1440×2560)
D) بندانگشتی واقعی هر ۱۳ تم در کاشی‌های گالری (بدون تصویر اشتباه/عمومی)
E) سناریوهای تم/لیست: پیش‌فرض فصلی لیست جدید + حفظ تم مناسبتی ذخیره‌شده
   + استقلال تنظیمات تم×قالب‌بندی + بازیابی پس از Restart
F) بازیابی از فایل پشتیبان JSON (مسیر واقعی restoreJSON)

اجرا (پیش‌نیاز: webroot روی :8099 — tests/run_all.sh خودش راه می‌اندازد):
    python3 tests/regression/test_v14.py
"""
import json
import os
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
URL = os.environ.get('LG_APP_URL', 'http://localhost:8099/app.html')
URL += '?no-onboarding'  # v1.5.0: آموزش اولین اجرا در تست‌ها باز نشود
OUT = Path(os.environ.get('LG_TEST_OUT', REPO / '.testout'))
OUT.mkdir(parents=True, exist_ok=True)
errors = []

# دادهٔ اولیهٔ مینیمال (بدون تزریق به رندرر — فقط state کاربر)
STATE_JS = """
localStorage.setItem('pricelist_fa_v1', JSON.stringify({
  v: 3,
  company: { name: 'کلینیک زیبایی آرام', tagline: 'واردات تجهیزات پزشکی', logo: '',
             phone: '021-12345678', mobile: '09121234567', email: 'i@arman.ir', website: '',
             instagram: '@arman', telegram: '', address: 'تهران' },
  settings: { currency: 'toman', layout: 'table', docTitle: 'لیست قیمت محصولات', mobile: false,
              template: 'nowruz', format: 'a4p', backgrounds: {}, themeConfig: {},
              preview: { fontScale: 1, density: 1, contentPad: 1, showBrand: true, showWarranty: true,
                         showUnit: true, showCode: false, showImages: true, showDate: true,
                         currencyWord: true, promo: '' } },
  categories: [{ id: 'c1', name: 'دسته یک' }, { id: 'c2', name: 'دسته دو' }],
  products: [],
  meta: { seeded: '', demoDismissed: true },
}));
"""

THEMES = ['black-friday', 'spring', 'summer', 'discount-festival', 'ramadan',
          'women-day', 'teacher-day', 'engineer-day', 'winter', 'yalda-night',
          'nowruz', 'valentine', 'autumn']


def make_products(n, long_name=False):
    prods = []
    for i in range(n):
        prods.append({
            'id': 'p%d' % i,
            'name': ('دستگاه لیزر دیود سه‌موج با خنک‌کاری پیشرفته ' + 'ط' * 70) if (long_name and i == 1)
                    else 'محصول شمارهٔ %d' % (i + 1),
            'catId': 'c1' if i % 2 == 0 else 'c2',
            'price': 100000 * (i + 1),
            'oldPrice': None,
            'unit': 'دستگاه', 'brand': 'UltraLift', 'warranty': '۱۸ ماه',
            'available': i != 3,
            'desc': 'توضیح کوتاه تستی',
            'photo': '', 'code': 'SKU-%04d' % i,
        })
    return prods


PROD_JS = json.dumps(make_products(110))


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
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(400)

        # ================= A) پنل کناری =================
        print('\n== A) پنل کناری «تنظیمات محتوا و استودیوی تم» ==')
        page.evaluate("(n)=>{state.products=n; state.settings.format='a4p'; state.settings.layout='table'; renderAll();}", json.loads(PROD_JS))
        page.wait_for_timeout(400)
        ok(not page.evaluate("()=>document.body.classList.contains('panel-open')"), 'پنل در شروع بسته است')
        page.click('#advToggle')
        page.wait_for_timeout(450)
        d = page.evaluate("""() => {
          const pn = document.getElementById('studioPanel');
          const bd = document.getElementById('panelBackdrop');
          const wrap = document.getElementById('docWrap');
          const pg = document.querySelector('#docRoot .page');
          const pnBox = pn.getBoundingClientRect();
          const pgBox = pg ? pg.getBoundingClientRect() : null;
          const st = getComputedStyle(pn);
          return {
            open: document.body.classList.contains('panel-open'),
            visible: st.visibility === 'visible' && st.transform === 'none',
            backdrop: !bd.hidden && bd.classList.contains('show'),
            hasContent: pn.querySelector('#advBody') !== null && pn.querySelector('#themeStudio .st-group') !== null,
            previewVisible: !!pgBox && pgBox.width > 100 && pgBox.right <= pnBox.left + 40,
            previewNotHidden: getComputedStyle(wrap).visibility !== 'hidden',
            wrapShrunk: wrap.getBoundingClientRect().right <= pnBox.left + 40,
            bodyScrollable: document.documentElement.scrollHeight > window.innerHeight,
          };
        }""")
        ok(d['open'] and d['visible'], 'پنل باز شد (کشویی + کلاس panel-open)', d)
        ok(d['hasContent'], 'پنل شامل تنظیمات محتوا و استودیوی تم است', d)
        ok(d['previewVisible'] and d['previewNotHidden'], 'پیش‌نمایش هم‌زمان کنار پنل دیده می‌شود (نه مخفی/جابه‌جا به پایین)', d)
        ok(d['wrapShrunk'], 'فضای پیش‌نمایش متناسب با فضای باقی‌مانده تنظیم شد (docWrap زیر پنل نمی‌رود)', d)
        # اسکرول مستقل پنل — اسکرول پنل صفحه را جابه‌جا نمی‌کند
        d2 = page.evaluate("""() => {
          const body = document.querySelector('#studioPanel .sp-body');
          const before = window.scrollY;
          body.scrollTop = 300;
          return { scrolled: body.scrollTop, before: before, after: window.scrollY,
                   canScroll: body.scrollHeight > body.clientHeight };
        }""")
        ok(d2['canScroll'] and d2['scrolled'] > 0 and d2['before'] == d2['after'],
           'اسکرول پنل مستقل است (جابه‌جایی کل صفحه رخ نمی‌دهد)', d2)
        # بستن واضح
        page.click('#panelClose')
        page.wait_for_timeout(350)
        ok(not page.evaluate("()=>document.body.classList.contains('panel-open')"), 'دکمهٔ بستن پنل را می‌بندد')
        # اسکرول پنل باز مانده (state در localStorage)
        ok(page.evaluate("()=>localStorage.getItem('lg_studio_panel_v1')") == '0', 'وضعیت بسته در localStorage ثبت شد')

        # رفتار موبایل: Drawer تمام‌عرض + بستن با پس‌زمینه + کنترل روی پیش‌نمایش نمی‌افتد
        mob = b.new_context(viewport={'width': 390, 'height': 780}, is_mobile=True, has_touch=True)
        mp = mob.new_page()
        mp.on('pageerror', lambda e: errors.append('mobile pageerror: ' + str(e)))
        mp.goto(URL)
        mp.evaluate(STATE_JS)
        mp.reload()
        mp.wait_for_timeout(900)
        mp.click('.tab-btn[data-tab=preview]')
        mp.wait_for_timeout(350)
        mp.click('#advToggle')
        mp.wait_for_timeout(400)
        dm = mp.evaluate("""() => {
          const pn = document.getElementById('studioPanel').getBoundingClientRect();
          const bd = document.getElementById('panelBackdrop');
          const closeBtn = document.getElementById('panelClose');
          const cs = getComputedStyle(document.getElementById('panelClose'));
          return { wide: pn.width >= window.innerWidth * 0.9, backdrop: !bd.hidden,
                   closeVisible: closeBtn.offsetWidth > 0 && closeBtn.offsetHeight > 0 && cs.visibility !== 'hidden' };
        }""")
        ok(dm['wide'] and dm['backdrop'] and dm['closeVisible'],
           'موبایل: پنل Drawer تقریباً تمام‌عرض + پس‌زمینهٔ بستن + دکمهٔ بستن واضح', dm)
        # کلیک روی نوار تیرهٔ سمت چپ (خارج پنل) می‌بندد — ساده و واضح
        mp.click('#panelBackdrop', position={'x': 8, 'y': 300})
        mp.wait_for_timeout(350)
        ok(not mp.evaluate("()=>document.body.classList.contains('panel-open')"),
           'موبایل: ضربه روی نوار پس‌زمینه (خارج پنل) آن را می‌بندد')
        mob.close()

        # ================= B) ناوبری صفحات — حداکثر ۲۰ شماره =================
        print('\n== B) ناوبری صفحات (حداکثر ۲۰ شماره؛ صفحات واقعی کامل) ==')
        # موبایل 9:19.5 جدولی: هر ردیف کارتی → سند چندصفحه‌ای واقعی (>20 صفحه)
        page.evaluate("""(n) => {
          state.products = n;
          state.settings.format = 'mobile95';
          state.settings.layout = 'table';
          state.settings.template = 'nowruz';
          renderAll();
        }""", json.loads(PROD_JS))
        page.wait_for_timeout(900)
        total = page.evaluate("()=>+document.getElementById('docRoot').dataset.pages")
        placed = page.evaluate("()=>({p:+document.getElementById('docRoot').dataset.count, e:+document.getElementById('docRoot').dataset.expected})")
        ok(total > 20 and placed['p'] == placed['e'] == 110,
           'سند ۱۱۰ محصولی در موبایل 9:19.5 همهٔ صفحات را ساخت (%d صفحه) — بدون حذف' % total, str(placed) + ' pages=' + str(total))
        d = page.evaluate("""() => ({
          nums: document.querySelectorAll('#pgNums .pg-num').length,
          active: document.querySelector('#pgNums .pg-num.active') ? document.querySelector('#pgNums .pg-num.active').dataset.pg : null,
          rangePrev: !document.getElementById('pgRangePrev').hidden,
          rangeNext: !document.getElementById('pgRangeNext').hidden,
          first: !document.getElementById('pgFirst').hidden, last: !document.getElementById('pgLast').hidden,
          goto: !document.getElementById('pgGoto').hidden,
          ind: document.getElementById('pgInd').textContent,
        })""")
        ok(d['nums'] <= 20 and d['nums'] >= 1, 'حداکثر ۲۰ شماره هم‌زمان نمایش داده می‌شود (%d)' % d['nums'], d)
        ok(d['active'] == '1', 'صفحهٔ فعال مشخص است (دکمهٔ ۱ روشن)', d)
        ok(d['rangeNext'] and d['first'] and d['last'] and d['goto'], 'بازهٔ بعدی + اول/آخر + ورود مستقیم موجودند', d)
        ok(d['rangePrev'] is False, 'در بازهٔ اول، «قبلی» پنهان است', d)
        # بازهٔ بعدی: شماره‌ها به‌روز می‌شوند ولی صفحهٔ فعال حفظ می‌شود
        # (پنجره تا آخر پر می‌شود: برای ۲۸ صفحه بازهٔ دوم = ۹..۲۸)
        page.click('#pgRangeNext')
        page.wait_for_timeout(250)
        d = page.evaluate("""() => ({
          nums: document.querySelectorAll('#pgNums .pg-num').length,
          firstNum: +document.querySelector('#pgNums .pg-num').dataset.pg,
          lastNum: +document.querySelector('#pgNums .pg-num:last-child').dataset.pg,
          rangeNextLeft: !document.getElementById('pgRangeNext').hidden,
          ind: document.getElementById('pgInd').textContent,
          total: +document.getElementById('docRoot').dataset.pages,
        })""")
        ok(d['firstNum'] > 1 and d['lastNum'] == d['total'] and d['nums'] <= 20,
           'عبور از مرز: بازهٔ ۲۰تایی به‌روز شد (بازهٔ دوم %d..%d از %d؛ بازه‌ها تا آخر)' % (d['firstNum'], d['lastNum'], d['total']), d)
        ok('۱' in d['ind'] and 'از' in d['ind'], 'شمارهٔ صفحهٔ فعلی هنگام جابه‌جایی بازه حفظ شد (همان صفحهٔ ۱)', d)
        page.click('#pgRangePrev')
        page.wait_for_timeout(250)
        ok(page.evaluate("()=>document.querySelector('#pgNums .pg-num').dataset.pg") == '1', 'بازگشت به بازهٔ اول')
        # کلیک روی شمارهٔ ۵ + ورود مستقیم با رقم فارسی
        page.click('#pgNums .pg-num[data-pg="5"]')
        page.wait_for_timeout(250)
        ok('۵' in page.inner_text('#pgInd'), 'کلیک روی شماره → صفحهٔ فعال عوض شد')
        page.fill('#pgGoto', '۲۵')
        page.press('#pgGoto', 'Enter')
        page.wait_for_timeout(350)
        ok('۲۵' in page.inner_text('#pgInd'), 'ورود مستقیم با رقم فارسی (۲۵) کار می‌کند', page.inner_text('#pgInd'))
        # اول/آخر
        page.click('#pgLast')
        page.wait_for_timeout(350)
        ok(page.evaluate("()=>activePageIdx") == total,
           'دکمهٔ آخرین صفحه → صفحهٔ %d (تعداد واقعی صفحات محدود نشد)' % total,
           page.inner_text('#pgInd'))
        page.click('#pgFirst')
        page.wait_for_timeout(350)
        ok(page.evaluate("()=>activePageIdx") == 1, 'دکمهٔ اولین صفحه → صفحهٔ ۱')

        # ================= C) دو فرمت موبایل مستقل =================
        print('\n== C) فرمت‌های موبایل 9:19.5 و 9:16 (مستقل) ==')
        for fmt_key, (w, h) in [('mobile95', (432, 936)), ('mobile', (432, 768))]:
            page.click('#formatSeg button[data-format="%s"]' % fmt_key)
            page.wait_for_timeout(400)
            d = page.evaluate("""(fk) => {
              const pg = document.querySelector('#docRoot .page');
              const c = document.querySelector('#docRoot .rg-content');
              return { fk: document.getElementById('docRoot').dataset.format,
                       w: pg.offsetWidth, h: pg.offsetHeight,
                       mirror: state.settings.mobile === true,
                       fmt: state.settings.format,
                       over: c ? c.scrollWidth - c.clientWidth : 0,
                       mrows: document.querySelectorAll('#docRoot .mrow').length };
            }""", fmt_key)
            ratio = d['h'] / d['w']
            expect = 19.5 / 9 if fmt_key == 'mobile95' else 16 / 9
            ok(d['fmt'] == fmt_key and (d['w'], d['h']) == (w, h),
               'قالب‌بندی %s → %d×%d دقیق' % (fmt_key, w, h), str(d))
            ok(abs(ratio - expect) < 0.01, '%s: نسبت تصویر دقیق (%.4f ≈ %.4f) بدون کشیدگی' % (fmt_key, ratio, expect))
            ok(d['mirror'] and d['over'] <= 1 and d['mrows'] > 0,
               '%s: mirror موبایل + جدول کارتی تمام‌عرض + بدون سرریز' % fmt_key)
        # استقلال تنظیمات دو فرمت موبایل (تغییر 9:19.5 روی 9:16 اثر ندارد و برعکس)
        page.evaluate("""() => {
          LGThemeShared.setPath('mobile95', 'bg.opacity', 0.31);
          LGThemeShared.setPath('mobile', 'bg.opacity', 0.83);
        }""")
        page.wait_for_timeout(300)
        d = page.evaluate("""() => ({
          m95: LGThemeCfg.effective(state, 'nowruz', 'mobile95').bg.opacity,
          m16: LGThemeCfg.effective(state, 'nowruz', 'mobile').bg.opacity,
          a4p: LGThemeCfg.effective(state, 'nowruz', 'a4p').bg.opacity,
        })""")
        ok(d['m95'] == 0.31 and d['m16'] == 0.83 and d['a4p'] == 1,
           'استقلال کامل: تنظیم 9:19.5 روی 9:16 و A4 اثر ندارد (و برعکس)', str(d))
        # اعمال بصری همان مقدار در صفحهٔ رندرشده
        page.evaluate("()=>{state.settings.format='mobile95'; renderDoc();}")
        page.wait_for_timeout(400)
        d = page.evaluate("()=>({op: document.querySelector('#docRoot .bg-layer img.bg-img').style.opacity})")
        ok(abs(float(d['op']) - 0.31) < 0.001, 'پیش‌نمایش 9:19.5 شفافیت مخصوص خودش را اعمال می‌کند', d)
        # قاعدهٔ چاپ به میلی‌متر واقعی فرمت
        page.evaluate("()=>{renderDoc();}")
        page.wait_for_timeout(300)
        rule = page.evaluate("()=>document.getElementById('printPageRule').textContent")
        ok('114.3' in rule and '247.65' in rule, 'قاعدهٔ چاپ موبایل 9:19.5 = 114.3mm×247.65mm', rule)

        # ================= D) بندانگشتی واقعی ۱۳ تم =================
        print('\n== D) گالری: بندانگشتی واقعی هر ۱۳ تم ==')
        d = page.evaluate("""() => {
          const cards = Array.from(document.querySelectorAll('.tpl-card'));
          return cards.map(c => {
            const th = c.querySelector('.tpl-thumb');
            const bg = th.style.backgroundImage || '';
            const r = th.getBoundingClientRect();
            return { tpl: c.dataset.tpl, name: c.querySelector('.tpl-name').textContent.trim(),
                     real: bg.indexOf('data:image/jpeg;base64,') >= 0,
                     rendered: r.width >= 100 && r.height >= 60 && getComputedStyle(th).display !== 'inline',
                     url: bg.slice(0, 60) };
          });
        }""")
        ok(len(d) == 13, 'گالری ۱۳ کاشی تم دارد', len(d))
        ok(all(x['real'] for x in d), 'هر کاشی تصویر واقعی JPEG (از خودِ Background/) دارد — نه گرادیان جایگزین',
           [x['tpl'] for x in d if not x['real']])
        ok(all(x['rendered'] for x in d),
           'بندانگشتی هر کاشی واقعاً «رندر» می‌شود (عرض/ارتفاع > 0 — بگ قدیمی span خطی برنمی‌گردد)',
           [x['tpl'] for x in d if not x['rendered']])
        urls = page.evaluate("""() => Array.from(document.querySelectorAll('.tpl-card .tpl-thumb'))
              .map(t => t.style.backgroundImage)""")
        ok(len(set(urls)) == 13, 'هر ۱۳ تصویر یکتاست — هیچ دو تمی تصویر یکسان/جاگذاری‌شده ندارند', len(set(urls)))
        match = page.evaluate("""() => {
          return Array.from(document.querySelectorAll('.tpl-card')).every(c => {
            const th = c.querySelector('.tpl-thumb');
            return th.style.backgroundImage.indexOf(window.LGTemplates.thumbOf(c.dataset.tpl).slice(0, 48)) >= 0;
          });
        }""")
        ok(match, 'تصویر هر کاشی دقیقاً با هویت همان تم مطابقت دارد (thumbOf)')
        active = page.evaluate("()=>document.querySelector('.tpl-card.active') ? document.querySelector('.tpl-card.active').dataset.tpl : null")
        ok(active == 'nowruz', 'انتخاب فعال از نظر بصری مشخص است', active)

        # ================= E) تم پیش‌فرض فصلی + حفظ تنظیمات هر لیست =================
        print('\n== E) تم فصلی هوشمند + حفظ تم مناسبتی + استقلال قالب‌بندی‌ها ==')
        # ۱) لیست جدید → فصل جاری + موبایل 9:19.5
        d = page.evaluate("""() => {
          const fresh = blankState();
          return { tpl: fresh.settings.template, fmt: fresh.settings.format,
                   expected: PriceUtils.seasonalTemplateId(window.LGTemplates.get) };
        }""")
        ok(d['tpl'] == d['expected'] and d['fmt'] == 'mobile95',
           'لیست جدید: تم فصل جاری (%s) + فرمت پیش‌فرض موبایل 9:19.5' % d['expected'], d)
        # ۲) انتخاب تم مناسبتی (شب یلدا) در زمستان → فقط همین لیست
        page.evaluate("""() => {
          state = blankState();
          state.settings.template = 'yalda-night';
          state.settings.format = 'a4p';
          LGThemeShared.setPath('a4p', 'bg.opacity', 0.44);
          renderAll();
          persist();
        }""")
        page.wait_for_timeout(700)
        # ۳) Restart: باز کردن مجدد → همان تم مناسبتی (نه تم زمستانی)
        page.reload()
        page.wait_for_timeout(1000)
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(400)
        d = page.evaluate("""() => ({ t: state.settings.template,
                                      op: LGThemeCfg.effective(state, 'yalda-night', 'a4p').bg.opacity })""")
        ok(d['t'] == 'yalda-night' and abs(d['op'] - 0.44) < 0.001,
           'باز کردن مجدد: لیست با همان تم شب یلدا و همان تنظیمات بازیابی شد (نه تم فصل)', d)
        # ۴) تغییر تم فصل جاری با انتخاب کاربر بازیابی نمی‌شود: لیست بعدی دوباره فصلی است
        d = page.evaluate("""() => {
          const fresh = blankState();
          return { fresh: fresh.settings.template, cur: state.settings.template };
        }""")
        ok(d['fresh'] == page.evaluate("()=>PriceUtils.seasonalTemplateId(window.LGTemplates.get)") and d['cur'] == 'yalda-night',
           'انتخاب مناسبتی پیش‌فرض فصلی را خراب نمی‌کند: لیست جدید دوباره فصلی است', d)
        # ۵) استقلال تم‌ها: تغییر یلدا روی زمستان اثری ندارد
        d = page.evaluate("""() => {
          LGThemeShared.setPath('a4p', 'bg.opacity', 0.77);
          return { yalda: LGThemeCfg.effective(state, 'yalda-night', 'a4p').bg.opacity,
                   winter: LGThemeCfg.effective(state, 'winter', 'a4p').bg.opacity,
                   a4l: LGThemeCfg.effective(state, 'winter', 'a4l').bg.opacity,
                   winterM95: LGThemeCfg.effective(state, 'winter', 'mobile95').surface.fillAlpha };
        }""")
        ok(d['yalda'] == 0.77 and d['winter'] == 0.77 and d['a4l'] == 1,
           '(2.1.3 §۲) تم هم‌اندازه (زمستان) همان تنظیم اشتراکی را می‌گیرد؛ اندازهٔ دیگر مستقل', d)
        # ۶) استقلال قالب‌بندی‌ها در یک تم (A4 عمودی/افقی/موبایل‌ها)
        d = page.evaluate("""() => {
          LGThemeCfg.setVal(state, 'winter', 'a4p', 'bg.zoom', 1.6);
          return { a4p: LGThemeCfg.effective(state, 'winter', 'a4p').bg.zoom,
                   a4l: LGThemeCfg.effective(state, 'winter', 'a4l').bg.zoom,
                   m95: LGThemeCfg.effective(state, 'winter', 'mobile95').bg.zoom,
                   m16: LGThemeCfg.effective(state, 'winter', 'mobile').bg.zoom };
        }""")
        ok(d['a4p'] == 1.6 and d['a4l'] == 1 and d['m95'] == 1 and d['m16'] == 1,
           'تغییر A4 عمودی: A4 افقی و هر دو موبایل مستقل ماندند', str(d))
        # ۷) چهار اسلات پس‌زمینهٔ سفارشی در استودیو (برای ۴ قالب‌بندی)
        page.click('#advToggle')
        page.wait_for_timeout(400)
        n_slots = page.evaluate("()=>document.querySelectorAll('#bgSlots .bg-slot').length")
        ok(n_slots == 4, 'استودیو برای هر ۴ قالب‌بندی اسلات پس‌زمینهٔ مستقل دارد', n_slots)
        page.click('#panelClose')
        page.wait_for_timeout(250)

        # ================= F) بازیابی از فایل پشتیبان JSON =================
        print('\n== F) بازیابی از فایل پشتیبان (restoreJSON) ==')
        backup = {
            'app': 'pricelist-fa', 'v': 1, 'exportedAt': '2026-12-13T10:00:00+03:30',
            'state': {
                'v': 3,
                'company': {'name': 'شرکت بازیابی', 'logo': '', 'tagline': '', 'phone': '021', 'mobile': '',
                            'email': '', 'website': '', 'instagram': '', 'telegram': '', 'address': ''},
                'settings': {'currency': 'toman', 'layout': 'editorial', 'docTitle': 'عنوان بازیابی',
                             'mobile': True, 'template': 'ramadan', 'format': 'mobile95',
                             'backgrounds': {}, 'themeConfig': {'ramadan': {'a4p': {'bg': {'opacity': 0.63}}}},
                             'preview': {}},
                'categories': [{'id': 'c1', 'name': 'دسته بازیابی'}],
                'products': [{'id': 'p1', 'name': 'کالای بازیابی‌شده', 'catId': 'c1', 'price': 500000}],
                'meta': {'seeded': '', 'demoDismissed': True},
            },
        }
        fpath = OUT / 'v14-restore.json'
        fpath.write_text(json.dumps(backup, ensure_ascii=False), encoding='utf-8')
        page.set_input_files('#restoreFile', str(fpath))
        page.wait_for_timeout(400)
        page.click('#confirmBack .btn-ok')
        page.wait_for_timeout(800)
        d = page.evaluate("""() => ({
          name: state.company.name, prod: state.products.length,
          tpl: state.settings.template, fmt: state.settings.format, lay: state.settings.layout,
          op: LGThemeCfg.effective(state, 'ramadan', 'a4p').bg.opacity,
        })""")
        ok(d['name'] == 'شرکت بازیابی' and d['prod'] == 1 and d['tpl'] == 'ramadan' and d['fmt'] == 'mobile95',
           'بازیابی کامل: شرکت/محصول/تم رمضان/فرمت 9:19.5 همه برگشتند', d)
        ok(abs(d['op'] - 0.63) < 0.001 and d['lay'] == 'editorial',
           'بازیابی: تنظیم اختصاصی تم + چیدمان هم دقیق برگشت', d)

        page.screenshot(path=str(OUT / 'v14-final.png'), full_page=False)
        b.close()

    print()
    print('نتیجهٔ تست‌های پذیرش v1.4.0: %d PASS / %d FAIL' % (passed, failed))
    if errors:
        print('خطاهای مرورگر:')
        for e in errors[:8]:
            print('  ', e[:250])
    if failed or errors:
        raise SystemExit(1)


if __name__ == '__main__':
    run()
