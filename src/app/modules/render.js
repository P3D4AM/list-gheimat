/* ------------------------------------------------------------------
 * Render — موتور ترکیب صفحات حرفه‌ای (فاز: Professional Preview Engine)
 *
 * معماری لایه‌ای:
 *   Page shell  — پس‌زمینه (دارایی کاربر یا جایگزین امن) + مناطق امن محتوا
 *   Layouts     — سه موتور مستقل: table / cards / editorial
 *   Pagination  — اندازه‌گیری واقعی DOM (fits)؛ بدون محصول جاافتاده/بریده
 *
 * اصل: پیش‌نمایش و خروجی «یک» رندر هستند — آنچه کاربر می‌بیند همان است
 * که در PDF/PNG/ZIP/PPTX می‌رود (Section 10/11).
 * ------------------------------------------------------------------ */
'use strict';
var VAL = window.PriceValidate;
var T = window.LGTemplates;
var docRoot, docScaleEl;

/* ---------------- کمکی امن ---------------- */
function safeImg(src, cls) {
  var s = VAL.imgSrc(src);
  if (!s) return '';
  return '<img' + (cls ? ' class="' + cls + '"' : '') + ' src="' + esc(s) + '" alt="">';
}
function scheduleDocRender() { clearTimeout(scheduleDocRender._t); scheduleDocRender._t = setTimeout(renderDoc, 250); }

/* ---------------- زمینهٔ رندر (Context) ---------------- */
function buildRenderCtx() {
  var s = state.settings;
  var tpl = T.safe(s.template);
  var format = T.FORMAT_KEYS.indexOf(s.format) >= 0 ? s.format : 'a4p';
  var layout = T.safeLayoutFor(tpl, s.layout === 'table' ? 'table' : (s.layout === 'editorial' ? 'editorial' : 'cards'));
  var f = T.fmt(format);
  var pv = s.preview || {};
  var cfg = LGThemeCfg.effective(state, tpl.id, format) || null;
  var regions = T.resolveRegions(tpl, format, cfg && cfg.region ? cfg.region : null);
  var fs = Math.max(8, 13.5 * (tpl.fonts.scale || 1) * (pv.fontScale || 1));
  var dn = (pv.density || 1);
  /* فاز ۴ VISTORA (§۱۲): فاصلهٔ مستقل افقی/عمودی کارت‌ها — از پیکربندی مؤثر
     تم×قالب‌بندی؛ در نبود آن همان blockGap رجیستری تم (سازگار با دادهٔ قدیمی) */
  var _su = (cfg && cfg.surface) || {};
  var baseGap = (tpl.spacing && tpl.spacing.blockGap) || 14;
  return {
    tpl: tpl, format: format, layout: layout, f: f, pv: pv, regions: regions, cfg: cfg,
    pageW: f.w, pageH: f.h,
    fs: fs, dn: dn,
    gap: baseGap * dn,
    gapH: (_su.cardGapH != null ? _su.cardGapH : baseGap) * dn,
    gapV: (_su.cardGapV != null ? _su.cardGapV : baseGap) * dn,
    palette: tpl.palette,
    cardsPerRow: (tpl.cards && tpl.cards.perRow && tpl.cards.perRow[format]) || 1,
  };
}
/* پیکربندی مؤثر تم×قالب‌بندی — در نبود تنظیمات هرگز null نمی‌ماند (رندر امن) */
function ctxCfg(ctx) {
  if (ctx.cfg) return ctx.cfg;
  return LGThemeCfg.defaultsFor(ctx.tpl.id, ctx.format) || {
    bg: { opacity: 1, fit: 'cover', zoom: 1, x: .5, y: .5 },
    surface: { fill: '#ffffff', fillAlpha: .45, headFill: ctx.palette.primary, headText: ctx.palette.onPrimary, line: ctx.palette.band, lineW: 1, text: ctx.palette.text, radius: 10, zebra: true, zebraFill: ctx.palette.soft, rowGap: 0, rowH: 1, padX: 1, cardGapH: 14, cardGapV: 14 },
    table: { cols: null, widths: null, alignH: 'auto', alignV: 'middle', wrap: 'wrap', price: { highlight: true, color: ctx.palette.price, showOld: true, showOff: true, separator: true } },
    fonts: { family: 'vazirmatn', lh: 1.55, title: 1, head: 1, product: 1, price: 1, desc: 1, foot: 1, colorTitle: ctx.palette.primary, colorText: ctx.palette.text, colorPrice: ctx.palette.price, align: 'auto' },
  };
}

function fits(container) { return container.scrollHeight <= container.clientHeight + 1; }

/* (3.1.2) رنگ سطر راه‌راه: تم‌هایی که zebraFill تقریباً سفید دارند (مثل زمستان)
   راه‌راه نامرئی می‌ساختند؛ رنگ‌های نزدیک به سفید کمی تیره می‌شوند تا راه‌راه
   واقعاً دیده شود — رنگ‌های رنگی (سبز/آبی/…) دست‌نخورده می‌مانند. */
function zebraCss(hex) {
  var h = LGThemeCfg.hexColor(hex, '#f6f6f6');
  var r = parseInt(h.slice(1, 3), 16), g = parseInt(h.slice(3, 5), 16), b = parseInt(h.slice(5, 7), 16);
  if (r >= 240 && g >= 240 && b >= 240) { r = Math.round(r * .88); g = Math.round(g * .88); b = Math.round(b * .88); }
  return 'rgba(' + r + ',' + g + ',' + b + ',.55)';
}

/* ---------------- پوستهٔ صفحه ----------------
 * هر صفحه = لایهٔ پس‌زمینه + مناطق امن (head/content/promo/foot) با مختصات
 * نسبیِ قالب → مطلق پیکسلی. محتوا هرگز روی تزئینات لبه قرار نمی‌گیرد. */
function regionCss(r, ctx, inset) {
  var x = Math.round(ctx.pageW * r.x + inset);
  var y = Math.round(ctx.pageH * r.y + inset * 0.4);
  var w = Math.round(ctx.pageW * r.w - inset * 2);
  var h = Math.round(ctx.pageH * r.h - inset * 0.8);
  return 'left:' + x + 'px;top:' + y + 'px;width:' + w + 'px;height:' + h + 'px;';
}

