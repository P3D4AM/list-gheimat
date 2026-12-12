#!/usr/bin/env python3
"""سازندهٔ رسمی لندینگ مناسبتی (یلدا) — زیرمجموعه‌سازی فونت + درون‌سازی + خروجی تک‌فایلی.

استفاده:
    python3 tools/build_landing.py                # → yalda-landing.html در ریشهٔ مخزن
    python3 tools/build_landing.py <مسیر> [مسیر…] # خروجی‌های اضافی

منبع: src/occasions/yalda/template.html (توکن‌های __FONT_400/500/700__)
فونت کامل وزیرمتن: assets/fonts/Vazirmatn-<وزن>.woff2
زیرمجموعهٔ ساخته‌شده (کش): assets/fonts/landing/yalda-<وزن>.woff2
"""
import base64
import sys
from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTFont

ROOT = Path(__file__).resolve().parents[1]
TEMPLATE = ROOT / 'src' / 'occasions' / 'yalda' / 'template.html'
FONTS = ROOT / 'assets' / 'fonts'
LANDING_F = FONTS / 'landing'
DEFAULT_OUT = ROOT / 'yalda-landing.html'

# بازه‌های یونیکد: لاتین + کل بلوک عربی/فارسی + نیم‌فاصله + علائم
RANGES = [
    (0x0020, 0x007E),  # Basic Latin
    (0x00A0, 0x00FF),  # Latin-1 (°, ×, é…)
    (0x0600, 0x06FF),  # Arabic block (همهٔ حروف فارسی، ارقام، ٪، ٬، ؟)
    (0x200C, 0x200D),  # ZWNJ / ZWJ
    (0x2010, 0x2027),  # خط تیره، سه‌نقطه، نقل‌قول
    (0x2039, 0x203A),  # گیومه « »
    (0x2212, 0x2212),  # منفی ریاضی
]


def unicodes_from(text: str) -> set:
    u = set()
    for a, b in RANGES:
        u |= set(range(a, b + 1))
    # هر کاراکتر متن قالب (احتیاط؛ مثل ارقام فارسی خاص)
    u |= {ord(c) for c in text if ord(c) >= 0x20}
    return u


def subset_font(weight: str, text: str) -> Path:
    src = FONTS / f'Vazirmatn-{weight}.woff2'
    dst = LANDING_F / f'yalda-{weight}.woff2'
    opts = subset.Options()
    opts.flavor = 'woff2'
    font = subset.load_font(str(src), opts)
    ss = subset.Subsetter(options=opts)
    ss.populate(unicodes=unicodes_from(text))
    ss.subset(font)
    subset.save_font(font, str(dst), opts)
    return dst


def main():
    LANDING_F.mkdir(parents=True, exist_ok=True)
    html = TEMPLATE.read_text(encoding='utf-8')
    for weight, token in [('Regular', '400'), ('Medium', '500'), ('Bold', '700')]:
        p = subset_font(weight, html)
        cmap = TTFont(str(p)).getBestCmap()
        missing = {c for c in set(html)
                   if ord(c) >= 0x20 and not c.isspace() and ord(c) not in cmap}
        if missing:
            print(f'⚠ weight {weight} missing glyphs: {sorted(missing)}')
        else:
            print(f'{weight}: coverage OK — {p.stat().st_size // 1024} KB')
        html = html.replace(f'__FONT_{token}__', base64.b64encode(p.read_bytes()).decode('ascii'))

    leftover = [t for t in ('__FONT_400__', '__FONT_500__', '__FONT_700__') if t in html]
    if leftover:
        raise SystemExit(f'توکن جامانده: {leftover}')

    outs = [Path(a) for a in sys.argv[1:]] or [DEFAULT_OUT]
    for out in outs:
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(html, encoding='utf-8')
        print(f'OK — {out} ({out.stat().st_size // 1024} KB)')


if __name__ == '__main__':
    main()
