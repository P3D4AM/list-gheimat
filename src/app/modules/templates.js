/* ------------------------------------------------------------------
 * Templates — رجیستری ۱۳ تم تصویری + قالب‌بندی‌ها + مناطق امن (فاز v1.3.0)
 *
 * فلسفه (مأموریت v1.3.0):
 *   هویت بصری هر تم = تصویر پس‌زمینهٔ واقعی او (از پوشهٔ Background؛
 *   نام تم = دقیقاً نام فایل تصویر). تصویر فقط تزئین/هویت است؛ همهٔ
 *   اجزای پویا (عنوان، جدول، قیمت‌ها، تاریخ، صفحه، پاورقی) توسط موتور
 *   رسم می‌شوند — هیچ متن/جدولی داخل تصویر فرض نمی‌شود.
 *
 *   سیستم تم‌های قدیمی (۲۰ تم SVG/رنگی) به‌طور کامل حذف شد؛ موتور اصلی
 *   رندر/صفحه‌بندی/خروجی دست‌نخورده ماند. شناسه‌های قدیمی با
 *   LGThemeCfg.migrateTemplateId روی تم واقعی جدید نگاشت می‌شوند.
 *
 * لایه‌ها:
 *   Background  — تصویر تم (تعبیه‌شده، آفلاین) یا تصویر سفارشی کاربر
 *   Content     — سه موتور چیدمان (table/cards/editorial) در مناطق امن
 *   Data        — محصولات واقعی کاربر (هیچ دادهٔ هاردکد اینجا نیست)
 *   Typography  — فونت/اندازه‌ها از پیکربندی تم×قالب‌بندی (LGThemeCfg)
 *   Pagination  — قواعد صفحه‌بندی مشترک موتور (render.js)
 *
 * افزودن تم جدید = افزودن تصویر به Background/ + معرفی نام فایل در
 * tools/build_app.py؛ بدون هیچ تغییری در موتور رندر.
 * ------------------------------------------------------------------ */
'use strict';
/* سازگاری Node (تست واحد): بدون DOM کار می‌کند */
var LG_G = (typeof window !== 'undefined') ? window : globalThis;
function escAttr(s) {
  return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;')
    .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

/* ============ ۱) قالب‌بندی‌های صفحه ============ */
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
  /* دو فرمت موبایل مستقل (v1.4.0 — Section ۵): 9:19.5 پیش‌فرض موبایل،
   * 9:16 برای گوشی‌های قدیمی‌تر؛ تنظیمات/مناطق/خروجی هرکدام جدا است. */
  mobile95: {
    key: 'mobile95', name: 'موبایل (۹:۱۹٫۵)', sub: '۱۴۴۰×۳۱۲۰ پیکسل',
    w: 432, h: 936, rw: 1440, rh: 3120,
    pt: 324, ptH: 702, ratio: 'mob',
  },
  mobile: {
    key: 'mobile', name: 'موبایل (۹:۱۶)', sub: '۱۴۴۰×۲۵۶۰ پیکسل',
    w: 432, h: 768, rw: 1440, rh: 2560,
    pt: 324, ptH: 576, ratio: 'mob',
  },
};
var FORMAT_KEYS = ['a4p', 'a4l', 'mobile95', 'mobile'];

function fmt(key) { return FORMATS[key] || FORMATS.a4p; }
function exportScale(key) { var f = fmt(key); return f.rw / f.w; } /* ضریب رندر خروجی */
/* آیا این قالب‌بندی از خانوادهٔ موبایل است؟ (ردیف کارتی/تایپ درشت/اسلاید عمودی) */
function isMobileFormat(key) { return key === 'mobile' || key === 'mobile95'; }

/* ============ ۲) مناطق امن محتوا ============ */
/* مختصات نسبی ۰..۱؛ مستقل از رزولوشن. هر قالب‌بندی مجموعهٔ خودش را دارد.
 * کاربر می‌تواند منطقهٔ محتوای هر تم×قالب‌بندی را جابه‌جا کند
 * (themeConfig.region) — همه در مختصات نسبی ذخیره می‌شود. */
