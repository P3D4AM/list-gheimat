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
  function fmtPrice(n, currency) {
    var c = CURRENCIES[currency] || CURRENCIES.toman;
    if (n === null || n === undefined || n === '' || isNaN(n)) return '';
    var grouped = Number(n).toLocaleString('en-US');
    if (c.latin) return c.prefix + grouped;
    return faDigits(grouped) + c.suffix;
  }
  function fmtPriceShort(n, currency) { // بدون کلمهٔ واحد (برای جدول‌ها)
    var c = CURRENCIES[currency] || CURRENCIES.toman;
    if (n === null || n === undefined || n === '' || isNaN(n)) return '';
    var grouped = Number(n).toLocaleString('en-US');
    return c.latin ? c.prefix + grouped : faDigits(grouped);
  }

  /* ---------- فصل ---------- */
  function seasonOfJalaliMonth(m) {
    if (m >= 1 && m <= 3) return 'spring';
    if (m >= 4 && m <= 6) return 'summer';
    if (m >= 7 && m <= 9) return 'autumn';
    return 'winter';
  }
  function detectSeason(date) {
    var j = toJalaali(date || new Date());
    return seasonOfJalaliMonth(j.jm);
  }

  /* تاریخ‌ها */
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

  /* ---------- تم‌های چهار فصل ---------- */
  var THEMES = {
    spring: { key: 'spring', name: 'بهار', primary: '#2F9E63', dark: '#1E6B44', tint: '#EAF7EF', band: '#D8F0E2', accent: '#E05C8A', price: '#1E6B44', soft: '#F7FBF9', seasonTitle: 'بهار' },
    summer: { key: 'summer', name: 'تابستان', primary: '#F59F00', dark: '#8A5A00', tint: '#FFF7E0', band: '#FFEFC4', accent: '#1E88E5', price: '#B45309', soft: '#FFFBF2', seasonTitle: 'تابستان' },
    autumn: { key: 'autumn', name: 'پاییز', primary: '#C2410C', dark: '#7C2D12', tint: '#FDF1E7', band: '#F6E3D3', accent: '#A16207', price: '#9A3412', soft: '#FEF9F5', seasonTitle: 'پاییز' },
    winter: { key: 'winter', name: 'زمستان', primary: '#1F5F8B', dark: '#123E5C', tint: '#E8F1F8', band: '#D6E7F3', accent: '#0E9BB5', price: '#123E5C', soft: '#F5F9FC', seasonTitle: 'زمستان' },
  };

  /* ---------- سبک‌های طراحی (ترکیب با تم فصلی) ---------- */
  var STYLES = {
    modern:   { key: 'modern',   name: 'مدرن',    desc: 'رنگی و گرادیانی' },
    minimal:  { key: 'minimal',  name: 'مینیمال', desc: 'ساده و خلوت' },
    lux:      { key: 'lux',      name: 'لوکس',    desc: 'شکیل و رسمی' },
    dark:     { key: 'dark',     name: 'تیره',    desc: 'زمینهٔ تیره' },
  };
  function hex(n) { return String(n).replace('#', ''); }

  g.PriceUtils = {
    toJalaali: toJalaali, jalaliShort: jalaliShort, jalaliLong: jalaliLong, jalaliYear: jalaliYear,
    J_MONTHS: J_MONTHS, faDigits: faDigits, enDigits: enDigits,
    CURRENCIES: CURRENCIES, fmtPrice: fmtPrice, fmtPriceShort: fmtPriceShort,
    detectSeason: detectSeason, THEMES: THEMES, STYLES: STYLES, hex: hex,
  };
})(typeof window !== 'undefined' ? window : globalThis);
