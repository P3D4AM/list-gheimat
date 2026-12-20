#!/usr/bin/env python3
"""sanity_help.py — آزمون دود مرکز راهنما (بخش ۶ v1.5.0) روی موتور واقعی.

موارد: ۲۲ موضوع، جست‌وجو، ؟ زمینه‌ای، آموزش اولین اجرا (یک‌بار + رد شدن + دوباره‌دیدن)
"""
import subprocess
import sys
import time
import urllib.request
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
BIN = ROOT / 'dist' / 'VISTORA-Portable-linux64' / 'VISTORA' / 'VISTORA'
DATA = '/tmp/lg-help-sanity'
PORT = 47698

passed = 0
def ok(cond, name):
    global passed
    print(('  PASS ' if cond else '  FAIL ') + name)
    if cond:
        passed += 1
    else:
        sys.exit(1)

def main():
    from playwright.sync_api import sync_playwright

    subprocess.run(['rm', '-rf', DATA])
    proc = subprocess.Popen([str(BIN), '--no-browser', '--port', str(PORT), '--data', DATA],
                           stdout=subprocess.PIPE, text=True)
    line = proc.stdout.readline()
    while line and not line.startswith('READY'):
        line = proc.stdout.readline()
    assert line.startswith('READY'), line
    print('engine>', line.strip())

    try:
        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1360, 'height': 860})
            page = ctx.new_page()
            errs = []
            page.on('pageerror', lambda e: errs.append(str(e)))
            page.goto(f'http://127.0.0.1:{PORT}/')
            page.wait_for_timeout(3000)

            # ۱) آموزش اولین اجرا در بار اول ظاهر می‌شود
            ok(page.is_visible('#onboardBack.open'), 'onboarding shows on first run')
            page.click('#obNext')
            page.wait_for_timeout(300)
            page.click('#obNext')
            page.wait_for_timeout(300)
            ok(page.is_visible('#onboardBack.open'), 'onboarding steps advance')
            page.click('#obSkip')
            page.wait_for_timeout(400)
            ok(not page.is_visible('#onboardBack.open'), 'onboarding skippable')
            # (2.1.3 §۳) onboarding = ترجیح سرور (user_prefs) — نه localStorage
            pref = page.evaluate(
                """async () => { const j = await (await fetch('api/ui-prefs')).json();
                                   return (j.prefs || {})['ui.onboarding']; }""")
            ok(pref is True, 'onboarding marked as seen (user_prefs on server)')

            # ۲) مرکز راهنما: ۳۰ موضوع
            page.click('#btnHelp')
            page.wait_for_timeout(500)
            ok(page.is_visible('#helpBack.open'), 'help center opens')
            # (2.1.2) LGHelp.topics آرایهٔ صادرشدهٔ قدیمی است (applyCatalog متغیر
            # درون‌ماژول را بازمی‌بندد) — مرجع واقعی: DOM رندرشده + کاتالوگ API
            n = page.evaluate("document.querySelectorAll('#helpList .hp-item').length")
            n_api = page.evaluate(
                """async () => { const j = await (await fetch('api/help/catalog')).json();
                                     return (j.topics || []).length; }""")
            ok(n == 30, f'30 topics rendered (got {n})')  # v1.7.0: + سرور/شبکه و حذف برنامه
            ok(n_api == 30, f'30 topics in catalog API (got {n_api})')

            # ۳) جست‌وجو با نرمال‌سازی فارسی
            page.fill('#helpSearch', 'پشتیبان')
            page.wait_for_timeout(400)
            visible_topics = page.evaluate(
                "document.querySelectorAll('#helpList .hp-item').length")
            ok(visible_topics >= 2, f'search finds backup topics (got {visible_topics})')
            first = page.evaluate(
                "(document.querySelector('#helpList .hp-item')||{}).dataset ? document.querySelector('#helpList .hp-item').dataset.topic : ''")
            ok(first in ('backup', 'portable-data', 'engine', 'install'), f'search top result relevant: {first}')
            # نیم‌فاصله/ی عربی
            page.fill('#helpSearch', 'پشتيبان')  # ي عربی
            page.wait_for_timeout(400)
            visible2 = page.evaluate("document.querySelectorAll('#helpList .hp-item').length")
            ok(visible2 >= 2, f'arabic-ye normalization in search (got {visible2})')
            page.fill('#helpSearch', '')
            page.wait_for_timeout(400)

            # ۴) محتوای موضوع + تصویر واقعی
            page.click('#helpList .hp-item[data-topic=backup]')
            page.wait_for_timeout(400)
            has_shot = page.evaluate("!!document.querySelector('#helpContent .hp-shot')")
            has_related = page.evaluate("document.querySelectorAll('#helpContent .hp-link').length >= 2")
            ok(has_shot, 'topic shows real screenshot')
            ok(has_related, 'related topics rendered')

            # ۵) لینک مرتبط کار می‌کند
            page.click('#helpContent .hp-link')
            page.wait_for_timeout(300)
            cur = page.evaluate("document.querySelector('#helpList .hp-item.active') ? document.querySelector('#helpList .hp-item.active').dataset.topic : ''")
            ok(len(cur) > 0, 'related link navigation works')

            # ۶) ؟ زمینه‌ای
            page.click('#helpClose')
            page.wait_for_timeout(300)
            page.click('.tab-btn[data-tab=preview]')
            page.wait_for_timeout(1200)
            page.click('#tplGallery')  # فوکوس
            page.click('.bar-title .ctx-help[data-help=themes]')
            page.wait_for_timeout(400)
            ok(page.is_visible('#helpBack.open'), 'contextual ? opens help center')
            t = page.evaluate("(document.querySelector('#helpList .hp-item.active')||{dataset:{topic:''}}).dataset.topic")
            ok(t == 'themes', f'contextual opens right topic: {t}')
            page.click('#helpClose')

            # ۷) دوباره‌دیدن آموزش از مرکز راهنما
            page.click('.tab-btn[data-tab=company]')
            page.wait_for_timeout(300)
            page.click('#btnHelp')
            page.wait_for_timeout(300)
            page.click('#obReplay')
            page.wait_for_timeout(400)
            ok(page.is_visible('#onboardBack.open'), 'onboarding replayable from help center')
            page.click('#obSkip')

            # ۸) مرتب‌سازی فصلی گالری (بخش ۵)
            order = page.evaluate(
                "Array.from(document.querySelectorAll('#tplGallery .tpl-card')).map(function(b){return b.dataset.tpl;})")
            ok(order[:4] == ['spring', 'summer', 'autumn', 'winter'], f'seasons first: {order[:4]}')
            ok(order[4:] == ['nowruz', 'yalda-night', 'ramadan', 'women-day', 'teacher-day', 'engineer-day', 'valentine', 'black-friday', 'discount-festival'], f'rest order: {order[4:]}')
            badge = page.evaluate("document.querySelectorAll('#tplGallery .tpl-chip.season').length")
            ok(badge == 1, f'one season badge (got {badge})')

            # انتخاب تم مناسبتی ترتیب را عوض نمی‌کند (کلیک JS — کاشی بیرون از اسکرول هم کار می‌کند)
            page.evaluate("document.querySelector('#tplGallery .tpl-card[data-tpl=yalda-night]').click()")
            page.wait_for_timeout(600)
            order2 = page.evaluate(
                "Array.from(document.querySelectorAll('#tplGallery .tpl-card')).map(function(b){return b.dataset.tpl;})")
            ok(order2 == order, 'selecting an occasion does not reorder gallery')

            ok(not errs, f'no page errors: {errs[:2]}')
            browser.close()
    finally:
        try:
            subprocess.run([str(BIN), '--exit', '--data', DATA], capture_output=True, timeout=15)
        except Exception:
            proc.terminate()

    print(f'\nALL {passed} HELP CHECKS PASSED')


if __name__ == '__main__':
    main()