function R(x, y, w, h) { return { x: x, y: y, w: w, h: h }; }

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
  mobile95: {
    /* صفحهٔ بلندتر (۹:۱۹٫۵): سرصفحه همان، بلوک محتوا بلندتر (محصولات بیشتر در هر صفحه)،
     * پانویس چسبیده به پایین — نسبت ۴۳۲×۹۳۶ = ۹:۱۹٫۵ دقیق (بدون کشیدگی) */
    logo: R(0.075, 0.042, 0.85, 0.105),
    meta: R(0.075, 0.155, 0.85, 0.055),
    content: R(0.07, 0.225, 0.86, 0.68),
    promo: R(0.075, 0.915, 0.85, 0.04),
    footer: R(0.075, 0.956, 0.85, 0.042),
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
function resolveRegions(tpl, formatKey, regionOverride) {
  var def = (tpl.regions && tpl.regions[formatKey]) || DEFAULT_REGIONS[formatKey];
  var out = {};
  Object.keys(DEFAULT_REGIONS[formatKey]).forEach(function (k) {
    var r = def[k] || DEFAULT_REGIONS[formatKey][k];
    function cl(v, fb) { return (typeof v === 'number' && isFinite(v) && v >= 0 && v <= 1) ? Math.min(1, v) : fb; }
    var dr = DEFAULT_REGIONS[formatKey][k];
    var o = (regionOverride && k === 'content') ? regionOverride : null;
    out[k] = {
      x: cl(o ? o.x : r.x, dr.x), y: cl(o ? o.y : r.y, dr.y),
      w: cl(o ? o.w : r.w, dr.w), h: cl(o ? o.h : r.h, dr.h),
    };
    /* پوشش و بریدگی منطقی: محتوا هرگز از صفحه بیرون نمی‌رود */
    out[k].w = Math.min(out[k].w, 1 - out[k].x);
    out[k].h = Math.min(out[k].h, 1 - out[k].y);
  });
  return out;
}

/* ============ ۳) استایل هر تم ============
 * dark: تم‌های زمینهٔ تیره (متن روشن) — بلک فرایدی و روز مهندس
 * palette: رنگ‌های هویتی هم‌راستا با تصویر (سرستون/قیمت/تزئین)
 * defaults.base: پیکربندی پیش‌فرض (پس‌زمینه/سطح جدول/فونت) — v1.3.0
 * defaults.mobile: تنظیم خوانایی موبایل (سطح پررنگ‌تر) */
function defBase(o) {
  return {
    bg: { opacity: o && o.opacity != null ? o.opacity : 1, fit: 'cover', zoom: 1, x: 0.5, y: 0.5 },
    surface: {
      fill: (o && o.fill) || '#ffffff', fillAlpha: (o && o.fillAlpha != null) ? o.fillAlpha : 0.45,
      headFill: null, headText: null, line: null, lineW: 1, vlines: false,
      text: null, radius: 10, zebra: true, zebraFill: null, rowGap: 0, rowH: 1, padX: 1,
      cardGapH: 14, cardGapV: 14,
    },
    table: {
      cols: null, widths: null, alignH: 'auto', alignV: 'middle', wrap: 'wrap',
      price: { highlight: true, color: null, showOld: true, showOff: true, separator: true },
    },
    region: null,
    /* 3.2.0: پاصفحهٔ قابل جابه‌جایی؛ مختصات خالی = منطقهٔ امن پیش‌فرض قالب */
    footer: { x: null, y: null, w: null, h: null, lh: 1.55, gap: 0.35 },
    fonts: {
      family: 'vazirmatn', lh: 1.55, title: 1, head: 1, product: 1, price: 1, desc: 1, foot: 1,
      colorTitle: null, colorText: null, colorPrice: null, align: 'auto',
    },
  };
}

var THEME_STYLE = {
  'black-friday': {
    dark: true,
    desc: 'مشکی مخملی با روبان‌ها و لهجه‌های طلایی — حس جشنوارهٔ فروش ویژه',
    palette: { primary: '#b9962f', dark: '#0d0d10', tint: '#26221a', band: '#3a3320', soft: '#17171d', bg: '#101014', text: '#f2ecdd', accent: '#d4af37', gold: '#d4af37', price: '#e5c96b', onPrimary: '#171005' },
    base: defBase({ fill: '#101014', fillAlpha: 0.38 }),
    mobile: { surface: { fillAlpha: 0.52 } },
  },
  'spring': {
    dark: false,
    desc: 'شکوفه‌های بهاری، سبز تازه و صورتی — قاب گل‌دار مناسب بهار',
    palette: { primary: '#2f9e63', dark: '#1e6b44', tint: '#eaf7ef', band: '#d8f0e2', soft: '#f7fbf9', bg: '#fdfcf8', text: '#14231b', accent: '#e05c8a', gold: '#7c8f3f', price: '#1e6b44', onPrimary: '#ffffff' },
    base: defBase({ fill: '#ffffff', fillAlpha: 0.48 }),
    mobile: { surface: { fillAlpha: 0.6 } },
  },
  'summer': {
    dark: false,
    desc: 'برگ‌های استوایی و فیروزهٔ خنک — حال‌وهوای تابستان',
    palette: { primary: '#0e9bb5', dark: '#155e75', tint: '#e0f5f9', band: '#c7edf5', soft: '#f4fbfd', bg: '#fdfaf2', text: '#0f2430', accent: '#f59f00', gold: '#f59f00', price: '#155e75', onPrimary: '#ffffff' },
    base: defBase({ fill: '#ffffff', fillAlpha: 0.5 }),
    mobile: { surface: { fillAlpha: 0.6 } },
  },
  'discount-festival': {
    dark: false,
    desc: 'هندسهٔ قرمز-مشکی و مرکز کرم — کمپین تخفیف پرانرژی',
    palette: { primary: '#dc2626', dark: '#7f1d1d', tint: '#fdeceb', band: '#f3d5d3', soft: '#fff6f5', bg: '#f5efe4', text: '#3b0b0b', accent: '#b91c1c', gold: '#f59f00', price: '#991b1b', onPrimary: '#ffffff' },
    base: defBase({ fill: '#fffdf6', fillAlpha: 0.5 }),
    mobile: { surface: { fillAlpha: 0.62 } },
  },
  'ramadan': {
    dark: false,
    desc: 'قوس و فانوس ماه رمضان، سرمه‌ای و طلایی — سفرهٔ افطار',
    palette: { primary: '#312e81', dark: '#1e1b4b', tint: '#efecfb', band: '#ddd8f3', soft: '#f8f7fd', bg: '#f7f2e8', text: '#1e1b3a', accent: '#b45309', gold: '#c2973f', price: '#312e81', onPrimary: '#ffffff' },
    base: defBase({ fill: '#fffbf0', fillAlpha: 0.5 }),
    mobile: { surface: { fillAlpha: 0.6 } },
  },
  'women-day': {
    dark: false,
    desc: 'گل‌های بنفش و شکوفهٔ بهاری — مخصوص روز زن',
    palette: { primary: '#a21caf', dark: '#701a75', tint: '#fbeaf9', band: '#f5d8f0', soft: '#fdf5fc', bg: '#fdf9fb', text: '#3b0d33', accent: '#db2777', gold: '#c2973f', price: '#701a75', onPrimary: '#ffffff' },
    base: defBase({ fill: '#ffffff', fillAlpha: 0.48 }),
    mobile: { surface: { fillAlpha: 0.6 } },
  },
  'teacher-day': {
    dark: false,
    desc: 'کتاب، قلم و سبز کلاس — احترام به روز معلم',
    palette: { primary: '#3f6212', dark: '#365314', tint: '#f3f8e8', band: '#e5efd3', soft: '#fafbf4', bg: '#faf6ec', text: '#22300f', accent: '#b45309', gold: '#a16207', price: '#365314', onPrimary: '#ffffff' },
    base: defBase({ fill: '#fffdf4', fillAlpha: 0.5 }),
    mobile: { surface: { fillAlpha: 0.6 } },
  },
  'engineer-day': {
    dark: true,
    desc: 'مدار و چرخ‌دنده‌های طلایی روی سرمه‌ای تیره — روز مهندس',
    palette: { primary: '#0f1e33', dark: '#060b14', tint: '#16223a', band: '#26364e', soft: '#0d1526', bg: '#0a101c', text: '#e8edf7', accent: '#d4af37', gold: '#d4af37', price: '#f0d078', onPrimary: '#e3c05c' },
    base: defBase({ fill: '#0d1526', fillAlpha: 0.42 }),
    mobile: { surface: { fillAlpha: 0.55 } },
  },
  'winter': {
    dark: false,
    desc: 'برف، یخ و برگ‌های سرد — قاب زمستانی روشن',
    palette: { primary: '#1f5f8b', dark: '#123e5c', tint: '#e8f1f8', band: '#d6e7f3', soft: '#f5f9fc', bg: '#f4f8fb', text: '#0f2029', accent: '#0e9bb5', gold: '#7c9dae', price: '#123e5c', onPrimary: '#ffffff' },
    base: defBase({ fill: '#ffffff', fillAlpha: 0.5 }),
    mobile: { surface: { fillAlpha: 0.62 } },
  },
  'yalda-night': {
    dark: false,
    desc: 'انار، شال سرمه‌ای و هویل سرخ — بلندترین شب سال',
    palette: { primary: '#7f1d1d', dark: '#450a0a', tint: '#fdecec', band: '#f3d6d6', soft: '#fff7f7', bg: '#f9f1e9', text: '#2b0b0b', accent: '#e11d48', gold: '#d4a017', price: '#7f1d1d', onPrimary: '#ffefef' },
    base: defBase({ fill: '#fffaf3', fillAlpha: 0.48 }),
    mobile: { surface: { fillAlpha: 0.6 } },
  },
  'nowruz': {
    dark: false,
    desc: 'سبزی سفرهٔ هفت‌سین و قاب سنتی — نوروز مبارک',
    palette: { primary: '#15803d', dark: '#14532d', tint: '#ecf7ef', band: '#d9f0e0', soft: '#f8fcf9', bg: '#faf8ef', text: '#122b18', accent: '#0369a1', gold: '#d4a017', price: '#14532d', onPrimary: '#ffffff' },
    base: defBase({ fill: '#fffdf6', fillAlpha: 0.48 }),
    mobile: { surface: { fillAlpha: 0.6 } },
  },
  'valentine': {
    dark: false,
    desc: 'گل‌های سرخ و رگه‌های صورتی — روز عشق',
    palette: { primary: '#be123c', dark: '#881337', tint: '#fdeef2', band: '#f8dce4', soft: '#fff7f9', bg: '#fdf4f5', text: '#3b0a1a', accent: '#e11d48', gold: '#d4a017', price: '#881337', onPrimary: '#ffffff' },
    base: defBase({ fill: '#ffffff', fillAlpha: 0.48 }),
    mobile: { surface: { fillAlpha: 0.6 } },
  },
  'autumn': {
    dark: false,
    desc: 'برگ‌های نارنجی و گرمای پاییز — تم فصلی گرم',
    palette: { primary: '#c2410c', dark: '#7c2d12', tint: '#fdf1e7', band: '#f6e3d3', soft: '#fef9f5', bg: '#f8f2ea', text: '#2b1608', accent: '#a16207', gold: '#a16207', price: '#9a3412', onPrimary: '#ffffff' },
    base: defBase({ fill: '#fffdf7', fillAlpha: 0.5 }),
    mobile: { surface: { fillAlpha: 0.62 } },
  },
};

/* ============ ۴) ساخت رجیستری از دارایی‌های Build ============ */
/* LGThemeBG در Build از پوشهٔ Background ساخته می‌شود (tools/build_app.py):
 *   order  — ترتیب گالری            names — نام تم = نام فایل
 *   data   — Data URI تصویر اصلی     thumb — بندانگشتی گالری
 * هر تم همهٔ سه قالب‌بندی و هر سه چیدمان را پشتیبانی می‌کند (موتور مشترک). */
var BGAssets = (typeof LG_G.LGThemeBG !== 'undefined') ? LG_G.LGThemeBG : { order: [], names: {}, meta: {}, data: {}, thumb: {} };
var TEMPLATES = [];
(BGAssets.order || []).forEach(function (id) {
  var st = THEME_STYLE[id];
  if (!st) return; /* استایل تعریف‌نشده → تم در Build نیست */
  var meta = BGAssets.meta[id] || { w: 0, h: 0, file: '' };
  TEMPLATES.push({
    id: id, version: 2,
    name: (BGAssets.names && BGAssets.names[id]) || id,   /* نام تم = دقیقاً نام فایل */
    desc: st.desc,
    file: meta.file, imgW: meta.w, imgH: meta.h,
    dark: !!st.dark,
    status: 'ready', category: 'theme',
    formats: FORMAT_KEYS.slice(),
    layouts: { preferred: 'table', supported: ['table', 'cards', 'editorial'] },
    palette: st.palette,
    fonts: { scale: 1, headScale: 1.06, priceScale: 1.04 },
    spacing: { blockGap: 14, lineGap: 8, radius: 12 },
    cards: { perRow: { a4p: 3, a4l: 4, mobile95: 1, mobile: 1 }, imgRatio: 2 / 1 },
    pagination: { keepTitleWithFirst: true, repeatTableHead: true, minFill: 0.35 },
    effects: { shadows: true },
    regions: null,
    defaults: { base: st.base, a4l: null, mobile: st.mobile || null, mobile95: st.mobile || null },
    compat: { appMin: '1.4.0' },
  });
});

/* ============ ۴٫۵) ترتیب گالری (بخش ۵ v1.5.0) ============
 * چهار تم فصلی (بهار، تابستان، پاییز، زمستان) «همیشه» در صدر گالری‌اند؛
 * بعد مناسبتی‌ها و بعد تجاری. این ترتیب نمایشی است و انتخابِ هر تمی
 * (مثلاً مناسبتی) چیزی را جابه‌جا نمی‌کند — ترتیب پایدار است.
 * تم‌های ناشناختهٔ آینده (Buildهای بعدی) انتهای فهرست با حفظ ترتیب Build می‌مانند. */
var GALLERY_SEASON_ORDER = ['spring', 'summer', 'autumn', 'winter'];
var GALLERY_OCCASION_ORDER = ['nowruz', 'yalda-night', 'ramadan', 'women-day', 'teacher-day', 'engineer-day', 'valentine'];
var GALLERY_COMMERCIAL_ORDER = ['black-friday', 'discount-festival'];
(function applyGalleryOrder() {
  var rank = {};
  GALLERY_SEASON_ORDER.forEach(function (id, i) { rank[id] = 100 + i; });
  GALLERY_OCCASION_ORDER.forEach(function (id, i) { rank[id] = 200 + i; });
  GALLERY_COMMERCIAL_ORDER.forEach(function (id, i) { rank[id] = 300 + i; });
  var next = 400;
  TEMPLATES.sort(function (a, b) {
    var ra = rank[a.id] != null ? rank[a.id] : (rank[a.id] = next++);
    var rb = rank[b.id] != null ? rank[b.id] : (rank[b.id] = next++);
    return ra - rb;
  });
})();

/* ============ ۵) حل‌کنندهٔ قالب ============ */
var _tplCache = {};
function getTemplate(id) {
  if (_tplCache[id]) return _tplCache[id];
  for (var i = 0; i < TEMPLATES.length; i++) {
    if (TEMPLATES[i].id === id) { _tplCache[id] = TEMPLATES[i]; return TEMPLATES[i]; }
  }
  return null;
}
function defaultTemplateId() {
  /* v1.4.0 (Section ۷): تم پیش‌فرض = تم فصل جاری از تقویم شمسی (بهار/تابستان/پاییز/زمستان).
   * این فقط برای «لیست جدید» یا لیستی بدون تم اختصاصی است؛ لیست‌های ذخیره‌شده
   * همیشه تم ذخیره‌شدهٔ خودشان را بازیابی می‌کنند (validation مسیر مستقل دارد). */
  var seasonal = (LG_G.PriceUtils && LG_G.PriceUtils.seasonalTemplateId)
    ? LG_G.PriceUtils.seasonalTemplateId(getTemplate) : null;
  if (seasonal && getTemplate(seasonal)) return seasonal;
  return getTemplate('nowruz') ? 'nowruz' : (TEMPLATES[0] ? TEMPLATES[0].id : '');
}
function safeTemplate(id) {
  var migrated = LG_G.LGThemeCfg ? LG_G.LGThemeCfg.migrateTemplateId(id) : id;
  var t = getTemplate(migrated);
  if (t) return t;
  var def = getTemplate(defaultTemplateId());   /* فصل جاری → نوروز */
  return def || TEMPLATES[0] || null;            /* سقوط امن نهایی (مخزن خالی) */
}
function safeLayoutFor(tpl, layout) {
  if (tpl && tpl.layouts && tpl.layouts.supported && tpl.layouts.supported.indexOf(layout) >= 0) return layout;
  return tpl ? tpl.layouts.preferred : 'table';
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

/* ============ ۶) پس‌زمینه‌ها ============ */
/* settings.backgrounds = { tplId: { a4p:url, a4l:url, mobile:url } }
   url: Data URL (حالت مستقل) یا /files/images/custom/… (حالت موتور — مسیر نسبی)
   تصویر سفارشی کاربر همیشه بر تصویر اصلی تم اولویت دارد. */
function bgOf(state, tplId, formatKey) {
  var bgs = (state && state.settings && state.settings.backgrounds) || {};
  var slot = bgs[tplId] || {};
  var v = slot[formatKey];
  var V = (typeof window !== 'undefined') ? window.PriceValidate : globalThis.PriceValidate;
  return (v && V && V.isImage(v)) ? v : '';
}
/* تصویر مؤثر تم: سفارشی کاربر ← تصویر اصلی تعبیه‌شدهٔ تم */
function themeBgOf(tplId, state, formatKey) {
  var custom = bgOf(state, tplId, formatKey);
  if (custom) return custom;
  return (BGAssets.data && BGAssets.data[tplId]) || '';
}
/* جایگزین امن: بدون هیچ دارایی، تم با گرادیان هم‌راستای پالت کار می‌کند */
function fallbackBgCss(tpl) {
  var p = tpl.palette;
  if (tpl.dark) return 'linear-gradient(160deg,' + p.dark + ' 0%,' + p.bg + ' 60%,' + p.dark + ' 100%)';
  return 'linear-gradient(168deg,' + p.tint + ' 0%,' + p.bg + ' 45%,' + p.soft + ' 100%)';
}
/* لایهٔ پس‌زمینهٔ صفحه — کنترل کامل شفافیت/حالت/بزرگ‌نمایی/موقعیت (نسبی)
 * شفافیت فقط روی تصویر اعمال می‌شود؛ متن و جدول هرگز کم‌رنگ نمی‌شوند. */
function bgLayersHtml(tpl, state, formatKey) {
  var cfgApi = LG_G.LGThemeCfg;
  var cfg = cfgApi ? cfgApi.effective(state, tpl.id, formatKey) : null;
  var bg = (cfg && cfg.bg) || { opacity: 1, fit: 'cover', zoom: 1, x: 0.5, y: 0.5 };
  var src = themeBgOf(tpl.id, state, formatKey);
  if (!src) {
    return '<div class="bg-layer fallback" style="background:' + fallbackBgCss(tpl) + '"></div>';
  }
  var pos = Math.round(bg.x * 1000) / 10 + '% ' + Math.round(bg.y * 1000) / 10 + '%';
  return '<div class="bg-layer" style="background:' + escAttr(tpl.palette.bg) + '">' +
    '<img class="bg-img" alt="" draggable="false" src="' + escAttr(src) + '" style="' +
    'opacity:' + bg.opacity + ';object-fit:' + bg.fit + ';object-position:' + pos + ';' +
    'transform:scale(' + bg.zoom + ');transform-origin:' + pos + '">' +
    '</div>';
}

/* رجیستری عمومی برای UI/تست‌ها */
var LGTemplates = {
  FORMATS: FORMATS,
  FORMAT_KEYS: FORMAT_KEYS,
  fmt: fmt,
  exportScale: exportScale,
  isMobileFormat: isMobileFormat,
  DEFAULT_REGIONS: DEFAULT_REGIONS,
  resolveRegions: resolveRegions,
  all: function () { return TEMPLATES.slice(); },
  get: getTemplate,
  safe: safeTemplate,
  safeLayoutFor: safeLayoutFor,
  templateSupports: templateSupports,
  bgOf: bgOf,
  themeBgOf: themeBgOf,
  bgLayersHtml: bgLayersHtml,
  fallbackBgCss: fallbackBgCss,
  thumbOf: function (id) { return (BGAssets.thumb && BGAssets.thumb[id]) || ''; },
  bgDataOf: function (id) { return (BGAssets.data && BGAssets.data[id]) || ''; },
  defaultId: defaultTemplateId,
  /* v1.5.0 (بخش ۵): شناسهٔ تم «پیشنهاد فصل» برای برچسب گالری */
  seasonalPickId: function () {
    var U2 = LG_G.PriceUtils;
    if (!U2 || !U2.seasonalTemplateId) return null;
    var id = U2.seasonalTemplateId(getTemplate);
    return getTemplate(id) ? id : null;
  },
  galleryOrderInfo: function () {
    return { seasons: GALLERY_SEASON_ORDER.slice(), occasions: GALLERY_OCCASION_ORDER.slice(), commercial: GALLERY_COMMERCIAL_ORDER.slice() };
  },
  readyCount: function () { return TEMPLATES.filter(function (t) { return t.status === 'ready'; }).length; },
  totalCount: function () { return TEMPLATES.length; },
};
LG_G.LGTemplates = LGTemplates;