function newPage(ctx, first) {
  var p = document.createElement('div');
  p.className = 'page' + (first ? ' first' : '');
  var f = ctx.f;
  p.style.width = f.w + 'px';
  p.style.height = f.h + 'px';
  p.innerHTML = T.bgLayersHtml(ctx.tpl, state, ctx.format);
  var head = document.createElement('div');
  head.className = 'rg rg-head';
  head.style.cssText = regionCss(ctx.regions.logo, ctx, 0);
  var content = document.createElement('div');
  content.className = 'rg rg-content';
  content.style.cssText = regionCss(ctx.regions.content, ctx, Math.max(0, 9 * (ctx.pv.contentPad || 1) - 4));
  content.style.fontSize = ctx.fs + 'px';
  content.style.lineHeight = String(ctxCfg(ctx).fonts.lh);
  content.style.boxSizing = 'border-box';
  content.style.borderRadius = Math.round(ctxCfg(ctx).surface.radius * 0.6) + 'px';
  /* سطح خوانایی (پشت جدول/کارت‌ها): رنگ + شفافیت مستقل از شفافیت پس‌زمینهٔ تصویری */
  var su = ctxCfg(ctx).surface;
  content.style.background = LGThemeCfg.rgba(su.fill, su.fillAlpha);
  var promo = document.createElement('div');
  promo.className = 'rg rg-promo';
  promo.style.cssText = regionCss(ctx.regions.promo, ctx, 0);
  var foot = document.createElement('div');
  foot.className = 'rg rg-foot';
  var defaultFoot = ctx.regions.footer;
  var footCfg = ctxCfg(ctx).footer || {};
  foot.style.cssText = regionCss({
    x: footCfg.x == null ? defaultFoot.x : footCfg.x,
    y: footCfg.y == null ? defaultFoot.y : footCfg.y,
    w: footCfg.w == null ? defaultFoot.w : footCfg.w,
    h: footCfg.h == null ? defaultFoot.h : footCfg.h,
  }, ctx, 0);
  foot.style.fontSize = Math.max(8, ctx.fs * ctxCfg(ctx).fonts.foot * 0.86) + 'px';
  foot.style.lineHeight = String(footCfg.lh || 1.55);
  foot.style.setProperty('--foot-gap', String(footCfg.gap == null ? 0.35 : footCfg.gap) + 'em');
  p.appendChild(head); p.appendChild(content); p.appendChild(promo); p.appendChild(foot);
  docRoot.appendChild(p);
  if (first) {
    head.innerHTML = headFirstHtml(ctx);
    if (ctx.pv.promo) promo.innerHTML =
      '<div class="promo-chip">' + icon('tag', 11) + esc(ctx.pv.promo) + '</div>';
  } else {
    head.innerHTML = headSlimHtml(ctx);
  }
  return { page: p, content: content, foot: foot };
}

/* ---------------- سرصفحه‌ها ---------------- */
function companyInitial() { return (state.company.name || '•').trim().charAt(0) || '•'; }

function headFirstHtml(ctx) {
  var c = state.company, P = ctx.palette;
  var logo = safeImg(c.logo) || '<span class="noimg" style="background:' + P.primary + ';color:' + P.onPrimary + '">' + esc(companyInitial()) + '</span>';
  var title = state.settings.docTitle || 'لیست قیمت';
  var groups = docGroups();
  var cur = U.CURRENCIES[state.settings.currency];
  var dateChip = ctx.pv.showDate === false ? '' :
    '<span class="chip">' + icon('calendar', 11) + U.jalaliLong() + '</span>';
  /* (3.1.2) «کلمهٔ واحد پول» خاموش = چیپ واحد پول از سرصفحه حذف می‌شود */
  var curChip = ctx.pv.currencyWord === false ? '' :
    '<span class="chip">' + icon('tag', 11) + esc(cur.label) + '</span>';
  return '<div class="hf-row">' +
    '<div class="hf-logo">' + logo + '</div>' +
    '<div class="hf-id">' +
    '<div class="hf-co">' + esc(c.name || 'نام شرکت شما') + '</div>' +
    (c.tagline ? '<div class="hf-tag">' + esc(c.tagline) + '</div>' : '') +
    '</div>' +
    '<div class="hf-doc">' +
    '<div class="hf-title">' + esc(title) + '</div>' +
    '<div class="hf-chips">' +
    dateChip +
    '<span class="chip">' + icon('box', 11) + U.faDigits(state.products.length) + ' کالا</span>' +
    '<span class="chip">' + icon('layers', 11) + U.faDigits(groups.length || 0) + ' دسته</span>' +
    curChip +
    '</div></div></div>' +
    '<div class="hf-rule" style="background:' + P.primary + '"></div>';
}
function headSlimHtml(ctx) {
  var c = state.company, P = ctx.palette;
  var logo = safeImg(c.logo) || '<span class="noimg sm" style="background:' + P.primary + ';color:' + P.onPrimary + '">' + esc(companyInitial()) + '</span>';
  var date = ctx.pv.showDate !== false && ctx.pv.showDatePages === true ?
    '<span class="chip hs-date">' + icon('calendar', 11) + U.jalaliLong() + '</span>' : '';
  return '<div class="hs-row">' +
    '<div class="hs-logo">' + logo + '</div>' +
    '<div class="hs-co">' + esc(c.name || '') + '<span class="hs-sep">·</span><span class="hs-doc">' + esc(state.settings.docTitle || '') + '</span></div>' +
    date + '<span class="hs-cont">ادامهٔ لیست</span></div>';
}

/* ---------------- پاصفحه ---------------- */
function footHtml(ctx, pageNo, total) {
  var c = state.company, items = contactItems();
  var parts = items.map(function (it) { return '<span class="f-item">' + icon(it.i, 11) + esc(it.t) + '</span>'; })
    .join('<span class="f-sep">|</span>');
  var l1;
  if (c.name || items.length) {
    l1 = (c.name ? '<span class="f-name">' + esc(c.name) + '</span>' : '') +
      (c.name && items.length ? '<span class="f-sep">|</span>' : '') + parts;
  } else {
    l1 = '<span class="f-item">' + esc(state.settings.docTitle || 'لیست قیمت') + '</span>';
  }
  var l2 = c.address ? '<div class="l2">' + icon('pin', 10) + '<span>' + esc(c.address) + '</span></div>' : '';
  var page = ctx.pv.showPageNumbers === false ? '' :
    '<span class="f-page">صفحه ' + U.faDigits(pageNo) + ' از ' + U.faDigits(total) + '</span>';
  /* ستون مستقل شماره: حتی با نشانی/تماس طولانی، شمارهٔ صفحه حذف یا کنار زده نمی‌شود */
  return '<div class="p-foot"><div class="f-main"><div class="l1">' + l1 + '</div>' + l2 +
    '</div>' + page + '</div>';
}

