/* ------------------------------------------------------------------
 * Render — ساخت سند (صفحات A4) با صفحه‌بندی خودکار، تم فصلی و سبک طراحی
 * ------------------------------------------------------------------ */
'use strict';
var VAL = window.PriceValidate;
var docRoot, docScaleEl;

/* درج امن تصویر: src فقط پس از اعتبارسنجی Data URL مجاز + escape صفت
   (عمق دفاعی: حتی اگر اعتبارسنجی خطا کند، خروج از صفت ممکن نیست) */
function safeImg(src, cls) {
  var s = VAL.imgSrc(src);
  if (!s) return '';
  return '<img' + (cls ? ' class="' + cls + '"' : '') + ' src="' + esc(s) + '" alt="">';
}

function scheduleDocRender() { clearTimeout(scheduleDocRender._t); scheduleDocRender._t = setTimeout(renderDoc, 250); }

/* ---------- نقش‌مایه‌های فصلی ---------- */
function flower(x, y, r, op) {
  var p = '';
  for (var k = 0; k < 5; k++) {
    var a = k * 72 / 180 * Math.PI;
    p += '<circle cx="' + (x + r * Math.cos(a)).toFixed(1) + '" cy="' + (y + r * Math.sin(a)).toFixed(1) + '" r="' + (r * 0.62).toFixed(1) + '" fill="#fff" fill-opacity="' + op + '"/>';
  }
  p += '<circle cx="' + x + '" cy="' + y + '" r="' + (r * 0.4).toFixed(1) + '" fill="#fff" fill-opacity="' + (op + 0.15) + '"/>';
  return p;
}
function snowflake(x, y, r, op) {
  var p = '';
  for (var k = 0; k < 3; k++) {
    var a = k * 60;
    p += '<line x1="' + (x - r) + '" y1="' + y + '" x2="' + (x + r) + '" y2="' + y + '" stroke="#fff" stroke-opacity="' + op + '" stroke-width="1.4" stroke-linecap="round" transform="rotate(' + a + ' ' + x + ' ' + y + ')"/>';
  }
  return p;
}
function motifsOf(key, y0) {
  var s = '';
  if (key === 'spring') {
    var fx = [52, 150, 262, 371, 470, 585, 668, 748], fr = [7, 5, 8, 5.5, 7, 5, 8, 6];
    for (var i = 0; i < fx.length; i++) s += flower(fx[i], y0 + 14 + (i % 3) * 4 - 4, fr[i], 0.22);
  } else if (key === 'summer') {
    var cx = 700, cy = y0 + 12;
    s += '<circle cx="' + cx + '" cy="' + cy + '" r="9" fill="#fff" fill-opacity="0.3"/>';
    for (var k = 0; k < 8; k++) {
      var an = k * 45 * Math.PI / 180;
      s += '<line x1="' + (cx + 12 * Math.cos(an)).toFixed(1) + '" y1="' + (cy + 12 * Math.sin(an)).toFixed(1) + '" x2="' + (cx + 17 * Math.cos(an)).toFixed(1) + '" y2="' + (cy + 17 * Math.sin(an)).toFixed(1) + '" stroke="#fff" stroke-opacity="0.38" stroke-width="1.6" stroke-linecap="round"/>';
    }
    s += '<path d="M24,' + (y0 + 26) + ' q14,-9 28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0 t28,0" fill="none" stroke="#fff" stroke-opacity="0.3" stroke-width="1.6" stroke-linecap="round"/>';
    s += '<circle cx="60" cy="' + (y0 + 8) + '" r="3" fill="#fff" fill-opacity="0.35"/><circle cx="200" cy="' + (y0 + 6) + '" r="2.2" fill="#fff" fill-opacity="0.3"/><circle cx="380" cy="' + (y0 + 9) + '" r="2.6" fill="#fff" fill-opacity="0.3"/><circle cx="520" cy="' + (y0 + 6) + '" r="2" fill="#fff" fill-opacity="0.32"/>';
  } else if (key === 'autumn') {
    var lx = [70, 190, 300, 420, 540, 650, 740], lr = [22, 30, 18, 26, 20, 32, 24];
    for (var j = 0; j < lx.length; j++) {
      s += '<path d="M0,-7 C5,-13 13,-12 15,-5 C13,3 5,7 0,7 C-3,3 -3,-3 0,-7 Z" fill="#fff" fill-opacity="0.26" transform="translate(' + lx[j] + ',' + (y0 + 14 + (j % 2) * 3) + ') rotate(' + ((j * 47) % 80 - 40) + ') scale(' + (lr[j] / 16).toFixed(2) + ')"/>';
    }
  } else {
    var sx = [60, 160, 258, 356, 455, 552, 652, 745], sr = [8, 6, 10, 6.5, 9, 6, 10, 7.5];
    for (var m = 0; m < sx.length; m++) s += snowflake(sx[m], y0 + 14 + (m % 3) * 3 - 3, sr[m], 0.4);
  }
  return s;
}
/* نوار مدرن: موج گرادیانی (لبهٔ بالا و پایین موج‌دار) + نقش‌مایه‌های فصلی */
function bandSvg(theme) {
  var s = '<svg viewBox="0 0 793 58" preserveAspectRatio="none" xmlns="http://www.w3.org/2000/svg">';
  s += '<defs><linearGradient id="pband' + theme.key + '" x1="0" y1="0" x2="1" y2="0">' +
    '<stop offset="0" stop-color="' + theme.primary + '"/><stop offset="1" stop-color="' + theme.dark + '"/></linearGradient></defs>';
  s += '<path d="M0,24 C130,8 260,40 396,28 S640,6 793,30 L793,47 C640,58 500,49 396,51 S130,57 0,47 Z" fill="url(#pband' + theme.key + ')"/>';
  s += '<path d="M0,40 C150,24 330,50 500,38 S720,20 793,42 L793,50 C620,58 480,53 396,54 S150,58 0,50 Z" fill="#fff" fill-opacity="0.13"/>';
  s += motifsOf(theme.key, 12);
  s += '</svg>';
  return s;
}

