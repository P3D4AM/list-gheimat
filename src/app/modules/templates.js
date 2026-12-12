/* ------------------------------------------------------------------
 * Templates — موتور قالب: قالب‌بندی صفحات، رجیستری ۲۰ قالب، مناطق امن محتوا
 *
 * لایه‌های جداشده (بخش ۵ مأموریت):
 *   Background  — تصویر پس‌زمینهٔ کاربر (Nano Banana) یا جایگزین امن CSS/SVG
 *   Decorative  — موتیف‌های تزئینی برداریِ خودِ قالب (بدون متن/جدول/قیمت)
 *   Content     — موتورهای چیدمان (table/cards/editorial) در مناطق امن
 *   Data        — محصولات واقعی کاربر (هیچ دادهٔ هاردکد اینجا نیست)
 *   Typography  — تنظیمات فونت/مقیاس هر قالب
 *   Pagination  — قواعد صفحه‌بندی هر قالب/قالب‌بندی
 *
 * افزودن قالب جدید = افزودن یک شیء T به آرایهٔ TEMPLATES (بدون تغییر موتور).
 * ------------------------------------------------------------------ */
'use strict';
/* سازگاری Node (تست واحد): بدون DOM کار می‌کند */
var LG_G = (typeof window !== 'undefined') ? window : globalThis;
function escAttr(s) {
  return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;')
    .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

/* ============ ۱) قالب‌بندی‌های صفحه (Section 3) ============ */
/* w/h: پیکسل CSS پیش‌نمایش (۹۶dpi) — rw/rh: رزولوشن رندر خروجی — pt: اندازهٔ PDF */
var FORMATS = {
  a4p: {
    key: 'a4p', name: 'A4 عمودی', sub: '۲۱۰×۲۹۷ میلی‌متر',
    w: 794, h: 1123, rw: 2480, rh: 3508,
    pt: 595.28, ptH: 841.89, ratio: 'a4p',
  },
  a4l: {
    key: 'a4l', name: 'A4 افقی', sub: '۲۹۷×۲۱۰ میلی‌متر',
    w: 1123, h: 794, rw: 3508, rh: 2480,
    pt: 841.89, ptH: 595.28, ratio: 'a4l',
  },
  mobile: {
    key: 'mobile', name: 'موبایل (۹:۱۶)', sub: '۱۴۴۰×۲۵۶۰ پیکسل',
    w: 432, h: 768, rw: 1440, rh: 2560,
    pt: 324, ptH: 576, ratio: 'mob',
  },
};
var FORMAT_KEYS = ['a4p', 'a4l', 'mobile'];

function fmt(key) { return FORMATS[key] || FORMATS.a4p; }
function exportScale(key) { var f = fmt(key); return f.rw / f.w; } /* ضریب رندر خروجی */

/* ============ ۲) مناطق امن محتوا (Section 8) ============ */
/* مختصات نسبی ۰..۱؛ مستقل از رزولوشن. هر قالب/قالب‌بندی مجموعهٔ خودش را دارد. */
function R(x, y, w, h) { return { x: x, y: y, w: w, h: h }; }

/* مناطق پیش‌فرض هر قالب‌بندی (پس‌زمینهٔ تزئینی لبه‌ها را اشغال می‌کند؛ محتوا داخل حاشیهٔ امن می‌ماند) */
var DEFAULT_REGIONS = {
  a4p: {
    logo: R(0.06, 0.052, 0.88, 0.10),
    meta: R(0.06, 0.162, 0.88, 0.052),
    content: R(0.058, 0.235, 0.884, 0.675),
    promo: R(0.06, 0.912, 0.88, 0.036),
    footer: R(0.06, 0.948, 0.88, 0.048),
  },
  a4l: {
    logo: R(0.05, 0.058, 0.90, 0.115),
    meta: R(0.05, 0.178, 0.90, 0.05),
    content: R(0.048, 0.245, 0.904, 0.645),
    promo: R(0.05, 0.90, 0.90, 0.04),
    footer: R(0.05, 0.942, 0.90, 0.05),
  },
  mobile: {
    logo: R(0.075, 0.048, 0.85, 0.115),
    meta: R(0.075, 0.172, 0.85, 0.06),
    content: R(0.07, 0.25, 0.86, 0.655),
    promo: R(0.075, 0.908, 0.85, 0.042),
    footer: R(0.075, 0.95, 0.85, 0.044),
  },
};

/* نرمال‌سازی/گیراندن مناطق — ورودی ناامن هرگز صفحه را نمی‌شکند */
function resolveRegions(tpl, formatKey) {
  var def = (tpl.regions && tpl.regions[formatKey]) || DEFAULT_REGIONS[formatKey];
  var out = {};
  Object.keys(DEFAULT_REGIONS[formatKey]).forEach(function (k) {
    var r = def[k] || DEFAULT_REGIONS[formatKey][k];
    function cl(v, fb) { return (typeof v === 'number' && isFinite(v) && v >= 0 && v <= 1) ? Math.min(1, v) : fb; }
    var dr = DEFAULT_REGIONS[formatKey][k];
    out[k] = {
      x: cl(r.x, dr.x), y: cl(r.y, dr.y),
      w: cl(r.w, dr.w), h: cl(r.h, dr.h),
    };
    /* پوشش و بریدگی منطقی: محتوا هرگز از صفحه بیرون نمی‌رود */
    out[k].w = Math.min(out[k].w, 1 - out[k].x);
    out[k].h = Math.min(out[k].h, 1 - out[k].y);
  });
  return out;
}

/* ============ ۳) موتیف‌های تزئینی برداری (بدون متن/قیمت/جدول) ============ */
function decorSvg(tpl, w, h) {
  var p = tpl.palette;
  var k = tpl.decor || 'soft';
  var s = '<svg class="decor-svg" viewBox="0 0 ' + w + ' ' + h + '" preserveAspectRatio="none" aria-hidden="true">';
  if (k === 'geometric') {
    s += '<circle cx="' + (w - 40) + '" cy="34" r="120" fill="' + p.primary + '" fill-opacity="0.07"/>' +
      '<circle cx="' + (w - 40) + '" cy="34" r="64" fill="' + p.primary + '" fill-opacity="0.05"/>' +
      '<path d="M0,' + h + ' L' + (w * 0.22) + ',' + (h * 0.86) + ' L' + (w * 0.46) + ',' + h + ' Z" fill="' + p.dark + '" fill-opacity="0.05"/>' +
      '<path d="M' + w + ',0 L' + (w * 0.72) + ',' + (h * 0.10) + ' L' + w + ',' + (h * 0.22) + ' Z" fill="' + p.primary + '" fill-opacity="0.06"/>';
  } else if (k === 'editorial') {
    s += '<rect x="0" y="0" width="' + w + '" height="' + (h * 0.30) + '" fill="' + p.dark + '" fill-opacity="0.045"/>' +
      '<circle cx="' + (w * 0.12) + '" cy="' + (h * 0.315) + '" r="' + (w * 0.035) + '" fill="' + p.accent + '" fill-opacity="0.5"/>' +
      '<path d="M' + (w * 0.55) + ',' + (h * 0.30) + ' h' + (w * 0.30) + '" stroke="' + p.accent + '" stroke-opacity="0.5" stroke-width="1.5"/>';
  } else if (k === 'lux') {
    s += '<path d="M0,4 L' + w + ',4" stroke="' + p.gold + '" stroke-opacity="0.55" stroke-width="2"/>' +
      '<path d="M0,' + (h - 4) + ' L' + w + ',' + (h - 4) + '" stroke="' + p.gold + '" stroke-opacity="0.55" stroke-width="2"/>' +
      '<circle cx="' + (w * 0.5) + '" cy="' + (h * 0.5) + '" r="' + (w * 0.42) + '" fill="none" stroke="' + p.gold + '" stroke-opacity="0.10" stroke-width="1"/>';
  } else if (k === 'tech') {
    s += '<path d="M0,0 L' + (w * 0.3) + ',0" stroke="' + p.primary + '" stroke-opacity="0.4" stroke-width="3"/>' +
      '<g stroke="' + p.primary + '" stroke-opacity="0.08">';
    for (var i = 1; i <= 6; i++) {
      var yy = (h * 0.30) + i * (h * 0.09);
      s += '<path d="M0,' + yy + ' L' + w + ',' + yy + '"/>';
    }
    s += '</g>';
  } else if (k === 'nature') {
    s += '<path d="M0,' + (h * 0.9) + ' q' + (w * 0.25) + ',-' + (h * 0.09) + ' ' + (w * 0.5) + ',0 t' + (w * 0.5) + ',0 L' + w + ',' + h + ' L0,' + h + ' Z" fill="' + p.primary + '" fill-opacity="0.06"/>' +
      '<circle cx="' + (w * 0.16) + '" cy="' + (h * 0.86) + '" r="14" fill="' + p.primary + '" fill-opacity="0.12"/>' +
      '<circle cx="' + (w * 0.24) + '" cy="' + (h * 0.91) + '" r="9" fill="' + p.primary + '" fill-opacity="0.10"/>';
  } else { /* soft (پیش‌فرض) */
    s += '<circle cx="' + (w * 0.92) + '" cy="' + (h * 0.06) + '" r="' + (w * 0.13) + '" fill="' + p.primary + '" fill-opacity="0.06"/>' +
      '<circle cx="' + (w * 0.05) + '" cy="' + (h * 0.95) + '" r="' + (w * 0.16) + '" fill="' + p.dark + '" fill-opacity="0.05"/>';
  }
  s += '</svg>';
  return s;
}

/* ============ ۴) جایگزین امن پس‌زمینه (Section 7) ============ */
/* قالب بدون دارایی کاربر هرگز نمی‌شکند — گرادیان/موتیف هویت بصری قالب را می‌سازد */
function fallbackBgCss(tpl) {
  var p = tpl.palette;
  if (tpl.decor === 'lux') {
    return 'linear-gradient(160deg,' + p.soft + ' 0%,' + p.tint + ' 55%,' + p.soft + ' 100%)';
  }
  if (tpl.decor === 'editorial') {
    return 'linear-gradient(180deg,' + p.tint + ' 0%,' + p.bg + ' 34%,' + p.bg + ' 100%)';
  }
  if (tpl.decor === 'tech') {
    return 'linear-gradient(135deg,' + p.bg + ' 0%,' + p.tint + ' 60%,' + p.bg + ' 100%)';
  }
  return 'linear-gradient(168deg,' + p.tint + ' 0%,' + p.bg + ' 42%,' + p.soft + ' 100%)';
}

/* ============ ۵) رجیستری قالب‌ها (Sections 5+6) ============ */
/* status:
   'ready'   — قالب کامل: پالت/تایپوگرافی/مناطق/قواعد صفحه‌بندی نهایی + پشتیبانی سه چیدمان
   'catalog' — ثبت‌شده در کاتالوگ با هویت بصری مشخص؛ در انتظار پس‌زمینهٔ گرافیکی کاربر
               (با جایگزین امن کار می‌کند و دادهٔ کاربر را از دست نمی‌دهد) */

function TPL_BASE(id, name, desc, category, palette, decor, opts) {
  return {
    id: id, version: 1, name: name, desc: desc, category: category,
    status: (opts && opts.status) || 'catalog',
    formats: (opts && opts.formats) || FORMAT_KEYS,
    layouts: (opts && opts.layouts) || { preferred: 'cards', supported: ['table', 'cards', 'editorial'] },
    palette: palette,
    decor: decor,
    fonts: (opts && opts.fonts) || { scale: 1, headScale: 1.12, priceScale: 1 },
    spacing: (opts && opts.spacing) || { blockGap: 14, lineGap: 8, radius: 14 },
    cards: (opts && opts.cards) || { perRow: { a4p: 3, a4l: 4, mobile: 1 }, imgRatio: 2 / 1 },
    pagination: (opts && opts.pagination) || {
      keepTitleWithFirst: true, repeatTableHead: true, minFill: 0.35,
    },
    effects: (opts && opts.effects) || { shadows: true },
    regions: (opts && opts.regions) || null, /* null = پیش‌فرض قالب‌بندی */
    compat: { appMin: '1.3.0' },
  };
}

var TEMPLATES = [
  /* ---------- سه قالب مرجع کامل (Section 15) ---------- */
  TPL_BASE('classic-formal', 'کلاسیک رسمی', 'جدول رسمی با سطرهای راه‌راه و تایپوگرافی اداری؛ مناسب لیست‌های طولانی و رسمی',
    'permanent',
    { primary: '#1f3a5f', dark: '#15293f', tint: '#eef2f7', band: '#dde6f0', soft: '#f7f9fc', bg: '#ffffff', text: '#1a2433', accent: '#8a6d2f', gold: '#b9962f', price: '#15293f', onPrimary: '#ffffff' },
    'soft',
    { status: 'ready', layouts: { preferred: 'table', supported: ['table', 'cards', 'editorial'] },
      fonts: { scale: 0.97, headScale: 1.05, priceScale: 1 },
      spacing: { blockGap: 12, lineGap: 6, radius: 8 }, effects: { shadows: false },
      cards: { perRow: { a4p: 3, a4l: 5, mobile: 1 }, imgRatio: 2 / 1 } }),
  TPL_BASE('modern-geometric', 'مدرن هندسی', 'کارت‌های رنگی با هندسهٔ ساده و سایهٔ نرم؛ مناسب کاتالوگ تصویری',
    'permanent',
    { primary: '#2563eb', dark: '#1e40af', tint: '#e8effc', band: '#d3e2fb', soft: '#f5f8fe', bg: '#ffffff', text: '#111827', accent: '#f59f00', gold: '#f59f00', price: '#1e40af', onPrimary: '#ffffff' },
    'geometric',
    { status: 'ready', layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] },
      fonts: { scale: 1, headScale: 1.15, priceScale: 1.05 },
      spacing: { blockGap: 14, lineGap: 8, radius: 16 },
      cards: { perRow: { a4p: 3, a4l: 4, mobile: 1 }, imgRatio: 2 / 1 } }),
  TPL_BASE('editorial-magazine', 'مجله‌ای', 'چیدمان نامتقارن با تصویر بزرگ و فضای سفید کنترل‌شده؛ برای لیست‌های ممتاز',
    'permanent',
    { primary: '#111111', dark: '#000000', tint: '#f3efe9', band: '#e7e0d5', soft: '#faf8f4', bg: '#fdfcf9', text: '#141414', accent: '#b45309', gold: '#a16207', price: '#111111', onPrimary: '#f7f4ee' },
    'editorial',
    { status: 'ready', layouts: { preferred: 'editorial', supported: ['cards', 'editorial', 'table'] },
      fonts: { scale: 1.03, headScale: 1.3, priceScale: 1.1 },
      spacing: { blockGap: 22, lineGap: 10, radius: 4 },
      cards: { perRow: { a4p: 3, a4l: 4, mobile: 1 }, imgRatio: 2 / 1 },
      pagination: { keepTitleWithFirst: true, repeatTableHead: false, minFill: 0.4 } }),

  /* ---------- فصلی (۴) ---------- */
  TPL_BASE('seasonal-spring', 'بهار', 'شکوفه، سبز تازه و صورتی — حال‌وهوای نوروز', 'seasonal',
    { primary: '#2f9e63', dark: '#1e6b44', tint: '#eaf7ef', band: '#d8f0e2', soft: '#f7fbf9', bg: '#ffffff', text: '#14231b', accent: '#e05c8a', gold: '#7c8f3f', price: '#1e6b44', onPrimary: '#ffffff' },
    'nature', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
  TPL_BASE('seasonal-summer', 'تابستان', 'فیروزه‌ای، آبی و آفتاب — حس تازگی', 'seasonal',
    { primary: '#0e9bb5', dark: '#155e75', tint: '#e0f5f9', band: '#c7edf5', soft: '#f4fbfd', bg: '#ffffff', text: '#0f2430', accent: '#f59f00', gold: '#f59f00', price: '#155e75', onPrimary: '#ffffff' },
    'geometric', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
  TPL_BASE('seasonal-autumn', 'پاییز', 'مسی، نارنجی و برگ — حال‌وهوای گرم', 'seasonal',
    { primary: '#c2410c', dark: '#7c2d12', tint: '#fdf1e7', band: '#f6e3d3', soft: '#fef9f5', bg: '#ffffff', text: '#2b1608', accent: '#a16207', gold: '#a16207', price: '#9a3412', onPrimary: '#ffffff' },
    'nature', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
  TPL_BASE('seasonal-winter', 'زمستان', 'آبی یخی، نقره‌ای و بلورین', 'seasonal',
    { primary: '#1f5f8b', dark: '#123e5c', tint: '#e8f1f8', band: '#d6e7f3', soft: '#f5f9fc', bg: '#ffffff', text: '#0f2029', accent: '#0e9bb5', gold: '#7c9dae', price: '#123e5c', onPrimary: '#ffffff' },
    'soft', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),

  /* ---------- مناسبتی (۸) ---------- */
  TPL_BASE('occasion-yalda', 'شب یلدا', 'سرمه‌ای شب، انار و طلایی — بلندترین شب سال', 'occasion',
    { primary: '#7f1d1d', dark: '#450a0a', tint: '#fdecec', band: '#f9d9d9', soft: '#fff7f7', bg: '#fffafa', text: '#2b0b0b', accent: '#e11d48', gold: '#d4a017', price: '#7f1d1d', onPrimary: '#fff5f5' },
    'lux', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
  TPL_BASE('occasion-nowruz', 'نوروز', 'سبزی سفرهٔ هفت‌سین و طلایی بهار', 'occasion',
    { primary: '#15803d', dark: '#14532d', tint: '#ecf7ef', band: '#d9f0e0', soft: '#f8fcf9', bg: '#ffffff', text: '#122b18', accent: '#0369a1', gold: '#d4a017', price: '#14532d', onPrimary: '#ffffff' },
    'nature', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
  TPL_BASE('occasion-ramadan', 'ماه رمضان', 'هلال، بنفش شب و روشنایی فانوس', 'occasion',
    { primary: '#4c3a91', dark: '#312e81', tint: '#efecfb', band: '#ddd8f3', soft: '#f8f7fd', bg: '#ffffff', text: '#1e1b3a', accent: '#b45309', gold: '#c2973f', price: '#312e81', onPrimary: '#ffffff' },
    'soft', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
  TPL_BASE('occasion-valentine', 'روز عشق', 'قرمز رمانتیک و گل‌سرخ', 'occasion',
    { primary: '#be123c', dark: '#881337', tint: '#fdeef2', band: '#f8dce4', soft: '#fff7f9', bg: '#ffffff', text: '#3b0a1a', accent: '#e11d48', gold: '#d4a017', price: '#881337', onPrimary: '#ffffff' },
    'soft', { layouts: { preferred: 'cards', supported: ['cards', 'editorial'] } }),
  TPL_BASE('occasion-women', 'روز زن', 'سرخابی ملایم و شکوفهٔ بهاری', 'occasion',
    { primary: '#a21caf', dark: '#701a75', tint: '#fbeaf9', band: '#f5d8f0', soft: '#fdf5fc', bg: '#ffffff', text: '#3b0d33', accent: '#db2777', gold: '#c2973f', price: '#701a75', onPrimary: '#ffffff' },
    'nature', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
  TPL_BASE('occasion-engineer', 'روز مهندس', 'آبی فنی و خطوط پلان', 'occasion',
    { primary: '#0f6fde', dark: '#1e3a8a', tint: '#e9f1fc', band: '#d4e5fa', soft: '#f5f9ff', bg: '#ffffff', text: '#0f1f33', accent: '#f59f00', gold: '#94a3b8', price: '#1e3a8a', onPrimary: '#ffffff' },
    'tech', { layouts: { preferred: 'table', supported: ['table', 'cards'] } }),
  TPL_BASE('occasion-teacher', 'روز معلم', 'سبز تخته‌سیاه و کرم کتاب', 'occasion',
    { primary: '#3f6212', dark: '#365314', tint: '#f3f8e8', band: '#e5efd3', soft: '#fafbf4', bg: '#ffffff', text: '#22300f', accent: '#b45309', gold: '#a16207', price: '#365314', onPrimary: '#ffffff' },
    'soft', { layouts: { preferred: 'table', supported: ['table', 'cards'] } }),
  TPL_BASE('occasion-discount', 'جشنوارهٔ تخفیف', 'قرمز-نارنجی پرانرژی برای کمپین‌های فروش', 'occasion',
    { primary: '#dc2626', dark: '#991b1b', tint: '#fdeceb', band: '#fbd5d3', soft: '#fff6f5', bg: '#ffffff', text: '#370b0b', accent: '#ea580c', gold: '#f59f00', price: '#991b1b', onPrimary: '#ffffff' },
    'geometric', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),

  /* ---------- تجاری دائمی (۸ — سه مورد مرجع بالا + این ۵) ---------- */
  TPL_BASE('luxury-gold', 'لوکس مشکی‌طلایی', 'مشکی مخملی با خطوط طلایی؛ حس برند گران‌قیمت', 'permanent',
    { primary: '#1b1b1f', dark: '#0d0d10', tint: '#f4f0e6', band: '#e8dfc9', soft: '#faf8f2', bg: '#101014', text: '#f2ecdd', accent: '#d4af37', gold: '#d4af37', price: '#e5c96b', onPrimary: '#f2ecdd' },
    'lux', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] },
      fonts: { scale: 1, headScale: 1.2, priceScale: 1.08 } }),
  TPL_BASE('minimal-white', 'مینیمال سفید', 'سفید خالص، خط‌های نازک و فضای خلوت', 'permanent',
    { primary: '#111827', dark: '#0b0f19', tint: '#f6f7f9', band: '#eceff3', soft: '#fafbfc', bg: '#ffffff', text: '#111827', accent: '#6b7280', gold: '#9ca3af', price: '#111827', onPrimary: '#ffffff' },
    'soft', { layouts: { preferred: 'table', supported: ['table', 'cards'] },
      spacing: { blockGap: 18, lineGap: 10, radius: 6 }, effects: { shadows: false } }),
  TPL_BASE('tech-industrial', 'تکنولوژیک و صنعتی', 'فولادی، آبی مکانیکی و خطوط دقیق', 'permanent',
    { primary: '#374151', dark: '#1f2937', tint: '#eef1f5', band: '#dde3ea', soft: '#f7f8fa', bg: '#ffffff', text: '#111827', accent: '#0e9bb5', gold: '#64a5b8', price: '#1f2937', onPrimary: '#ffffff' },
    'tech', { layouts: { preferred: 'table', supported: ['table', 'cards'] } }),
  TPL_BASE('medical-care', 'پزشکی و سلامت', 'فیروزه‌ای ملایم و سفید بهداشتی', 'permanent',
    { primary: '#0891b2', dark: '#155e75', tint: '#e6f7fb', band: '#cdecf7', soft: '#f4fcfe', bg: '#ffffff', text: '#0c2a33', accent: '#10b981', gold: '#7dd3c0', price: '#155e75', onPrimary: '#ffffff' },
    'soft', { layouts: { preferred: 'table', supported: ['table', 'cards', 'editorial'] },
      spacing: { blockGap: 12, lineGap: 8, radius: 12 } }),
  TPL_BASE('beauty-cosmetics', 'زیبایی و آرایشی', 'رزگلد ملایم و کرم برای برندهای زیبایی', 'permanent',
    { primary: '#be185d', dark: '#9d174d', tint: '#fceff5', band: '#f8dce9', soft: '#fef6fa', bg: '#ffffff', text: '#3d0b24', accent: '#db2777', gold: '#d4a017', price: '#9d174d', onPrimary: '#ffffff' },
    'nature', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
  TPL_BASE('nature-organic', 'طبیعت و ارگانیک', 'سبز گیاهی، قهوه‌ای خاک و بافت طبیعی', 'permanent',
    { primary: '#4d7c0f', dark: '#3f6212', tint: '#f0f7e6', band: '#e0eed0', soft: '#f9fcf4', bg: '#ffffff', text: '#1f2a0d', accent: '#a16207', gold: '#a16207', price: '#3f6212', onPrimary: '#ffffff' },
    'nature', { layouts: { preferred: 'cards', supported: ['table', 'cards', 'editorial'] } }),
];

/* ============ ۶) حل‌کنندهٔ قالب ============ */
var _tplCache = {};
function getTemplate(id) {
  if (_tplCache[id]) return _tplCache[id];
  for (var i = 0; i < TEMPLATES.length; i++) {
    if (TEMPLATES[i].id === id) { _tplCache[id] = TEMPLATES[i]; return TEMPLATES[i]; }
  }
  return null;
}
function defaultTemplateId() { return 'modern-geometric'; }
function safeTemplate(id) {
  var t = getTemplate(id);
  return t || getTemplate(defaultTemplateId());
}
function safeLayoutFor(tpl, layout) {
  if (tpl && tpl.layouts && tpl.layouts.supported && tpl.layouts.supported.indexOf(layout) >= 0) return layout;
  return tpl ? tpl.layouts.preferred : 'cards';
}
/* اعتبارسنجی سازگاری قالب+قالب‌بندی (تست‌ها: Section 13) */
function templateSupports(tplId, formatKey, layout) {
  var t = getTemplate(tplId);
  if (!t) return { ok: false, reason: 'unknown-template' };
  var fmtOk = t.formats.indexOf(formatKey) >= 0;
  var layOk = !layout || t.layouts.supported.indexOf(layout) >= 0;
  if (!fmtOk) return { ok: false, reason: 'unsupported-format', supported: t.formats };
  if (!layOk) return { ok: false, reason: 'unsupported-layout', supported: t.layouts.supported };
  return { ok: true, template: t };
}

/* ============ ۷) پس‌زمینه‌های کاربر (Section 7) ============ */
/* settings.backgrounds = { tplId: { a4p:url, a4l:url, mobile:url } }
   url: Data URL (حالت مستقل) یا /files/images/custom/… (حالت موتور — مسیر نسبی) */
function bgOf(state, tplId, formatKey) {
  var bgs = (state && state.settings && state.settings.backgrounds) || {};
  var slot = bgs[tplId] || {};
  var v = slot[formatKey];
  var V = (typeof window !== 'undefined') ? window.PriceValidate : globalThis.PriceValidate;
  return (v && V && V.isImage(v)) ? v : '';
}
/* جایگزین امن: بدون دارایی، قالب با گرادیان+موتیف کار می‌کند */
function bgLayersHtml(tpl, state, formatKey) {
  var f = fmt(formatKey);
  var user = bgOf(state, tpl.id, formatKey);
  if (user) {
    return '<div class="bg-layer user" style="background:' + fallbackBgCss(tpl) + '">' +
      '<img src="' + escAttr(user) + '" alt=""></div>';
  }
  return '<div class="bg-layer fallback" style="background:' + fallbackBgCss(tpl) + '">' +
    decorSvg(tpl, f.w, f.h) + '</div>';
}

/* رجیستری عمومی برای UI/تست‌ها */
var LGTemplates = {
  FORMATS: FORMATS,
  FORMAT_KEYS: FORMAT_KEYS,
  fmt: fmt,
  exportScale: exportScale,
  DEFAULT_REGIONS: DEFAULT_REGIONS,
  resolveRegions: resolveRegions,
  all: function () { return TEMPLATES.slice(); },
  get: getTemplate,
  safe: safeTemplate,
  safeLayoutFor: safeLayoutFor,
  templateSupports: templateSupports,
  bgOf: bgOf,
  bgLayersHtml: bgLayersHtml,
  fallbackBgCss: fallbackBgCss,
  decorSvg: decorSvg,
  defaultId: defaultTemplateId,
  readyCount: function () { return TEMPLATES.filter(function (t) { return t.status === 'ready'; }).length; },
  totalCount: function () { return TEMPLATES.length; },
};
LG_G.LGTemplates = LGTemplates;
