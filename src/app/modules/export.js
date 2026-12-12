/* ------------------------------------------------------------------
 * Export — خروجی PDF / چاپ / Excel / PowerPoint / پشتیبان‌گیری
 * ------------------------------------------------------------------ */
'use strict';
var VAL = window.PriceValidate;

var overlayEl;
function showOverlay(msg) {
  if (!overlayEl) overlayEl = document.getElementById('overlay');
  overlayEl.querySelector('.msg').textContent = msg;
  overlayEl.classList.add('open');
}
function hideOverlay() { overlayEl.classList.remove('open'); }

/* ---------------- PDF (دانلود مستقیم) ---------------- */
async function exportPDF() {
  try {
    if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
    showOverlay('در حال ساخت PDF… ممکن است چند لحظه طول بکشد');
    await document.fonts.ready;
    renderDoc();
    /* اگر تب پیش‌نمایش فعال نیست، سند پنهان است و dom-to-image صفحهٔ خالی می‌سازد؛ موقتاً مرئی می‌کنیم */
    var wrap = document.getElementById('docWrap');
    var wasHidden = wrap && getComputedStyle(wrap).visibility === 'hidden';
    if (wasHidden) wrap.style.visibility = 'visible';
    var pages = docRoot.querySelectorAll('.page');
    var imgs = [];
    for (var i = 0; i < pages.length; i++) {
      var el = pages[i];
      imgs.push(await domtoimage.toJpeg(el, {
        quality: 0.93, bgcolor: '#ffffff',
        width: el.offsetWidth * 2, height: el.offsetHeight * 2,
        style: { transform: 'scale(2)', transformOrigin: 'top left', width: el.offsetWidth + 'px', height: el.offsetHeight + 'px' },
      }));
      overlayEl.querySelector('.msg').textContent = 'در حال ساخت PDF… صفحهٔ ' + U.faDigits(i + 1) + ' از ' + U.faDigits(pages.length);
    }
    if (wasHidden) wrap.style.visibility = '';
    /* اندازهٔ صفحه: A4 یا هم‌اندازهٔ گوشی (نسخهٔ موبایل) — از خود سند خوانده می‌شود */
    var pg0 = docRoot.querySelector('.page');
    var pw = pg0 ? pg0.offsetWidth : 793, ph = pg0 ? pg0.offsetHeight : 1121;
    var bytes = PdfMini.build({
      images: imgs,
      pageW: Math.round(pw * 0.75 * 1000) / 1000,
      pageH: Math.round(ph * 0.75 * 1000) / 1000,
      title: (state.settings.docTitle || 'لیست قیمت') + ' — ' + U.STYLES[activeStyle()].name + ' ' + U.THEMES[activeSeason()].name,
      author: state.company.name || '',
    });
    downloadBlob(bytes, 'application/pdf', exportBaseName('pdf'));
    hideOverlay();
    toast('فایل PDF دانلود شد');
  } catch (e) {
    if (document.getElementById('docWrap').style.visibility) document.getElementById('docWrap').style.visibility = '';
    hideOverlay();
    console.error(e);
    toast('ساخت PDF ناموفق بود؛ از دکمهٔ «چاپ / ذخیرهٔ PDF» استفاده کنید.', 'err', 6000);
  }
}

/* ---------------- چاپ (ذخیرهٔ برداری PDF) ---------------- */
function printDoc() {
  renderDoc();
  setTimeout(function () { window.print(); }, 60);
}

