/* ------------------------------------------------------------------
 * Core — وضعیت برنامه، ذخیره‌سازی، آیکون‌ها، پردازش تصویر
 * ذخیره‌سازی واقعی در modules/storage.js (LGStore): دو حالت LocalStorage
 * (۳.۰ Server-Only) همهٔ ذخیره‌سازی از طریق سرور مرکزی (SQLite + پوشهٔ Data).
 * ------------------------------------------------------------------ */
'use strict';
var U = window.PriceUtils;
var VAL = window.PriceValidate;
var Store = window.LGStore;
var T = window.LGTemplates;   /* رجیستری تم‌ها (modules/templates.js) */

/* ---------------- آیکون‌های SVG ---------------- */
var ICON_PATHS = {
  phone: '<path d="M22 16.92v3a2 2 0 0 1-2.18 2 19.79 19.79 0 0 1-8.63-3.07 19.5 19.5 0 0 1-6-6 19.79 19.79 0 0 1-3.07-8.67A2 2 0 0 1 4.11 2h3a2 2 0 0 1 2 1.72c.13.96.36 1.9.7 2.81a2 2 0 0 1-.45 2.11L8.09 9.91a16 16 0 0 0 6 6l1.27-1.27a2 2 0 0 1 2.11-.45c.91.34 1.85.57 2.81.7A2 2 0 0 1 22 16.92z"/>',
  mobile: '<rect x="5" y="2" width="14" height="20" rx="2"/><path d="M12 18h.01"/>',
  mail: '<rect x="2" y="4" width="20" height="16" rx="2"/><path d="m22 7-10 5L2 7"/>',
  globe: '<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>',
  instagram: '<rect x="2" y="2" width="20" height="20" rx="5"/><path d="M16 11.37A4 4 0 1 1 12.63 8 4 4 0 0 1 16 11.37z"/><path d="M17.5 6.5h.01"/>',
  telegram: '<path d="M22 2 11 13"/><path d="M22 2 15 22l-4-9-9-4z"/>',
  pin: '<path d="M20 10c0 6-8 12-8 12s-8-6-8-12a8 8 0 0 1 16 0Z"/><circle cx="12" cy="10" r="3"/>',
  building: '<path d="M3 21h18"/><path d="M5 21V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16"/><path d="M9 7h.01M15 7h.01M9 11h.01M15 11h.01M9 15h.01M15 15h.01"/>',
  layers: '<path d="M12 2 2 7l10 5 10-5-10-5z"/><path d="M2 17l10 5 10-5"/><path d="M2 12l10 5 10-5"/>',
  box: '<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="M3.3 7l8.7 5 8.7-5"/><path d="M12 22V12"/>',
  eye: '<path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  trash: '<path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>',
  edit: '<path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/>',
  up: '<path d="m18 15-6-6-6 6"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>',
  upload: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5"/><path d="M12 3v12"/>',
  printer: '<path d="M6 9V2h12v7"/><rect x="6" y="14" width="12" height="8"/><path d="M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2"/>',
  image: '<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  check: '<path d="M20 6 9 17l-5-5"/>',
  clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
  info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
  save: '<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><path d="M17 21v-8H7v8M7 3v5h8"/>',
  restore: '<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/>',
  search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
  calendar: '<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>',
  sprout: '<path d="M7 20h10"/><path d="M10 20c5.5-2.5.8-6.4 3-10"/><path d="M9.5 9.4c1.1.8 1.8 2.2 2.3 3.7-2 .4-3.5.4-4.8-.3-1.2-.6-2.3-1.9-3-4.2 2.8-.5 4.4 0 5.5.8z"/><path d="M14.1 6a7 7 0 0 0-1.1 4c1.9-.1 3.3-.6 4.3-1.4 1-1 1.6-2.3 1.7-4.6-2.7.1-4 1-4.9 2z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  leaf: '<path d="M11 20A7 7 0 0 1 9.8 6.1C15.5 5 17 4.48 19 2c1 2 2 4.18 2 8 0 5.5-4.78 10-10 10Z"/><path d="M2 21c0-3 1.85-5.36 5.08-6C9.5 14.52 12 13 13 12"/>',
  snow: '<path d="M12 2v20M2 12h20M4.9 4.9l14.2 14.2M19.1 4.9 4.9 19.1"/>',
  grid: '<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/>',
  table: '<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 9h18M3 15h18M12 3v18"/>',
  ppt: '<path d="M2 3h20"/><path d="M21 3v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V3"/><path d="m7 21 5-5 5 5"/>',
  file: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="M16 13H8M16 17H8"/>',
  tag: '<path d="M12.586 2.586A2 2 0 0 0 11.172 2H4a2 2 0 0 0-2 2v7.172a2 2 0 0 0 .586 1.414l8.704 8.704a2.426 2.426 0 0 0 3.42 0l6.58-6.58a2.426 2.426 0 0 0 0-3.42z"/><circle cx="7.5" cy="7.5" r=".5" fill="currentColor"/>',
  shield: '<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="m9 11.5 2 2 4-4.5"/>',
  sparkle: '<path d="M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M5.6 18.4l2.1-2.1M16.3 7.7l2.1-2.1"/><circle cx="12" cy="12" r="3.2"/>',
  gem: '<path d="M6 3h12l4 6-10 13L2 9z"/><path d="M11 3 8 9l4 13 4-13-3-6M2 9h20"/>',
  moon: '<path d="M12 3a6 6 0 0 0 9 9 9 7 0 1 1-9-9z"/>',
  play: '<path d="m6 3 14 9-14 9z"/>',
  power: '<path d="M12 2v10"/><path d="M18.4 6.6a9 9 0 1 1-12.77.04"/>',
};
function icon(name, size) {
  var s = size || 16;
  return '<svg width="' + s + '" height="' + s + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">' + (ICON_PATHS[name] || '') + '</svg>';
}