/* ---------- اجزای صفحه ---------- */
function companyInitial() { return (state.company.name || '•').trim().charAt(0) || '•'; }

function headFirstHtml(theme) {
  var c = state.company;
  var logo = safeImg(c.logo) || '<span class="noimg">' + esc(companyInitial()) + '</span>';
  var coSub = c.address && c.address.length > 66 ? c.address.slice(0, 64) + '…' : (c.address || '');
  var title = state.settings.docTitle || 'لیست قیمت';
  return '<div class="p-head"><div class="row">' +
    '<div class="logo">' + logo + '</div>' +
    '<div><div class="co-name">' + esc(c.name || 'نام شرکت شما') + '</div>' +
    (c.tagline ? '<div class="co-tag">' + esc(c.tagline) + '</div>' : '') +
    (coSub ? '<div class="co-sub">' + esc(coSub) + '</div>' : '') + '</div>' +
    '<div class="doc-block">' +
    '<div class="doc-title">' + esc(title) + '</div>' +
    '<div class="season-chip">' + icon(theme.iconName, 12) + esc(theme.name + ' ' + U.faDigits(U.jalaliYear())) + '</div>' +
    '<div class="date">' + esc(U.jalaliLong()) + '</div>' +
    '</div></div>' +
    '<div class="p-band">' + bandSvg(theme) + '</div></div>';
}
function headSlimHtml(theme) {
  var c = state.company;
  var logo = safeImg(c.logo) || '<span class="noimg">' + esc(companyInitial()) + '</span>';
  return '<div class="p-head-slim"><div class="row">' +
    '<div class="logo">' + logo + '</div>' +
    '<div><div class="co">' + esc(c.name || 'نام شرکت شما') + '</div>' +
    '<div class="doc-t">' + esc(state.settings.docTitle || '') + '</div></div>' +
    '<div class="season-mini">' + esc(theme.name + ' ' + U.faDigits(U.jalaliYear())) + '</div>' +
    '</div></div>';
}
function footHtml() {
  var c = state.company, items = contactItems();
  var logo = safeImg(c.logo) || '<span class="noimg">' + esc(companyInitial()) + '</span>';
  var parts = items.map(function (it) {
    return '<span class="f-item">' + icon(it.i, 11) + esc(it.t) + '</span>';
  }).join('<span class="f-sep">|</span>');
  var hasAny = c.name || items.length;
  var l1 = hasAny ?
    '<div class="f-logo">' + logo + '</div>' +
    (c.name ? '<span class="f-name">' + esc(c.name) + '</span>' : '') +
    (c.name && items.length ? '<span class="f-sep">|</span>' : '') + parts
    : '<span class="f-item">' + esc(state.settings.docTitle || 'لیست قیمت') + '</span>';
  var l2 = c.address ? '<div class="l2">' + icon('pin', 10) + '<span>' + esc(c.address) + '</span></div>' : '';
  /* شمارهٔ صفحه از اول با پهن‌ترین حالت ممکن رزرو می‌شود تا درج شمارهٔ واقعی،
     ارتفاع پانویس را بعد از صفحه‌بندی تغییر ندهد و چیزی از صفحه بیرون نزند */
  return '<div class="p-foot' + (hasAny ? '' : ' none') + '"><div class="l1">' + l1 +
    '<span class="f-page">صفحه ' + U.faDigits(888) + ' از ' + U.faDigits(888) + '</span></div>' + l2 + '</div>';
}