/* 3.2.0 — جلد: تصویر/پالت همان تم؛ متن، چیدمان و تصویر جلد قابل شخصی‌سازی */
function coverHtml(ctx) {
  var pv = ctx.pv, c = state.company, P = ctx.palette;
  var title = pv.coverTitle || state.settings.docTitle || 'لیست قیمت';
  var subtitle = pv.coverSubtitle || c.tagline || 'لیست قیمت محصولات';
  var logo = pv.coverShowLogo === false ? '' :
    '<div class="cover-logo">' + (safeImg(c.logo) || '<span style="background:' + P.primary + ';color:' + P.onPrimary + '">' + esc(companyInitial()) + '</span>') + '</div>';
  var image = safeImg(pv.coverImage, 'cover-photo');
  var date = pv.coverShowDate === false || pv.showDate === false ? '' :
    '<div class="cover-date">' + icon('calendar', 14) + U.jalaliLong() + '</div>';
  return '<div class="cover-shade"></div><div class="cover-frame"></div>' +
    '<div class="cover-content">' + logo +
    '<div class="cover-kicker">' + esc(c.name || 'لیست قیمت') + '</div>' +
    '<h1 class="cover-title">' + esc(title) + '</h1>' +
    (subtitle ? '<div class="cover-subtitle">' + esc(subtitle) + '</div>' : '') +
    '<div class="cover-rule" style="background:' + P.accent + '"></div>' + date +
    (image ? '<div class="cover-media">' + image + '</div>' : '') + '</div>';
}

function newCoverPage(ctx) {
  var p = document.createElement('div');
  p.className = 'page cover-page';
  p.dataset.coverLayout = pvSafeLayout(ctx.pv.coverLayout);
  p.style.width = ctx.f.w + 'px';
  p.style.height = ctx.f.h + 'px';
  p.innerHTML = T.bgLayersHtml(ctx.tpl, state, ctx.format) + coverHtml(ctx);
  docRoot.appendChild(p);
  return p;
}
function pvSafeLayout(v) { return v === 'split' || v === 'minimal' ? v : 'center'; }

/* خطوط عمودی باید روی هر رنگ سطری دیده شوند؛ اگر رنگ خط با سطح هم‌کنتراست
   باشد فقط برای خطوط عمودی یک تُن خواناتر مشتق می‌کنیم (رنگ خطوط افقی دست‌نخورده). */
function vlinesColor(ctx) {
  var su = ctxCfg(ctx).surface;
  var c = LGThemeCfg.hexToRgb(su.line), b = LGThemeCfg.hexToRgb(su.fill);
  function lum(x) {
    function ch(v) { v /= 255; return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }
    return 0.2126 * ch(x.r) + 0.7152 * ch(x.g) + 0.0722 * ch(x.b);
  }
  var ratio = (Math.max(lum(c), lum(b)) + 0.05) / (Math.min(lum(c), lum(b)) + 0.05);
  if (ratio >= 1.45) return su.line;
  return lum(b) > 0.3 ? 'rgba(35,45,55,.42)' : 'rgba(255,255,255,.42)';
}

/* ---------------- عنوان دسته ---------------- */
function catTitleHtml(name, cont, count, ctx) {
  var P = ctx.palette;
  if (ctx.layout === 'editorial') {
    return '<div class="cat-title ed"' + (cont ? ' data-cont="1"' : '') + '>' +
      '<span class="ed-idx" style="color:' + P.accent + '">' + U.faDigits(cont ? count.idx : count.idx) + '</span>' +
      '<span class="ed-name">' + esc(name) + (cont ? ' — ادامه' : '') + '</span>' +
      (cont ? '' : '<span class="ed-line" style="background:' + P.primary + '"></span>') +
      (count.n && !cont ? '<span class="ed-n">' + U.faDigits(count.n) + ' کالا</span>' : '') +
      '</div>';
  }
  return '<div class="cat-title' + (cont ? ' cont' : '') + '"><span class="cbar" style="background:' + P.primary + '"></span>' +
    '<span class="ctext">' + esc(name) + (cont ? ' (ادامه)' : '') + '</span>' +
    (count && !cont ? '<span class="cnum">' + U.faDigits(count) + ' کالا</span>' : '') + '<span class="cline"></span></div>';
}

/* ================= موتور ۱: جدول حرفه‌ای ================= */
/* گزینه‌های قیمت از پیکربندی تم×قالب‌بندی (برجسته‌سازی/رنگ/قبل‌تخفیف/جداکننده) */
function priceOpts(ctx) { return ctxCfg(ctx).table.price; }
function fmtP(n, cur, ctx) { return U.fmtPriceShort(n, cur, { separator: priceOpts(ctx).separator }); }