/* ---------------- وضعیت ---------------- */
function uid() { return Date.now().toString(36) + Math.random().toString(36).slice(2, 7); }

function blankState() {
  /* v1.4.0 (Section ۵ و ۷): لیست جدید از تم فصل جاری (تقویم شمسی) و
   * قالب‌بندی موبایل 9:19.5 (پیش‌فرض موبایل جدید) شروع می‌شود. لیست‌های
   * ذخیره‌شده هرگز از این مسیر بازنویسی نمی‌شوند — فقط ساخت لیست تازه. */
  var U2 = window.PriceUtils, T2 = window.LGTemplates;
  var tplId = (U2 && U2.seasonalTemplateId) ? (U2.seasonalTemplateId(T2 ? T2.get : null) || 'nowruz') : 'nowruz';
  return {
    v: 3,
    company: { name: '', logo: '', tagline: '', phone: '', mobile: '', email: '', website: '', instagram: '', telegram: '', address: '' },
    settings: { currency: 'toman', layout: 'table', docTitle: 'لیست قیمت محصولات', mobile: true,
      template: tplId, format: 'mobile95', backgrounds: {}, themeConfig: {},
      preview: { fontScale: 1, density: 1, contentPad: 1, showBrand: true, showWarranty: true, showUnit: true, showCode: false, showImages: true, showDate: true, currencyWord: true, promo: '' } },
    categories: [],
    products: [],
    meta: { seeded: '', demoDismissed: true },
  };
}

var state = null;
var saveTimer = null;

/* اعتبارسنجی کامل ساختاری (whitelist + نوع + محدوده + تصاویر Data URL/فایل موتور)؛
   دادهٔ ناقص/آلوده پاک‌سازی می‌شود نه این‌که کل اطلاعات کاربر دور ریخته شود.
   async: در حالت engine، state از موتور (SQLite) خوانده می‌شود. */