/* ---------------- Excel ---------------- */
function exportXLSX() {
  if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
  try {
    var t = U.THEMES[activeSeason()];
    var style = activeStyle();
    var cur = state.settings.currency, curLabel = U.CURRENCIES[cur].label;
    var groups = docGroups();
    var header = ['ردیف', 'نام محصول', 'دسته', 'برند / سازنده', 'قیمت (' + curLabel + ')', 'قیمت پیش از تخفیف', 'درصد تخفیف', 'واحد فروش', 'گارانتی', 'موجودی', 'توضیحات'];
    var rows = [], n = 0;
    var banded = 0;
    groups.forEach(function (g) {
      g.items.forEach(function (p) {
        n++; banded++;
        var band = (banded % 2 === 0);
        var pct = (p.oldPrice && p.oldPrice > (p.price || 0)) ? Math.round((1 - (p.price || 0) / p.oldPrice) * 100) : '';
        rows.push([
          { v: n, s: band ? 11 : 10 },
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
      });
    });
    var contacts = contactItems().map(function (it) { return it.t; }).join('  |  ');
    /* رنگ سرستون بر اساس سبک طراحی */
    var theme;
    if (style === 'dark') theme = { dark: '111827', fill: '1B2436', band: 'F1F3F7' };
    else if (style === 'lux') theme = { dark: '242C3C', fill: '8A6D2F', band: 'F7F2E3' };
    else if (style === 'minimal') theme = { dark: U.hex(t.dark), fill: U.hex(t.dark), band: 'F4F5F7' };
    else theme = { dark: U.hex(t.dark), fill: U.hex(t.primary), band: U.hex(t.band) };
    var bytes = XlsxMini.build({
      sheetName: 'لیست قیمت',
      infoRows: 3,
      info: [
        state.company.name || 'لیست قیمت',
        contacts,
        (state.settings.docTitle || 'لیست قیمت محصولات') + ' — ' + t.name + ' ' + U.faDigits(U.jalaliYear()) +
        '  |  واحد پول: ' + curLabel + '  |  تاریخ: ' + U.jalaliShort(),
      ],
      header: header,
      colWidths: [6, 26, 16, 18, 16, 18, 10, 11, 15, 11, 48],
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

/* ---------------- نرمال‌سازی تصاویر برای خروجی‌ها (فاز ۲) ----------------
   خروجی PPTX به بایت‌های واقعی عکس نیاز دارد؛ در حالت engine عکس‌ها آدرس فایل‌اند.
   همهٔ آدرس‌های /files/ به Data URL تبدیل می‌شوند (در حالت محلی کار اضافه‌ای نیست). */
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
async function stateForExport() {
  var st = JSON.parse(JSON.stringify(state));
  var tasks = [];
  if (st.company && /^\/files\//.test(st.company.logo || '')) {
    tasks.push(fetchAsDataUrl(st.company.logo).then(function (d) { st.company.logo = d; }));
  }
  (st.products || []).forEach(function (p) {
    if (p && /^\/files\//.test(p.photo || '')) {
      tasks.push(fetchAsDataUrl(p.photo).then(function (d) { p.photo = d; }));
    }
  });
  await Promise.all(tasks);
  return st;
}

/* ---------------- PowerPoint ---------------- */
async function exportPPTX() {
  if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
  try {
    showOverlay('در حال ساخت PowerPoint…');
    var t = U.THEMES[activeSeason()];
    var cur = state.settings.currency;
    var st2 = await stateForExport();
    var pptx = new PptxGenJS();
    PptxBuilder.build(pptx, st2, {
      theme: t, style: activeStyle(), currency: cur, currencyLabel: U.CURRENCIES[cur].label,
      seasonLabel: U.STYLES[activeStyle()].name + ' ' + t.name + ' ' + U.faDigits(U.jalaliYear()),
      dateStr: U.jalaliLong(), company: st2.company,
      layout: state.settings.layout === 'table' ? 'table' : 'cards',
      mobile: state.settings.mobile !== false,
      docTitle: state.settings.docTitle,
    });
    var buf = await pptx.write({ outputType: 'arraybuffer' });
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
/* در حالت engine، موتور نسخهٔ کامل با عکس‌های درون‌سازی‌شده می‌سازد؛
   در حالت محلی همان خروجی قدبی (عکس‌ها از قبل Data URL هستند). */
async function backupJSON() {
  var payload = await Store.exportStateJson(state);
  var fname = 'پشتیبان-لیست-قیمت-' + U.jalaliShort().replace(/\//g, '-') + '.json';
  downloadBlob(JSON.stringify(payload, null, 1), 'application/json', fname);
  toast('فایل پشتیبان دانلود شد');
}
/* بازیابی پشتیبان — اعتبارسنجی کامل ساختاری قبل از جایگزینی؛
   فایل مخرب/خراب/ناسازگار هرگز وارد state نمی‌شود و اطلاعات فعلی دست‌نخورده می‌ماند. */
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