function tableHeadHtml(ctx, cols) {
  var cur = state.settings.currency;
  var pv = ctx.pv;
  /* (3.1.2) «کلمهٔ واحد پول» خاموش = بدون پسوند واحد در سرستون قیمت */
  var curWord = pv.currencyWord !== false;
  var priceHead = 'قیمت' + (!curWord ? '' :
    cur === 'usd' ? ' ($)' : cur === 'eur' ? ' (€)' : cur === 'rial' ? ' (ریال)' : ' (تومان)');
  var tb = ctxCfg(ctx).table;
  /* عرض ستون‌ها: وزن نسبی کاربر (پیش‌فرض هر ستون ۱) — مستقل از رزولوشن */
  var ws = tb.widths || {};
  var tw = 0;
  cols.forEach(function (c) { tw += ws[c] || 1; });
  var cg = '<colgroup>';
  cols.forEach(function (c) {
    cg += '<col class="c-' + c + '"' + (ws[c] && ws[c] !== 1 ? ' style="width:' + (((ws[c] || 1) / tw) * 100).toFixed(2) + '%"' : '') + '>';
  });
  cg += '</colgroup>';
  var th = '<thead><tr>';
  cols.forEach(function (c) {
    var labels = {
      idx: 'ردیف', code: 'کد', img: '', name: 'محصول', desc: 'توضیحات', unit: 'واحد',
      war: 'گارانتی', av: 'موجودی', price: priceHead,
    };
    th += '<th class="h-' + c + (c === 'name' || c === 'desc' ? ' ta-r' : '') + '">' + (labels[c] || '') + '</th>';
  });
  th += '</tr></thead>';
  return cg + th;
}
function tableRowHtml(p, idx, ctx, cols) {
  var po = priceOpts(ctx);
  var tb = ctxCfg(ctx).table;
  var cells = {
    idx: '<td class="c-idx">' + U.faDigits(idx) + '</td>',
    code: '<td class="c-code">' + esc(p.code || '—') + '</td>',
    img: '<td class="c-img">' + (safeImg(p.photo, 'timg') || '<div class="tph">' + esc((p.name || '؟').trim().charAt(0)) + '</div>') + '</td>',
    name: '<td class="c-name"><div class="tn">' + esc(p.name || 'بدون نام') + '</div>' +
      (ctx.pv.showBrand !== false && p.brand ? '<div class="tb">' + esc(p.brand) + '</div>' : '') + '</td>',
    desc: '<td class="tdesc">' + esc(p.desc || '') + '</td>',
    unit: '<td class="c-unit">' + esc(p.unit || '—') + '</td>',
    war: '<td class="c-war">' + esc(p.warranty || '—') + '</td>',
    av: '<td class="c-av"><span class="av-dot ' + (p.available === false ? 'off' : 'on') + '"></span>' + (p.available === false ? 'ناموجود' : 'موجود') + '</td>',
  };
  /* خانهٔ قیمت: دو خط هم‌قد — خط قبل‌تخفیف (طبق تنظیم) و خط نهایی */
  var priceLine = '<div class="t-now"><span class="now' + (po.highlight ? '' : ' plain') + '">' + fmtP(p.price, state.settings.currency, ctx) + '</span></div>';
  var oldLine = '<div class="t-old"></div>';
  if (po.showOld && p.oldPrice && p.oldPrice > (p.price || 0) && p.oldPrice > 0) {
    var pct = Math.round((1 - (p.price || 0) / p.oldPrice) * 100);
    oldLine = '<div class="t-old"><span class="old">' + fmtP(p.oldPrice, state.settings.currency, ctx) + '</span>' +
      (po.showOff ? '<span class="toff">' + U.faDigits(pct) + '٪−</span>' : '') + '</div>';
  }
  cells.price = '<td class="tprice">' + oldLine + priceLine + '</td>';
  var tr = '<tr data-pid="' + esc(p.id) + '">';
  cols.forEach(function (c) { tr += cells[c]; });
  return tr + '</tr>';
}
/* ستون‌ها: ترتیب/نمایش کاربر (themeConfig.table.cols) یا تشخیص خودکار از داده‌ها */
function tableColsFor(ctx, groups) {
  var tb = ctxCfg(ctx).table;
  var pv = ctx.pv;
  var cols;
  if (tb.cols && tb.cols.length) cols = tb.cols.slice();   /* ساختار صریح کاربر */
  else {
    var anyPhoto = groups.some(function (g) { return g.items.some(function (p) { return !!p.photo; }); });
    var anyCode = groups.some(function (g) { return g.items.some(function (p) { return !!p.code; }); });
    var anyDesc = groups.some(function (g) { return g.items.some(function (p) { return !!p.desc; }); });
    cols = ['idx'];
    if (pv.showCode !== false && anyCode) cols.push('code');
    if (pv.showImages !== false && anyPhoto) cols.push('img');
    cols.push('name');
    if (anyDesc) cols.push('desc');
    if (pv.showUnit !== false) cols.push('unit');
    if (pv.showWarranty !== false) cols.push('war');
    cols.push('av', 'price');
  }
  /* (3.1.2) فیلدهای نمایش (تنظیمات محتوا) همیشه بر ستون‌های نهایی حاکم‌اند —
     حتی وقتی ساختار ستون‌ها در استودیوی تم صریح شده باشد (OFF برنده است) */
  if (pv.showCode === false) cols = cols.filter(function (c) { return c !== 'code'; });
  if (pv.showImages === false) cols = cols.filter(function (c) { return c !== 'img'; });
  if (pv.showUnit === false) cols = cols.filter(function (c) { return c !== 'unit'; });
  if (pv.showWarranty === false) cols = cols.filter(function (c) { return c !== 'war'; });
  return cols;
}

function runTableLayout(groups, ctx, api) {
  var fKey = ctx.format;
  if (T.isMobileFormat(fKey)) {
    /* جدول موبایل (9:16 و 9:19.5): ردیف‌های کارتی تمام‌عرض — همهٔ فیلدها حفظ می‌شود */
    groups.forEach(function (g, gi) {
      var placed = false, n = 0;
      var titleEl = api.placeTitle(catTitleHtml(g.name, false, g.items.length, ctx));
      g.items.forEach(function (p) {
        n++;
        var el = document.createElement('div');
        /* (3.1.2) سطرهای یک‌درمیان (راه‌راه) در ردیف‌های کارتی موبایل +
           فاصلهٔ عمودی: فاصلهٔ کارت‌ها + فاصلهٔ سطرها (هر دو اسلایدر مستقل) */
        el.className = 'mrow' + (n % 2 === 0 ? ' alt' : '');
        el.setAttribute('data-pid', esc(p.id));
        el.style.marginBottom = (ctx.gapV + (ctxCfg(ctx).surface.rowGap || 0)) + 'px';
        el.innerHTML = mrowHtml(p, n, ctx);
        api.content.appendChild(el);
        if (!fits(api.content)) {
          el.remove();
          api.nextPage();
          if (placed) api.content.insertAdjacentHTML('beforeend', catTitleHtml(g.name, true, { idx: gi + 1, n: g.items.length }, ctx));
          else api.content.appendChild(titleEl);
          api.content.appendChild(el);
        } else placed = true;
      });
    });
    return;
  }
  /* A4 عمودی/افقی: جدول واقعی با سرستون تکرارشونده */
  groups.forEach(function (g, gi) {
    var cols = tableColsFor(ctx, groups);
    var titleEl = api.placeTitle(catTitleHtml(g.name, false, g.items.length, ctx));
    var table = document.createElement('table');
    table.className = 'ptable';
    table.innerHTML = tableHeadHtml(ctx, cols) + '<tbody></tbody>';
    api.content.appendChild(table);
    var tbody = table.querySelector('tbody');
    var n = 0, placed = false;
    g.items.forEach(function (p) {
      n++;
      var trw = document.createElement('tbody');
      trw.innerHTML = tableRowHtml(p, n, ctx, cols);
      var trEl = trw.firstElementChild;
      tbody.appendChild(trEl);
      if (!fits(api.content)) {
        trEl.remove();
        if (!tbody.children.length) table.remove();
        api.nextPage();
        if (placed) api.content.insertAdjacentHTML('beforeend', catTitleHtml(g.name, true, { idx: gi + 1, n: g.items.length }, ctx));
        else api.content.appendChild(titleEl);
        table = document.createElement('table');
        /* تداوم راه‌راهی: سطر زوج باید سایه بگیرد (n فرد است → ردیف بعدی در جدول تازه زوج) */
        table.className = 'ptable' + (n % 2 === 0 ? ' flip' : '');
        table.innerHTML = tableHeadHtml(ctx, cols) + '<tbody></tbody>';
        api.content.appendChild(table);
        tbody = table.querySelector('tbody');
        tbody.appendChild(trEl);
      } else placed = true;
    });
  });
}

