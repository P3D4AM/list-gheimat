/* ------------------------------------------------------------------
 * Theme-Config — پیکربندی مستقل هر تم × هر قالب‌بندی (فاز v1.3.0)
 *
 * ذخیره‌سازی: settings.themeConfig = { [themeId]: { [formatKey]: {...} } }
 *   هر تم برای هر یک از سه قالب‌بندی (A4 عمودی/افقی/موبایل) پیکربندی
 *   مستقل خودش را دارد؛ مقدار «کاربر» روی «پیش‌فرض تم» اولویت دارد.
 *
 * همهٔ مختصات نسبی (۰..۱) ذخیره می‌شوند تا در هر رزولوشنی — پیش‌نمایش،
 * PDF و PNG — همان نتیجه حاصل شود (Section ۵ مأموریت).
 *
 * این ماژول در Node (تست واحد) هم بدون DOM کار می‌کند.
 * ------------------------------------------------------------------ */
'use strict';
var LG_G = (typeof window !== 'undefined') ? window : globalThis;

var ThemeCfg = (function () {
  'use strict';

  /* ---------- خانواده‌های فونت ----------
   * دو فونت اول درون برنامه تعبیه شده‌اند (آفلاین). فونت‌های سیستمی با
   * پشتهٔ جایگزین قابل پیش‌بینی: اگر فونت موجود نباشد، بعدی در پشته
   * استفاده می‌شود و شکل حروف هرگز به‌هم نمی‌ریزد. */
  var FONTS = [
    { id: 'vazirmatn', name: 'وزیرمتن (پیش‌فرض)', stack: "'Vazirmatn',Tahoma,sans-serif", bundled: true },
    { id: 'shabnam', name: 'شبنم', stack: "'Shabnam','Vazirmatn',Tahoma,sans-serif", bundled: true },
    { id: 'sahel', name: 'ساحل', stack: "'Sahel','Vazirmatn',Tahoma,sans-serif", bundled: true },
    { id: 'tahoma', name: 'تاهوما (سیستمی)', stack: "Tahoma,Segoe UI,sans-serif", bundled: false },
    { id: 'segoe', name: 'سیگو یو‌آی (سیستمی)', stack: "'Segoe UI',Tahoma,sans-serif", bundled: false },
    { id: 'arial', name: 'آریال (سیستمی)', stack: "Arial,'Segoe UI',Tahoma,sans-serif", bundled: false },
  ];
  function fontStack(id) {
    for (var i = 0; i < FONTS.length; i++) if (FONTS[i].id === id) return FONTS[i].stack;
    return FONTS[0].stack;
  }

  /* ---------- ستون‌های جدول (ساختار قابل تنظیم کاربر) ---------- */
  var COLS = [
    { id: 'idx', name: 'ردیف' },
    { id: 'code', name: 'کد کالا' },
    { id: 'img', name: 'تصویر' },
    { id: 'name', name: 'محصول' },
    { id: 'desc', name: 'توضیحات' },
    { id: 'unit', name: 'واحد' },
    { id: 'war', name: 'گارانتی' },
    { id: 'av', name: 'موجودی' },
    { id: 'price', name: 'قیمت' },
  ];
  var COL_IDS = COLS.map(function (c) { return c.id; });
  function colName(id) {
    for (var i = 0; i < COLS.length; i++) if (COLS[i].id === id) return COLS[i].name;
    return id;
  }

  /* ---------- محدوده‌های امن (گیراندن ورودی کاربر) ---------- */
  var R = {
    bgOpacity: [0, 1], bgZoom: [1, 3], bgPos: [0, 1],
    fillAlpha: [0, 1], lineW: [0, 4], radius: [0, 28], rowGap: [0, 8], rowH: [0.7, 1.6], padX: [0.5, 2],
    cardGapH: [0, 40], cardGapV: [0, 40],
    scale: [0.7, 1.5], lh: [1.1, 2.2], region: [0.02, 0.98], sizeW: [0.3, 0.96], sizeH: [0.2, 0.92],
  };
  var FITS = ['cover', 'contain'];
  var ALIGNS = ['auto', 'right', 'center', 'left'];
  var VALIGNS = ['top', 'middle', 'bottom'];
  var WRAPS = ['wrap', 'truncate'];

  function clamp(v, lo, hi, fb) {
    v = Number(v);
    if (!isFinite(v)) v = fb;
    return Math.min(hi, Math.max(lo, v));
  }
  function r2(v) { return Math.round(v * 100) / 100; }

  /* رنگ هگز سالم یا مقدار جایگزین */
  function hexColor(v, fb) {
    if (typeof v === 'string' && /^#[0-9a-fA-F]{6}$/.test(v)) return v.toLowerCase();
    return fb;
  }
  /* hex + alpha → rgba — محاسبه در JS (بدون color-mix) تا در همهٔ موتورها یکسان باشد */
  function hexToRgb(h) {
    h = hexColor(h, '#000000');
    return { r: parseInt(h.slice(1, 3), 16), g: parseInt(h.slice(3, 5), 16), b: parseInt(h.slice(5, 7), 16) };
  }
  function rgba(hex, alpha) {
    var c = hexToRgb(hex);
    return 'rgba(' + c.r + ',' + c.g + ',' + c.b + ',' + r2(clamp(alpha, 0, 1, 1)) + ')';
  }

  /* ---------- مهاجرت تم‌های قدیمی (v2 → v1.3.0) ----------
   * سیستم تم‌های قدیمی حذف شده؛ شناسه‌های قدیمی روی نزدیک‌ترین
   * تم واقعی جدید نگاشت می‌شوند تا دادهٔ کاربر هیچ‌وقت گم نشود. */
  var OLD_TPL_MAP = {
    'seasonal-spring': 'spring', 'seasonal-summer': 'summer', 'seasonal-autumn': 'autumn', 'seasonal-winter': 'winter',
    'occasion-yalda': 'yalda-night', 'occasion-nowruz': 'nowruz', 'occasion-ramadan': 'ramadan',
    'occasion-valentine': 'valentine', 'occasion-women': 'women-day', 'occasion-engineer': 'engineer-day',
    'occasion-teacher': 'teacher-day', 'occasion-discount': 'discount-festival',
    'luxury-gold': 'black-friday', 'minimal-white': 'nowruz', 'tech-industrial': 'engineer-day',
    'medical-care': 'nowruz', 'beauty-cosmetics': 'valentine', 'nature-organic': 'spring',
    'classic-formal': 'nowruz', 'modern-geometric': 'nowruz', 'editorial-magazine': 'nowruz',
  };
  function migrateTemplateId(id) {
    return OLD_TPL_MAP[id] || id;
  }

  /* ---------- پیش‌فرض‌های تم (از رجیستری LGTemplates) ---------- */
  function tplRegistry() {
    return LG_G.LGTemplates;
  }
  function deep(o) { return o == null ? o : JSON.parse(JSON.stringify(o)); }

  /* پیش‌فرض کامل برای themeId × formatKey — رنگ‌های اشتقاقی از پالت تم پر می‌شوند */
  function defaultsFor(themeId, fmtKey) {
    var T = tplRegistry();
    var t = (T && T.get(themeId)) || (T && T.get(T.defaultId())) || null;
    if (!t) return null;
    var p = t.palette;
    var d = deep(t.defaults.base) || {};
    var f = t.defaults && t.defaults[fmtKey] ? deep(t.defaults[fmtKey]) : null;
    if (f) mergeInto(d, f);

    /* رنگ‌های اشتقاقی — فقط اگر کاربر/تم مقدار خاصی نداده باشد */
    var su = d.surface; su.fill = su.fill || p.soft;
    su.headFill = su.headFill || p.primary; su.headText = su.headText || p.onPrimary;
    su.line = su.line || p.band; su.text = su.text || p.text;
    su.zebraFill = su.zebraFill || p.soft;
    d.table.price.color = d.table.price.color || p.price;
    d.fonts.colorTitle = d.fonts.colorTitle || p.primary;
    d.fonts.colorText = d.fonts.colorText || p.text;
    d.fonts.colorPrice = d.fonts.colorPrice || p.price;
    return d;
  }

  /* merge b روی a (بازگشتی؛ فقط کلیدهای موجود در a پذیرفته می‌شود) */
  function mergeInto(a, b) {
    Object.keys(b || {}).forEach(function (k) {
      var bv = b[k];
      if (bv == null) return;
      if (a && typeof a[k] === 'object' && a[k] != null && typeof bv === 'object' && !Array.isArray(bv)) {
        mergeInto(a[k], bv);
      } else if (a) {
        a[k] = deep(bv);
      }
    });
    return a;
  }

  /* ---------- تنظیمات کاربر (state.settings.themeConfig) ---------- */
  function userStore(state) {
    if (!state.settings) state.settings = {};
    if (!state.settings.themeConfig) state.settings.themeConfig = {};
    return state.settings.themeConfig;
  }
  function userSlot(state, themeId, fmtKey, create) {
    var st = userStore(state);
    if (create) {
      if (!st[themeId]) st[themeId] = {};
      if (!st[themeId][fmtKey]) st[themeId][fmtKey] = {};
    }
    return (st[themeId] && st[themeId][fmtKey]) || null;
  }

  /* پیکربندی مؤثر = پیش‌فرض تم ⊕ تنظیمات کاربر (کاربر اولویت دارد) */
  function effective(state, themeId, fmtKey) {
    var d = defaultsFor(themeId, fmtKey);
    if (!d) return null;
    var u = userSlot(state, themeId, fmtKey, false);
    if (u) mergeInto(d, u);
    /* گیراندن نهایی — ورودی ناامن هرگز رندر را نمی‌شکند */
    var bg = d.bg;
    bg.opacity = r2(clamp(bg.opacity, R.bgOpacity[0], R.bgOpacity[1], 1));
    bg.zoom = r2(clamp(bg.zoom, R.bgZoom[0], R.bgZoom[1], 1));
    bg.x = r2(clamp(bg.x, R.bgPos[0], R.bgPos[1], .5));
    bg.y = r2(clamp(bg.y, R.bgPos[0], R.bgPos[1], .5));
    if (FITS.indexOf(bg.fit) < 0) bg.fit = 'cover';
    var su = d.surface;
    su.fillAlpha = r2(clamp(su.fillAlpha, R.fillAlpha[0], R.fillAlpha[1], 0));
    su.lineW = r2(clamp(su.lineW, R.lineW[0], R.lineW[1], 1));
    su.radius = r2(clamp(su.radius, R.radius[0], R.radius[1], 0));
    su.rowGap = r2(clamp(su.rowGap, R.rowGap[0], R.rowGap[1], 0));
    su.rowH = r2(clamp(su.rowH, R.rowH[0], R.rowH[1], 1));
    su.padX = r2(clamp(su.padX, R.padX[0], R.padX[1], 1));
    /* فاز ۴ VISTORA (§۱۲): فاصلهٔ مستقل افقی/عمودی کارت‌ها — هر تم × هر قالب‌بندی */
    su.cardGapH = r2(clamp(su.cardGapH, R.cardGapH[0], R.cardGapH[1], 14));
    su.cardGapV = r2(clamp(su.cardGapV, R.cardGapV[0], R.cardGapV[1], 14));
    su.fill = hexColor(su.fill, '#ffffff');
    su.headFill = hexColor(su.headFill, '#333333');
    su.headText = hexColor(su.headText, '#ffffff');
    su.line = hexColor(su.line, '#dddddd');
    su.text = hexColor(su.text, '#1f2937');
    su.zebraFill = hexColor(su.zebraFill, '#f6f6f6');
    su.zebra = !!su.zebra;
    su.vlines = !!su.vlines;
    var tb = d.table;
    if (tb.cols) {
      if (!Array.isArray(tb.cols) || !tb.cols.length) tb.cols = null;
      else {
        var seen = {};
        tb.cols = tb.cols.filter(function (c) {
          var ok = COL_IDS.indexOf(c) >= 0 && !seen[c];
          seen[c] = true; return ok;
        });
        if (!tb.cols.length) tb.cols = null;
      }
    }
    if (tb.cols && tb.cols.indexOf('name') < 0) tb.cols.push('name');   /* محصول همیشه هست */
    if (tb.cols && tb.cols.indexOf('price') < 0) tb.cols.push('price'); /* قیمت همیشه هست */
    if (tb.widths && typeof tb.widths === 'object' && !Array.isArray(tb.widths)) {
      var w2 = {};
      Object.keys(tb.widths).forEach(function (k) {
        if (COL_IDS.indexOf(k) >= 0 && tb.cols && tb.cols.indexOf(k) >= 0) {
          w2[k] = r2(clamp(tb.widths[k], 0.4, 6, 1));
        }
      });
      tb.widths = Object.keys(w2).length ? w2 : null;
    } else tb.widths = null;
    if (ALIGNS.indexOf(tb.alignH) < 0) tb.alignH = 'auto';
    if (VALIGNS.indexOf(tb.alignV) < 0) tb.alignV = 'middle';
    if (WRAPS.indexOf(tb.wrap) < 0) tb.wrap = 'wrap';
    var pr = tb.price;
    pr.highlight = !!pr.highlight; pr.showOld = !!pr.showOld; pr.showOff = !!pr.showOff;
    pr.separator = !!pr.separator;
    pr.color = hexColor(pr.color, '#111827');
    var fo = d.fonts;
    if (FONTS.map(function (x) { return x.id; }).indexOf(fo.family) < 0) fo.family = 'vazirmatn';
    fo.lh = r2(clamp(fo.lh, R.lh[0], R.lh[1], 1.55));
    ['title', 'head', 'product', 'price', 'desc', 'foot'].forEach(function (k) {
      fo[k] = r2(clamp(fo[k], R.scale[0], R.scale[1], 1));
    });
    if (ALIGNS.indexOf(fo.align) < 0) fo.align = 'auto';
    fo.colorTitle = hexColor(fo.colorTitle, '#111827');
    fo.colorText = hexColor(fo.colorText, '#1f2937');
    fo.colorPrice = hexColor(fo.colorPrice, '#111827');
    if (d.region) {
      var g = d.region;
      g.x = r2(clamp(g.x, R.region[0], R.region[1], 0.058));
      g.y = r2(clamp(g.y, R.region[0], R.region[1], 0.235));
      g.w = r2(clamp(g.w, R.sizeW[0], R.sizeW[1], 0.884));
      g.h = r2(clamp(g.h, R.sizeH[0], R.sizeH[1], 0.675));
      if (g.x + g.w > 0.99) g.w = r2(0.99 - g.x);
      if (g.y + g.h > 0.985) g.h = r2(0.985 - g.y);
    }
    return d;
  }

  /* ---------- نوشتن تنظیمات (مسیرهای شناخته‌شده؛ مقدار نامعتبر نادیده) ---------- */
  /* path مثل 'bg.opacity' یا 'surface.fill' یا 'table.price.color' */
  function setVal(state, themeId, fmtKey, path, value) {
    var d = defaultsFor(themeId, fmtKey);
    if (!d) return false;
    var u = userSlot(state, themeId, fmtKey, true);
    var parts = path.split('.');
    var node = u;
    for (var i = 0; i < parts.length - 1; i++) {
      if (!node[parts[i]] || typeof node[parts[i]] !== 'object') node[parts[i]] = {};
      node = node[parts[i]];
    }
    var key = parts[parts.length - 1];
    switch (path) {
      case 'bg.opacity': node[key] = r2(clamp(value, R.bgOpacity[0], R.bgOpacity[1], 1)); break;
      case 'bg.zoom': node[key] = r2(clamp(value, R.bgZoom[0], R.bgZoom[1], 1)); break;
      case 'bg.x': case 'bg.y': node[key] = r2(clamp(value, R.bgPos[0], R.bgPos[1], .5)); break;
      case 'bg.fit': if (FITS.indexOf(value) >= 0) node[key] = value; break;
      case 'surface.fillAlpha': node[key] = r2(clamp(value, R.fillAlpha[0], R.fillAlpha[1], 0)); break;
      case 'surface.lineW': node[key] = r2(clamp(value, R.lineW[0], R.lineW[1], 1)); break;
      case 'surface.radius': node[key] = r2(clamp(value, R.radius[0], R.radius[1], 0)); break;
      case 'surface.rowGap': node[key] = r2(clamp(value, R.rowGap[0], R.rowGap[1], 0)); break;
      case 'surface.rowH': node[key] = r2(clamp(value, R.rowH[0], R.rowH[1], 1)); break;
      case 'surface.padX': node[key] = r2(clamp(value, R.padX[0], R.padX[1], 1)); break;
      case 'surface.cardGapH': node[key] = r2(clamp(value, R.cardGapH[0], R.cardGapH[1], 14)); break;
      case 'surface.cardGapV': node[key] = r2(clamp(value, R.cardGapV[0], R.cardGapV[1], 14)); break;
      case 'surface.zebra': case 'surface.vlines': node[key] = !!value; break;
      case 'surface.fill': case 'surface.headFill': case 'surface.headText':
      case 'surface.line': case 'surface.text': case 'surface.zebraFill':
      case 'table.price.color':
        node[key] = hexColor(value, null) || undefined; break;   /* نامعتبر → حذف override */
      case 'table.alignH': if (ALIGNS.indexOf(value) >= 0) node[key] = value; break;
      case 'table.alignV': if (VALIGNS.indexOf(value) >= 0) node[key] = value; break;
      case 'table.wrap': if (WRAPS.indexOf(value) >= 0) node[key] = value; break;
      case 'table.cols': {
        if (value === null || value === undefined) { delete node.cols; break; }
        if (!Array.isArray(value)) break;
        var seen = {}, clean = value.filter(function (c) {
          var ok = COL_IDS.indexOf(c) >= 0 && !seen[c]; seen[c] = true; return ok;
        });
        if (clean.indexOf('name') < 0) clean.unshift('name');
        if (clean.indexOf('price') < 0) clean.push('price');
        node[key] = clean; break;
      }
      case 'table.widths': {
        if (value === null || value === undefined) { delete node.widths; break; }
        if (typeof value !== 'object' || Array.isArray(value)) break;
        var w3 = {};
        Object.keys(value).forEach(function (k) {
          if (COL_IDS.indexOf(k) >= 0) w3[k] = r2(clamp(value[k], 0.4, 6, 1));
        });
        node[key] = w3; break;
      }
      case 'table.price.highlight': case 'table.price.showOld': case 'table.price.showOff':
      case 'table.price.separator':
        if (!node.price) node.price = {};
        node[key] = !!value; break;
      case 'fonts.lh': node[key] = r2(clamp(value, R.lh[0], R.lh[1], 1.55)); break;
      case 'fonts.title': case 'fonts.head': case 'fonts.product': case 'fonts.price':
      case 'fonts.desc': case 'fonts.foot':
        node[key] = r2(clamp(value, R.scale[0], R.scale[1], 1)); break;
      case 'fonts.family': if (FONTS.map(function (x) { return x.id; }).indexOf(value) >= 0) node[key] = value; break;
      case 'fonts.align': if (ALIGNS.indexOf(value) >= 0) node[key] = value; break;
      case 'fonts.colorTitle': case 'fonts.colorText': case 'fonts.colorPrice':
        node[key] = hexColor(value, null) || undefined; break;
      case 'region': {
        if (value === null) { delete u.region; break; }
        if (typeof value !== 'object') break;
        var g2 = {
          x: r2(clamp(value.x, R.region[0], R.region[1], 0.058)),
          y: r2(clamp(value.y, R.region[0], R.region[1], 0.235)),
          w: r2(clamp(value.w, R.sizeW[0], R.sizeW[1], 0.884)),
          h: r2(clamp(value.h, R.sizeH[0], R.sizeH[1], 0.675)),
        };
        if (g2.x + g2.w > 0.99) g2.w = r2(0.99 - g2.x);
        if (g2.y + g2.h > 0.985) g2.h = r2(0.985 - g2.y);
        u.region = g2; break;
      }
      default: return false;
    }
    return true;
  }

  /* ---------- بازگردانی تنظیمات ---------- */
  function resetFormat(state, themeId, fmtKey) {
    var st = userStore(state);
    if (st[themeId] && st[themeId][fmtKey]) delete st[themeId][fmtKey];
    if (st[themeId] && !Object.keys(st[themeId]).length) delete st[themeId];
  }
  function resetTheme(state, themeId) {
    var st = userStore(state);
    delete st[themeId];
  }

  return {
    FONTS: FONTS, COLS: COLS, COL_IDS: COL_IDS, RANGES: R,
    FITS: FITS, ALIGNS: ALIGNS, VALIGNS: VALIGNS, WRAPS: WRAPS,
    fontStack: fontStack, colName: colName,
    rgba: rgba, hexColor: hexColor, clamp: clamp,
    migrateTemplateId: migrateTemplateId, OLD_TPL_MAP: OLD_TPL_MAP,
    defaultsFor: defaultsFor, effective: effective,
    setVal: setVal, resetFormat: resetFormat, resetTheme: resetTheme,
    userSlot: userSlot,
  };
})();

LG_G.LGThemeCfg = ThemeCfg;
