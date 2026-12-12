#!/usr/bin/env python3
"""تست ویژگی‌ها: ۴ سبک، نسخهٔ موبایل (صفحهٔ هم‌اندازهٔ گوشی)، تم تیرهٔ برنامه، هماهنگی جدول.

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


def run():
    with sync_playwright() as p:
        b = p.chromium.launch()
        ctx = b.new_context(viewport={'width': 1440, 'height': 950}, accept_downloads=True)
        page = ctx.new_page()
        page.on('pageerror', lambda e: errors.append('pageerror: ' + str(e)))
        page.on('console', lambda m: errors.append('console: ' + m.text) if m.type == 'error' else None)

        page.goto(URL, wait_until='networkidle')
        page.wait_for_timeout(1200)

        # ---------- ۱) نسخهٔ موبایل: صفحهٔ باریک هم‌اندازهٔ گوشی، بدون سرریز ----------
        mob = page.evaluate("""() => {
          const pg = document.querySelector('#docRoot .page');
          const c = pg.querySelector('.p-content');
          return { mobile: document.getElementById('docRoot').dataset.mobile,
                   w: pg.offsetWidth, h: pg.offsetHeight, over: c.scrollHeight - c.clientHeight };
        }""")
        print('mobile default:', mob)
        assert mob['mobile'] == 'on', 'حالت موبایل باید به‌صورت پیش‌فرض روشن باشد'
        assert (mob['w'], mob['h']) == (430, 932), 'صفحهٔ موبایل باید ۴۳۰×۹۳۲ باشد'
        assert mob['over'] <= 1, 'محتوای صفحه نباید سرریز کند'

        # خاموش کردن با دکمهٔ پیش‌نمایش → A4
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(500)
        page.click('#pillMobile')
        page.wait_for_timeout(600)
        a4 = page.evaluate("""() => {
          const pg = document.querySelector('#docRoot .page');
          return { mobile: document.getElementById('docRoot').dataset.mobile,
                   w: pg.offsetWidth, h: pg.offsetHeight,
                   pill: document.getElementById('pillMobile').classList.contains('active') };
        }""")
        print('after toggle off:', a4)
        assert a4['mobile'] == 'off' and (a4['w'], a4['h']) == (793, 1121), 'خاموش‌کردن موبایل باید صفحهٔ A4 بدهد'
        assert a4['pill'] is False
        # روشن کردن دوباره
        page.click('#pillMobile')
        page.wait_for_timeout(500)
        assert page.evaluate("document.getElementById('docRoot').dataset.mobile") == 'on'

        # سوییچ تنظیمات همگام است؟
        page.click('.tab-btn[data-tab=company]')
        page.wait_for_timeout(400)
        sw = page.evaluate("document.getElementById('f-mobile').checked")
        print('settings switch synced:', sw)
        assert sw is True

        # قانون چاپ
        pr = page.evaluate("document.getElementById('printPageRule').textContent")
        assert '113.77mm' in pr and '246.59mm' in pr, 'قانون چاپ باید هم‌اندازهٔ گوشی باشد'
        page.click('.tab-btn[data-tab=preview]')
        page.wait_for_timeout(300)
        page.click('#pillMobile'); page.wait_for_timeout(400)
        pr = page.evaluate("document.getElementById('printPageRule').textContent")
        assert 'A4' in pr, 'قانون چاپ در حالت خاموش باید A4 باشد'
        page.click('#pillMobile'); page.wait_for_timeout(400)

        # اندازهٔ صفحهٔ PDF دانلودی (موبایل روشن)
        page.click('.seg button[data-layout=table]')
        page.wait_for_timeout(700)
        with page.expect_download(timeout=120000) as dl:
            page.click('#btnPDF')
        dl.value.save_as(f'{OUT}/dl-mobile.pdf')
        import re
        raw = open(f'{OUT}/dl-mobile.pdf', 'rb').read(4000).decode('latin-1')
        mb = re.search(r'/MediaBox \[0 0 ([\d.]+) ([\d.]+)\]', raw)
        print('mobile PDF MediaBox:', mb.groups() if mb else None)
        assert mb and abs(float(mb.group(1)) - 322.5) < 1 and abs(float(mb.group(2)) - 699) < 1, \
            'صفحهٔ PDF موبایل باید ~۳۲۲×۶۹۹ pt باشد'
        page.click('.seg button[data-layout=cards]')
        page.wait_for_timeout(400)

        # ---------- ۲) تم تیرهٔ برنامه ----------
        body_dark_before = page.evaluate("document.body.classList.contains('dark')")
        page.click('#btnDark')
        page.wait_for_timeout(300)
        body_dark = page.evaluate("document.body.classList.contains('dark')")
        card_bg = page.evaluate("getComputedStyle(document.querySelector('.card')).backgroundColor")
        saved = page.evaluate("localStorage.getItem('pricelist_dark_v1')")
        print('dark mode:', body_dark_before, '→', body_dark, '| card bg:', card_bg, '| saved:', saved)
        assert body_dark is True and saved == '1'
        assert card_bg != 'rgb(255, 255, 255)'
        page.screenshot(path=f'{OUT}/dark-app.png')
        page.click('#btnDark')  # برگشت به روشن
        page.wait_for_timeout(300)
        assert page.evaluate("document.body.classList.contains('dark')") is False
        # خروجی‌ها نباید تحت تأثیر تم برنامه باشند
        page.evaluate("applyDarkMode(true)")
        page.wait_for_timeout(200)
        doc_page_bg = page.evaluate("getComputedStyle(document.querySelector('#docRoot .page')).backgroundColor")
        print('doc page bg while app dark:', doc_page_bg)
        assert doc_page_bg == 'rgb(255, 255, 255)', 'صفحهٔ خروجی باید سفید بماند'

        # ---------- ۳) هماهنگی جدول (A4): خطوط عمودی + تداوم راه‌راهی ----------
        page.evaluate("applyDarkMode(false)")
        page.click('#pillMobile')  # A4
        page.wait_for_timeout(400)
        page.click('.seg button[data-layout=table]')
        page.wait_for_timeout(800)
        grid = page.evaluate("""() => {
          const td = document.querySelector('.ptable tbody tr td + td');
          const cs = getComputedStyle(td);
          return {vborder: cs.borderInlineStartWidth, hborder: cs.borderBottomWidth, tableBorder: getComputedStyle(document.querySelector('.ptable')).borderTopWidth};
        }""")
        print('table grid widths:', grid)
        px = lambda v: float(str(v).replace('px', ''))
        assert px(grid['vborder']) >= 1 and px(grid['hborder']) >= 1, 'خطوط عمودی و افقی باید وجود داشته باشند'

        zebra = page.evaluate("""() => {
          const issues = [];
          for (const tb of document.querySelectorAll('.ptable')) {
            let prev = null;
            for (const tr of tb.querySelectorAll('tbody tr')) {
              const bg = getComputedStyle(tr.firstElementChild).backgroundColor;
              if (prev !== null && bg === prev) issues.push('دو ردیف پشت‌سرهم هم‌رنگ درون یک جدول: ' + bg);
              prev = bg;
            }
          }
          return issues.slice(0, 3);
        }""")
        print('zebra continuity (within each table):', zebra if zebra else 'سالم')
        assert not zebra, 'راه‌راهی نباید درون جدول بشکند'

        zebra2 = page.evaluate("""() => {
          const pages = [...document.querySelectorAll('#docRoot .page')];
          let issues = [];
          for (let i = 1; i < pages.length; i++) {
            const prevTables = [...pages[i-1].querySelectorAll('.ptable tbody')];
            const contTitle = pages[i].querySelector('.cat-title.cont');
            if (!contTitle || !prevTables.length) continue;
            const lastBg = getComputedStyle(prevTables[prevTables.length-1].lastElementChild.firstElementChild).backgroundColor;
            const firstTr = pages[i].querySelector('.ptable tbody tr');
            if (!firstTr) continue;
            const firstBg = getComputedStyle(firstTr.firstElementChild).backgroundColor;
            if (lastBg === firstBg) issues.push(`صفحهٔ ${i+1}: مرز دو ردیف هم‌رنگ (${lastBg})`);
          }
          return issues;
        }""")
        print('page-boundary zebra issues:', zebra2 if zebra2 else 'هیچ')
        assert not zebra2, 'راه‌راهی نباید در مرز صفحات بشکند'

        # ---------- ۴) هر ۴ سبک در هر دو حالت رندر می‌شوند ----------
        for mode in ['mobile', 'a4']:
            page.evaluate(f"state.settings.mobile={'true' if mode=='mobile' else 'false'}")
            for style in ['modern', 'minimal', 'lux', 'dark']:
                page.evaluate(f"state.settings.style='{style}'; renderDoc()")
                page.wait_for_timeout(400)
                r = page.evaluate("""() => {
                  const pages = [...document.querySelectorAll('#docRoot .page')];
                  return { n: pages.length,
                    over: pages.some(pg => pg.querySelector('.p-content').scrollHeight > pg.querySelector('.p-content').clientHeight + 2) };
                }""")
                print(f'{mode} {style:8}: pages={r["n"]} overflow={r["over"]}')
                assert r['n'] >= 1 and r['over'] is False, f'{mode}/{style} خراب است'
        # اسکرین‌شات چهار سبک (A4 جدولی)
        for style, fn in [('modern', 'sty-modern.png'), ('minimal', 'sty-minimal.png'), ('lux', 'sty-lux.png'), ('dark', 'sty-dark.png')]:
            page.evaluate(f"state.settings.style='{style}'; renderDoc()")
            page.wait_for_timeout(400)
            page.evaluate("document.querySelector('#docWrap').scrollTop = 0")
            page.screenshot(path=f'{OUT}/{fn}')

        # اسکرین‌شات نسخهٔ موبایل (کارتی و جدولی)
        page.evaluate("state.settings.mobile=true; state.settings.style='modern'; renderDoc()")
        page.wait_for_timeout(500)
        page.screenshot(path=f'{OUT}/mob-cards.png')
        page.evaluate("state.settings.layout='table'; renderDoc()")
        page.wait_for_timeout(500)
        page.screenshot(path=f'{OUT}/mob-table.png')

        # ---------- ۵) ترکیب سبک × فصل ----------
        for ssn, sty in [('summer', 'lux'), ('spring', 'minimal'), ('winter', 'dark'), ('autumn', 'modern')]:
            page.evaluate(f"state.settings.season='{ssn}'; state.settings.style='{sty}'; renderDoc()")
            page.wait_for_timeout(350)
            n = page.evaluate("document.querySelectorAll('#docRoot .page').length")
            print(f'{sty}×{ssn}: pages={n}')
            assert n >= 1

        # برگشت به حالت اولیه
        page.evaluate("state.settings.season='auto'; state.settings.style='modern'; state.settings.mobile=true; state.settings.layout='cards'; persist()")
        page.wait_for_timeout(300)

        b.close()
    print('\nJS errors:', errors[:10] if errors else '(none)')
    assert not errors


if __name__ == '__main__':
    run()
    print('ALL OK')