async function loadState() {
  try {
    return await Store.load();
  } catch (e) {
    console.error('خطای خواندن دادهٔ ذخیره‌شده:', e);
    return null;
  }
}
var savePendingForReconnect = false;
function persist() {
  clearTimeout(saveTimer);
  saveTimer = setTimeout(function () {
    Store.save(state).then(function () {
      setSaveState('ذخیره شد', true);
      savePendingForReconnect = false;
    }).catch(function (e) {
      /* v1.5.0 (بخش ۲): اگر موتور موقتاً قطع است، بی‌صدا در نوار وضعیت بمان؛
         پایشگر با وصل‌شدن دوبارهٔ موتور همین ذخیرهٔ معلق را ادامه می‌دهد. */
      if (Store.mode === 'engine' && Store.engineStatus === 'disconnected') {
        savePendingForReconnect = true;
        setSaveState('در انتظار موتور…', false);
        return;
      }
      /* چندکاربره (بخش ۱۰.۴): تعارض نسخه → دیالوگ تصمیم کاربر */
      if (e && e.status === 409 && window.LG_AUTH) {
        setSaveState('تعارض نسخه', false);
        LG_AUTH.handleConflict(e.body && typeof e.body.revision === 'number' ? e.body.revision : null);
        return;
      }
      /* چندکاربره: نشست منقضی → صفحهٔ ورود */
      if (e && e.status === 401 && Store.serverMode) { location.href = 'login'; return; }
      /* چندکاربره: نبود مجوز → پیام روشن (Backend اعمال کرده) */
      if (e && e.status === 403 && Store.serverMode) {
        setSaveState('بدون مجوز', false);
        toast((e.body && e.body.error) || 'شما مجوز ذخیرهٔ این تغییر را ندارید.', 'err', 6000);
        return;
      }
      setSaveState('خطای ذخیره', false);
      if (e && e.quota) {
        toast('حجم داده‌ها بیش از ظرفیت مرورگر است. عکس‌ها را کمتر/کوچکتر کنید یا از «پشتیبان‌گیری فایل» استفاده کنید.', 'err', 6000);
      } else {
        toast('ذخیره‌سازی ناموفق بود؛ ۳ ثانیه بعد دوباره تلاش می‌شود. اگر تکرار شد، فایل اجرایی را باز کرده و از پشتیبان بازیابی کنید.', 'err', 7000);
        scheduleSaveRetry();
      }
    });
  }, 350);
}
/* فراخوانی از پایشگر موتور: بعد از وصل‌شدن دوباره، ذخیرهٔ معلق را بفرست */
function flushPendingSave() {
  if (!savePendingForReconnect) return;
  savePendingForReconnect = false;
  persist();
}
var saveRetryTimer = null;
function scheduleSaveRetry() {
  if (saveRetryTimer) return;
  saveRetryTimer = setTimeout(function () { saveRetryTimer = null; persist(); }, 3000);
}
var saveStateTimer = null;
function setSaveState(txt, ok) {
  var el = document.getElementById('saveState');
  if (!el) return;
  el.innerHTML = (ok ? icon('check', 12) : icon('info', 12)) + '<span>' + txt + '</span>';
  clearTimeout(saveStateTimer);
  saveStateTimer = setTimeout(function () { el.innerHTML = '<span></span>'; }, 2200);
}

/* ---------------- ابزار ---------------- */
function esc(s) {
  return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;')
    .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}
function toast(msg, type, ms) {
  var wrap = document.getElementById('toasts');
  var t = document.createElement('div');
  t.className = 'toast ' + (type || '');
  t.innerHTML = icon(type === 'err' ? 'info' : 'check', 14) + '<span>' + esc(msg) + '</span>';
  wrap.appendChild(t);
  setTimeout(function () { t.style.opacity = '0'; t.style.transition = 'opacity .3s'; setTimeout(function () { t.remove(); }, 320); }, ms || 3200);
}
/* رنگ تاکید خود برنامه از پالت تم تصویری فعال می‌آید (v1.3.0 — سیستم فصلی قدیمی حذف شد) */
function applyThemeAccent() {
  var t = T.safe(state.settings.template);
  document.documentElement.style.setProperty('--accent', t.palette.primary);
  document.documentElement.style.setProperty('--accent-dark', t.palette.dark);
  document.documentElement.style.setProperty('--accent-tint', t.palette.tint);
}
function catName(id) {
  var c = state.categories.filter(function (x) { return x.id === id; })[0];
  return c ? c.name : '';
}
/* محصولات گروه‌بندی‌شده به ترتیب دسته‌ها؛ دسته‌های خالی حذف؛ بدون دسته = سایر */
function docGroups() {
  var groups = state.categories.map(function (c) {
    return { id: c.id, name: c.name, items: state.products.filter(function (p) { return p.catId === c.id; }) };
  });
  var rest = state.products.filter(function (p) { return !catName(p.catId); });
  if (rest.length) groups.push({ id: null, name: 'سایر محصولات', items: rest });
  return groups.filter(function (g) { return g.items.length; });
}

