/* ------------------------------------------------------------------
 * Export — PDF / PNG / ZIP تصاویر / چاپ / Excel / PowerPoint / پشتیبان‌گیری
 * همهٔ خروجی‌های گرافیکی از «همان رندر پیش‌نمایش» ساخته می‌شوند
 * (Section 11: پیش‌نمایش و خروجی یکسان‌اند).
 * ------------------------------------------------------------------ */
'use strict';
var VAL = window.PriceValidate;
var T = window.LGTemplates;

var overlayEl;
function showOverlay(msg) {
  if (!overlayEl) overlayEl = document.getElementById('overlay');
  overlayEl.querySelector('.msg').textContent = msg;
  overlayEl.classList.add('open');
}
function hideOverlay() { overlayEl.classList.remove('open'); }

/* ---------------- رندر صفحهٔ n با رزولوشن کامل قالب‌بندی ----------------
 * dom-to-image سند پنهان را خالی می‌سازد؛ مثل نسخهٔ قبل موقتاً مرئی می‌کنیم.
 * scale = rw/w قالب‌بندی: a4p ≈ ۳٫۱۲ ، a4l ≈ ۳٫۱۲ ، mobile ≈ ۳٫۳۳ */
function renderPageImage(pageEl, formatKey, type, quality) {
  var f = T.fmt(formatKey);
  var scale = T.exportScale(formatKey);
  var opts = {
    width: Math.round(f.w * scale), height: Math.round(f.h * scale),
    style: {
      transform: 'scale(' + scale + ')', transformOrigin: 'top left',
      width: f.w + 'px', height: f.h + 'px',
    },
  };
  if (type === 'jpeg') { opts.quality = quality || 0.82; opts.bgcolor = '#ffffff'; return domtoimage.toJpeg(pageEl, opts); }
  return domtoimage.toPng(pageEl, opts);
}

function currentCtxFormat() {
  return (docRoot && docRoot.dataset && T.FORMAT_KEYS.indexOf(docRoot.dataset.format) >= 0)
    ? docRoot.dataset.format : state.settings.format;
}

/* ---------------- PDF (دانلود مستقیم) ---------------- */
async function exportPDF() {
  try {
    if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
    showOverlay('در حال ساخت PDF… ممکن است چند لحظه طول بکشد');
    await document.fonts.ready;
    renderDoc();
    var wrap = document.getElementById('docWrap');
    var wasHidden = wrap && getComputedStyle(wrap).visibility === 'hidden';
    if (wasHidden) wrap.style.visibility = 'visible';
    var formatKey = currentCtxFormat();
    var f = T.fmt(formatKey);
    var pages = docRoot.querySelectorAll('.page');
    var imgs = [];
    for (var i = 0; i < pages.length; i++) {
      imgs.push(await renderPageImage(pages[i], formatKey, 'jpeg', 0.82));
      overlayEl.querySelector('.msg').textContent = 'در حال ساخت PDF… صفحهٔ ' + U.faDigits(i + 1) + ' از ' + U.faDigits(pages.length);
    }
    if (wasHidden) wrap.style.visibility = '';
    var tpl = T.safe(state.settings.template);
    var bytes = PdfMini.build({
      images: imgs,
      pageW: f.pt, pageH: f.ptH,   /* اندازهٔ دقیق: a4p 595.28×841.89 ، a4l معکوس ، mobile 324×576 */
      title: (state.settings.docTitle || 'لیست قیمت') + ' — ' + tpl.name,
      author: state.company.name || '',
    });
    downloadBlob(bytes, 'application/pdf', exportBaseName('pdf'));
    hideOverlay();
    toast('فایل PDF دانلود شد — ' + U.faDigits(pages.length) + ' صفحه، ' + f.name);
  } catch (e) {
    if (document.getElementById('docWrap').style.visibility) document.getElementById('docWrap').style.visibility = '';
    hideOverlay();
    console.error(e);
    toast('ساخت PDF ناموفق بود؛ از دکمهٔ «چاپ / ذخیرهٔ PDF» استفاده کنید.', 'err', 6000);
  }
}

