#!/usr/bin/env python3
"""§۱۰ مأموریت — بررسی بصری واقعی v1.4.0 با اسکرین‌شات از مرورگر.

۸ منظر الزامی:
  1) پیش‌نمایش با پنل کناری باز     2) پیش‌نمایش با پنل بسته
  3) تنظیمات پس‌زمینه (بدون هم‌پوشانی) 4) گالری ۱۳ تم
  5) فرمت موبایل 9:16              6) فرمت موبایل 9:19.5
  7) صفحه‌بندی بیش از ۲۰ صفحه        8) تم مناسبتی و تم فصلی
همچنین چک مکانیکی هم‌پوشانی/خروج از محدوده برای همهٔ کنترل‌های تنظیمات پس‌زمینه.
"""
import json
import os
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
URL = os.environ.get('LG_APP_URL', 'http://localhost:8099/app.html')
URL += '?no-onboarding'  # v1.5.0: آموزش اولین اجرا در تست‌ها باز نشود
OUT = Path(REPO / '.testout' / 'v14-shots')
OUT.mkdir(parents=True, exist_ok=True)

STATE_JS = """
localStorage.setItem('pricelist_fa_v1', JSON.stringify({
  v: 3,
  company: { name: 'کلینیک زیبایی آرام', tagline: 'واردات تجهیزات پزشکی', logo: '', phone: '021-12345678',
             mobile: '09121234567', email: 'i@arman.ir', website: '', instagram: '@arman', telegram: '', address: 'تهران' },
  settings: { currency: 'toman', layout: 'table', docTitle: 'لیست قیمت محصولات', mobile: false,
              template: 'nowruz', format: 'a4p', backgrounds: {}, themeConfig: {},
              preview: { fontScale: 1, density: 1, contentPad: 1, showBrand: true, showWarranty: true,
                         showUnit: true, showCode: false, showImages: true, showDate: true, currencyWord: true, promo: 'آخرین به‌روزرسانی قیمت‌ها' } },
  categories: [{ id: 'c1', name: 'لیزر و IPL' }, { id: 'c2', name: 'جوانسازی' }],
  products: [],
  meta: { seeded: '', demoDismissed: true },
}));
"""

PRODUCTS = json.dumps([
    {'id': 'p%d' % i, 'name': 'دستگاه زیبایی مدل %d' % (i + 1), 'catId': 'c1' if i % 2 else 'c2',
     'price': 100000 * (i + 1), 'oldPrice': 125000 * (i + 1) if i % 3 == 0 else None,
     'unit': 'دستگاه', 'brand': 'UltraLift', 'warranty': '۱۸ ماه', 'available': i != 4,
     'desc': 'توضیح کوتاه', 'photo': '', 'code': 'SKU-%03d' % i}
    for i in range(24)
])