/* ---------- خلاصهٔ سند (صفحهٔ اول) ---------- */
function introHtml(groups) {
  var n = state.products.length;
  var currency = U.CURRENCIES[state.settings.currency];
  return '<div class="doc-intro">' +
    '<span class="di-item">' + icon('box', 11) + U.faDigits(n) + ' کالا</span>' +
    '<span class="di-sep"></span>' +
    '<span class="di-item">' + icon('layers', 11) + U.faDigits(groups.length) + ' دسته</span>' +
    '<span class="di-sep"></span>' +
    '<span class="di-item">' + icon('calendar', 11) + 'به‌روزرسانی: ' + U.jalaliShort() + '</span>' +
    '<span class="di-sep"></span>' +
    '<span class="di-item">' + icon('tag', 11) + 'واحد پول: ' + currency.label + '</span>' +
    '</div>';
}

/* ---------- کارت محصول ---------- */
function priceEls(p, cur) {
  var out = { old: '', off: '', offImg: '' };
  if (p.oldPrice && p.oldPrice > (p.price || 0) && p.oldPrice > 0) {
    var pct = Math.round((1 - (p.price || 0) / p.oldPrice) * 100);
    out.old = '<span class="old">' + U.fmtPriceShort(p.oldPrice, cur) + '</span>';
    out.off = '<span class="off2">' + U.faDigits(pct) + '٪ تخفیف</span>';
    out.offImg = '<span class="off-badge">' + U.faDigits(pct) + '٪</span>';
  }
  return out;
}
function cardHtml(p, theme) {
  var cur = state.settings.currency, pe = priceEls(p, cur);
  var ph = safeImg(p.photo) || '<div class="ph">' + esc((p.name || '؟').trim().charAt(0)) + '</div>';
  var curLabel = (cur === 'usd' || cur === 'eur') ? '' : '<span class="cur">' + esc(U.CURRENCIES[cur].label) + '</span>';
  var meta = [];
  if (p.brand) meta.push('<span>' + icon('gem', 10) + esc(p.brand) + '</span>');
  if (p.warranty) meta.push('<span>' + icon('shield', 10) + 'گارانتی ' + esc(p.warranty) + '</span>');
  return '<div class="pcard">' +
    '<div class="pcard-img">' + ph +
    '<span class="avail ' + (p.available === false ? 'off' : 'on') + '">' + (p.available === false ? 'ناموجود' : 'موجود') + '</span>' +
    pe.offImg + '</div>' +
    '<div class="pcard-body">' +
    '<div class="pcard-name">' + esc(p.name || 'بدون نام') + (p.unit ? ' <span class="unit">(' + esc(p.unit) + ')</span>' : '') + '</div>' +
    (meta.length ? '<div class="pcard-meta">' + meta.join('<span class="pm-sep">·</span>') + '</div>' : '') +
    (p.desc ? '<div class="pcard-desc">' + esc(p.desc) + '</div>' : '<div class="pcard-desc"></div>') +
    '<div class="pcard-price">' + pe.old +
    '<span class="now">' + U.fmtPriceShort(p.price, cur) + '</span>' + curLabel + pe.off + '</div>' +
    '</div></div>';
}