/* ---------------- پردازش تصویر ---------------- */
function fileToImage(file) {
  return new Promise(function (resolve, reject) {
    var url = URL.createObjectURL(file);
    var img = new Image();
    img.onload = function () { resolve(img); setTimeout(function () { URL.revokeObjectURL(url); }, 4000); };
    img.onerror = function () { reject(new Error('عکس قابل خواندن نیست')); };
    img.src = url;
  });
}
function readFileAs(file, how) {
  return new Promise(function (resolve, reject) {
    var r = new FileReader();
    r.onload = function () { resolve(r.result); };
    r.onerror = function () { reject(new Error('read')); };
    if (how === 'text') r.readAsText(file); else r.readAsDataURL(file);
  });
}
/* SVG: به‌صورت برداری رندر و به PNG تبدیل می‌شود تا در همهٔ خروجی‌ها کار کند */
async function processSvg(file, opts) {
  opts = opts || {};
  var maxDim = opts.maxDim || 900;
  try {
    var txt = await readFileAs(file, 'text');
    if (!/<svg[\s>]/i.test(txt)) throw new Error('not svg');
    if (!/\swidth\s*=/i.test(txt)) {
      var m = txt.match(/viewBox\s*=\s*["']\s*[-\d.]+[ ,]+[-\d.]+[ ,]+([\d.]+)[ ,]+([\d.]+)/i);
      var W = m ? parseFloat(m[1]) : 1024, H = m ? parseFloat(m[2]) : 1024;
      txt = txt.replace(/<svg/i, '<svg width="' + W + '" height="' + H + '"');
    }
    var url = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(txt);
    var img = await new Promise(function (resolve, reject) {
      var im = new Image();
      im.onload = function () { resolve(im); };
      im.onerror = function () { reject(new Error('svg load')); };
      im.src = url;
    });
    var w = img.naturalWidth || img.width, h = img.naturalHeight || img.height;
    if (!w || !h) throw new Error('svg size');
    var sc = Math.min(1, maxDim / Math.max(w, h));
    var canvas = document.createElement('canvas');
    canvas.width = Math.max(1, Math.round(w * sc));
    canvas.height = Math.max(1, Math.round(h * sc));
    canvas.getContext('2d').drawImage(img, 0, 0, canvas.width, canvas.height);
    return canvas.toDataURL('image/png');
  } catch (e) {
    /* اگر رندر ممکن نشد، خود فایل SVG پاس داده می‌شود (مرورگرها مستقیم نمایش می‌دهند) */
    return readFileAs(file, 'url');
  }
}
async function processImage(file, opts) {
  opts = opts || {};
  if (/svg/i.test(file.type)) return processSvg(file, opts);
  var maxDim = opts.maxDim || 900, quality = opts.quality || 0.85;
  var source = null;
  if (window.createImageBitmap) {
    try { source = await createImageBitmap(file, { imageOrientation: 'from-image' }); } catch (e) { source = null; }
  }
  if (!source) source = await fileToImage(file);
  var w = source.width, h = source.height;
  if (!w || !h) throw new Error('ابعاد عکس نامعتبر است');
  var sc = Math.min(1, maxDim / Math.max(w, h));
  var cw = Math.max(1, Math.round(w * sc)), ch = Math.max(1, Math.round(h * sc));
  var canvas = document.createElement('canvas');
  canvas.width = cw; canvas.height = ch;
  var ctx = canvas.getContext('2d');
  var keepPng = opts.keepPng && /png/i.test(file.type);
  if (keepPng) {
    ctx.drawImage(source, 0, 0, cw, ch);
    /* اگر شفافیت ندارد، JPEG سبک‌تر است */
    try {
      var d = ctx.getImageData(0, 0, cw, ch).data, hasAlpha = false;
      for (var i = 3; i < d.length; i += 4) if (d[i] < 250) { hasAlpha = true; break; }
      if (hasAlpha) return canvas.toDataURL('image/png');
    } catch (e) { /* ادامه با JPEG */ }
  }
  ctx.fillStyle = '#ffffff';
  ctx.fillRect(0, 0, cw, ch);
  ctx.drawImage(source, 0, 0, cw, ch);
  return canvas.toDataURL('image/jpeg', quality);
}

/* ---------------- دانلود ---------------- */
function downloadBlob(data, mime, filename) {
  var blob = (data instanceof Blob) ? data : new Blob([data], { type: mime });
  var url = URL.createObjectURL(blob);
  var a = document.createElement('a');
  a.href = url; a.download = filename;
  document.body.appendChild(a);
  a.click();
  setTimeout(function () { URL.revokeObjectURL(url); a.remove(); }, 1500);
}
function exportBaseName(ext) {
  /* نام فایل خروجی از تم و قالب‌بندی واقعی فعلی ساخته می‌شود */
  var t = T.safe(state.settings.template);
  var f = T.fmt(state.settings.format);
  return 'لیست-قیمت-' + t.name + '-' + f.name.replace(/\s*\(.+\)$/, '') + '-' + U.faDigits(U.jalaliYear()) + '.' + ext;
}

/* ---------------- رشته تماس ---------------- */
function contactItems() {
  var c = state.company, out = [];
  if (c.phone) out.push({ i: 'phone', t: c.phone });
  if (c.mobile) out.push({ i: 'mobile', t: c.mobile });
  if (c.email) out.push({ i: 'mail', t: c.email });
  if (c.website) out.push({ i: 'globe', t: c.website });
  if (c.instagram) out.push({ i: 'instagram', t: c.instagram });
  if (c.telegram) out.push({ i: 'telegram', t: c.telegram });
  return out;
}