def run():
    with sync_playwright() as p:
        b = p.chromium.launch()
        ctx = b.new_context(viewport={'width': 1440, 'height': 900})
        page = ctx.new_page()
        page.goto(URL)
        page.evaluate(STATE_JS)
        page.reload()
        page.wait_for_timeout(1100)
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(500)
        page.evaluate("(n)=>{state.products=n; state.settings.format='a4p'; renderAll();}", json.loads(PRODUCTS))
        page.wait_for_timeout(600)

        # 1) پنل باز — پیش‌نمایش زنده کنار پنل
        page.click('#advToggle')
        page.wait_for_timeout(600)
        page.evaluate("()=>document.querySelector('#studioPanel .sp-body').scrollTop=0")
        page.screenshot(path=str(OUT / '1-panel-open.png'), clip={'x': 0, 'y': 0, 'width': 1440, 'height': 900})
        # 3) تنظیمات پس‌زمینه (اسکرول به گروه پس‌زمینه در پنل)
        page.evaluate("""() => {
          const body = document.querySelector('#studioPanel .sp-body');
          const g = document.querySelector('#themeStudio .st-group h4');
          body.scrollTop = g ? g.offsetTop - 150 : 0;
        }""")
        page.wait_for_timeout(300)
        box = page.evaluate("""() => {
          const pn = document.getElementById('studioPanel').getBoundingClientRect();
          return { x: pn.x, y: 0, width: pn.width, height: window.innerHeight };
        }""")
        page.screenshot(path=str(OUT / '3-bg-settings.png'),
                        clip={'x': box['x'], 'y': 0, 'width': box['width'], 'height': box['height']})

        # چک مکانیکی: هیچ کنترل/متنی در تنظیمات پس‌زمینه هم‌پوشانی یا خروج از پنل ندارد
        overlap = page.evaluate("""() => {
          const pn = document.getElementById('studioPanel');
          const pnBox = pn.getBoundingClientRect();
          const items = pn.querySelectorAll('.st-ctl, .st-hint, .st-head, .bg-slot, button');
          const bad = [];
          for (const el of items) {
            const r = el.getBoundingClientRect();
            if (r.width === 0) continue;
            if (r.right > pnBox.right + 1 || r.left < pnBox.left - 1) bad.push('outside:' + el.className);
            const label = el.querySelector ? el.querySelector('label') : null;
            if (label) {
              const txt = label.querySelector('.st-ltxt');
              const val = label.querySelector('.st-val');
              if (txt && val) {
                const t = txt.getBoundingClientRect(), v = val.getBoundingClientRect();
                if (t.right > v.left + 1 && t.left < v.right - 1 && t.bottom > v.top + 1 && t.top < v.bottom - 1)
                  bad.push('label-overlap:' + el.className);
              }
            }
          }
          // اسکرول افقی پنل = خروج کنترل از محدوده
          const body = pn.querySelector('.sp-body');
          if (body.scrollWidth > body.clientWidth + 1) bad.push('panel-hscroll:' + (body.scrollWidth - body.clientWidth));
          return bad;
        }""")
        print('BG-SETTINGS-MECHANICAL:', overlap or 'OK — بدون هم‌پوشانی/خروج')

        # 2) پنل بسته
        page.click('#panelClose')
        page.wait_for_timeout(500)
        page.screenshot(path=str(OUT / '2-panel-closed.png'), clip={'x': 0, 'y': 0, 'width': 1440, 'height': 900})

        # 4) گالری ۱۳ تم
        page.evaluate("()=>{window.scrollTo(0,0);}")
        page.wait_for_timeout(300)
        gal = page.evaluate("()=>{const b=document.getElementById('tplGallery').getBoundingClientRect(); return {x:Math.max(0,b.x),y:Math.max(0,b.y),width:Math.min(1440,b.width),height:Math.min(260,b.height)};}")
        page.screenshot(path=str(OUT / '4-gallery.png'), clip=gal)

        # 5) موبایل 9:16
        page.evaluate("()=>{state.settings.format='mobile'; state.settings.template='summer'; renderAll();}")
        page.wait_for_timeout(600)
        page.evaluate("()=>{document.getElementById('docWrap').scrollIntoView();}")
        page.wait_for_timeout(400)
        pg = page.evaluate("""() => {
          const el = document.querySelector('#docRoot .page');
          const r = el.getBoundingClientRect();
          const sc = r.width / el.offsetWidth;
          return { x: Math.max(0, r.x - 24), y: Math.max(0, r.y - 10), width: Math.min(r.width + 48, 1440), height: Math.min(r.height + 20, 890) };
        }""")
        page.screenshot(path=str(OUT / '5-mobile-916.png'), clip=pg)

        # 6) موبایل 9:19.5
        page.evaluate("()=>{state.settings.format='mobile95'; renderAll();}")
        page.wait_for_timeout(600)
        pg = page.evaluate("""() => {
          const el = document.querySelector('#docRoot .page');
          const r = el.getBoundingClientRect();
          return { x: Math.max(0, r.x - 24), y: Math.max(0, r.y - 10), width: Math.min(r.width + 48, 1440), height: Math.min(r.height + 20, 890) };
        }""")
        page.screenshot(path=str(OUT / '6-mobile-9195.png'), clip=pg)

        # 7) صفحه‌بندی بیش از ۲۰ صفحه (نوار ناوبری)
        many = json.dumps([
            {'id': 'q%d' % i, 'name': 'کالای %d' % (i + 1), 'catId': 'c1', 'price': 90000 * (i + 1),
             'oldPrice': None, 'unit': 'عدد', 'brand': '', 'warranty': '', 'available': True, 'desc': '', 'photo': '', 'code': ''}
            for i in range(110)
        ])
        page.evaluate("(n)=>{state.products=n; state.settings.format='mobile95'; state.settings.template='winter'; renderAll();}", json.loads(many))
        page.wait_for_timeout(1200)
        page.evaluate("()=>{window.scrollTo(0,0);}")
        page.wait_for_timeout(300)
        nav = page.evaluate("""() => {
          const el = document.getElementById('pageNav');
          const r = el.getBoundingClientRect();
          return { x: Math.max(0, r.x - 12), y: Math.max(0, r.y - 12), width: Math.min(r.width + 24, 1440), height: Math.min(r.height + 24, 200) };
        }""")
        page.screenshot(path=str(OUT / '7-pagination.png'), clip=nav)

        # 8) تم مناسبتی (شب یلدا) در برابر تم فصلی (پاییز) — دو کاشی گالری
        page.evaluate("()=>{state.products=state.products.slice(0,8); state.settings.format='a4p'; renderAll();}")
        page.wait_for_timeout(500)
        page.evaluate("()=>{window.scrollTo(0,0);}")
        page.wait_for_timeout(300)
        page.locator('.tpl-card[data-tpl="yalda-night"]').scroll_into_view_if_needed()
        page.wait_for_timeout(300)
        gal = page.evaluate("""() => {
          const cards = Array.from(document.querySelectorAll('.tpl-card'));
          const y = cards.find(c => c.dataset.tpl === 'yalda-night');
          const a = cards.find(c => c.dataset.tpl === 'autumn');
          const ry = y.getBoundingClientRect(), ra = a.getBoundingClientRect();
          const left = Math.min(ry.x, ra.x), right = Math.max(ry.right, ra.right);
          return { x: Math.max(0, left - 14), y: Math.max(0, Math.min(ry.y, ra.y) - 6), width: Math.min(right - left + 28, 1440), height: 210 };
        }""")
        page.screenshot(path=str(OUT / '8-seasonal-occasion.png'), clip=gal)

        # چک نسبت واقعی دو صفحهٔ موبایل در رندر نهایی
        ratio = page.evaluate("""() => {
          state.settings.format='mobile'; renderDoc();
          const p1 = document.querySelector('#docRoot .page');
          const r1 = p1.offsetWidth / p1.offsetHeight;
          state.settings.format='mobile95'; renderDoc();
          const p2 = document.querySelector('#docRoot .page');
          const r2 = p2.offsetWidth / p2.offsetHeight;
          return { r16: r1, r195: r2 };
        }""")
        print('MOBILE-RATIOS:', ratio)
        b.close()
    print('SHOTS SAVED →', OUT)


if __name__ == '__main__':
    run()