function mrowHtml(p, idx, ctx) {
  var cur = state.settings.currency, pe = priceEls(p, cur, ctx);
  var ph = (ctx.pv.showImages !== false && safeImg(p.photo)) || '<div class="ph">' + esc((p.name || '؟').trim().charAt(0)) + '</div>';
  /* (3.1.2) «کلمهٔ واحد پول» خاموش = نشان واحد کنار قیمت حذف می‌شود */
  var curLabel = (ctx.pv.currencyWord !== false && cur !== 'usd' && cur !== 'eur') ? '<span class="cur">' + esc(U.CURRENCIES[cur].label) + '</span>' : '';
  var meta = [];
  if (ctx.pv.showCode !== false && p.code) meta.push('<span>' + icon('tag', 10) + esc(p.code) + '</span>');
  if (ctx.pv.showBrand !== false && p.brand) meta.push('<span>' + icon('gem', 10) + esc(p.brand) + '</span>');
  if (ctx.pv.showWarranty !== false && p.warranty) meta.push('<span>' + icon('shield', 10) + 'گارانتی ' + esc(p.warranty) + '</span>');
  if (ctx.pv.showUnit !== false && p.unit) meta.push('<span>' + icon('box', 10) + esc(p.unit) + '</span>');
  return '<div class="mrow-top">' +
    '<div class="mrow-img">' + ph + '</div>' +
    '<div class="mrow-info">' +
    '<div class="mrow-name"><span class="mnum">' + U.faDigits(idx) + '</span>' + esc(p.name || 'بدون نام') + '</div>' +
    (meta.length ? '<div class="mrow-meta">' + meta.join('<span class="msep">·</span>') + '</div>' : '') +
    (p.desc ? '<div class="mrow-desc">' + esc(p.desc) + '</div>' : '') +
    '</div></div>' +
    '<div class="mrow-price">' + pe.old +
    '<span class="now">' + fmtP(p.price, cur, ctx) + '</span>' + curLabel + pe.off +
    '<span class="mav ' + (p.available === false ? 'off' : 'on') + '">' + (p.available === false ? 'ناموجود' : 'موجود') + '</span></div>';
}

/* ================= موتور ۲: کارت محصول ================= */
/* قیمت در همهٔ چیدمان‌ها از همان پیکربندی تم دنبال می‌کند (سازگاری کامل با جدول) */
function priceEls(p, cur, ctx) {
  var po = priceOpts(ctx);
  var out = { old: '', off: '', offImg: '' };
  if (po.showOld && p.oldPrice && p.oldPrice > (p.price || 0) && p.oldPrice > 0) {
    var pct = Math.round((1 - (p.price || 0) / p.oldPrice) * 100);
    out.old = '<span class="old">' + fmtP(p.oldPrice, cur, ctx) + '</span>';
    if (po.showOff) {
      out.off = '<span class="off2">' + U.faDigits(pct) + '٪ تخفیف</span>';
      out.offImg = '<span class="off-badge">' + U.faDigits(pct) + '٪</span>';
    }
  }
  return out;
}
function cardHtml(p, ctx) {
  var cur = state.settings.currency, pe = priceEls(p, cur, ctx);
  var showImg = ctx.pv.showImages !== false;
  var ph = showImg ? (safeImg(p.photo) || '<div class="ph">' + esc((p.name || '؟').trim().charAt(0)) + '</div>') : '';
  /* (3.1.2) «کلمهٔ واحد پول» خاموش = نشان واحد کنار قیمت حذف می‌شود */
  var curLabel = (ctx.pv.currencyWord !== false && cur !== 'usd' && cur !== 'eur') ? '<span class="cur">' + esc(U.CURRENCIES[cur].label) + '</span>' : '';
  var meta = [];
  if (ctx.pv.showCode !== false && p.code) meta.push('<span class="pcode">' + icon('tag', 10) + esc(p.code) + '</span>');
  if (ctx.pv.showBrand !== false && p.brand) meta.push('<span>' + icon('gem', 10) + esc(p.brand) + '</span>');
  if (ctx.pv.showWarranty !== false && p.warranty) meta.push('<span>' + icon('shield', 10) + 'گارانتی ' + esc(p.warranty) + '</span>');
  if (ctx.pv.showUnit !== false && p.unit) meta.push('<span>' + icon('box', 10) + esc(p.unit) + '</span>');
  return '<div class="pcard" data-pid="' + esc(p.id) + '">' +
    (ph ? '<div class="pcard-img">' + ph +
      '<span class="avail ' + (p.available === false ? 'off' : 'on') + '">' + (p.available === false ? 'ناموجود' : 'موجود') + '</span>' +
      pe.offImg + '</div>' : '') +
    '<div class="pcard-body">' +
    '<div class="pcard-name">' + esc(p.name || 'بدون نام') + (ctx.pv.showUnit !== false && p.unit ? ' <span class="unit">(' + esc(p.unit) + ')</span>' : '') + '</div>' +
    (meta.length ? '<div class="pcard-meta">' + meta.join('<span class="pm-sep">·</span>') + '</div>' : '') +
    (p.desc ? '<div class="pcard-desc">' + esc(p.desc) + '</div>' : '') +
    '<div class="pcard-price">' + pe.old +
    '<span class="now">' + fmtP(p.price, cur, ctx) + '</span>' + curLabel + pe.off + '</div>' +
    '</div></div>';
}
function runCardsLayout(groups, ctx, api) {
  var per = ctx.cardsPerRow;
  groups.forEach(function (g, gi) {
    var placed = false, i = 0;
    var titleEl = api.placeTitle(catTitleHtml(g.name, false, g.items.length, ctx));
    while (i < g.items.length) {
      var rowEls = g.items.slice(i, i + per);
      var row = document.createElement('div');
      row.className = 'cards';
      /* فاصلهٔ مستقل افقی/عمودی (§۱۲) — longhand تا با RTL همیشه درست باشد */
      row.style.columnGap = ctx.gapH + 'px';
      row.style.rowGap = ctx.gapV + 'px';
      row.innerHTML = rowEls.map(function (p) { return cardHtml(p, ctx); }).join('');
      api.content.appendChild(row);
      if (!fits(api.content)) {
        row.remove();
        api.nextPage();
        if (placed) api.content.insertAdjacentHTML('beforeend', catTitleHtml(g.name, true, { idx: gi + 1, n: g.items.length }, ctx));
        else api.content.appendChild(titleEl);
        api.content.appendChild(row);
      } else placed = true;
      i += per;
    }
  });
}

