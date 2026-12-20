#!/usr/bin/env python3
"""سازندهٔ رسمی اپلیکیشن ویستورا (VISTORA) — خروجی تک‌فایلی HTML از منبع چندفایلی.

استفاده:
    python3 tools/build_app.py                # → vistora.html در ریشهٔ مخزن
    python3 tools/build_app.py <مسیر> [مسیر…] # خروجی‌های اضافی (مثلاً webroot تست)
    python3 tools/build_app.py --mode engine  # نسخهٔ موتور (موتور محلی/SQLite)

ساختار منبع:
    src/app/template.html      — قالب HTML با توکن‌های جای‌نگاه
    src/app/styles/app.css     — استایل‌ها (توکن‌های فونت)
    src/app/modules/*.js       — منطق برنامه (ترتیب درج در JS_PARTS)
    src/app/exporters/*.js     — مولدهای خروجی (PDF/XLSX/PPTX)
    Background/*.jpeg          — تصاویر هویت بصری تم‌ها (۱۳ تم؛ نام تم = نام فایل)
    assets/fonts/*.woff2        — فونت‌های فارسی زیرمجموعهٔ درون‌سازی‌شده
    assets/libs/*.min.js        — کتابخانه‌های شخص ثالث

دارایی‌های تم (فاز v1.3.0):
    هر تصویر Background/*.jpeg در Build به‌صورت Data URI درون برنامه تعبیه می‌شود
    تا نرم‌افزار کاملاً آفلاین کار کند. فایل‌های اصلی دست‌نخورده می‌مانند؛ نسخهٔ
    Build با فشرده‌سازی JPEG q85 (بدون تغییر ابعاد) ساخته می‌شود.
"""
import argparse
import base64
import io
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT / 'src' / 'app'
ASSETS = ROOT / 'assets'
FONTS = ASSETS / 'fonts'
LIBS = ASSETS / 'libs'
BG_DIR = ROOT / 'Background'
DEFAULT_OUT = ROOT / 'vistora.html'
FAVICON = ASSETS / 'brand' / 'favicon.png'

CSS_TOKENS = {'__FONT_400__': 'Regular', '__FONT_500__': 'Medium', '__FONT_700__': 'Bold'}

# فونت‌های اختیاری انتخابی کاربر (خانوادهٔ سوم onwards در UI) — درون‌سازی با توکن
EXTRA_FONTS = [
    ('__FONT_SHABNAM_400__', 'Shabnam-Regular.woff2'),
    ('__FONT_SHABNAM_700__', 'Shabnam-Bold.woff2'),
    ('__FONT_SAHEL_400__', 'Sahel-Regular.woff2'),
    ('__FONT_SAHEL_700__', 'Sahel-Bold.woff2'),
]

# ترتیب درج اسکریپت‌ها مهم است (وابستگی خطی؛ بدون سیستم ماژول)
# storage.js باید قبل از core.js باشد (core از LGStore استفاده می‌کند — فاز ۲ Portable).
# themestore.js باید بعد از templates.js باشد (اندازه‌های خروجی) و قبل از storage.js
#   (مهاجرت Build مستقل پیش از validateState) — مأموریت 2.1.3 §۲.
# 'generated:theme-bg' در Build از پوشهٔ Background ساخته می‌شود (قبل از templates.js).
# 'generated:help-shots' تصاویر واقعی راهنما را از assets/help-shots تعبیه می‌کند (بخش ۶ v1.5.0).
JS_PARTS = [
    'modules/utils.js', 'modules/validation.js', 'generated:theme-bg', 'modules/theme-config.js',
    'modules/templates.js', 'modules/themestore.js', 'modules/storage.js', 'modules/demo-assets.js', 'modules/core.js',
    'modules/demo.js',
    'exporters/xlsx.js', 'exporters/pdf.js', 'exporters/pptx.js', 'exporters/zip.js',
    'modules/multiuser.js', 'modules/adminui.js', 'modules/whatsapp.js', 'modules/render.js', 'modules/export.js',
    'generated:help-shots', 'modules/help.js', 'modules/ui.js',
]

# حالت Build: standalone (تک‌فایل مستقل — ذخیره LocalStorage) یا
# engine (نسخهٔ Portable — ذخیره در SQLite از طریق موتور محلی؛ فاز ۲ مأموریت)
BUILD_MODES = ('standalone', 'engine')

# ---------------------------------------------------------------------------
# تم‌ها: نگاشت نام فایل → شناسهٔ ascii پایدار + نام نمایشی = دقیقاً نام فایل
# (Section ۲ مأموریت: نام تم از نام فایل تصویر استخراج می‌شود).
# ترتیب = ترتیب نمایش در گالری (مطابق Background/files.txt).
# ---------------------------------------------------------------------------
THEME_SOURCES = [
    ('بلک فرایدی.jpeg', 'black-friday'),
    ('بهار.jpeg', 'spring'),
    ('تابستان.jpeg', 'summer'),
    ('جشنواره تخفیف.jpeg', 'discount-festival'),
    ('رمضان.jpeg', 'ramadan'),
    ('روز زن.jpeg', 'women-day'),
    ('روز معلم.jpeg', 'teacher-day'),
    ('روز مهندس.jpeg', 'engineer-day'),
    ('زمستان.jpeg', 'winter'),
    ('شب یلدا.jpeg', 'yalda-night'),
    ('نوروز.jpeg', 'nowruz'),
    ('ولنتاین.jpeg', 'valentine'),
    ('پاییز.jpeg', 'autumn'),
]