/* ---------------- PNG — تصویر صفحهٔ فعلی با ابعاد کامل قالب‌بندی ---------------- */
async function exportPNG() {
  try {
    if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
    showOverlay('در حال ساخت تصویر PNG…');
    await document.fonts.ready;
    renderDoc();
    var wrap = document.getElementById('docWrap');
    var wasHidden = wrap && getComputedStyle(wrap).visibility === 'hidden';
    if (wasHidden) wrap.style.visibility = 'visible';
    var formatKey = currentCtxFormat();
    var f = T.fmt(formatKey);
    var pages = docRoot.querySelectorAll('.page');
    /* صفحهٔ فعلیِ ناوبری؛ اگر معتبر نبود، صفحهٔ اول */
    var idx = Math.min(Math.max(1, activePageIdx || 1), pages.length) - 1;
    var dataUrl = await renderPageImage(pages[idx], formatKey, 'png');
    if (wasHidden) wrap.style.visibility = '';
    /* Data URL → Blob */
    var b64 = dataUrl.split(',')[1];
    var bin = atob(b64);
    var bytes = new Uint8Array(bin.length);
    for (var i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i) & 0xFF;
    var name = exportBaseName('png').replace(/\.png$/, '-صفحه-' + U.faDigits(idx + 1) + '.png');
    downloadBlob(bytes, 'image/png', name);
    hideOverlay();
    toast('تصویر PNG دانلود شد (' + f.rw + '×' + f.rh + ')');
  } catch (e) {
    if (document.getElementById('docWrap').style.visibility) document.getElementById('docWrap').style.visibility = '';
    hideOverlay();
    console.error(e);
    toast('ساخت PNG ناموفق بود', 'err');
  }
}

/* ---------------- ZIP — همهٔ صفحات به‌صورت PNG ---------------- */
async function exportZIP() {
  try {
    if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
    showOverlay('در حال ساخت ZIP تصاویر…');
    await document.fonts.ready;
    renderDoc();
    var wrap = document.getElementById('docWrap');
    var wasHidden = wrap && getComputedStyle(wrap).visibility === 'hidden';
    if (wasHidden) wrap.style.visibility = 'visible';
    var formatKey = currentCtxFormat();
    var pages = docRoot.querySelectorAll('.page');
    var entries = [];
    for (var i = 0; i < pages.length; i++) {
      var dataUrl = await renderPageImage(pages[i], formatKey, 'png');
      var bin = atob(dataUrl.split(',')[1]);
      var bytes = new Uint8Array(bin.length);
      for (var j = 0; j < bin.length; j++) bytes[j] = bin.charCodeAt(j) & 0xFF;
      entries.push({ name: 'صفحه-' + (i + 1) + '.png', data: bytes });
      overlayEl.querySelector('.msg').textContent = 'در حال رندر تصاویر… صفحهٔ ' + U.faDigits(i + 1) + ' از ' + U.faDigits(pages.length);
    }
    if (wasHidden) wrap.style.visibility = '';
    var zipBytes = ZipMini.build(entries);
    downloadBlob(zipBytes, 'application/zip', exportBaseName('zip'));
    hideOverlay();
    toast('فایل ZIP دانلود شد — ' + U.faDigits(pages.length) + ' تصویر PNG');
  } catch (e) {
    if (document.getElementById('docWrap').style.visibility) document.getElementById('docWrap').style.visibility = '';
    hideOverlay();
    console.error(e);
    toast('ساخت ZIP ناموفق بود', 'err');
  }
}

/* ---------------- چاپ (ذخیرهٔ برداری PDF) ---------------- */
function printDoc() {
  renderDoc();
  setTimeout(function () { window.print(); }, 60);
}