/* ================= موتور ۳: مجله‌ای (Editorial) =================
 * واقعاً متفاوت از کارت/جدول: بلوک‌های ترکیبی نامتقارن (قهرمان/دوتایی/فشرده)،
 * تایپوگرامی نمایشی و فضای سفید کنترل‌شده. هر بلوک اتمیک است — هرگز نصف نمی‌شود. */
function edInitialHtml(p, ctx) {
  return '<span class="ed-photoph" style="background:' + ctx.palette.tint + ';color:' + ctx.palette.primary + '">' + esc((p.name || '؟').trim().charAt(0)) + '</span>';
}
function edPriceHtml(p, ctx, big) {
  var cur = state.settings.currency, pe = priceEls(p, cur, ctx);
  /* (3.1.2) «کلمهٔ واحد پول» خاموش = نشان واحد کنار قیمت حذف می‌شود */
  var curLabel = (ctx.pv.currencyWord !== false && cur !== 'usd' && cur !== 'eur') ? '<span class="cur">' + esc(U.CURRENCIES[cur].label) + '</span>' : '';
  return '<div class="ed-price' + (big ? ' big' : '') + '">' + pe.old +
    '<span class="now">' + fmtP(p.price, cur, ctx) + '</span>' + curLabel + pe.off + '</div>';
}
function edHeroBlock(p, ctx) {
  var img = (ctx.pv.showImages !== false && safeImg(p.photo)) || edInitialHtml(p, ctx);
  return '<div class="ed-block ed-hero" data-pid="' + esc(p.id) + '">' +
    '<div class="ed-hero-media">' + img + '</div>' +
    '<div class="ed-hero-text">' +
    (ctx.pv.showCode !== false && p.code ? '<div class="ed-kicker">کد ' + esc(p.code) + '</div>' : '') +
    '<div class="ed-hero-name">' + esc(p.name || 'بدون نام') + '</div>' +
    (p.desc ? '<div class="ed-hero-desc">' + esc(p.desc) + '</div>' : '') +
    '<div class="ed-hero-foot">' + edPriceHtml(p, ctx, true) +
    '<span class="ed-avail ' + (p.available === false ? 'off' : 'on') + '">' + (p.available === false ? 'ناموجود' : 'موجود') + '</span>' +
    '</div></div></div>';
}
function edFeatureBlock(p, ctx, flip) {
  var img = (ctx.pv.showImages !== false && safeImg(p.photo)) || edInitialHtml(p, ctx);
  return '<div class="ed-block ed-feature' + (flip ? ' flip' : '') + '" data-pid="' + esc(p.id) + '">' +
    '<div class="ed-feature-media">' + img + '</div>' +
    '<div class="ed-feature-text">' +
    '<div class="ed-feature-name">' + esc(p.name || 'بدون نام') + '</div>' +
    (p.desc ? '<div class="ed-feature-desc">' + esc(p.desc) + '</div>' : '') +
    edPriceHtml(p, ctx, false) + '</div></div>';
}
function edDuoBlock(a, b, ctx) {
  function one(p, withImg) {
    var img = withImg && ctx.pv.showImages !== false ? (safeImg(p.photo) || edInitialHtml(p, ctx)) : '';
    return '<div class="ed-duo-item' + (withImg ? ' img' : ' text') + '" data-pid="' + esc(p.id) + '">' +
      (img ? '<div class="ed-duo-media">' + img + '</div>' : '') +
      '<div class="ed-duo-body">' +
      (withImg ? '' : '<div class="ed-duo-initial">' + esc((p.name || '؟').trim().charAt(0)) + '</div>') +
      '<div class="ed-duo-name">' + esc(p.name || '') + '</div>' +
      (p.desc ? '<div class="ed-duo-desc">' + esc(p.desc) + '</div>' : '') +
      edPriceHtml(p, ctx, false) + '</div></div>';
  }
  var aImg = !!a.photo, bImg = !!b.photo && !aImg; /* حداقل یکی متنی — ترکیب نامتقارن */
  return '<div class="ed-block ed-duo">' + one(a, aImg) + one(b, bImg) + '</div>';
}
function edStripBlock(items, ctx) {
  var rows = items.map(function (p) {
    var img = (ctx.pv.showImages !== false && p.photo) ? safeImg(p.photo, 'ed-strip-img') : '<span class="ed-strip-initial">' + esc((p.name || '؟').trim().charAt(0)) + '</span>';
    return '<div class="ed-strip" data-pid="' + esc(p.id) + '">' + img +
      '<div class="ed-strip-name">' + esc(p.name || '') +
      (p.desc ? '<span class="ed-strip-desc">' + esc(p.desc) + '</span>' : '') + '</div>' +
      edPriceHtml(p, ctx, false) + '</div>';
  });
  return '<div class="ed-block ed-stripblock">' + rows.join('') + '</div>';
}
function runEditorialLayout(groups, ctx, api) {
  var mobile = T.isMobileFormat(ctx.format);
  var flipState = { n: 0 };
  groups.forEach(function (g, gi) {
    var placed = false, i = 0, bi = 0;
    var titleEl = api.placeTitle(catTitleHtml(g.name, false, { idx: gi + 1, n: g.items.length }, ctx));
    while (i < g.items.length) {
      var rest = g.items.length - i;
      var el = document.createElement('div');
      var html;
      if (i === 0 && !placed) {
        /* قهرمان گروه: کالای اول بزرگ — در موبایل اتمی و تنها می‌آید تا صفحهٔ اول هرگز
         * خالی نماند (هر بلوک مستقل در صفحه‌بندی شرکت می‌کند) */
        html = edHeroBlock(g.items[i], ctx);
        i += 1; bi++;
      } else if (mobile && rest >= 2 && bi % 2 === 0) {
        /* موبایل: نوار دو‌تایی فشرده */
        html = edStripBlock(g.items.slice(i, i + 2), ctx);
        i += 2; bi++;
      } else if (!mobile && rest >= 3 && bi % 2 === 0) {
        /* تنوع ترکیب: نوار سه‌تایی */
        html = edStripBlock(g.items.slice(i, i + 3), ctx);
        i += 3; bi++;
      } else if (!mobile && rest >= 2) {
        html = edDuoBlock(g.items[i], g.items[i + 1], ctx);
        i += 2; bi++;
      } else {
        flipState.n++;
        html = edFeatureBlock(g.items[i], ctx, flipState.n % 2 === 0);
        i += 1; bi++;
      }
      el.innerHTML = html;
      /* بلوک اتمیک: اگر جا نشد، هیچ‌بخشی از آن نصف نمی‌شود */
      var kids = Array.prototype.slice.call(el.children);
      kids.forEach(function (k) { k.style.marginBottom = ctx.gapV + 'px'; api.content.appendChild(k); });
      if (!fits(api.content)) {
        kids.forEach(function (k) { k.remove(); });
        api.nextPage();
        api.moveTitle(titleEl, g.name, gi, g.items.length, placed);
        kids.forEach(function (k) { api.content.appendChild(k); });
      } else placed = true;
    }
  });
}