/* ---------- ردیف جدول ---------- */
function tableHeadHtml() {
  var cur = state.settings.currency;
  /* واحد پول در سرستون قیمت می‌آید تا اعداد تک‌خطی و مرتب بمانند */
  var priceHead = 'قیمت' + (cur === 'usd' ? ' ($)' : cur === 'eur' ? ' (€)' :
    cur === 'rial' ? ' (ریال)' : ' (تومان)');
  return '<colgroup><col class="c-idx"><col class="c-img"><col class="c-name"><col><col class="c-unit"><col class="c-war"><col class="c-av"><col class="c-price"></colgroup>' +
    '<thead><tr><th>ردیف</th><th></th><th class="ta-r">محصول</th><th class="ta-r">توضیحات</th><th>واحد</th><th>گارانتی</th><th>موجودی</th><th class="ta-r">' + priceHead + '</th></tr></thead>';
}
function tableRowHtml(p, idx, theme) {
  var cur = state.settings.currency;
  var img = safeImg(p.photo, 'timg') || '<div class="tph">' + esc((p.name || '؟').trim().charAt(0)) + '</div>';
  /* خانهٔ قیمت: همیشه دو خطِ هم‌قد — خط «قیمت قبل + درصد» (خالی اگر تخفیف نیست) و خط «عدد درشت» */
  var oldLine = '<div class="t-old"></div>';
  if (p.oldPrice && p.oldPrice > (p.price || 0) && p.oldPrice > 0) {
    var pct = Math.round((1 - (p.price || 0) / p.oldPrice) * 100);
    oldLine = '<div class="t-old"><span class="old">' + U.fmtPriceShort(p.oldPrice, cur) + '</span>' +
      '<span class="toff">' + U.faDigits(pct) + '٪−</span></div>';
  }
  var priceLine = '<div class="t-now"><span class="now">' + U.fmtPriceShort(p.price, cur) + '</span></div>';
  return '<tr>' +
    '<td class="c-idx">' + U.faDigits(idx) + '</td>' +
    '<td class="c-img">' + img + '</td>' +
    '<td class="c-name"><div class="tn">' + esc(p.name || 'بدون نام') + '</div>' +
    (p.brand ? '<div class="tb">' + esc(p.brand) + '</div>' : '') + '</td>' +
    '<td class="tdesc">' + esc(p.desc || '') + '</td>' +
    '<td class="c-unit">' + esc(p.unit || '—') + '</td>' +
    '<td class="c-war">' + esc(p.warranty || '—') + '</td>' +
    '<td class="c-av"><span class="av-dot ' + (p.available === false ? 'off' : 'on') + '"></span>' + (p.available === false ? 'ناموجود' : 'موجود') + '</td>' +
    '<td class="tprice">' + oldLine + priceLine + '</td>' +
    '</tr>';
}
function catTitleHtml(name, cont, count) {
  return '<div class="cat-title' + (cont ? ' cont' : '') + '"><span class="cbar"></span>' +
    '<span class="ctext">' + esc(name) + (cont ? ' (ادامه)' : '') + '</span>' +
    (count && !cont ? '<span class="cnum">' + U.faDigits(count) + ' کالا</span>' : '') + '<span class="cline"></span></div>';
}