/* ---------------- Excel (دادهٔ ساختاری — نه اسکرین‌شات) ---------------- */
function exportXLSX() {
  if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
  try {
    var tpl = T.safe(state.settings.template);
    var P = tpl.palette;
    var cur = state.settings.currency, curLabel = U.CURRENCIES[cur].label;
    var groups = docGroups();
    var pv = state.settings.preview || {};
    var anyCode = state.products.some(function (p) { return !!p.code; });
    var showCode = anyCode && (pv.showCode === undefined ? false : pv.showCode);
    var header = ['ردیف'];
    if (showCode) header.push('کد کالا');
    header = header.concat(['نام محصول', 'دسته', 'برند / سازنده', 'قیمت (' + curLabel + ')', 'قیمت پیش از تخفیف', 'درصد تخفیف', 'واحد فروش', 'گارانتی', 'موجودی', 'توضیحات']);
    var rows = [], n = 0;
    var banded = 0;
    groups.forEach(function (g) {
      g.items.forEach(function (p) {
        n++; banded++;
        var band = (banded % 2 === 0);
        var row = [{ v: n, s: band ? 11 : 10 }];
        if (showCode) row.push({ v: p.code || '', s: band ? 5 : 4 });
        var pct = (p.oldPrice && p.oldPrice > (p.price || 0)) ? Math.round((1 - (p.price || 0) / p.oldPrice) * 100) : '';
        row = row.concat([
          { v: p.name || '', s: band ? 5 : 4 },
          { v: g.name, s: band ? 5 : 4 },
          { v: p.brand || '', s: band ? 5 : 4 },
          { v: (p.price === null || p.price === undefined || p.price === '') ? null : Number(p.price), s: band ? 7 : 6 },
          (p.oldPrice && p.oldPrice > 0) ? { v: Number(p.oldPrice), s: band ? 13 : 12 } : null,
          pct !== '' ? { v: pct, s: band ? 9 : 8 } : null,
          { v: p.unit || '', s: band ? 11 : 10 },
          { v: p.warranty || '', s: band ? 11 : 10 },
          { v: p.available === false ? 'ناموجود' : 'موجود', s: p.available === false ? (band ? 17 : 16) : (band ? 15 : 14) },
          { v: p.desc || '', s: band ? 5 : 4 },
        ]);
        rows.push(row);
      });
    });
    var contacts = contactItems().map(function (it) { return it.t; }).join('  |  ');
    /* رنگ سرستون از پالت قالب انتخابی (Section 10: سفارشی‌سازی رنگ در حد مجاز قالب) */
    var theme = { dark: U.hex(P.dark), fill: U.hex(P.primary), band: U.hex(P.band) };
    var colWidths = [6];
    if (showCode) colWidths.push(13);
    colWidths = colWidths.concat([26, 16, 18, 16, 18, 10, 11, 15, 11, 48]);
    var bytes = XlsxMini.build({
      sheetName: 'لیست قیمت',
      infoRows: 3,
      info: [
        state.company.name || 'لیست قیمت',
        contacts,
        (state.settings.docTitle || 'لیست قیمت محصولات') + ' — ' + tpl.name +
          '  |  واحد پول: ' + curLabel + '  |  تاریخ: ' + U.jalaliShort(),
      ],
      header: header,
      colWidths: colWidths,
      rows: rows,
      theme: theme,
    });
    downloadBlob(bytes, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', exportBaseName('xlsx'));
    toast('فایل Excel دانلود شد');
  } catch (e) {
    console.error(e);
    toast('ساخت Excel ناموفق بود', 'err');
  }
}

/* ---------------- نرمال‌سازی تصاویر برای خروجی‌ها (فاز ۲) ---------------- */
function fetchAsDataUrl(u) {
  return fetch(u).then(function (r) {
    if (!r.ok) throw new Error('خواندن فایل عکس ناموفق: ' + u);
    return r.blob();
  }).then(function (b) {
    return new Promise(function (res, rej) {
      var fr = new FileReader();
      fr.onload = function () { res(fr.result); };
      fr.onerror = function () { rej(new Error('read')); };
      fr.readAsDataURL(b);
    });
  });
}
/* خروجی PPTX: عکس فقط در نسخهٔ موقت خروجی و در ابعاد واقعی نمایش کوچک می‌شود.
   عکس ذخیره‌شده و خروجی‌های PDF/PNG (که صفحه را در 300dpi می‌سازند) دست نمی‌خورند. */
function optimizeProductImage(dataUrl) {
  if (!/^data:image\/(png|jpe?g);base64,/i.test(dataUrl)) return Promise.resolve(dataUrl);
  return new Promise(function (resolve) {
    var img = new Image();
    img.onload = function () {
      try {
        var maxDim = 720, sc = Math.min(1, maxDim / Math.max(img.width, img.height));
        if (sc === 1 && /^data:image\/jpe?g/i.test(dataUrl) && dataUrl.length < 180000) return resolve(dataUrl);
        var canvas = document.createElement('canvas');
        canvas.width = Math.max(1, Math.round(img.width * sc));
        canvas.height = Math.max(1, Math.round(img.height * sc));
        var cx = canvas.getContext('2d');
        var isPng = /^data:image\/png/i.test(dataUrl);
        if (!isPng) { cx.fillStyle = '#ffffff'; cx.fillRect(0, 0, canvas.width, canvas.height); }
        cx.drawImage(img, 0, 0, canvas.width, canvas.height);
        resolve(isPng ? canvas.toDataURL('image/png') : canvas.toDataURL('image/jpeg', 0.8));
      } catch (e) { resolve(dataUrl); }
    };
    img.onerror = function () { resolve(dataUrl); };
    img.src = dataUrl;
  });
}
async function stateForExport() {
  var st = JSON.parse(JSON.stringify(state));
  var tasks = [];
  if (st.company && /^\/files\//.test(st.company.logo || '')) {
    tasks.push(fetchAsDataUrl(st.company.logo).then(function (d) { st.company.logo = d; }));
  }
  (st.products || []).forEach(function (p) {
    if (p && /^\/files\//.test(p.photo || '')) {
      tasks.push(fetchAsDataUrl(p.photo).then(optimizeProductImage).then(function (d) { p.photo = d; }));
    } else if (p && /^data:image\//.test(p.photo || '')) {
      tasks.push(optimizeProductImage(p.photo).then(function (d) { p.photo = d; }));
    }
  });
  /* پس‌زمینه‌های /files/ هم برای خروجی مستقل عادی می‌شوند */
  var bgs = (st.settings && st.settings.backgrounds) || {};
  Object.keys(bgs).forEach(function (tid) {
    Object.keys(bgs[tid] || {}).forEach(function (fk) {
      var v = bgs[tid][fk];
      if (/^\/files\//.test(v || '')) {
        tasks.push(fetchAsDataUrl(v).then(function (d) { bgs[tid][fk] = d; }));
      }
    });
  });
  await Promise.all(tasks);
  return st;
}

/* ---------------- PowerPoint (اسلایدهای قابل ویرایش) ---------------- */
async function exportPPTX() {
  if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
  try {
    showOverlay('در حال ساخت PowerPoint…');
    var tpl = T.safe(state.settings.template);
    var cur = state.settings.currency;
    var formatKey = currentCtxFormat();
    var st2 = await stateForExport();
    /* فاز ۴ VISTORA (§۱۲): فاصلهٔ افقی/عمودی کارت‌ها — همان مقادیر پیش‌نمایش
       (تم×قالب‌بندی × چگالی) برای PPTX به اینچ تبدیل می‌شود (px/96) */
    var _tcfg = LGThemeCfg.effective(state, tpl.id, formatKey) || { surface: {} };
    var _dn = (state.settings.preview && state.settings.preview.density) || 1;
    var _baseGap = (tpl.spacing && tpl.spacing.blockGap) || 14;
    var cardGapHin = ((_tcfg.surface.cardGapH != null ? _tcfg.surface.cardGapH : _baseGap) * _dn) / 96;
    var cardGapVin = ((_tcfg.surface.cardGapV != null ? _tcfg.surface.cardGapV : _baseGap) * _dn) / 96;
    var pptx = new PptxGenJS();
    PptxBuilder.build(pptx, st2, {
      template: tpl,
      palette: tpl.palette,
      format: formatKey,
      currency: cur, currencyLabel: U.CURRENCIES[cur].label,
      seasonLabel: tpl.name,
      dateStr: U.jalaliLong(), company: st2.company,
      layout: state.settings.layout === 'table' ? 'table' : (state.settings.layout === 'editorial' ? 'editorial' : 'cards'),
      docTitle: state.settings.docTitle,
      promo: (state.settings.preview && state.settings.preview.promo) || '',
      cardGapH: cardGapHin, cardGapV: cardGapVin,
    });
    var buf = await pptx.write({ outputType: 'arraybuffer', compression: true });
    downloadBlob(new Uint8Array(buf), 'application/vnd.openxmlformats-officedocument.presentationml.presentation', exportBaseName('pptx'));
    hideOverlay();
    toast('فایل PowerPoint دانلود شد');
  } catch (e) {
    hideOverlay();
    console.error(e);
    toast('ساخت PowerPoint ناموفق بود', 'err');
  }
}

/* ---------------- پشتیبان‌گیری ---------------- */
async function backupJSON() {
  var payload = await Store.exportStateJson(state);
  var fname = 'پشتیبان-لیست-قیمت-' + U.jalaliShort().replace(/\//g, '-') + '.json';
  downloadBlob(JSON.stringify(payload, null, 1), 'application/json', fname);
  toast('فایل پشتیبان دانلود شد');
}
function restoreJSON(file) {
  if (!file) return;
  var reader = new FileReader();
  reader.onload = function () {
    var obj;
    try { obj = JSON.parse(reader.result); }
    catch (e) { toast('فایل پشتیبان معتبر نیست — محتوای JSON خراب است.', 'err', 5000); return; }

    var res = VAL.validateState(obj);
    if (!res.ok || !res.state) {
      toast('ساختار این فایل با این برنامه سازگار نیست (اطلاعات شرکت/محصولات یافت نشد).', 'err', 6000);
      return;
    }
    var rep = res.report;
    var notes = [];
    if (rep.version > VAL.SCHEMA_VERSION) notes.push('نسخهٔ فایل پشتیبان جدید‌تر از نسخهٔ برنامه است؛ موارد ناشناخته نادیده گرفته می‌شود');
    if (rep.dropped > 0) notes.push(U.faDigits(rep.dropped) + ' مورد نامعتبر در فایل حذف می‌شود');
    if (rep.version > 0 && rep.version < VAL.SCHEMA_VERSION) notes.push('فایل پشتیبان قدیمی است و به‌صورت خودکار به‌روزرسانی می‌شود');

    var msg = 'اطلاعات فعلی با محتوای فایل پشتیبان جایگزین می‌شود. ادامه می‌دهید؟' +
      (notes.length ? '\n\n• ' + notes.join('\n• ') : '') +
      '\n(' + U.faDigits(res.state.products.length) + ' محصول، ' + U.faDigits(res.state.categories.length) + ' دسته)';
    confirmDialog('بازیابی پشتیبان', msg, function () {
      /* (2.1.3 §۹) پشتیبان قدیمی ممکن است themeConfig با مسیرهای اشتراکی
         داشته باشد؛ پیش از validateState (که آنها را حذف می‌کند) به لایهٔ
         اندازه منتقل شوند — همان مهاجرت LocalStorage قدیمی. */
      if (window.LGThemeShared && typeof window.LGThemeShared.migrateLegacyRaw === 'function') {
        try { window.LGThemeShared.migrateLegacyRaw(obj && obj.state ? obj.state : obj); } catch (e) { }
      }
      state = res.state;
      persist();
      renderAll();
      toast('اطلاعات با موفقیت بازیابی شد' + (rep.dropped > 0 ? ' — موارد نامعتبر حذف شد' : ''));
    });
  };
  reader.onerror = function () { toast('خواندن فایل پشتیبان ناموفق بود.', 'err'); };
  reader.readAsText(file);
}

/* ---------------- دیالوگ تأیید ---------------- */
function confirmDialog(title, msg, onOk, okLabel) {
  var bd = document.getElementById('confirmBack');
  bd.querySelector('.m-title').textContent = title;
  bd.querySelector('.m-msg').textContent = msg;
  var ok = bd.querySelector('.btn-ok'), cancel = bd.querySelector('.btn-cancel');
  if (okLabel) ok.textContent = okLabel; else ok.textContent = 'بله، انجام بده';
  bd.classList.add('open');
  var close = function () { bd.classList.remove('open'); ok.onclick = null; cancel.onclick = null; };
  ok.onclick = function () { close(); onOk(); };
  cancel.onclick = close;
}