/* ---------------- چیدمان اصلی ---------------- */
var LAYOUT_RUNNERS = { table: runTableLayout, cards: runCardsLayout, editorial: runEditorialLayout };

function renderDoc() {
  if (!docRoot) docRoot = document.getElementById('docRoot');
  if (!docScaleEl) docScaleEl = document.querySelector('.doc-scale');
  var ctx = buildRenderCtx();
  var P = ctx.palette;
  var cfg = ctxCfg(ctx);
  var su = cfg.surface, fo = cfg.fonts, tb = cfg.table;
  docRoot.dataset.tpl = ctx.tpl.id;
  docRoot.dataset.format = ctx.format;
  docRoot.dataset.layout = ctx.layout;
  docRoot.dataset.status = ctx.tpl.status;
  /* حالت‌های ساختاری پیکربندی تم (جدول) — CSS در app.css */
  docRoot.dataset.zebra = su.zebra ? 'on' : 'off';
  docRoot.dataset.vlines = su.vlines ? 'on' : 'off';
  docRoot.dataset.align = tb.alignH;
  docRoot.dataset.valign = tb.alignV;
  docRoot.dataset.wrap = tb.wrap;
  docRoot.dataset.textalign = fo.align;
  docRoot.style.setProperty('--pd', P.primary);
  docRoot.style.setProperty('--pd-dark', P.dark);
  docRoot.style.setProperty('--pd-tint', P.tint);
  docRoot.style.setProperty('--pd-band', P.band);
  docRoot.style.setProperty('--pd-soft', P.soft);
  docRoot.style.setProperty('--pd-bg', P.bg);
  docRoot.style.setProperty('--pd-text', P.text);
  docRoot.style.setProperty('--pd-accent', P.accent);
  docRoot.style.setProperty('--pd-price', P.price);
  docRoot.style.setProperty('--pd-on', P.onPrimary);
  docRoot.style.setProperty('--pd-gold', P.gold);
  /* پیکربندی تم × قالب‌بندی (مستقل از پالت ثابت تم) — v1.3.0 */
  docRoot.style.setProperty('--pfont', LGThemeCfg.fontStack(fo.family));
  docRoot.style.setProperty('--fc-title', fo.colorTitle);
  docRoot.style.setProperty('--fc-text', fo.colorText);
  docRoot.style.setProperty('--fc-price', fo.colorPrice);
  docRoot.style.setProperty('--fs-title', String(fo.title));
  docRoot.style.setProperty('--fs-head', String(fo.head));
  docRoot.style.setProperty('--fs-product', String(fo.product));
  docRoot.style.setProperty('--fs-price', String(fo.price));
  docRoot.style.setProperty('--fs-desc', String(fo.desc));
  docRoot.style.setProperty('--tbl-head', su.headFill);
  docRoot.style.setProperty('--tbl-headtext', su.headText);
  docRoot.style.setProperty('--tbl-text', su.text);
  docRoot.style.setProperty('--tbl-line', su.line);
  docRoot.style.setProperty('--tbl-linew', su.lineW + 'px');
  docRoot.style.setProperty('--tbl-vline', vlinesColor(ctx));
  docRoot.style.setProperty('--tbl-zebra', zebraCss(su.zebraFill));
  docRoot.style.setProperty('--tbl-rowgap', su.rowGap + 'px');
  docRoot.style.setProperty('--tbl-rowh', String(su.rowH));
  docRoot.style.setProperty('--tbl-padx', String(su.padX));
  /* (3.1.2) گردی گوشه‌ها واقعاً به کارت‌ها/ردیف‌ها هم اعمال می‌شود — قبلاً فقط
     جعبهٔ محتوا گرد می‌شد و --pcard-radius هرگز ست نمی‌شد (مقدار ۱۴px ثابت می‌ماند) */
  docRoot.style.setProperty('--tbl-radius', su.radius + 'px');
  docRoot.style.setProperty('--pcard-radius', su.radius + 'px');
  /* سطح کارت/ردیف موبایل: هم‌رنگ سطح جدول اما کم‌شفاف‌تر تا عمق بصری بماند */
  docRoot.style.setProperty('--surf-card', LGThemeCfg.rgba(su.fill, Math.min(1, su.fillAlpha + .5)));
  /* (3.1.2) فونت و تراز مستقل عناصر سرصفحه/پاصفحه — خانوادهٔ خالی = فونت کلی */
  function alignOf(a, dflt) { return (a === 'right' || a === 'center' || a === 'left') ? a : dflt; }
  var JUSTIFY = { right: 'flex-start', center: 'center', left: 'flex-end' };
  var aTitle = alignOf(fo.alignTitle, 'left'), aCo = alignOf(fo.alignCo, 'start'), aFoot = alignOf(fo.alignFoot, 'center');
  docRoot.style.setProperty('--font-title', fo.familyTitle ? LGThemeCfg.fontStack(fo.familyTitle) : 'inherit');
  docRoot.style.setProperty('--font-co', fo.familyCo ? LGThemeCfg.fontStack(fo.familyCo) : 'inherit');
  docRoot.style.setProperty('--font-foot', fo.familyFoot ? LGThemeCfg.fontStack(fo.familyFoot) : 'inherit');
  docRoot.style.setProperty('--align-title', aTitle);
  docRoot.style.setProperty('--align-title-justify', JUSTIFY[aTitle] || 'flex-end');
  docRoot.style.setProperty('--align-co', aCo);
  docRoot.style.setProperty('--align-foot', aFoot);
  docRoot.style.setProperty('--align-foot-justify', JUSTIFY[aFoot] || 'center');
  docRoot.style.setProperty('--pfs', ctx.fs + 'px');
  docRoot.style.setProperty('--dn', String(ctx.dn));
  docRoot.style.setProperty('--pcard-ratio', (ctx.tpl.cards && ctx.tpl.cards.imgRatio) ? String(ctx.tpl.cards.imgRatio) : '2');
  docRoot.style.setProperty('--pcard-per', String(ctx.cardsPerRow || 3));
  docRoot.innerHTML = '';

  var groups = docGroups();
  var placedProducts = 0;
  docRoot.dataset.cover = ctx.pv.showCover === true ? 'on' : 'off';
  if (ctx.pv.showCover === true) newCoverPage(ctx);
  var shell = newPage(ctx, true);
  var content = shell.content;
  var pages = [shell];

  if (!groups.length) {
    content.insertAdjacentHTML('beforeend',
      '<div class="doc-empty"><div class="big">هنوز محصولی ثبت نشده است</div>' +
      '<div>از تب «محصولات»، اولین محصول خود را اضافه کنید تا اینجا نمایش داده شود.</div></div>');
  } else {
    var api = {
      get content() { return content; },
      placeTitle: function (html) {
        /* عنوان فقط درج می‌شود؛ همراه‌شدنش با اولین آیتم در جا نشدن، در flush همان آیتم حل می‌شود */
        var w = document.createElement('div');
        w.innerHTML = html;
        var el = w.firstChild;
        content.appendChild(el);
        return el;
      },
      nextPage: function () {
        shell = newPage(ctx, false);
        content = shell.content;
        pages.push(shell);
      },
      /* جابه‌جایی عنوان دسته به صفحهٔ تازه — عنوان یتیم نمی‌ماند */
      moveTitle: function (titleEl, gName, gi, gLen, placed) {
        if (titleEl && titleEl.parentNode === content) titleEl.remove();
        if (placed) {
          content.insertAdjacentHTML('beforeend', catTitleHtml(gName, true, { idx: gi + 1, n: gLen }, ctx));
        } else if (titleEl) {
          content.appendChild(titleEl);
        }
      },
    };
    var runner = LAYOUT_RUNNERS[ctx.layout] || runCardsLayout;
    runner(groups, ctx, api);
  }
  placedProducts = docRoot.querySelectorAll('[data-pid]').length;

  /* شماره‌گذاری و پانویس‌ها */
  var total = pages.length;
  pages.forEach(function (sh, i) {
    sh.foot.innerHTML = footHtml(ctx, i + 1, total);
  });

  docRoot.dataset.pages = String(total);
  docRoot.dataset.count = String(placedProducts);
  docRoot.dataset.expected = String(state.products.length);

  syncPrintPageRule();
  updatePreviewScale();
  if (typeof pageNavRefresh === 'function') pageNavRefresh(docRoot.querySelectorAll('.page').length);
}

