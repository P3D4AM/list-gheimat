#!/usr/bin/env python3
"""capture_v15_shots.py — نمای‌های الزامی v1.5.0 برای بازبینی بصری (بخش ۱۴).

  ۱) مرکز راهنما (۲۲ موضوع + جست‌وجو + تصویر واقعی)   ۲) آموزش اولین اجرا
  ۳) گالری: فصل‌ها اول + برچسب «پیشنهاد فصل»            ۴) نوار قطعی موتور
"""
import json
import os
import signal
import subprocess
import time
import urllib.request
from pathlib import Path

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
BIN = REPO / 'dist' / 'ListGheimat-Portable-linux64' / 'ListGheimat' / 'ListGheimat'
OUT = REPO / '.testout' / 'v15-shots'
PORT = 47697
DATA = '/tmp/lg-v15-visual'


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    subprocess.run(['rm', '-rf', DATA])
    proc = subprocess.Popen([str(BIN), '--no-browser', '--port', str(PORT), '--data', DATA],
                            stdout=subprocess.PIPE, text=True)
    line = proc.stdout.readline()
    while line and not line.startswith('READY'):
        line = proc.stdout.readline()
    assert line.startswith('READY'), line
    print('engine>', line.strip())
    try:
        t0 = time.time()
        while time.time() - t0 < 40:
            try:
                with urllib.request.urlopen(f'http://127.0.0.1:{PORT}/api/health', timeout=10) as r:
                    h = json.loads(r.read())
                    if h['counts']['products'] >= 5:
                        break
            except Exception:
                pass
            time.sleep(0.8)

        with sync_playwright() as p:
            b = p.chromium.launch()
            ctx = b.new_context(viewport={'width': 1440, 'height': 900})
            page = ctx.new_page()
            page.goto(f'http://127.0.0.1:{PORT}/')
            page.wait_for_timeout(2800)

            # ۲) آموزش اولین اجرا (اولین بار)
            page.screenshot(path=str(OUT / '2-onboarding.png'), clip={'x': 0, 'y': 0, 'width': 1440, 'height': 900})
            page.evaluate("var s=document.getElementById('obSkip'); if(s)s.click();")
            page.wait_for_timeout(500)

            # ۳) گالری: فصل‌ها اول + برچسب پیشنهاد فصل
            page.click('.tab-btn[data-tab=preview]')
            page.wait_for_timeout(1800)
            page.evaluate("window.scrollTo(0,0)")
            page.wait_for_timeout(400)
            page.screenshot(path=str(OUT / '3-gallery-seasons.png'), clip={'x': 0, 'y': 0, 'width': 1440, 'height': 420})
            order = page.evaluate("Array.from(document.querySelectorAll('#tplGallery .tpl-card')).map(b=>b.dataset.tpl)")
            print('gallery order:', order)

            # ۱) مرکز راهنما
            page.click('#btnHelp')
            page.wait_for_timeout(700)
            page.screenshot(path=str(OUT / '1-help-center.png'), clip={'x': 0, 'y': 0, 'width': 1440, 'height': 900})
            page.click('#helpClose')
            page.wait_for_timeout(400)

            # ۴) نوار قطعی: --exit → بنر
            subprocess.run([str(BIN), '--exit', '--data', DATA], capture_output=True, timeout=25)
            t0 = time.time()
            while time.time() - t0 < 20:
                if page.is_visible('#engineBanner'):
                    break
                time.sleep(0.4)
            page.screenshot(path=str(OUT / '4-engine-banner.png'), clip={'x': 0, 'y': 0, 'width': 1440, 'height': 300})
            print('banner visible:', page.is_visible('#engineBanner'))
            b.close()
    finally:
        try:
            subprocess.run([str(BIN), '--exit', '--data', DATA], capture_output=True, timeout=15)
        except Exception:
            proc.terminate()
        try:
            proc.wait(timeout=8)
        except Exception:
            proc.kill()
    for f in sorted(OUT.iterdir()):
        print(f.name, f.stat().st_size // 1024, 'KB')


if __name__ == '__main__':
    main()
