/* ------------------------------------------------------------------
 * Validation — اعتبارسنجی ساختاری داده‌ها، امنیت URL و تصاویر Data URL
 * محیط: مرورگر و Node (بدون وابستگی به DOM — قابل تست واحد)
 *
 * اصول:
 *  - دادهٔ ورودی (localStorage یا فایل پشتیبان) هرگز «مطمئن» فرض نمی‌شود.
 *  - اعتبارسنجی = انتخاب فیلدهای مجاز (whitelist) + بررسی نوع/محدوده + پاک‌سازی.
 *  - دادهٔ نامعتبر: فیلد حذف/جایگزین می‌شود؛ کل داده هرگز بی‌دلیل دور ریخته نمی‌شود.
 *  - گزارش تغییرات (report) برای پیام شفاف به کاربر برمی‌گردد.
 * ------------------------------------------------------------------ */
(function (g) {
  'use strict';

  /* ---------------- ثابت‌ها ---------------- */
  var SCHEMA_VERSION = 3;           // v3: تم‌های تصویری — settings.themeConfig (پیکربندی مستقل هر تم×قالب‌بندی) + مهاجرت شناسهٔ تم‌های قدیمی
                                    // v2: settings.template/format/backgrounds/preview + products.code
  var LANDING_SCHEMA_VERSION = 2;   // نسخهٔ اسکیمای دادهٔ لندینگ مناسبتی

  var MAX = {
    companyField: 200, docTitle: 200, catName: 80,
    name: 160, brand: 120, unit: 60, warranty: 120, desc: 2000,
    address: 500, id: 64, cats: 200, prods: 5000,
    imgDataUrl: 5 * 1024 * 1024,   // ~۵ مگابایت پایهٔ۶۴
    landingText: 3000, landingItems: 200,
  };

  /* MIMEهای مجاز برای تصاویر درون‌سازی‌شده (خروجی processImage همین‌هاست) */
  var IMG_RE = /^data:image\/(png|jpe?g|webp|gif);base64,[A-Za-z0-9+\/=\s]+$/;
  var SVG_B64_RE = /^data:image\/svg\+xml;base64,[A-Za-z0-9+\/=\s]+$/;
  var SVG_UTF8_RE = /^data:image\/svg\+xml;charset=utf-8,[!-~]+$/; /* فقط کاراکترهای چاپی URI-safe */

  /* فایل موتور Portable (فاز ۲): آدرس نسبی که موتور محلی می‌سازد.
     فقط مسیرهای images/documents با نام‌های امن [a-z0-9-_] —
     بدون «..»، بدون نقطهٔ آغازین، بدون پارامتر/fragment (ضد Path Traversal). */
  var ENGINE_FILE_RE = /^\/files\/(images|documents)\/[a-z0-9][a-z0-9_\-]*(\.[a-z0-9]{1,8})?(\/[a-z0-9][a-z0-9_\-]*(\.[a-z0-9]{1,8})?)*$/;
  var ENGINE_FILE_MAX = 300;

  /* پروتکل‌های مجاز لینک (موجه نیستیم؛ بقیهٔ schemeها رد می‌شوند) */
  var URL_OK_RE = /^(https?:\/\/|mailto:|tel:)/i;
  var URL_REL_OK_RE = /^(#|\/|\.\.?\/)/;

  var CURRENCIES = ['toman', 'rial', 'usd', 'eur'];
  var LAYOUTS = ['table', 'cards', 'editorial'];      /* سه چیدمان موتور مشترک */
  var FORMAT_KEYS = ['a4p', 'a4l', 'mobile95', 'mobile'];       /* v1.4.0: چهار قالب‌بندی مستقل (9:19.5 + 9:16) */
  var PREVIEW_NUMS = { fontScale: [0.8, 1.25], density: [0.75, 1.3], contentPad: [0.5, 1.6] };
  var MAX_CODE = 40;                                 /* کد کالا (SKU) */
  var MAX_THEME_CFG = 40;                            /* سقف تعداد کلیدهای themeConfig (تم‌ها) */

  /* ---------------- ابزار پایه ---------------- */
  function type(v) { return Object.prototype.toString.call(v).slice(8, -1).toLowerCase(); }
  function isObj(v) { return v !== null && type(v) === 'object'; }

  /* متن امن: رشته + حذف کاراکترهای کنترلی (به‌جز نویسهٔ خط جدید) + سقف طول */
  function cleanText(v, max) {
    if (v === null || v === undefined) return '';
    var s = String(v)
      .replace(/[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]/g, '')
      .replace(/^\s+|\s+$/g, '');
    if (max && s.length > max) s = s.slice(0, max);
    return s;
  }
  /* تبدیل ارقام فارسی/عربی به لاتین (مستقل از DOM) */
  var FA_DIGITS = '۰۱۲۳۴۵۶۷۸۹';
  var AR_DIGITS = '٠١٢٣٤٥٦٧٨٩';
  function enDigitsLocal(v) {
    return String(v)
      .replace(/[۰-۹]/g, function (d) { return String(FA_DIGITS.indexOf(d)); })
      .replace(/[٠-٩]/g, function (d) { return String(AR_DIGITS.indexOf(d)); });
  }
  function num(v, min, max, fallback) {
    var n;
    if (typeof v === 'number') n = v;
    else if (typeof v === 'string') {
      var s = enDigitsLocal(v).replace(/[,،٬\s]/g, '');
      n = s === '' ? NaN : Number(s);
    } else n = Number(v);
    if (!isFinite(n)) return fallback;
    if (n < min) n = min;
    if (n > max) n = max;
    return n;
  }
  function boolOr(v, fb) { return v === true || v === false ? v : fb; }

  /* شناسهٔ یکتای کوتاه و امن (برای idهای جامانده) */
  var uidCounter = 0;
  function genId(prefix) {
    uidCounter++;
    return (prefix || 'x') + 'g' + Date.now().toString(36) + '-' + uidCounter + '-' + Math.floor(Math.random() * 1296).toString(36);
  }

  /* ---------------- تصاویر ---------------- */
  /* فقط Data URL تصویری با MIME مجاز یا آدرس فایل موتور با شکل امن؛ طول محدود؛ بدون امکان خروج از صفت src */
  function isImage(v) {
    if (typeof v !== 'string' || !v) return false;
    if (v.length > MAX.imgDataUrl) return false;
    if (IMG_RE.test(v) || SVG_B64_RE.test(v) || SVG_UTF8_RE.test(v)) {
      /* svg در <img> اسکریپت اجرا نمی‌کند؛ b64/URI-encode هم قابل خروج از صفت نیست */
      return true;
    }
    if (v.charAt(0) === '/' && v.length <= ENGINE_FILE_MAX && ENGINE_FILE_RE.test(v)) {
      return true;   /* آدرس نسبی هم‌مبدأ موتور محلی؛ در حالت LocalStorage هرگز رخ نمی‌دهد */
    }
    return false;
  }
  /* مقدار امن برای درج در صفت src (رشتهٔ نهایی ازescape برای عمق دفاعی هم می‌گذرد) */
  function imgSrc(v) { return isImage(v) ? v : ''; }

  /* ---------------- URL ---------------- */
  function safeUrl(v, fallback) {
    if (typeof v !== 'string') return fallback || '';
    var s = v.trim().replace(/[\u0000-\u001F\u007F]/g, '');
    if (!s || URL_OK_RE.test(s) || URL_REL_OK_RE.test(s)) return s || (fallback || '');
    /* بدون پروتکل ولی شبیه دامنه (github.com/x) → https */
    if (/^[a-z0-9][a-z0-9.-]*\.[a-z]{2,}(\/|$|\?)/i.test(s)) return 'https://' + s;
    return fallback || '';
  }

  /* ---------------- تاریخ/زمان شمارش معکوس ----------------
     مقدار بدون افست (خروجی input[type=datetime-local]) به‌عنوان وقت ایران (+۰۳:۳۰)
     تفسیر می‌شود تا شمارش مستقل از منطقهٔ زمانی دستگاه، درست باشد. */
  function parseCountdown(v) {
    if (typeof v !== 'string') return null;
    var s = v.trim();
    var m = s.match(/^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/);
    if (m) {
      var iso = m[1] + '-' + m[2] + '-' + m[3] + 'T' + m[4] + ':' + m[5] + ':' + (m[6] || '00') + '+03:30';
      var t = new Date(iso).getTime();
      return isNaN(t) ? null : iso;
    }
    /* مقدار با افست یا Z صریح: همان‌طور که هست */
    if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2})?([+-]\d{2}:\d{2}|Z)$/.test(s)) {
      var t2 = new Date(s).getTime();
      return isNaN(t2) ? null : s;
    }
    return null;
  }

  /* ================= اسکیمای اپ اصلی ================= */
  var COMPANY_FIELDS = ['name', 'logo', 'tagline', 'phone', 'mobile', 'email', 'website', 'instagram', 'telegram', 'address'];

  function validCompany(raw) {
    var c = { name: '', logo: '', tagline: '', phone: '', mobile: '', email: '', website: '', instagram: '', telegram: '', address: '' };
    if (!isObj(raw)) return c;
    COMPANY_FIELDS.forEach(function (f) {
      if (f === 'logo') { c.logo = isImage(raw.logo) ? raw.logo : ''; return; }
      if (typeof raw[f] === 'string') {
        c[f] = cleanText(raw[f], f === 'address' ? MAX.address : MAX.companyField);
      }
    });
    return c;
  }

  /* پس‌زمینه‌های کاربر: { tplId: { a4p:img, a4l:img, mobile:img } } — فقط تصویر امن، سقف ۳ قالب‌بندی */
  function validBackgrounds(raw) {
    var out = {};
    if (!isObj(raw)) return out;
    Object.keys(raw).forEach(function (tid) {
      if (typeof tid !== 'string' || tid.length > MAX.id || !/^[a-z0-9][a-z0-9\-]*$/.test(tid)) return;
      var slot = raw[tid];
      if (!isObj(slot)) return;
      var clean = {};
      FORMAT_KEYS.forEach(function (fk) {
        if (isImage(slot[fk])) clean[fk] = slot[fk];
      });
      if (Object.keys(clean).length) out[tid] = clean;
    });
    return out;
  }

  /* تنظیمات پیش‌نمایش (کارت «تنظیمات پیشرفته») — همه با مقدار پیش‌فرض امن */
  function validPreviewOpts(raw) {
    var d = {
      fontScale: 1, density: 1, contentPad: 1,
      showBrand: true, showWarranty: true, showUnit: true, showCode: false,
      showImages: true, showDate: true, showDatePages: false, currencyWord: true, promo: '',
      showCover: false, coverTitle: '', coverSubtitle: '', coverImage: '', coverLayout: 'center',
      coverShowLogo: true, coverShowDate: true, showPageNumbers: true,
    };
    if (!isObj(raw)) return d;
    ['showBrand', 'showWarranty', 'showUnit', 'showCode', 'showImages', 'showDate', 'showDatePages', 'currencyWord',
      'showCover', 'coverShowLogo', 'coverShowDate', 'showPageNumbers']
      .forEach(function (k) { d[k] = boolOr(raw[k], d[k]); });
    Object.keys(PREVIEW_NUMS).forEach(function (k) {
      var lo = PREVIEW_NUMS[k][0], hi = PREVIEW_NUMS[k][1];
      d[k] = Math.round(num(raw[k], lo, hi, 1) * 100) / 100;
    });
    d.promo = cleanText(raw.promo, 200);
    d.coverTitle = cleanText(raw.coverTitle, 120);
    d.coverSubtitle = cleanText(raw.coverSubtitle, 200);
    d.coverLayout = ['center', 'split', 'minimal'].indexOf(raw.coverLayout) >= 0 ? raw.coverLayout : 'center';
    d.coverImage = isImage(raw.coverImage) ? raw.coverImage : '';
    return d;
  }

  /* v3 — پیکربندی مستقل هر تم × هر قالب‌بندی:
   * { [tplId]: { [formatKey]: { bg…, surface…, table…, fonts…, region? } } }
   * اعتبارسنجی از مسیر نویسندهٔ واحد (LGThemeCfg.setVal) بازپخش می‌شود تا
   * منطق گیراندن/whitelist دقیقاً یک‌جا بماند؛ هر مسیر ناشناخته حذف می‌شود. */
  var TC_PATHS = [
    ['bg', 'opacity'], ['bg', 'zoom'], ['bg', 'x'], ['bg', 'y'], ['bg', 'fit'],
    ['surface', 'fill'], ['surface', 'fillAlpha'], ['surface', 'headFill'], ['surface', 'headText'],
    ['surface', 'line'], ['surface', 'lineW'], ['surface', 'text'], ['surface', 'radius'],
    ['surface', 'zebra'], ['surface', 'vlines'], ['surface', 'zebraFill'], ['surface', 'rowGap'], ['surface', 'rowH'], ['surface', 'padX'],
    ['surface', 'cardGapH'], ['surface', 'cardGapV'],
    ['table', 'alignH'], ['table', 'alignV'], ['table', 'wrap'], ['table', 'cols'], ['table', 'widths'],
    ['table', 'price', 'highlight'], ['table', 'price', 'color'], ['table', 'price', 'showOld'],
    ['table', 'price', 'showOff'], ['table', 'price', 'separator'],
    ['fonts', 'family'], ['fonts', 'lh'], ['fonts', 'title'], ['fonts', 'head'], ['fonts', 'product'],
    ['fonts', 'price'], ['fonts', 'desc'], ['fonts', 'foot'], ['fonts', 'align'],
    ['fonts', 'colorTitle'], ['fonts', 'colorText'], ['fonts', 'colorPrice'],
  ];
  function validThemeConfig(raw) {
    var out = {};
    if (!isObj(raw)) return out;
    var C = g.LGThemeCfg;
    if (!C || !C.setVal) return out;
    var idRe = /^[a-z0-9][a-z0-9\-]*$/;
    Object.keys(raw).slice(0, MAX_THEME_CFG).forEach(function (tid) {
      if (typeof tid !== 'string' || tid.length > MAX.id || !idRe.test(tid)) return;
      var slot = raw[tid];
      if (!isObj(slot)) return;
      var fake = { settings: { themeConfig: {} } };
      var touched = false;
      Object.keys(slot).forEach(function (fk) {
        if (FORMAT_KEYS.indexOf(fk) < 0) return;
        var fslot = slot[fk];
        if (!isObj(fslot)) return;
        TC_PATHS.forEach(function (p) {
          var node = fslot;
          for (var i = 0; i < p.length - 1; i++) {
            node = (node && isObj(node[p[i]])) ? node[p[i]] : null;
          }
          if (!node) return;
          var leaf = node[p[p.length - 1]];
          if (leaf === undefined) return;
          if (C.setVal(fake, tid, fk, p.join('.'), leaf)) touched = true;
        });
        if (fslot.region !== undefined) {
          if (C.setVal(fake, tid, fk, 'region', fslot.region === null ? null : fslot.region)) touched = true;
        }
      });
      if (touched && fake.settings.themeConfig[tid]) out[tid] = fake.settings.themeConfig[tid];
    });
    return out;
  }

  /* v1.4.0 (Section ۷): پیش‌فرض فصلی — فقط برای لیست «بدون تم اختصاصی».
   * تم ذخیره‌شدهٔ لیست‌های قبلی هرگز بازنویسی نمی‌شود؛ این مسیر صرفاً جایگزین
   * مقدار هاردکد «nowruz» قدیمی است. رجیستری تم هنوز لود نشده → بدون بررسی
   * رجیستری (T.safe در زمان رندر سقوط امن خودش را دارد). */
  function seasonalFallback() {
    var PU = g.PriceUtils;
    if (PU && typeof PU.seasonalTemplateId === 'function') {
      var id = PU.seasonalTemplateId(null);
      if (typeof id === 'string' && id) return id;
    }
    return 'nowruz';
  }

  function validSettings(raw) {
    var s = {
      currency: 'toman', layout: 'table',
      docTitle: 'لیست قیمت محصولات', mobile: false,
      /* v2 — موتور قالب */
      template: null, format: null, backgrounds: {}, preview: validPreviewOpts(null),
      /* v3 — تم‌های تصویری: پیکربندی مستقل هر تم×قالب‌بندی
       * (فیلدهای قدیمی season/style در v3 حذف شدند — سیستم تم فصلی از ریشه برداشته شد) */
      themeConfig: {},
    };
    if (!isObj(raw)) { s.template = seasonalFallback(); s.format = 'mobile95'; return s; }
    if (CURRENCIES.indexOf(raw.currency) >= 0) s.currency = raw.currency;
    if (LAYOUTS.indexOf(raw.layout) >= 0) s.layout = raw.layout;
    if (raw.docTitle !== undefined) s.docTitle = cleanText(raw.docTitle, MAX.docTitle) || s.docTitle;
    s.mobile = boolOr(raw.mobile, false);
    /* v3: شناسهٔ تم‌های قدیمی روی تم واقعی جدید نگاشت می‌شود (داده هرگز گم نمی‌شود) */
    if (typeof raw.template === 'string' && raw.template.length <= MAX.id &&
      /^[a-z0-9][a-z0-9\-]*$/.test(raw.template)) {
      s.template = (g.LGThemeCfg && g.LGThemeCfg.migrateTemplateId) ? g.LGThemeCfg.migrateTemplateId(raw.template) : raw.template;
    } else s.template = seasonalFallback();   /* v1.4.0: بدون تم اختصاصی → فصل جاری */
    if (FORMAT_KEYS.indexOf(raw.format) >= 0) s.format = raw.format;
    else if (raw.mobile === true) s.format = 'mobile';   /* مهاجرت: نسخهٔ قدیمی موبایل=روشن (9:16 حفظ می‌شود) */
    else if (raw.mobile === false) s.format = 'a4p';
    else s.format = 'mobile95';   /* v1.4.0: لیست جدید بدون قالب‌بندی → موبایل 9:19.5 (پیش‌فرض جدید) */
    s.backgrounds = validBackgrounds(raw.backgrounds);
    s.preview = validPreviewOpts(raw.preview);
    s.themeConfig = validThemeConfig(raw.themeConfig);   /* v3 */
    /* mirror: هر دو فرمت موبایل پرچم mobile را روشن می‌کنند (سازگاری برنامه‌های قدیمی) */
    s.mobile = s.format === 'mobile' || s.format === 'mobile95';
    return s;
  }

  function validCategories(raw, report) {
    var out = [];
    if (type(raw) !== 'array') return out;
    var seen = {};
    for (var i = 0; i < raw.length && out.length < MAX.cats; i++) {
      var c = raw[i];
      if (!isObj(c)) { report.dropped++; continue; }
      var name = cleanText(c.name, MAX.catName);
      if (!name) { report.dropped++; continue; }
      var id = typeof c.id === 'string' && c.id.length <= MAX.id ? c.id : genId('c');
      while (seen[id]) id = genId('c');
      seen[id] = true;
      out.push({ id: id, name: name });
    }
    if (raw.length > MAX.cats) report.dropped += raw.length - MAX.cats;
    return out;
  }

  function validProducts(raw, catIds, report) {
    var out = [];
    if (type(raw) !== 'array') return out;
    for (var i = 0; i < raw.length && out.length < MAX.prods; i++) {
      var p = raw[i];
      if (!isObj(p)) { report.dropped++; continue; }
      var name = cleanText(p.name, MAX.name);
      if (!name) { report.dropped++; continue; }
      var item = {
        id: (typeof p.id === 'string' && p.id.length <= MAX.id) ? p.id : genId('p'),
        name: name,
        catId: (p.catId === null || p.catId === undefined) ? null :
          ((typeof p.catId === 'string' && catIds[p.catId]) ? p.catId : null),
        price: (p.price === null || p.price === undefined || p.price === '') ? null : num(p.price, 0, 1e15, 0),
        oldPrice: (p.oldPrice === null || p.oldPrice === undefined || p.oldPrice === '') ? null : num(p.oldPrice, 0, 1e15, null),
        unit: cleanText(p.unit, MAX.unit),
        brand: cleanText(p.brand, MAX.brand),
        warranty: cleanText(p.warranty, MAX.warranty),
        available: boolOr(p.available, true),
        desc: cleanText(p.desc, MAX.desc),
        photo: isImage(p.photo) ? p.photo : '',
        code: cleanText(p.code, MAX_CODE),   /* v2: کد کالا (اختیاری) */
      };
      out.push(item);
    }
    if (raw.length > MAX.prods) report.dropped += raw.length - MAX.prods;
    return out;
  }

  /* validateState(raw) → {ok, state, report}
     ok=false فقط وقتی ورود اصلاً state نیست (نه آبجکت، یا محصولات/شرکت کاملاً ناموجود) */
  function validateState(raw) {
    var report = { dropped: 0, sanitized: 0, version: 0 };
    if (!isObj(raw)) return { ok: false, state: null, report: report };
    if (raw.state && isObj(raw.state)) raw = raw.state; /* پشتیبان کامل {app,v,state} */

    var state = {
      v: SCHEMA_VERSION,
      company: validCompany(raw.company),
      settings: validSettings(raw.settings),
      categories: [],
      products: [],
      meta: { seeded: '', demoDismissed: true },
    };
    var catIds = {};
    state.categories = validCategories(raw.categories, report);
    state.categories.forEach(function (c) { catIds[c.id] = true; });
    state.products = validProducts(raw.products, catIds, report);

    /* حداقل محتوا برای معتبر بودن: نه شرکت خالی نه هیچ محصول/دسته‌ای → احتمالاً دادهٔ بیربط */
    var hasAny = state.products.length || state.categories.length || state.company.name;
    if (!hasAny && !(type(raw.products) === 'array' && raw.products.length === 0 && isObj(raw.company))) {
      return { ok: false, state: null, report: report };
    }

    if (isObj(raw.meta)) {
      state.meta.seeded = cleanText(raw.meta.seeded, 20);
      state.meta.demoDismissed = boolOr(raw.meta.demoDismissed, true);
    }
    report.version = typeof raw.v === 'number' ? raw.v : 0;
    return { ok: true, state: state, report: report };
  }

  /* ================= اسکیمای لندینگ مناسبتی ================= */
  var LANDING_ITEM_FIELDS = { id: MAX.id, n: MAX.name, u: MAX.unit, c: MAX.catName, ic: 40, img: MAX.imgDataUrl };

  function validLandingTexts(raw, defaults) {
    var out = {};
    Object.keys(defaults).forEach(function (k) {
      out[k] = typeof raw[k] === 'string'
        ? cleanText(raw[k], MAX.landingText)
        : defaults[k];
    });
    return out;
  }

  function validLandingItems(raw, icons, report) {
    var out = [];
    if (type(raw) !== 'array') return out;
    var seen = {};
    for (var i = 0; i < raw.length && out.length < MAX.landingItems; i++) {
      var it = raw[i];
      if (!isObj(it)) { report.dropped++; continue; }
      var name = cleanText(it.n, MAX.name);
      if (!name) { report.dropped++; continue; }
      var id = (typeof it.id === 'string' && it.id.length <= MAX.id && !seen[it.id]) ? it.id : genId('i');
      seen[id] = true;
      var oldV = (it.old === '' || it.old === null || it.old === undefined || isNaN(Number(it.old))) ? '' : num(it.old, 0, 1e15, 0);
      out.push({
        id: id,
        n: name,
        p: num(it.p, 0, 1e15, 0),
        old: oldV,
        u: cleanText(it.u, MAX.unit),
        c: cleanText(it.c, MAX.catName),
        ic: (typeof it.ic === 'string' && icons[it.ic]) ? it.ic : 'pome',
        img: isImage(it.img) ? it.img : '',
      });
    }
    if (raw.length > MAX.landingItems) report.dropped += raw.length - MAX.landingItems;
    return out;
  }

  function validLandingPdf(raw, defaults) {
    var out = {};
    Object.keys(defaults).forEach(function (k) {
      out[k] = raw[k] === undefined ? !!defaults[k] : !!raw[k];
    });
    return out;
  }

  /* validateLanding(raw, defaults, icons) → D امن (شماتیک v2 لندینگ) */
  function validateLanding(raw, defaults, icons) {
    var report = { dropped: 0, sanitized: 0 };
    var d = {
      v: LANDING_SCHEMA_VERSION,
      texts: validLandingTexts(isObj(raw) && isObj(raw.texts) ? raw.texts : {}, defaults.texts),
      countdown: defaults.countdown,
      ctaUrl: safeUrl(isObj(raw) ? raw.ctaUrl : '', defaults.ctaUrl),
      items: [],
      images: { hero: '', logo: '' },
      pdf: {},
    };
    if (isObj(raw)) {
      var cd = parseCountdown(String(raw.countdown || ''));
      if (cd) d.countdown = String(raw.countdown).trim();
      d.items = validLandingItems(raw.items, icons, report);
      if (isObj(raw.images)) {
        d.images.hero = isImage(raw.images.hero) ? raw.images.hero : '';
        d.images.logo = isImage(raw.images.logo) ? raw.images.logo : '';
      }
      d.pdf = validLandingPdf(isObj(raw.pdf) ? raw.pdf : {}, defaults.pdf);
    }
    if (!d.items.length) d.items = JSON.parse(JSON.stringify(defaults.items));
    d.report = report;
    return d;
  }

  /* علامت‌های خرید: فقط نگاشت string→true */
  function validBought(raw) {
    var out = {};
    if (isObj(raw)) {
      Object.keys(raw).forEach(function (k) {
        if (typeof k === 'string' && k.length > 0 && k.length <= MAX.id && raw[k]) out[k] = true;
      });
    }
    return out;
  }

  g.PriceValidate = {
    SCHEMA_VERSION: SCHEMA_VERSION,
    LANDING_SCHEMA_VERSION: LANDING_SCHEMA_VERSION,
    MAX: MAX,
    cleanText: cleanText,
    num: num,
    isImage: isImage,
    imgSrc: imgSrc,
    safeUrl: safeUrl,
    parseCountdown: parseCountdown,
    validateState: validateState,
    validateLanding: validateLanding,
    validBought: validBought,
    genId: genId,
  };
})(typeof window !== 'undefined' ? window : globalThis);