BG_QUALITY = 85      # کیفیت JPEG نسخهٔ تعبیه‌شده (بدون تغییر ابعاد)
THUMB_W = 150         # عرض بندانگشتی گالری


def read(p: Path) -> str:
    return p.read_text(encoding='utf-8')


def font_b64(name: str) -> str:
    data = (FONTS / f'Vazirmatn-{name}-sub.woff2').read_bytes()
    return base64.b64encode(data).decode('ascii')


def js_safe(code: str) -> str:
    """جلوگیری از بسته‌شدن تگ اسکریپت"""
    return code.replace('</script', '<\\/script').replace('<!--', '<\\!--')


def jpeg_b64_bytes(img, quality: int) -> bytes:
    buf = io.BytesIO()
    img.save(buf, 'JPEG', quality=quality, optimize=True, progressive=True)
    return buf.getvalue()


def build_theme_bg_js() -> str:
    """ماژول دارایی تم‌ها از پوشهٔ Background — تعبیهٔ Data URI + بندانگشتی + متادیتا.

    نام تم = دقیقاً نام فایل (بدون پسوند). فایل اصلی دست‌نخورده؛ نسخهٔ Build با
    فشرده‌سازی q85 و همان ابعاد ساخته می‌شود (بدون اعوجاج).
    """
    try:
        from PIL import Image
    except ImportError:
        raise SystemExit('پیش‌نیاز Build: pillow (pip install pillow) — برای بهینه‌سازی تصاویر تم')

    if not BG_DIR.is_dir():
        raise SystemExit('پوشهٔ Background/ پیدا نشد — تصاویر تم‌ها لازم است')

    present = {p.name for p in BG_DIR.iterdir() if p.suffix.lower() in ('.jpeg', '.jpg', '.png')}
    missing = [f for f, _ in THEME_SOURCES if f not in present]
    if missing:
        raise SystemExit(f'تصویر تم یافت نشد: {missing} — پوشهٔ Background ناقص است')

    data, thumb, meta, order, names = {}, {}, {}, [], {}
    total = 0
    for fname, tid in THEME_SOURCES:
        path = BG_DIR / fname
        img = Image.open(path)
        w, h = img.size
        if img.mode != 'RGB':
            img = img.convert('RGB')
        raw = jpeg_b64_bytes(img, BG_QUALITY)
        total += len(raw)
        data[tid] = 'data:image/jpeg;base64,' + base64.b64encode(raw).decode('ascii')

        im2 = img.copy()
        im2.thumbnail((THUMB_W, 4096))
        traw = jpeg_b64_bytes(im2, 72)
        thumb[tid] = 'data:image/jpeg;base64,' + base64.b64encode(traw).decode('ascii')

        order.append(tid)
        names[tid] = path.stem          # نام تم = نام فایل بدون پسوند
        meta[tid] = {'w': w, 'h': h, 'file': fname}

    def dump(obj):
        return json_dump_js(obj)

    js = (
        '/* تولیدشده توسط tools/build_app.py — دارایی تم‌ها؛ ویرایش دستی ممنوع */\n'
        "/* eslint-disable */'use strict';\n"
        'var LG_G = (typeof window !== "undefined") ? window : globalThis;\n'
        'LG_G.LGThemeBG = {\n'
        f'  order: {dump(order)},\n'
        f'  names: {dump(names)},\n'
        f'  meta: {dump(meta)},\n'
        f'  data: {dump(data)},\n'
        f'  thumb: {dump(thumb)},\n'
        '  dpiNote: "ابعاد اصلی تصاویر تم حفظ شده است (بدون بزرگ‌نمایی مصنوعی)؛ '
        'کیفیت چاپ واقعی متناسب با رزولوشن اصلی تصویر هر تم است."\n'
        '};\n'
    )
    kb = total // 1024
    print(f'OK — تم‌ها: {len(order)} تصویر تعبیه‌شده ({kb} KB بعد از بهینه‌سازی q{BG_QUALITY})')
    return js


