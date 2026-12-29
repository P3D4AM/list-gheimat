/* ------------------------------------------------------------------
 * Utils — ابزارهای مشترک: تاریخ شمسی، قالب‌بندی قیمت، تم‌های فصلی
 * الگوریتم تبدیل تاریخ جلالی برگرفته از کتابخانهٔ jalaali-js (MIT)
 * محیط: مرورگر و Node
 * ------------------------------------------------------------------ */
(function (g) {
  'use strict';

  /* ---------- ریاضیات ---------- */
  function div(a, b) { return ~~(a / b); }
  function mod(a, b) { return a - ~~(a / b) * b; }

  /* ---------- تبدیل تاریخ شمسی (jalaali-js, MIT) ---------- */
  var breaks = [-61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635, 2060, 2097, 2192, 2262, 2324, 2394, 2456, 3178];
  function jalCal(jy) {
    var bl = breaks.length, gy = jy + 621, leapJ = -14, jp = breaks[0], jm, jump = 0, leap, n, i;
    if (jy < jp || jy >= breaks[bl - 1]) throw new Error('Invalid Jalaali year ' + jy);
    for (i = 1; i < bl; i += 1) {
      jm = breaks[i]; jump = jm - jp;
      if (jy < jm) break;
      leapJ = leapJ + div(jump, 33) * 8 + div(mod(jump, 33), 4);
      jp = jm;
    }
    n = jy - jp;
    leapJ = leapJ + div(n, 33) * 8 + div(mod(n, 33) + 3, 4);
    if (mod(jump, 33) === 4 && jump - n === 4) leapJ += 1;
    var leapG = div(gy, 4) - div((div(gy, 100) + 1) * 3, 4) - 150;
    var march = 20 + leapJ - leapG;
    if (jump - n < 6) n = n - jump + div(jump + 4, 33) * 33;
    leap = mod(mod(n + 1, 33) - 1, 4);
    if (leap === -1) leap = 4;
    return { leap: leap, gy: gy, march: march };
  }
  function g2d(gy, gm, gd) {
    var d = div((gy + div(gm - 8, 6) + 100100) * 1461, 4) + div(153 * mod(gm + 9, 12) + 2, 5) + gd - 34840408;
    d = d - div(div(gy + 100100 + div(gm - 8, 6), 100) * 3, 4) + 752;
    return d;
  }
  function d2g(jdn) {
    var j = 4 * jdn + 139361631;
    j = j + div(div(4 * jdn + 183187720, 146097) * 3, 4) * 4 - 3908;
    var i = div(mod(j, 1461), 4) * 5 + 308;
    var gd = div(mod(i, 153), 5) + 1;
    var gm = mod(div(i, 153), 12) + 1;
    var gy = div(j, 1461) - 100100 + div(8 - gm, 6);
    return { gy: gy, gm: gm, gd: gd };
  }
  function j2d(jy, jm, jd) {
    var r = jalCal(jy);
    return g2d(r.gy, 3, r.march) + (jm - 1) * 31 - div(jm, 7) * (jm - 7) + jd - 1;
  }
  function d2j(jdn) {
    var gy = d2g(jdn).gy, jy = gy - 621, r = jalCal(jy), jdn1f = g2d(gy, 3, r.march), k, jm, jd;
    k = jdn - jdn1f;
    if (k >= 0) {
      if (k <= 185) { jm = 1 + div(k, 31); jd = mod(k, 31) + 1; return { jy: jy, jm: jm, jd: jd }; }
      else k -= 186;
    } else { jy -= 1; k += 179; if (r.leap === 1) k += 1; }
    jm = 7 + div(k, 30); jd = mod(k, 30) + 1;
    return { jy: jy, jm: jm, jd: jd };
  }
  function toJalaali(date) {
    return d2j(g2d(date.getFullYear(), date.getMonth() + 1, date.getDate()));
  }

  var J_MONTHS = ['فروردین', 'اردیبهشت', 'خرداد', 'تیر', 'مرداد', 'شهریور', 'مهر', 'آبان', 'آذر', 'دی', 'بهمن', 'اسفند'];
  var WEEKDAYS = ['یکشنبه', 'دوشنبه', 'سه‌شنبه', 'چهارشنبه', 'پنجشنبه', 'جمعه', 'شنبه'];

  function pad2(n) { return n < 10 ? '۰' + n : '' + n; }

  /* تبدیل ارقام لاتین به فارسی + جداکنندهٔ هزارگان */
  var FA_DIGITS = '۰۱۲۳۴۵۶۷۸۹';
  function faDigits(s) {
    return String(s).replace(/[0-9]/g, function (d) { return FA_DIGITS[+d]; }).replace(/,/g, '٬');
  }
  /* اعداد فارسی در ورودی → لاتین */
  function enDigits(s) {
    return String(s).replace(/[۰-۹]/g, function (d) { return String(FA_DIGITS.indexOf(d)); })
      .replace(/[٠-٩]/g, function (d) { return String('٠١٢٣٤٥٦٧٨٩'.indexOf(d)); });
  }

  /* ---------- واحد پول ---------- */
  var CURRENCIES = {
    toman: { label: 'تومان', prefix: '', suffix: ' تومان', latin: false },
    rial: { label: 'ریال', prefix: '', suffix: ' ریال', latin: false },
    usd: { label: 'دلار', prefix: '$', suffix: '', latin: true },
    eur: { label: 'یورو', prefix: '€', suffix: '', latin: true },
  };
  function fmtPrice(n, currency, opts) {
    var c = CURRENCIES[currency] || CURRENCIES.toman;
    if (n === null || n === undefined || n === '' || isNaN(n)) return '';
    var sep = !(opts && opts.separator === false);   /* جداکنندهٔ هزارگان (قابل خاموش‌کردن) */
    var grouped = sep ? Number(n).toLocaleString('en-US') : String(Math.round(Number(n)));
    if (c.latin) return c.prefix + grouped;
    return faDigits(grouped) + c.suffix;
  }
  function fmtPriceShort(n, currency, opts) { // بدون کلمهٔ واحد (برای جدول‌ها)
    var c = CURRENCIES[currency] || CURRENCIES.toman;
    if (n === null || n === undefined || n === '' || isNaN(n)) return '';
    var sep = !(opts && opts.separator === false);
    var grouped = sep ? Number(n).toLocaleString('en-US') : String(Math.round(Number(n)));
    return c.latin ? c.prefix + grouped : faDigits(grouped);
  }

  /* تاریخ‌ها — تقویم جلالی مستقل از هر تم (v1.3.0: سیستم فصلی قدیمی حذف شد) */
  function jalaliShort(date) { // ۱۴۰۴/۰۸/۲۵
    var j = toJalaali(date || new Date());
    return faDigits(j.jy + '/' + pad2(j.jm) + '/' + pad2(j.jd));
  }
  function jalaliLong(date) { // شنبه ۲۵ آبان ۱۴۰۴
    var d = date || new Date();
    var j = toJalaali(d);
    return WEEKDAYS[d.getDay()] + ' ' + faDigits(j.jd) + ' ' + J_MONTHS[j.jm - 1] + ' ' + faDigits(j.jy);
  }
  function jalaliYear(date) { return toJalaali(date || new Date()).jy; }

  /* ---------- فصل شمسی و تم پیش‌فرض فصلی (v1.4.0) ---------- */
  /* بازه‌ها (Section ۷ مأموریت):
   * بهار ۱ فروردین–۳۰ خرداد | تابستان ۱ تیر–۳۱ شهریور
   * پاییز ۱ مهر–۳۰ آذر     | زمستان ۱ دی–۲۹/۳۰ اسفند
   * تشخیص فقط از تاریخ شمسی محلی سیستم است — نه فصل تقریبی میلادی. */
  function jalaliSeason(date) {
  var j = toJalaali(date || new Date());
  if (j.jm <= 3) return 'spring';
    if (j.jm <= 6) return 'summer';
    if (j.jm <= 9) return 'autumn';
    return 'winter';
    }
  var SEASON_NAMES = { spring: 'بهار', summer: 'تابستان', autumn: 'پاییز', winter: 'زمستان' };
  var SEASON_THEMES = { spring: 'spring', summer: 'summer', autumn: 'autumn', winter: 'winter' };
  /* شناسهٔ تم فصل جاری؛ getTemplate اختیاری (تابع has/get رجیستری) — اگر تم فصل
   * در Build نبود، نوروز جایگزین می‌شود تا هرگز مقدار ناموجود برنگردد. */
  function seasonalTemplateId(getTemplate) {
  var id = SEASON_THEMES[jalaliSeason()];
    if (getTemplate && !getTemplate(id)) id = 'nowruz';
    return id;
  }

  /* ---------- پنجرهٔ ناوبری صفحات (حداکثر ۲۰ شماره — Section ۳ v1.4.0) ----------
   * این فقط منطق «نمایش» کنترل ناوبری است؛ تعداد واقعی صفحات خروجی را
   * محدود نمی‌کند (مثلاً ۴۵ صفحه = همان ۴۵ صفحه در PDF/PNG/ZIP).
   * total: تعداد کل صفحات، active: صفحهٔ فعال (۱-مبنا)، winStart: شروع بازهٔ قبلی
   * keepWindow: با true بازه جابه‌جا می‌شود ولی شمارهٔ صفحهٔ فعال حفظ می‌شود (دکمه‌های بازه).
   * خروجی: { start, end, total, active, single, prevRange, nextRange, first, last, activeInside } */
  var PAGENAV_MAX = 20;
  function pageWindowState(total, active, winStart, keepWindow) {
    total = Math.max(1, Math.round(total) || 1);
    active = Math.min(total, Math.max(1, Math.round(active) || 1));
    var maxWin = Math.min(PAGENAV_MAX, total);
    var start = Math.round(winStart) || 1;
    /* بازهٔ نمونهٔ قبلی داخل محدودهٔ معقول نگه داشته می‌شود */
    start = Math.min(Math.max(1, start), Math.max(1, total - maxWin + 1));
    /* صفحهٔ فعال داخل بازهٔ نمایش دیده می‌شود — مگر keepWindow (جابه‌جایی بازه:
     * بازه عوض می‌شود، شمارهٔ فعال همان می‌ماند) */
    if (!keepWindow && (active < start || active > start + maxWin - 1)) {
      start = Math.floor((active - 1) / maxWin) * maxWin + 1;
    }
    var end = Math.min(total, start + maxWin - 1);
    return {
      total: total, active: active, start: start, end: end,
      single: total <= maxWin,
      prevRange: start > 1, nextRange: end < total,
      first: active === 1, last: active === total,
      activeInside: active >= start && active <= end,
      rangePrevStart: Math.max(1, start - maxWin),
      rangeNextStart: Math.min(end + 1, total),
    };
  }

  function hex(n) { return String(n).replace('#', ''); }

  /* ---------- (2.1.4 §۱.۵) تفکیک خطاهای HTTP → پیام فارسی ----------
   * e = خطای fetch با e.status (پس از نگاشت در storage/api helper) یا
   * e.body = پاسخ JSON سرور ({error:...}) — متن سرور همیشه اولویت دارد.
   * خروجی برای toast/dlg است؛ هرگز 404 را «خطای شبکه» جلوه نمی‌دهد. */
  function httpErrText(e) {
    if (!e) return 'خطای نامشخص';
    /* متن خطای JSON سرور (مثلاً 409 تعارض تغییر حالت) معتبرترین توضیح است */
    if (e.body && typeof e.body.error === 'string' && e.body.error) {
      return e.body.error;
    }
    if (typeof e.message === 'string' && e.message && e.status === undefined) {
      /* TypeError: Failed to fetch — موتور/شبکه در دسترس نیست */
      return 'ارتباط با موتور برقرار نیست؛ اتصال را بررسی کنید. داده‌ها سالم‌اند.';
    }
    switch (e.status) {
      case 401: return 'نشست شما منقضی شده است؛ دوباره وارد شوید.';
      case 403: return 'شما مجوز انجام این عمل را ندارید.';
      case 404: return 'این عمل در حالت جاری در دسترس نیست (مسیر روی موتور فعال وجود ندارد).';
      case 409: return 'این عملیات با وضعیت جاری برنامه تعارض دارد؛ وضعیت را تازه کنید.';
      case 400: return 'درخواست نامعتبر است.';
      case 500: case 502: case 503: case 504:
        return 'خطای داخلی موتور؛ دوباره تلاش کنید.';
    }
    if (e.status) return 'خطا (HTTP ' + e.status + ')';
    var m = String(e.message || e);
    /* پیام خام 'HTTP xxx' از helperهای قدیمی — بازتفکیک */
    if (m.indexOf('HTTP 401') === 0) return 'نشست شما منقضی شده است؛ دوباره وارد شوید.';
    if (m.indexOf('HTTP 403') === 0) return 'شما مجوز انجام این عمل را ندارید.';
    if (m.indexOf('HTTP 404') === 0) return 'این عمل در حالت جاری در دسترس نیست (مسیر روی موتور فعال وجود ندارد).';
    if (m.indexOf('HTTP 409') === 0) return 'این عملیات با وضعیت جاری برنامه تعارض دارد؛ وضعیت را تازه کنید.';
    if (m.indexOf('HTTP 5') === 0) return 'خطای داخلی موتور؛ دوباره تلاش کنید.';
    return m;
  }

  g.PriceUtils = {
    toJalaali: toJalaali, jalaliShort: jalaliShort, jalaliLong: jalaliLong, jalaliYear: jalaliYear,
    jalaliSeason: jalaliSeason, seasonalTemplateId: seasonalTemplateId,
    SEASON_NAMES: SEASON_NAMES, SEASON_THEMES: SEASON_THEMES,
    J_MONTHS: J_MONTHS, faDigits: faDigits, enDigits: enDigits,
    CURRENCIES: CURRENCIES, fmtPrice: fmtPrice, fmtPriceShort: fmtPriceShort,
    pageWindowState: pageWindowState, PAGENAV_MAX: PAGENAV_MAX,
    hex: hex, httpErrText: httpErrText,
  };
})(typeof window !== 'undefined' ? window : globalThis);