/* اندازهٔ کاغذ چاپ = اندازهٔ صفحه‌های سند (سه قالب‌بندی مستقل) */
function syncPrintPageRule() {
  var el = document.getElementById('printPageRule');
  if (!el) {
    el = document.createElement('style');
    el.id = 'printPageRule';
    document.head.appendChild(el);
  }
  var ctx = buildRenderCtx();
  var mm = function (px) { return (px * 25.4 / 96).toFixed(2) + 'mm'; };
  var size = ctx.format === 'a4l' ? 'A4 landscape' :
    ctx.format === 'a4p' ? 'A4' : mm(ctx.f.w) + ' ' + mm(ctx.f.h);   /* موبایل 9:16 و 9:19.5 به میلی‌متر واقعی خودشان */
  el.textContent = '@media print{@page{size:' + size + ';margin:0}}';
}

function updatePreviewScale() {
  var wrap = document.getElementById('docWrap');
  if (!wrap || !docScaleEl || document.body.classList.contains('printonly')) return;
  var pg = docRoot ? docRoot.querySelector('.page') : null;
  var pw = pg ? pg.offsetWidth : 794;
  docScaleEl.style.width = pw + 'px';
  var avail = wrap.clientWidth - 26;
  var s = Math.min(1, Math.round(avail / pw * 1000) / 1000);
  if (s <= 0) s = 0.3;
  if (window.CSS && CSS.supports && CSS.supports('zoom: 0.5')) {
    docScaleEl.style.zoom = s;
    docScaleEl.style.transform = '';
    docScaleEl.style.marginBottom = '';
  } else {
    docScaleEl.style.zoom = '';
    docScaleEl.style.transform = 'scale(' + s + ')';
    docScaleEl.style.transformOrigin = 'top center';
    var h = docScaleEl.scrollHeight;
    docScaleEl.style.marginBottom = -(h * (1 - s)) + 'px';
  }
}
window.addEventListener('resize', function () { clearTimeout(updatePreviewScale._t); updatePreviewScale._t = setTimeout(updatePreviewScale, 180); });