def build_help_shots_js() -> str:
    """تصاویر واقعیِ خود برنامه برای مرکز راهنما (بخش ۶ v1.5.0).

    تصاویر با tools/capture_help_shots.py از خود اپ واقعی (نسخهٔ engine) گرفته و
    فشرده در assets/help-shots/*.jpg ذخیره می‌شوند؛ Build فقط تعبیه می‌کند.
    پوشهٔ خالی/غایب = بدون تصویر (متن‌ها کامل‌اند؛ تست همین را چک می‌کند).
    """
    import json
    shots_dir = ROOT / 'assets' / 'help-shots'
    data = {}
    if shots_dir.is_dir():
        for p in sorted(shots_dir.glob('*.jpg')):
            b64 = base64.b64encode(p.read_bytes()).decode('ascii')
            data[p.stem] = 'data:image/jpeg;base64,' + b64
    js = (
        '/* تولیدشده توسط tools/build_app.py — تصاویر راهنما؛ ویرایش دستی ممنوع */\n'
        "/* eslint-disable */'use strict';\n"
        'var LG_G = (typeof window !== "undefined") ? window : globalThis;\n'
        f'LG_G.LGHelpShots = {json.dumps(data, ensure_ascii=False).replace("</", "<\\/")};\n'
    )
    if data:
        total = sum(len(v) for v in data.values())
        print(f'OK — راهنما: {len(data)} تصویر واقعی تعبیه‌شده ({total // 1024} KB)')
    else:
        print('هشدار — تصاویر راهنما پیدا نشد (assets/help-shots خالی است)')
    return js


def json_dump_js(obj) -> str:
    """JSON با اطمینان از عدم بسته‌شدن تگ اسکریپت."""
    import json
    s = json.dumps(obj, ensure_ascii=False, separators=(',', ':'))
    return s.replace('</', '<\\/')


def build(mode='standalone') -> str:
    if mode not in BUILD_MODES:
        raise SystemExit(f'حالت Build نامعتبر: {mode} (مجاز: {BUILD_MODES})')
    html = read(SRC / 'template.html')

    # آیکون‌ها → عنصر با data-icon
    html = re.sub(r'__I_([A-Z]+)__',
                  lambda m: f'<i data-icon="{m.group(1).lower()}"></i>', html)

    # فاوآیکون برند (منبع تک‌: assets/brand — هم‌هندسهٔ آیکون EXE/نصاب)
    if not FAVICON.exists():
        raise SystemExit('فاوآیکون برند پیدا نشد: assets/brand/favicon.png (tools/make_vistora_icons.py)')
    html = html.replace('__FAVICON__',
                        'data:image/png;base64,' + base64.b64encode(FAVICON.read_bytes()).decode('ascii'))

    # CSS + فونت‌ها
    css = read(SRC / 'styles' / 'app.css')
    for token, weight in CSS_TOKENS.items():
        css = css.replace(token, font_b64(weight))
    for token, fname in EXTRA_FONTS:
        p = FONTS / fname
        if p.exists():
            css = css.replace(token, base64.b64encode(p.read_bytes()).decode('ascii'))
        else:
            raise SystemExit(f'فایل فونت پیدا نشد: {p}')
    html = html.replace('__APP_CSS__', css)

    # کتابخانه‌ها
    html = html.replace('__LIB_DOM2IMG__', js_safe(read(LIBS / 'dom-to-image-more.min.js')))
    html = html.replace('__LIB_PPTX__', js_safe(read(LIBS / 'pptxgen.bundle.min.js')))

    # اسکریپت‌های برنامه (توکن حالت ذخیره‌سازی در storage.js جایگزین می‌شود)
    parts = []
    for rel in JS_PARTS:
        if rel == 'generated:theme-bg':
            parts.append(build_theme_bg_js())
            continue
        if rel == 'generated:help-shots':
            parts.append(build_help_shots_js())
            continue
        p = SRC / rel
        if not p.exists():
            raise SystemExit(f'فایل منبع پیدا نشد: {p}')
        code = read(p)
        if rel == 'modules/storage.js':
            code = code.replace('__BUILD_MODE__', mode)
        if rel == 'modules/help.js':
            # (2.1.1 فاز ۳) کاتالوگ راهنما — منبع واحد engine/help_topics.json:
            # استندالون = درون‌خطی کامل (تک‌کاربره)؛ engine = null و بارگذاری
            # از api/help/catalog (در حالت سرور فیلترشده بر اساس مجوز کاربر).
            help_src = ROOT / 'engine' / 'help_topics.json'
            if mode == 'standalone':
                catalog = json.loads(help_src.read_text(encoding='utf-8'))
                code = code.replace('__HELP_CATALOG__',
                                    json.dumps(catalog, ensure_ascii=False).replace('</', '<\\/'))
            else:
                code = code.replace('__HELP_CATALOG__', 'null')
        parts.append(code)
    html = html.replace('__JS_ALL__', js_safe('\n\n'.join(parts)))

    # بررسی توکن جامانده
    leftover = re.findall(r'__[A-Z0-9_]+__', html)
    if leftover:
        raise SystemExit(f'توکن جامانده: {sorted(set(leftover))}')

    return html


def main():
    ap = argparse.ArgumentParser(description='سازندهٔ رسمی اپلیکیشن ویستورا (VISTORA)')
    ap.add_argument('outs', nargs='*', help='مسیر(های) خروجی؛ پیش‌فرض vistora.html')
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
