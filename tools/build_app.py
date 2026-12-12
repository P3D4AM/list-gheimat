#!/usr/bin/env python3
"""سازندهٔ رسمی اپلیکیشن لیست قیمت‌ساز — خروجی تک‌فایلی HTML از منبع چندفایلی.

استفاده:
    python3 tools/build_app.py                # → list-gheimat.html در ریشهٔ مخزن
    python3 tools/build_app.py <مسیر> [مسیر…] # خروجی‌های اضافی (مثلاً webroot تست)

ساختار منبع:
    src/app/template.html      — قالب HTML با توکن‌های جای‌نگاه
    src/app/styles/app.css     — استایل‌ها (توکن‌های فونت)
    src/app/modules/*.js       — منطق برنامه (ترتیب درج در JS_PARTS)
    src/app/exporters/*.js     — مولدهای خروجی (PDF/XLSX/PPTX)
    assets/fonts/*-sub.woff2    — فونت‌های زیرمجموعهٔ درون‌سازی‌شده
    assets/libs/*.min.js        — کتابخانه‌های شخص ثالث
"""
import argparse
import base64
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT / 'src' / 'app'
ASSETS = ROOT / 'assets'
FONTS = ASSETS / 'fonts'
LIBS = ASSETS / 'libs'
DEFAULT_OUT = ROOT / 'list-gheimat.html'

CSS_TOKENS = {'__FONT_400__': 'Regular', '__FONT_500__': 'Medium', '__FONT_700__': 'Bold'}

# ترتیب درج اسکریپت‌ها مهم است (وابستگی خطی؛ بدون سیستم ماژول)
# storage.js باید قبل از core.js باشد (core از LGStore استفاده می‌کند — فاز ۲ Portable).
JS_PARTS = [
    'modules/utils.js', 'modules/validation.js', 'modules/templates.js',
    'modules/storage.js', 'modules/demo-assets.js', 'modules/core.js', 'modules/demo.js',
    'exporters/xlsx.js', 'exporters/pdf.js', 'exporters/pptx.js', 'exporters/zip.js',
    'modules/render.js', 'modules/export.js', 'modules/ui.js',
]

# حالت Build: standalone (تک‌فایل مستقل — ذخیره LocalStorage) یا
# engine (نسخهٔ Portable — ذخیره در SQLite از طریق موتور محلی؛ فاز ۲ مأموریت)
BUILD_MODES = ('standalone', 'engine')


def read(p: Path) -> str:
    return p.read_text(encoding='utf-8')


def font_b64(name: str) -> str:
    data = (FONTS / f'Vazirmatn-{name}-sub.woff2').read_bytes()
    return base64.b64encode(data).decode('ascii')


def js_safe(code: str) -> str:
    """جلوگیری از بسته‌شدن تگ اسکریپت"""
    return code.replace('</script', '<\\/script').replace('<!--', '<\\!--')


def build(mode='standalone') -> str:
    if mode not in BUILD_MODES:
        raise SystemExit(f'حالت Build نامعتبر: {mode} (مجاز: {BUILD_MODES})')
    html = read(SRC / 'template.html')

    # آیکون‌ها → عنصر با data-icon
    html = re.sub(r'__I_([A-Z]+)__',
                  lambda m: f'<i data-icon="{m.group(1).lower()}"></i>', html)

    # CSS + فونت‌ها
    css = read(SRC / 'styles' / 'app.css')
    for token, weight in CSS_TOKENS.items():
        css = css.replace(token, font_b64(weight))
    html = html.replace('__APP_CSS__', css)

    # کتابخانه‌ها
    html = html.replace('__LIB_DOM2IMG__', js_safe(read(LIBS / 'dom-to-image-more.min.js')))
    html = html.replace('__LIB_PPTX__', js_safe(read(LIBS / 'pptxgen.bundle.min.js')))

    # اسکریپت‌های برنامه (توکن حالت ذخیره‌سازی در storage.js جایگزین می‌شود)
    parts = []
    for rel in JS_PARTS:
        p = SRC / rel
        if not p.exists():
            raise SystemExit(f'فایل منبع پیدا نشد: {p}')
        code = read(p)
        if rel == 'modules/storage.js':
            code = code.replace('__BUILD_MODE__', mode)
        parts.append(code)
    html = html.replace('__JS_ALL__', js_safe('\n\n'.join(parts)))

    # بررسی توکن جامانده
    leftover = re.findall(r'__[A-Z0-9_]+__', html)
    if leftover:
        raise SystemExit(f'توکن جامانده: {sorted(set(leftover))}')

    return html


def main():
    ap = argparse.ArgumentParser(description='سازندهٔ اپلیکیشن لیست قیمت‌ساز')
    ap.add_argument('outs', nargs='*', help='مسیر(های) خروجی؛ پیش‌فرض list-gheimat.html')
    ap.add_argument('--mode', choices=BUILD_MODES, default='standalone',
                    help='standalone: تک‌فایل مستقل (LocalStorage) | engine: نسخهٔ Portable (موتور محلی/SQLite)')
    args = ap.parse_args()
    outs = [Path(a) for a in args.outs] or [DEFAULT_OUT]
    html = build(args.mode)
    for out in outs:
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(html, encoding='utf-8')
        print(f'OK — {out} ({out.stat().st_size / 1024:.0f} KB, mode={args.mode})')


if __name__ == '__main__':
    main()