/* ---------- ردیف جدولیِ موبایل (کارت افقی تمام‌عرض؛ همهٔ فیلدها حفظ می‌شود) ---------- */
function mrowHtml(p, idx) {
  var cur = state.settings.currency, pe = priceEls(p, cur);
  var ph = safeImg(p.photo) || '<div class="ph">' + esc((p.name || '؟').trim().charAt(0)) + '</div>';
  var curLabel = (cur === 'usd' || cur === 'eur') ? '' : '<span class="cur">' + esc(U.CURRENCIES[cur].label) + '</span>';
  var meta = [];
  if (p.brand) meta.push('<span>' + icon('gem', 10) + esc(p.brand) + '</span>');
  if (p.warranty) meta.push('<span>' + icon('shield', 10) + 'گارانتی ' + esc(p.warranty) + '</span>');
  if (p.unit) meta.push('<span>' + icon('tag', 10) + esc(p.unit) + '</span>');
  return '<div class="mrow-top">' +
    '<div class="mrow-img">' + ph + '</div>' +
    '<div class="mrow-info">' +
    '<div class="mrow-name"><span class="mnum">' + U.faDigits(idx) + '</span>' + esc(p.name || 'بدون نام') + '</div>' +
    (meta.length ? '<div class="mrow-meta">' + meta.join('<span class="msep">·</span>') + '</div>' : '') +
    (p.desc ? '<div class="mrow-desc">' + esc(p.desc) + '</div>' : '') +
    '</div></div>' +
    '<div class="mrow-price">' + pe.old +
    '<span class="now">' + U.fmtPriceShort(p.price, cur) + '</span>' + curLabel + pe.off +
    '<span class="mav ' + (p.available === false ? 'off' : 'on') + '">' + (p.available === false ? 'ناموجود' : 'موجود') + '</span></div>';
}

/* ---------- ساخت صفحات ---------- */
function newPage(first, theme) {
  var p = document.createElement('div');
  p.className = 'page';
  p.innerHTML = first ? headFirstHtml(theme) : headSlimHtml(theme);
  var content = document.createElement('div');
  content.className = 'p-content';
  p.appendChild(content);
  p.insertAdjacentHTML('beforeend', footHtml());
  docRoot.appendChild(p);
  return content;
}

function renderDoc() {
  if (!docRoot) docRoot = document.getElementById('docRoot');
  if (!docScaleEl) docScaleEl = document.querySelector('.doc-scale');
  var theme = U.THEMES[activeSeason()];
  theme.iconName = { spring: 'sprout', summer: 'sun', autumn: 'leaf', winter: 'snow' }[theme.key];
  docRoot.dataset.theme = theme.key;
  docRoot.dataset.style = activeStyle();
  docRoot.dataset.mobile = state.settings.mobile === false ? 'off' : 'on';
  docRoot.innerHTML = '';

  var groups = docGroups();
  var layout = state.settings.layout === 'table' ? 'table' : 'cards';
  var mob = state.settings.mobile !== false; /* صفحهٔ باریک هم‌اندازهٔ گوشی */
  var content = newPage(true, theme);
  function fits(el) { return el.scrollHeight <= el.clientHeight + 1; }

  if (!groups.length) {
    content.insertAdjacentHTML('beforeend',
      '<div class="doc-empty"><div class="big">هنوز محصولی ثبت نشده است</div>' +
      '<div>از تب «محصولات»، اولین محصول خود را اضافه کنید تا اینجا نمایش داده شود.</div></div>');
  } else {
    content.insertAdjacentHTML('beforeend', introHtml(groups));
  }

  groups.forEach(function (g) {
    var title = document.createElement('div');
    title.innerHTML = catTitleHtml(g.name, false, g.items.length);
    var titleEl = title.firstChild;
    content.appendChild(titleEl);
    /* اگر خود عنوان در جای باقی‌مانده جا نشد → از صفحهٔ جدید شروع شود (نه زیر پانویس) */
    if (!fits(content)) {
      titleEl.remove();
      content = newPage(false, theme);
      content.appendChild(titleEl);
    }

    if (layout === 'cards') {
      var i = 0;
      var per = mob ? 1 : 2; /* موبایل: هر کارت یک ردیف تمام‌عرض */
      /* آیا ردیفی از همین دسته در همین صفحه چیده شده است؟ (برای جلوگیری از عنوان یتیم) */
      var placed = false;
      while (i < g.items.length) {
        var pair = g.items.slice(i, i + per);
        var row = document.createElement('div');
        row.className = 'cards';
        row.innerHTML = pair.map(function (p) { return cardHtml(p, theme); }).join('');
        content.appendChild(row);
        if (!fits(content)) {
          row.remove();
          content = newPage(false, theme);
          if (placed) content.insertAdjacentHTML('beforeend', catTitleHtml(g.name, true));
          else content.appendChild(titleEl); /* عنوان همراه ردیف اول به صفحهٔ جدید می‌رود */
          content.appendChild(row);
        } else placed = true;
        i += per;
      }
    } else if (mob) {
      /* جدولیِ موبایل: ردیف‌های افقی (کارت‌های تمام‌عرض) */
      var n = 0, placed2 = false;
      g.items.forEach(function (p) {
        n++;
        var el = document.createElement('div');
        el.className = 'mrow';
        el.innerHTML = mrowHtml(p, n);
        content.appendChild(el);
        if (!fits(content)) {
          el.remove();
          content = newPage(false, theme);
          if (placed2) content.insertAdjacentHTML('beforeend', catTitleHtml(g.name, true));
          else content.appendChild(titleEl); /* عنوان همراه اولین ردیف به صفحهٔ جدید می‌رود */
          content.appendChild(el);
        } else placed2 = true;
      });
    } else {
      var table = document.createElement('table');
      table.className = 'ptable';
      table.innerHTML = tableHeadHtml() + '<tbody></tbody>';
      content.appendChild(table);
      var tbody = table.querySelector('tbody');
      var n = 0;
      var placed2 = false;
      g.items.forEach(function (p) {
        n++;
        var tr = document.createElement('tbody');
        tr.innerHTML = tableRowHtml(p, n, theme);
        var trEl = tr.firstElementChild;
        tbody.appendChild(trEl);
        if (!fits(content)) {
          trEl.remove();
          if (!tbody.children.length) table.remove(); /* جدول بدون ردیف حذف شود */
          content = newPage(false, theme);
          if (placed2) content.insertAdjacentHTML('beforeend', catTitleHtml(g.name, true));
          else content.appendChild(titleEl); /* عنوان همراه اولین ردیف به صفحهٔ جدید می‌رود */
          table = document.createElement('table');
          /* تداوم راه‌راهی: اگر ردیف بعدی زوج است باید سایه بگیرد (موقعیت ۱ در جدول جدید فرده) */
          table.className = 'ptable' + (n % 2 === 0 ? ' flip' : '');
          table.innerHTML = tableHeadHtml() + '<tbody></tbody>';
          content.appendChild(table);
          tbody = table.querySelector('tbody');
          tbody.appendChild(trEl);
        } else placed2 = true;
      });
    }
  });

  /* شماره صفحه‌ها */
  var pages = docRoot.querySelectorAll('.page');
  var total = U.faDigits(pages.length);
  pages.forEach(function (p, i) {
    var fp = p.querySelector('.f-page');
    if (fp) fp.textContent = 'صفحه ' + U.faDigits(i + 1) + ' از ' + total;
  });

  syncPrintPageRule();
  updatePreviewScale();
}

/* اندازهٔ کاغذ چاپ همیشه هم‌اندازهٔ صفحه‌های سند: A4 یا هم‌اندازهٔ گوشی */
function syncPrintPageRule() {
  var el = document.getElementById('printPageRule');
  if (!el) {
    el = document.createElement('style');
    el.id = 'printPageRule';
    document.head.appendChild(el);
  }
  var mob = state.settings.mobile !== false;
  var mm = function (px) { return (px * 25.4 / 96).toFixed(2) + 'mm'; };
  el.textContent = '@media print{@page{size:' + (mob ? mm(430) + ' ' + mm(932) : 'A4') + ';margin:0}}';
}

function updatePreviewScale() {
  var wrap = document.getElementById('docWrap');
  if (!wrap || !docScaleEl || document.body.classList.contains('printonly')) return;
  var pg = docRoot ? docRoot.querySelector('.page') : null;
  var pw = pg ? pg.offsetWidth : 793; /* A4 یا صفحهٔ باریک موبایل */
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
