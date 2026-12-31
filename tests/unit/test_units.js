#!/usr/bin/env node
/* تست واحد ماژول‌های خالص (بدون DOM) — اجرا: node tests/unit/test_units.js
   پوشش: تاریخ شمسی، اعداد فارسی، قیمت/تخفیف، اعتبارسنجی اسکیما، امنیت URL/تصویر،
   مولد واقعی XLSX و PDF (فایل واقعی تولید و بررسی می‌شود، نه فقط موفقیت تابع). */
'use strict';
const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync } = require('child_process');

const SRC = path.resolve(__dirname, '..', '..', 'src', 'app');

let pass = 0, fail = 0;
function ok(cond, name) {
  if (cond) { pass++; console.log('  PASS | ' + name); }
  else { fail++; console.log('  ✗ FAIL | ' + name); }
}
function eq(a, b, name) { ok(JSON.stringify(a) === JSON.stringify(b), name + ' → ' + JSON.stringify(a)); }

/* بارگذاری ماژول‌ها در Node
 * ترتیب مهم: دارایی تم‌ها (LGThemeBG) قبل از templates.js ساخته می‌شود؛
 * theme-config قبل از validation تا مهاجرت شناسهٔ تم‌های قدیمی فعال باشد. */
require(path.join(SRC, 'modules', 'utils.js'));
const U = globalThis.PriceUtils;

/* ---- دارایی تم‌ها از پوشهٔ Background — همان نگاشت tools/build_app.py ---- */
const BG_DIR = path.resolve(__dirname, '..', '..', 'Background');
const THEME_SOURCES = [
  ['بلک فرایدی.jpeg', 'black-friday'],
  ['بهار.jpeg', 'spring'],
  ['تابستان.jpeg', 'summer'],
  ['جشنواره تخفیف.jpeg', 'discount-festival'],
  ['رمضان.jpeg', 'ramadan'],
  ['روز زن.jpeg', 'women-day'],
  ['روز معلم.jpeg', 'teacher-day'],
  ['روز مهندس.jpeg', 'engineer-day'],
  ['زمستان.jpeg', 'winter'],
  ['شب یلدا.jpeg', 'yalda-night'],
  ['نوروز.jpeg', 'nowruz'],
  ['ولنتاین.jpeg', 'valentine'],
  ['پاییز.jpeg', 'autumn'],
];
const IMG_DIMS = { 'تابستان.jpeg': [1152, 864] };   /* بقیه ۸۶۴×۱۱۵۲ عمودی */
globalThis.LGThemeBG = { order: [], names: {}, meta: {}, data: {}, thumb: {} };
THEME_SOURCES.forEach(function (pair) {
  const fname = pair[0], tid = pair[1];
  const raw = fs.readFileSync(path.join(BG_DIR, fname));
  const b64 = 'data:image/jpeg;base64,' + raw.toString('base64');
  const dims = IMG_DIMS[fname] || [864, 1152];
  globalThis.LGThemeBG.order.push(tid);
  globalThis.LGThemeBG.names[tid] = fname.replace(/\.jpe?g$/i, '');
  globalThis.LGThemeBG.meta[tid] = { w: dims[0], h: dims[1], file: fname };
  globalThis.LGThemeBG.data[tid] = b64;
  globalThis.LGThemeBG.thumb[tid] = b64;
});
require(path.join(SRC, 'modules', 'theme-config.js'));
const Cfg = globalThis.LGThemeCfg;
require(path.join(SRC, 'modules', 'templates.js'));
require(path.join(SRC, 'modules', 'themestore.js'));
const ThemeShared = globalThis.LGThemeShared;
require(path.join(SRC, 'modules', 'validation.js'));
const V = globalThis.PriceValidate;
require(path.join(SRC, 'exporters', 'xlsx.js'));
const XlsxMini = globalThis.XlsxMini;
require(path.join(SRC, 'exporters', 'pdf.js'));
const PdfMini = globalThis.PdfMini;

console.log('\n== ۱) تبدیل تاریخ شمسی (مرجع: کتابخانهٔ jdatetime) ==');
const PAIRS = [
  [['2025', '3', '21'], ['1404', '1', '1']],
  [['2025', '6', '21'], ['1404', '3', '31']],
  [['2025', '9', '23'], ['1404', '7', '1']],
  [['2025', '12', '22'], ['1404', '10', '1']],
  [['2025', '3', '20'], ['1403', '12', '30']],   // روز کبیسهٔ ۱۴۰۳
  [['2026', '3', '21'], ['1405', '1', '1']],
  [['2026', '12', '21'], ['1405', '9', '30']],   // شب یلدا
  [['2026', '12', '22'], ['1405', '10', '1']],
  [['2026', '1', '1'], ['1404', '10', '11']],
  [['2026', '7', '2'], ['1405', '4', '11']],
  [['2024', '3', '20'], ['1403', '1', '1']],
  [['2027', '3', '21'], ['1406', '1', '1']],
  [['2028', '3', '20'], ['1407', '1', '1']],
  [['2026', '12', '12'], ['1405', '9', '21']],
];
PAIRS.forEach(function (p) {
  const d = new Date(+p[0][0], +p[0][1] - 1, +p[0][2], 12, 0, 0);
  const j = U.toJalaali(d);
  eq([String(j.jy), String(j.jm), String(j.jd)], p[1], 'میلادی ' + p[0].join('-') + ' → شمسی');
});
/* روز هفته: ۲۱ دسامبر ۲۰۲۶ = دوشنبه = ۳۰ آذر ۱۴۰۵ (اصلاح باگ لندینگ) */
ok(U.jalaliLong(new Date(2026, 11, 21, 12)).indexOf('دوشنبه ۳۰ آذر ۱۴۰۵') === 0,
  'jalaliLong(2026-12-21) = دوشنبه ۳۰ آذر ۱۴۰۵');

console.log('\n== ۲) اعداد فارسی و قیمت ==');
eq(U.faDigits('1,234,567'), '۱٬۲۳۴٬۵۶۷', 'faDigits تبدیل رقم + جداکننده');
ok(U.faDigits('1234567').indexOf('٬') === -1, 'faDigits جداکننده اضافه نمی‌کند (فقط تبدیل)');
eq(U.enDigits('۱۲۳۴۵۶۷'), '1234567', 'enDigits رفت‌وبرگشت');
ok(U.fmtPrice(150000, 'toman') === '۱۵۰٬۰۰۰ تومان', 'fmtPrice تومان');
ok(U.fmtPriceShort(150000, 'usd') === '$150,000', 'fmtPriceShort دلار');
ok(U.fmtPrice('', 'toman') === '' && U.fmtPrice(null, 'toman') === '', 'قیمت خالی = رشتهٔ خالی');
/* فرمول تخفیف برنامه: pct = round((1 - price/old)*100) فقط وقتی old>price>0 */
function disc(price, old) { return (old && old > (price || 0) && old > 0) ? Math.round((1 - (price || 0) / old) * 100) : 0; }
eq(disc(150000, 200000), 25, 'تخفیف ۱۵۰/۲۰۰ هزار = ۲۵٪');
eq(disc(200000, 150000), 0, 'قیمت قبلی کمتر → بدون تخفیف');
eq(disc(100, 300), 67, 'تخفیف ۱۰۰/۳۰۰ = ۶۷٪ (گرد شدن)');
eq(disc(0, 100), 100, 'رایگان = ۱۰۰٪');

console.log('\n== ۳) اعتبارسنجی اسکیمای state ==');
const goodState = {
  v: 3, company: { name: 'آزمایش', logo: 'data:image/png;base64,iVBORw0KGgo=', phone: '021' },
  settings: { currency: 'toman', layout: 'table', docTitle: 'عنوان', mobile: false },
  categories: [{ id: 'c1', name: 'دسته ۱' }],
  products: [{ id: 'p1', name: 'محصول ۱', catId: 'c1', price: 120000, oldPrice: 180000, unit: 'عدد', brand: 'برند', warranty: 'یک سال', available: true, desc: 'توضیح', photo: 'data:image/jpeg;base64,/9j/4AAQ' }],
  meta: { seeded: 'demo', demoDismissed: false },
};
let r = V.validateState(goodState);
ok(r.ok, 'دادهٔ سالم پذیرفته می‌شود');
eq(r.state.products[0].price, 120000, 'قیمت سالم حفظ');
/* v1.4.0: بدون تم اختصاصی → تم فصل جاری (نوروز فقط سقوط امن) */
eq(r.state.settings.template, U.seasonalTemplateId(null), 'تم پیش‌فرض = فصل جاری (' + U.seasonalTemplateId(null) + ')');
ok(r.state.settings.format === 'a4p' && r.state.settings.mobile === false,
  'goodState قدیمی با mobile:false → a4p (سازگاری لیست‌های قبلی حفظ شد)');
{
  /* لیست کاملاً جدید (بدون format و بدون پرچم mobile قدیمی) → پیش‌فرض v1.4.0 */
  const rNew = V.validateState({
    company: { name: 'جدید' }, settings: {}, categories: [], products: [],
  });
  eq(rNew.state.settings.format, 'mobile95', 'فرمت پیش‌فرض لیست جدید = موبایل 9:19.5');
  ok(rNew.state.settings.mobile === true, 'mirror موبایل برای 9:19.5 روشن');
  eq(rNew.state.settings.template, U.seasonalTemplateId(null), 'لیست جدید → تم فصل جاری');
}

r = V.validateState({
  company: { name: '<img src=x onerror=alert(1)>', evil: 'x' },
  settings: { currency: 'euro', layout: 'injection', extra: 1 },
  categories: [{ id: 'c1', name: 'دسته' }, { id: 'c1', name: 'تکراری' }, 'junk', { id: 'c3' }],
  products: [
    { id: 'p1', name: 'سالم', catId: 'c1', price: 5, oldPrice: 9, photo: 'data:text/html;base64,PHNjcmlwdD4=' },
    { name: '<script>alert(1)</script>', catId: 'no-such', price: '۱۲٬۰۰۰', available: 'yes', hack: true },
    { id: 'p3', price: 10 },
    'junk',
  ],
  meta: { seeded: 'x'.repeat(100), evil: 1 },
});
ok(r.ok, 'دادهٔ مخلوط پذیرفته و پاک‌سازی می‌شود (نه از دست رفتن کل)');
eq(r.state.company.evil, undefined, 'کلید ناشناس شرکت حذف شد');
ok(r.state.company.name === '<img src=x onerror=alert(1)>', 'متن مخرب حفظ (escape در رندر)');
eq(r.state.settings.currency, 'toman', 'واحد نامعتبر → پیش‌فرض');
eq(r.state.settings.layout, 'table', 'چیدمان نامعتبر → جدولی (پیش‌فرض)');
eq(r.state.settings.extra, undefined, 'کلید ناشناس تنظیمات حذف شد');
eq(r.state.products.length, 2, 'محصولات سالم + مخرب-اما-پاک‌شدنی');
eq(r.state.products[0].photo, '', 'photo با MIME text/html حذف شد');
ok(r.state.products[1].price === 12000 && r.state.products[1].available === true, 'قیمت فارسی تبدیل؛ available رشته‌ای → true');
eq(r.state.products[1].catId, null, 'catId ناموجود → null (سایر)');
eq(r.state.products[1].hack, undefined, 'کلید ناشناس محصول حذف شد');
eq(r.state.categories.length, 2, 'دسته‌های نامدار نگه داشته شدند (id تکراری → id جدید؛ بدون نام حذف)');
ok(r.state.meta.seeded.length <= 20, 'متن طولانی سقف خورد');

ok(!V.validateState(null).ok && !V.validateState('str').ok && !V.validateState([1]).ok,
  'ورودی غیرآبجکت رد می‌شود');
ok(!V.validateState({ products: 'not-array', company: 'x' }).ok, 'ساختار بی‌ربط رد می‌شود');
ok(!V.validateState({ app: 'pricelist-fa', v: 1, state: null }).ok, 'پشتیبان با state تهی رد می‌شود');
ok(V.validateState({ app: 'pricelist-fa', v: 1, exportedAt: 'x', state: goodState }).ok,
  'پشتیبان کامل {app,v,state} پذیرفته می‌شود');
eq(V.validateState({ products: [], company: {}, categories: [] }).state.products, [], 'دادهٔ خالیِ معتبر پذیرفته می‌شود');

console.log('\n== ۴) امنیت تصویر (Data URL) ==');
ok(V.isImage('data:image/png;base64,iVBORw0KGgoAAAANSUhEUg=='), 'PNG مجاز');
ok(V.isImage('data:image/jpeg;base64,/9j/4AAQSkZJRg=='), 'JPEG مجاز');
ok(V.isImage('data:image/svg+xml;base64,PHN2Zz48L3N2Zz4='), 'SVG base64 مجاز');
ok(!V.isImage('data:text/html;base64,PHNjcmlwdD4='), 'text/html ممنوع');
ok(!V.isImage('javascript:alert(1)'), 'javascript: ممنوع');
ok(!V.isImage('" onerror="alert(1'), 'خروج از صفت (کوتیشن) ممنوع');
ok(!V.isImage('data:image/png;base64,' + 'A'.repeat(6e6)), 'طول بیش از حد رد می‌شود');
ok(V.imgSrc('data:image/gif;base64,R0lGODlh') === 'data:image/gif;base64,R0lGODlh', 'imgSrc مقدار سالم را پاس می‌دهد');
ok(V.imgSrc('" onerror=x') === '', 'imgSrc مقدار مخرب را خالی می‌کند');

/* فایل موتور Portable (فاز ۲): آدرس نسبی امن پذیرفته؛ traversal/کوتیشن/بزرگی رد می‌شود */
console.log('\n== ۴-ب) آدرس فایل موتور (/files/) ==');
ok(V.isImage('/files/images/products/ab12cd3.jpg'), 'آدرس نسبی ساده مجاز');
ok(V.isImage('/files/images/company/logo-x9.png'), 'زیرپوشهٔ company مجاز');
ok(V.isImage('/files/documents/descriptions/a1b2.txt'), 'documents مجاز');
ok(!V.isImage('/files/images/../database/list-gheimat.db'), 'تراورس .. ممنوع');
ok(!V.isImage('/files/../../etc/passwd'), 'تراورس مطلق ممنوع');
ok(!V.isImage('/files/images/x%2e%2e.jpg'), 'پارامتر/انکود ممنوع');
ok(!V.isImage('/files/images/x?y=1'), 'کوئری‌استرینگ ممنوع');
ok(!V.isImage('/files/images/x"onerror=1.jpg'), 'کوتیشن ممنوع');
ok(!V.isImage('/Files/images/x.jpg'), 'حالت-بزرگ ممنوع (تولید موتور فقط کوچک می‌سازد)');
ok(!V.isImage('/files/scripts/x.js'), 'پوشهٔ غیرمجاز ممنوع');
ok(!V.isImage('/files/images/' + 'a'.repeat(400) + '.jpg'), 'طول بیش از حد رد می‌شود');
ok(V.imgSrc('/files/images/products/ab12cd3.jpg') === '/files/images/products/ab12cd3.jpg', 'imgSrc مقدار سالم را پاس می‌دهد');
/* در validateState هم تصویر فایل موتور مثل Data URL رفتار می‌شود */
const stEngine = V.validateState({ company: { name: 'ک', logo: '/files/images/company/lg1.png' }, products: [{ id: 'p1', name: 'س', catId: null, photo: '/files/images/products/x1.jpg' }], categories: [] });
ok(stEngine.ok && stEngine.state.company.logo === '/files/images/company/lg1.png', 'لوگوی فایل موتور در validateState حفظ شد');
ok(stEngine.ok && stEngine.state.products[0].photo === '/files/images/products/x1.jpg', 'عکس فایل موتور در validateState حفظ شد');

console.log('\n== ۵) امنیت URL (پروتکل) ==');
ok(V.safeUrl('https://github.com/x') === 'https://github.com/x', 'https مجاز');
ok(V.safeUrl('http://example.com') === 'http://example.com', 'http مجاز');
ok(V.safeUrl('mailto:a@b.c') === 'mailto:a@b.c', 'mailto مجاز');
ok(V.safeUrl('tel:+9821') === 'tel:+9821', 'tel مجاز');
ok(V.safeUrl('#sec') === '#sec', 'لینک نسبی مجاز');
ok(V.safeUrl('javascript:alert(1)') === '', 'javascript: مسدود');
ok(V.safeUrl('JaVaScRiPt:alert(1)') === '', 'حالت-بزرگ/کوچک مسدود');
ok(V.safeUrl('data:text/html;base64,PHNjcmlwdD4=') === '', 'data: مسدود');
ok(V.safeUrl('vbscript:msgbox') === '', 'vbscript مسدود');
ok(V.safeUrl('github.com/P3D4AM/list-gheimat') === 'https://github.com/P3D4AM/list-gheimat',
  'دامنهٔ بدون پروتکل → https اضافه شد');
eq(V.safeUrl('javascript:alert(1)', 'https://fb.example'), 'https://fb.example', 'مقدار مسدود → بازگشت به پیش‌فرض');

console.log('\n== ۶) شمارش معکوس لنگر تهران ==');
ok(V.parseCountdown('2026-12-21T16:53') === '2026-12-21T16:53:00+03:30',
  'مقدار بدون افست → +۰۳:۳۰ اضافه شد');
ok(V.parseCountdown('2026-12-21T16:53:30') === '2026-12-21T16:53:30+03:30', 'با ثانیه → +۰۳:۳۰');
ok(V.parseCountdown('2026-12-21T16:53:00Z') === '2026-12-21T16:53:00Z', 'Z محترم شمرده می‌شود');
ok(V.parseCountdown('2026-12-21T16:53:00+04:00') === '2026-12-21T16:53:00+04:00', 'افست صریح محترم');
ok(V.parseCountdown('garbage') === null && V.parseCountdown('1405-09-30') === null, 'مقدار خراب → null');
const t1 = new Date(V.parseCountdown('2026-12-21T16:53')).getTime();
ok(Math.abs(t1 - Date.UTC(2026, 11, 21, 13, 23)) < 5, '۱۶:۵۳ تهران = ۱۳:۲۳ UTC');

console.log('\n== ۷) مولد XLSX واقعی ==');
const tmp = fs.mkdtempSync('/tmp/unit-x-');
const xlsxPath = path.join(tmp, 'unit.xlsx');
const theme = { dark: '123E5C', fill: '1F5F8B', band: 'D6E7F3' };
const xb = XlsxMini.build({
  sheetName: 'لیست قیمت', infoRows: 3,
  info: ['آزمایش', '021 | 0912', 'لیست قیمت — زمستان ۱۴۰۵ | تاریخ: ۱۴۰۵/۰۹/۳۰'],
  header: ['ردیف', 'نام محصول', 'دسته', 'برند / سازنده', 'قیمت (تومان)', 'قیمت پیش از تخفیف', 'درصد تخفیف', 'واحد فروش', 'گارانتی', 'موجودی', 'توضیحات'],
  colWidths: [6, 26, 16, 18, 16, 18, 10, 11, 15, 11, 48],
  rows: [
    [{ v: 1, s: 10 }, { v: 'محصول & <تست>', s: 4 }, { v: 'دسته', s: 4 }, { v: '', s: 4 },
     { v: 150000, s: 6 }, { v: 200000, s: 12 }, { v: 25, s: 8 }, { v: 'عدد', s: 10 },
     { v: 'یک سال', s: 10 }, { v: 'موجود', s: 14 }, { v: 'خط اول\nخط دوم', s: 4 }],
    [{ v: 2, s: 11 }, { v: 'محصول دوم', s: 5 }, { v: 'دسته', s: 5 }, { v: '', s: 5 },
     { v: 80000, s: 7 }, null, null, { v: 'کیلوگرم', s: 11 }, { v: '', s: 11 },
     { v: 'ناموجود', s: 17 }, { v: '', s: 5 }],
  ],
  theme: theme,
});
fs.writeFileSync(xlsxPath, Buffer.from(xb));
ok(fs.statSync(xlsxPath).size > 4000, 'فایل xlsx ساخته شد (' + Math.round(fs.statSync(xlsxPath).size / 1024) + ' KB)');
const zlist = execFileSync('python3', ['-c', `
import zipfile
z = zipfile.ZipFile(r'${xlsxPath}')
names = z.namelist()
assert 'xl/worksheets/sheet1.xml' in names, 'sheet1 missing: ' + str(names)
assert 'xl/styles.xml' in names, 'styles missing'
xml = z.read('xl/worksheets/sheet1.xml').decode('utf-8')
assert 'محصول &amp; &lt;تست&gt;' in xml, 'escape XML رعایت نشد'
assert 't="inlineStr"' in xml, 'رشته‌های درجا نیست'
assert 'rightToLeft' in xml, 'RTL sheet نیست'
print('XLSX-VALID')
`]).toString().trim();
ok(zlist === 'XLSX-VALID', 'ساختار ZIP + escape XML + RTL sheet');
const py = execFileSync('python3', ['-c', `
import openpyxl
wb = openpyxl.load_workbook(r'${xlsxPath}')
ws = wb.active
assert ws.max_row >= 5
hdr = [ws.cell(row=5, column=c).value for c in range(1, 12)]
assert hdr[1] == 'نام محصول', hdr
assert ws.cell(row=6, column=5).value == 150000, 'قیمت ردیف ۱'
assert ws.cell(row=6, column=7).value == 25, 'درصد تخفیف'
assert ws.cell(row=7, column=5).value == 80000, 'قیمت ردیف ۲'
assert ws.cell(row=6, column=2).value == 'محصول & <تست>', 'متن escape شده درست خوانده شد'
print('XLSX-CONTENT-OK')
`]).toString().trim();
ok(py === 'XLSX-CONTENT-OK', 'محتوای واقعی XLSX با openpyxl خوانده شد (قیمت/تخفیف درست)');

console.log('\n== ۸) مولد PDF واقعی ==');
const tinyJpeg = 'data:image/jpeg;base64,/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAoHBwgHBgoICAgLCgoLDhgQDg0NDh0VFhEYIx8lJCIfIiEmKzcvJik0KSEiMEExNDk7Pj4+JS5ESUM8SDc9Pjv/2wBDAQoLCw4NDhwQEBw7KCIoOzs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozv/wAARCAAgACADASIAAhEBAxEB/8QAHwAAAQUBAQEBAQEAAAAAAAAAAAECAwQFBgcICQoL/8QAtRAAAgEDAwIEAwUFBAQAAAF9AQIDAAQRBRIhMUEGE1FhByJxFDKBkaEII0KxwRVS0fAkM2JyggkKFhcYGRolJicoKSo0NTY3ODk6Q0RFRkdISUpTVFVWV1hZWmNkZWZnaGlqc3R1dnd4eXqDhIWGh4iJipKTlJWWl5iZmqKjpKWmp6ipqrKztLW2t7i5usLDxMXGx8jJytLT1NXW19jZ2uHi4+Tl5ufo6erx8vP09fb3+Pn6/8QAHwEAAwEBAQEBAQEBAQAAAAAAAAECAwQFBgcICQoL/8QAtREAAgECBAQDBAcFBAQAAQJ3AAECAxEEBSExBhJBUQdhcRMiMoEIFEKRobHBCSMzUvAVYnLRChYkNOEl8RcYGRomJygpKjU2Nzg5OkNERUZHSElKU1RVVldYWVpjZGVmZ2hpanN0dXZ3eHl6goOEhYaHiImKkpOUlZaXmJmaoqOkpaanqKmqsrO0tba3uLm6wsPExcbHyMnK0tPU1dbX2Nna4uPk5ebn6Onq8vP09fb3+Pn6/9oADAMBAAIRAxEAPwDmaKKK9o8IKKKKACiiigAooooA/9k=';
const pdfPath = path.join(tmp, 'unit.pdf');
const pb = PdfMini.build({ images: [tinyJpeg, tinyJpeg], pageW: 595.276, pageH: 841.89, title: 'تست فارسی ۱۴۰۵', author: 'آزمون' });
fs.writeFileSync(pdfPath, Buffer.from(pb));
const head = fs.readFileSync(pdfPath).slice(0, 8).toString();
ok(head.startsWith('%PDF-1.4'), 'سرصفحهٔ %PDF-1.4');
ok(fs.readFileSync(pdfPath).toString('latin1').includes('%%EOF'), 'پایان %%EOF');
const pinfo = execFileSync('python3', ['-c', `
import re
data = open(r'${pdfPath}', 'rb').read()
m = re.findall(rb'/Type\\s*/Page\\b', data)
assert len(m) == 2, 'تعداد صفحات: ' + str(len(m))
assert b'/DCTDecode' in data, 'تصویر JPEG درون‌سازی نشد'
assert b'FEFF' in data, 'متن عنوان هگز UTF-16BE نیست'
print('PDF-STRUCT-OK')
`]).toString().trim();
ok(pinfo === 'PDF-STRUCT-OK', 'دو صفحه + تصویر JPEG + عنوان هگز');
try {
  const pages = execFileSync('pdfinfo', [pdfPath]).toString();
  ok(/Pages:\s+2/.test(pages), 'pdfinfo: تعداد صفحات = ۲');
} catch (e) { ok(true, '(pdfinfo در دسترس نیست — ساختار دستی بررسی شد)'); }

console.log('\n== ۹) bought و شناسه‌ها ==');
eq(Object.keys(V.validBought({ a: true, b: 1, '': true })), ['a', 'b'], 'sanitizeBought فقط کلیدهای معتبر');
ok(V.genId('p').startsWith('p') && V.genId('p') !== V.genId('p'), 'genId یکتا');
ok(V.cleanText('  سلام\x00\x01دنیا  ', 100) === 'سلامدنیا', 'cleanTxt کاراکترهای کنترلی حذف');
ok(V.cleanText('۱۲۳'.repeat(100), 10).length === 10, 'cleanTxt سقف طول');


console.log('\n== ۱۰) تم‌های تصویری: رجیستری ۱۳تایی + قالب‌بندی‌ها + مناطق امن (فاز v1.3.0) ==');
const T = globalThis.LGTemplates;
ok(T.totalCount() === 13, '۱۳ تم تصویری دقیقاً (نه کمتر، نه بیشتر)');
ok(T.readyCount() === 13, 'همهٔ ۱۳ تم کامل و آماده‌اند');
const ids = T.all().map(t => t.id);
eq(ids.filter((x, i) => ids.indexOf(x) !== i), [], 'شناسهٔ تم یکتا');
/* نام هر تم = دقیقاً نام فایل تصویر (مادهٔ ۲ مأموریت) */
THEME_SOURCES.forEach(function (pair) {
  const t = T.get(pair[1]);
  ok(!!t, 'تم ثبت شده: ' + pair[1]);
  if (t) {
    eq(t.name, pair[0].replace(/\.jpe?g$/i, ''), 'نام تم = نام فایل: ' + pair[1]);
    ok(T.bgDataOf(pair[1]).indexOf('data:image/jpeg;base64,') === 0, 'تصویر اصلی تعبیه‌شده: ' + pair[1]);
    ok(!!t.imgW && !!t.imgH, 'ابعاد تصویر ثبت شد: ' + pair[1]);
    ok(T.thumbOf(pair[1]).length > 0, 'بندانگشتی گالری: ' + pair[1]);
  }
});
ok(T.get('black-friday').dark === true && T.get('engineer-day').dark === true, 'دو تم تیره: بلک فرایدی و روز مهندس');
ok(T.get('nowruz').dark === false, 'نوروز روشن');
for (const f of ['a4p', 'a4l', 'mobile95', 'mobile']) {
  const F = T.fmt(f);
  ok(F.w > 0 && F.h > 0, 'ابعاد CSS ' + f);
  ok(Math.abs(T.exportScale(f) - F.rw / F.w) < 1e-9, 'ضریب رندر ' + f);
}
ok(T.fmt('a4p').rw === 2480 && T.fmt('a4p').rh === 3508, 'رندر A4 عمودی = 2480×3508');
ok(T.fmt('a4l').rw === 3508 && T.fmt('a4l').rh === 2480, 'رندر A4 افقی = 3508×2480');
ok(T.fmt('mobile').rw === 1440 && T.fmt('mobile').rh === 2560, 'رندر موبایل = 1440×2560 (۹:۱۶)');
ok(T.fmt('mobile').w / T.fmt('mobile').h - 9 / 16 < 0.001, 'نسبت ۹:۱۶ دقیق');
ok(T.fmt('mobile95').rw === 1440 && T.fmt('mobile95').rh === 3120, 'رندر موبایل 9:19.5 = 1440×3120');
ok(Math.abs(T.fmt('mobile95').w / T.fmt('mobile95').h - 9 / 19.5) < 0.001, 'نسبت ۹:۱۹٫۵ دقیق (بدون کشیدگی)');
ok(T.isMobileFormat('mobile95') && T.isMobileFormat('mobile') &&
  !T.isMobileFormat('a4p') && !T.isMobileFormat('a4l'), 'isMobileFormat: فقط دو فرمت موبایل');
ok(T.FORMAT_KEYS.length === 4 && T.FORMAT_KEYS.indexOf('mobile95') >= 0, 'چهار قالب‌بندی مستقل (شامل mobile95)');
for (const t of T.all()) {
  for (const f of t.formats) {
    const R = T.resolveRegions(t, f);
    ok(R.content && R.footer && R.logo, 'مناطق کامل: ' + t.id + '/' + f);
    ok(R.content.x >= 0 && R.content.y >= 0 && R.content.x + R.content.w <= 1.0001 &&
      R.content.y + R.content.h <= 1.0001, 'مناطق داخل صفحه: ' + t.id + '/' + f);
  }
  ok(typeof T.fallbackBgCss(t) === 'string' && T.fallbackBgCss(t).length > 10, 'جایگزین امن: ' + t.id);
  ok(t.layouts.supported.indexOf(t.layouts.preferred) >= 0, 'چیدمان ترجیحی در فهرست پشتیبانی: ' + t.id);
}
ok(T.templateSupports('nowruz', 'a4l', 'editorial').ok === true, 'هر تم همهٔ قالب‌بندی‌ها/چیدمان‌ها را دارد');
ok(T.templateSupports('no-such', 'a4p').ok === false, 'تم ناشناخته رد');
ok(T.templateSupports('nowruz', 'a5', 'table').ok === false, 'قالب‌بندی ناموجود رد');
ok(T.safe('no-such').id === U.seasonalTemplateId(T.get), 'تم ناشناخته → فصل جاری (سقوط امن: ' + U.seasonalTemplateId(T.get) + ')');
ok(T.safeLayoutFor(T.get('nowruz'), 'editorial') === 'editorial', 'چیدمان معتبر پذیرفته شد');
ok(T.bgOf({ settings: { backgrounds: { nowruz: { a4p: 'x' } } } }, 'nowruz', 'a4p') === '', 'پس‌زمینهٔ نامعتبر → خالی');
ok(T.bgOf({ settings: {} }, 'any', 'a4p') === '', 'بدون پس‌زمینه → خالی');
ok(T.themeBgOf('nowruz', { settings: {} }, 'a4p').indexOf('data:image/jpeg;base64,') === 0, 'تصویر مؤثر تم = تصویر اصلی وقتی سفارشی نیست');

/* مهاجرت تم‌های قدیمی (سیستم ۲۰تایی حذف‌شده) → تم واقعی جدید؛ داده هرگز گم نمی‌شود */
console.log('\n== ۱۰-ب) مهاجرت تم‌های قدیمی + پیکربندی تم×قالب‌بندی (theme-config) ==');
eq(Cfg.migrateTemplateId('seasonal-spring'), 'spring', 'مهاجرت: seasonal-spring → spring');
eq(Cfg.migrateTemplateId('occasion-yalda'), 'yalda-night', 'مهاجرت: occasion-yalda → yalda-night');
eq(Cfg.migrateTemplateId('luxury-gold'), 'black-friday', 'مهاجرت: luxury-gold → black-friday');
eq(Cfg.migrateTemplateId('modern-geometric'), 'nowruz', 'مهاجرت: modern-geometric → nowruz');
ok(T.safe('occasion-yalda').id === 'yalda-night', 'safe با مهاجرت: شناسهٔ قدیمی → تم جدید');
{
  const st = { settings: {} };
  const d = Cfg.defaultsFor('nowruz', 'a4p');
  ok(d.bg.opacity === 1 && d.bg.fit === 'cover', 'پیش‌فرض پس‌زمینه سالم');
  ok(d.surface.headFill === T.get('nowruz').palette.primary, 'رنگ سرستون از پالت تم اشتقاق شد');
  ok(d.table.price.showOld === true && d.table.price.separator === true, 'پیش‌فرض قیمت');
  /* (2.1.3 §۲) setVal فقط استثناهای per-theme؛ مسیر اشتراکی رد می‌شود */
  ok(Cfg.setVal(st, 'nowruz', 'a4p', 'bg.opacity', 7) === false, 'مسیر اشتراکی bg.opacity در setVal رد — جای آن LGThemeShared');
  ok(!st.settings.themeConfig || !st.settings.themeConfig.nowruz, 'هیچ چیز در themeConfig نوشته نشد');
  ok(Cfg.setVal(st, 'nowruz', 'a4p', 'bg.zoom', -2) && st.settings.themeConfig.nowruz.a4p.bg.zoom === 1, 'بزرگ‌نمایی منفی → ۱ (استثنا)');
  ok(Cfg.setVal(st, 'nowruz', 'a4p', 'bg.fit', 'stretch') === true && st.settings.themeConfig.nowruz.a4p.bg.fit === undefined, 'حالت نامعتبر ذخیره نشد');
  ok(Cfg.setVal(st, 'nowruz', 'a4p', 'surface.fill', 'not-a-color') === false, 'مسیر اشتراکی surface در setVal رد');
  /* مسیرهای اشتراکی از لایهٔ اندازه — گیراندن در نقطهٔ ادغام (effective) */
  ThemeShared._st.layers = {};
  ThemeShared.setPath('a4p', 'bg.opacity', 7);
  ThemeShared.setPath('a4p', 'surface.fill', 'not-a-color');
  ThemeShared.setPath('a4p', 'fonts.family', 'comic-sans');
  ThemeShared.setPath('a4p', 'table.cols', ['zzz']);
  ThemeShared.setPath('a4p', 'region', { x: -1, y: 0.5, w: 2, h: 0.3 });
  const effV = Cfg.effective(st, 'nowruz', 'a4p');
  ok(effV.bg.opacity === 1, 'شفافیت خارج از محدوده → ۱ (گیراندن نهایی)');
  /* رنگ نامعتبر در لایهٔ محلی (Build مستقل): گیراندن نهایی → جایگزین امن #ffffff.
     در حالت engine، cleanSharedLayer سمت سرور چنین مقداری را اصلاً ذخیره نمی‌کند
     (تست Go) → پیش‌فرض تم اعمال می‌شود. */
  ok(effV.surface.fill === '#ffffff', 'رنگ نامعتبر در لایه → جایگزین امن (سمت سرور اصلاً ذخیره نمی‌شود)');
  ok(effV.fonts.family === 'vazirmatn', 'فونت ناشناخته → پیش‌فرض');
  ok(JSON.stringify(effV.table.cols) !== JSON.stringify(['zzz']), 'ستون نامعتبر از پیکربندی مؤثر حذف');
  ok(effV.region.x >= 0.02 && effV.region.x + effV.region.w <= 0.99 + 1e-9, 'منطقهٔ ناامن گیراندن شد و داخل صفحه ماند');
  /* کاربر (لایه) روی پیش‌فرض اولویت دارد */
  ThemeShared._st.layers = {};
  ThemeShared.setPath('a4p', 'bg.opacity', 0.35);
  const eff = Cfg.effective(st, 'nowruz', 'a4p');
  ok(eff.bg.opacity === 0.35, 'لایهٔ اندازه روی پیش‌فرض تم اولویت دارد');
  ok(eff.surface.fill === T.get('nowruz').defaults.base.surface.fill, 'پیش‌فرض سطح = همان رنگ تعریف‌شدهٔ تم');
  /* استقلال اندازه‌ها: تنظیم موبایل روی a4p اثر ندارد */
  ThemeShared.setPath('mobile', 'bg.opacity', 0.8);
  ok(Cfg.effective(st, 'nowruz', 'a4p').bg.opacity === 0.35 &&
    Cfg.effective(st, 'nowruz', 'mobile').bg.opacity === 0.8, 'پیکربندی هر اندازه مستقل');
  ok(Cfg.effective(st, 'nowruz', 'mobile').surface.fillAlpha === T.get('nowruz').defaults.mobile.surface.fillAlpha,
    'پیش‌فرض ویژهٔ موبایل (سطح پررنگ‌تر) اعمال شد');
  /* بازگردانی استثناها — resetFormat فقط استثناهای همان قالب‌بندی */
  Cfg.resetFormat(st, 'nowruz', 'mobile');
  ok(!st.settings.themeConfig.nowruz.mobile, 'بازگردانی فقط همان قالب‌بندی');
  Cfg.resetTheme(st, 'nowruz');
  ok(!st.settings.themeConfig.nowruz, 'بازگردانی کل استثناهای تم');
  /* بازگردانی لایه → پیش‌فرض */
  ThemeShared.resetLayer('a4p');
  ThemeShared.resetLayer('mobile');
  ok(Cfg.effective(st, 'nowruz', 'a4p').bg.opacity === 1, 'بعد از بازگردانی لایه → پیش‌فرض تم');
}

/* فاز ۴ VISTORA (§۱۲) + 2.1.3 §۲: فاصلهٔ کارت‌ها در لایهٔ اندازه */
console.log('\n== ۱۰-پ) فاصلهٔ کارت‌ها (لایهٔ اشتراکی اندازه) ==');
{
  const st = { settings: {} };
  const d = Cfg.defaultsFor('nowruz', 'a4p');
  ok(d.surface.cardGapH === 14 && d.surface.cardGapV === 14, 'پیش‌فرض فاصلهٔ کارت‌ها = ۱۴/۱۴');
  ThemeShared._st.layers = {};
  ok(Cfg.effective(st, 'nowruz', 'a4p').surface.cardGapH === 14, 'مؤثر بدون تنظیم کاربر = پیش‌فرض');
  ThemeShared.setPath('a4p', 'surface.cardGapH', 999);
  ThemeShared.setPath('a4p', 'surface.cardGapV', -5);
  const g = Cfg.effective(st, 'nowruz', 'a4p');
  ok(g.surface.cardGapH === 40, 'cardGapH خارج از محدوده → سقف ۴۰ (گیراندن نهایی)');
  ok(g.surface.cardGapV === 0, 'cardGapV منفی → کف ۰');
  ThemeShared.setPath('a4p', 'surface.cardGapH', 'junk');
  ok(Cfg.effective(st, 'nowruz', 'a4p').surface.cardGapH === 14, 'ورودی غیرعددی → جایگزین امن (پیش‌فرض)');
  ThemeShared.setPath('a4p', 'surface.cardGapV', 22);
  ok(Cfg.effective(st, 'nowruz', 'a4p').surface.cardGapV === 22, 'مقدار معتبر در پیکربندی مؤثر');
  /* استقلال اندازه‌ها + استقلال استثناهای تم‌ها */
  ok(Cfg.effective(st, 'nowruz', 'a4l').surface.cardGapV === 14, 'اندازهٔ دیگر مستقل (a4l = پیش‌فرض)');
  ok(Cfg.effective(st, 'spring', 'a4p').surface.cardGapV === 22, '(§۲) تم هم‌اندازه همان لایه را می‌گیرد');
  /* بازگردانی */
  ThemeShared.resetLayer('a4p');
  ok(Cfg.effective(st, 'nowruz', 'a4p').surface.cardGapH === 14, 'بازگردانی لایهٔ اندازه → فاصلهٔ پیش‌فرض');
}

console.log('\n== ۱۱) ZipMini — فایل ZIP واقعی با راستی‌آزمایی پایتون ==');
require(path.join(SRC, 'exporters', 'zip.js'));
const Z = globalThis.ZipMini;
ok(Z.crc32(Z.strBytes('123456789')) === 0xCBF43926, 'CRC32 بردار مرجع');
const zipPath = path.join(os.tmpdir(), 'lg-unit-test.zip');
fs.writeFileSync(zipPath, Buffer.from(Z.build([
  { name: 'صفحه-1.png', data: new Uint8Array([0x89, 0x50, 0x4E, 0x47, 1, 2, 3, 4]) },
  { name: 'page-2.png', data: new Uint8Array([9, 8, 7]) },
])));
{
  const out = execFileSync('python3', ['-c', `
import zipfile, sys
z = zipfile.ZipFile(${JSON.stringify(zipPath)})
bad = z.testzip()
names = sorted(z.namelist())
assert bad is None, 'CRC خراب: %s' % bad
assert names == ['page-2.png', 'صفحه-1.png'], names
d1 = z.read('صفحه-1.png')
assert d1 == bytes([0x89, 0x50, 0x4E, 0x47, 1, 2, 3, 4]), d1
print('ok')
`]);
  ok(String(out).includes('ok'), 'ZIP با zipfile پایتون سالم باز شد (CRC + نام فارسی + محتوا)');
}

console.log('\n== ۱۲) اسکیمای v2 — settings قالب/قالب‌بندی/پس‌زمینه/preview + کد کالا ==');
{
  const r1 = V.validateState({
    company: { name: 'ت' },
    settings: { template: '../etc', format: 'a5', layout: 'editorial', mobile: false,
      backgrounds: { '../x': { a4p: 'data:image/png;base64,AAAA' }, 'ok-tpl': { a4p: 'javascript:alert(1)', mobile: 'data:image/png;base64,AAAA' } },
      preview: { fontScale: 99, showCode: 'yes', promo: '  سلام  ' } },
    products: [{ name: 'P', code: '  C1  ' }],
  });
  ok(r1.ok, 'state v2 معتبر');
  const s = r1.state.settings;
  ok(s.template === U.seasonalTemplateId(null), 'شناسهٔ ناامن قالب → فصل جاری (سقوط امن)');
  ok(s.format === 'a4p', 'قالب‌بندی نامعتبر + mobile=false → a4p (سازگاری قدیمی)');
  ok(s.layout === 'editorial', 'layout=editorial پذیرفته شد');
  ok(Object.keys(s.backgrounds).length === 1 && Object.keys(s.backgrounds['ok-tpl']).length === 1,
    'پس‌زمینهٔ نامعتبر حذف، سالم ماند');
  ok(s.preview.fontScale === 1.25, 'fontScale clamp شد');
  ok(s.preview.showCode === false, 'نوع نادرست showCode → پیش‌فرض false');
  ok(s.preview.promo === 'سلام', 'پرومو trim شد');
  ok(r1.state.products[0].code === 'C1', 'کد کالا cleanText شد');
}
{
  /* اسکیمای v3+2.1.3 — themeConfig فقط استثناهای per-theme (bg.zoom/fit/x/y):
     مسیرهای اشتراکی حذف می‌شوند (جایشان لایهٔ اندازه است) و استثناها پاک‌سازی می‌شوند */
  const rt = V.validateState({
    company: { name: 'ت' },
    settings: {
      template: 'nowruz', format: 'a4p',
      themeConfig: {
        nowruz: {
          a4p: {
            bg: { opacity: 2.5, zoom: 0.2, evil: 1 },
            surface: { fill: 'javascript:alert(1)', fillAlpha: -2 },
            fonts: { family: 'hack-font', title: 99 },
          },
          a9: { bg: { zoom: 1.5 } },   /* قالب‌بندی ناشناخته → حذف */
        },
        '../evil': { a4p: { bg: { zoom: 1.5 } } },   /* شناسهٔ ناامن → حذف */
      },
    },
    products: [{ name: 'P' }],
  });
  ok(rt.ok, 'state با themeConfig معتبر');
  const tc = rt.state.settings.themeConfig;
  ok(Object.keys(tc).length === 1 && tc.nowruz, 'فقط تم شناخته‌شده ماند');
  const slot = tc.nowruz.a4p;
  ok(slot.bg.zoom === 1, 'بزرگ‌نمایی زیر محدوده → ۱ (گیراندن استثنا)');
  ok(slot.bg.opacity === undefined, '(2.1.3) مسیر اشتراکی bg.opacity از themeConfig حذف — جای آن لایهٔ اندازه است');
  ok(slot.bg.evil === undefined, 'کلید ناشناخته bg حذف');
  ok(slot.surface === undefined, '(2.1.3) گروه اشتراکی surface از themeConfig حذف');
  ok(slot.fonts === undefined, '(2.1.3) گروه اشتراکی fonts از themeConfig حذف');
  ok(!tc.nowruz.a9, 'قالب‌بندی ناشناخته حذف');
}

console.log('\n== ۱۲.۵) لایهٔ اشتراکی بر اساس اندازهٔ خروجی (2.1.3 §۲) ==');
{
  ThemeShared.mode = 'engine'; /* (۳.۰) تنها حالت — سرور */
  ThemeShared._st.layers = {};
  ok(Cfg.isSharedPath('fonts.lh') && Cfg.isSharedPath('surface.fill') && Cfg.isSharedPath('region'), 'مسیرهای اشتراکی شناسایی شدند');
  ok(Cfg.isExceptionPath('bg.zoom') && Cfg.isExceptionPath('bg.x'), 'مسیرهای استثنا شناسایی شدند');
  /* نوشتن در لایهٔ a4p — کلید = اندازهٔ رندر خروجی */
  ThemeShared.setPath('a4p', 'fonts.lh', 1.9);
  ThemeShared.setPath('a4p', 'surface.fill', '#123456');
  ok(ThemeShared.sizeKeyOf('a4p') === '2480x3508', 'اندازهٔ a4p = ۲۴۸۰×۳۵۰۸');
  ok(ThemeShared.layerFor('a4p').fonts.lh === 1.9, 'نوشتن در لایهٔ اندازه');
  ok(!ThemeShared.layerFor('a4l'), 'اندازهٔ دیگر مستقل — بدون لایه');
  /* ادغام سه‌لایه: L1 تم ⊕ L2 اندازه ⊕ L3 استثنای تم */
  const st = { settings: { template: 'nowruz', format: 'a4p', themeConfig: {
    nowruz: { a4p: { bg: { zoom: 2 } } },
  } } };
  const effNowruz = Cfg.effective(st, 'nowruz', 'a4p');
  ok(effNowruz.fonts.lh === 1.9 && effNowruz.surface.fill === '#123456', 'L2 اشتراکی روی پیش‌فرض تم اعمال شد');
  ok(effNowruz.bg.zoom === 2, 'L3 استثنای همین تم روی L2 اولویت دارد');
  /* اشتراک بین تم‌های هم‌اندازه — تم دیگر همان تنظیم اشتراکی را می‌گیرد */
  const effSpring = Cfg.effective(st, 'spring', 'a4p');
  ok(effSpring.fonts.lh === 1.9, '(§۲) تم هم‌اندازهٔ دیگر همان L2 را می‌گیرد');
  ok(effSpring.bg.zoom === 1, 'استثنای per-theme به تم دیگر نشت نمی‌کند');
  /* اندازهٔ مستقل: a4l لایهٔ خودش را دارد */
  const effA4l = Cfg.effective(st, 'nowruz', 'a4l');
  ok(effA4l.fonts.lh !== 1.9, 'اندازهٔ دیگر مستقل است');
  /* بازگردانی لایه */
  ThemeShared.resetLayer('a4p');
  ok(!ThemeShared.layerFor('a4p') || !ThemeShared.layerFor('a4p').fonts, 'بازگردانی لایه؛ تم‌ها به پیش‌فرض برمی‌گردند');
  ok(Cfg.effective(st, 'spring', 'a4p').fonts.lh === Cfg.effective({ settings: { themeConfig: {} } }, 'spring', 'a4p').fonts.lh, 'پس از بازگردانی، دو تم هم‌اندازه دوباره هم‌سان‌اند');
  /* (۳.۰) مهاجرت themeConfig قدیمی Build مستقل حذف شد — Build مستقل منسوخ
     است؛ مهاجرت legacy themes در سمت سرور (extractLegacyLayers در
     POST /api/migrate) انجام می‌شود و تست Go آن را پوشش می‌دهد. */
}
{
  const r2 = V.validateState({
    company: { name: 'ت' }, settings: { mobile: true },
    products: [{ name: 'P' }],
  });
  ok(r2.state.settings.format === 'mobile' && r2.state.settings.mobile === true,
    'مهاجرت: state قدیمی mobile=true → format=mobile');
  const r3 = V.validateState({
    company: { name: 'ت' }, settings: { mobile: false }, products: [{ name: 'P' }],
  });
  ok(r3.state.settings.format === 'a4p' && r3.state.settings.mobile === false, 'mobile=false → a4p');
  const r4 = V.validateState({
    company: { name: 'ت' }, settings: { format: 'a4l' }, products: [{ name: 'P' }],
  });
  ok(r4.state.settings.format === 'a4l' && r4.state.settings.mobile === false, 'format=a4l → mirror موبایل خاموش');
  ok(V.validateState({ company: { name: 'x' }, settings: {}, products: [] }).state.settings.preview.showBrand === true,
    'پیش‌فرض‌های preview امن');
  /* v1.4.0: دو فرمت موبایل مستقل — state ذخیره‌شده بدون تغییر بازیابی می‌شود */
  const rm95 = V.validateState({
    company: { name: 'ت' }, settings: { template: 'yalda-night', format: 'mobile95' },
    products: [{ name: 'P' }],
  });
  ok(rm95.state.settings.format === 'mobile95' && rm95.state.settings.mobile === true,
    'format=mobile95 حفظ شد + mirror روشن');
  const rm16 = V.validateState({
    company: { name: 'ت' }, settings: { template: 'yalda-night', format: 'mobile' },
    products: [{ name: 'P' }],
  });
  ok(rm16.state.settings.format === 'mobile' && rm16.state.settings.mobile === true,
    'format=mobile (9:16) حفظ شد + mirror روشن');
  ok(rm95.state.settings.template === 'yalda-night' && rm16.state.settings.template === 'yalda-night',
    'تم ذخیره‌شدهٔ هر لیست بدون تغییر ماند (هر دو فرمت)');
}

/* ================= ۱۳) فصل شمسی + تم پیش‌فرض فصلی (v1.4.0 — Section ۷) ================= */
console.log('\n== ۱۳) فصل شمسی و تم پیش‌فرض فصلی ==');
{
  /* تاریخ‌های مرجع از بخش ۱ (تبدیل‌های راستی‌آزمایی‌شده) */
  eq(U.jalaliSeason(new Date(2025, 2, 21, 12)), 'spring', '۱ فروردین ۱۴۰۴ → بهار');
  eq(U.jalaliSeason(new Date(2025, 5, 21, 12)), 'spring', '۳۱ خرداد ۱۴۰۴ (روز آخر بهار) → بهار');
  eq(U.jalaliSeason(new Date(2026, 6, 2, 12)), 'summer', '۱۱ تیر ۱۴۰۵ → تابستان');
  eq(U.jalaliSeason(new Date(2025, 8, 23, 12)), 'autumn', '۱ مهر ۱۴۰۴ → پاییز');
  eq(U.jalaliSeason(new Date(2026, 11, 12, 12)), 'autumn', '۲۱ آذر ۱۴۰۵ (روز آخر پاییز) → پاییز');
  eq(U.jalaliSeason(new Date(2025, 11, 22, 12)), 'winter', '۱ دی ۱۴۰۴ → زمستان');
  /* نگاشت فصل → تم */
  eq(U.SEASON_THEMES[U.jalaliSeason(new Date(2025, 2, 21, 12))], 'spring', 'بهار → تم بهار');
  eq(U.SEASON_THEMES[U.jalaliSeason(new Date(2025, 11, 22, 12))], 'winter', 'زمستان → تم زمستان');
  /* seasonalTemplateId: با رجیستری کامل = تم فصل؛ بدون رجیستری = همان شناسه؛
     رجیستری خالی → نوروز (سقوط امن) */
  ok(T.get(U.seasonalTemplateId(T.get)) != null, 'تم فصل جاری در رجیستری موجود است');
  eq(U.seasonalTemplateId(null), U.SEASON_THEMES[U.jalaliSeason()], 'بدون رجیستری → شناسهٔ فصل جاری');
  eq(U.seasonalTemplateId(() => null), 'nowruz', 'رجیستری بدون تم فصل → نوروز');
  ok(T.get(T.defaultId()) != null, 'defaultId (فصلی) همیشه تم واقعی برمی‌گرداند');
}

/* ================= ۱۴) ناوبری صفحات — حداکثر ۲۰ شماره (v1.4.0 — Section ۳) ================= */
console.log('\n== ۱۴) پنجرهٔ ناوبری صفحات (حداکثر ۲۰ شماره) ==');
{
  const W = U.pageWindowState;
  eq(U.PAGENAV_MAX, 20, 'سقف نمایش = ۲۰');
  ok(W(1, 1, 1).single && W(1, 1, 1).start === 1 && W(1, 1, 1).end === 1, '۱ صفحه: تک، بدون بازه');
  ok(W(20, 1, 1).single && W(20, 1, 1).end === 20 && !W(20, 1, 1).nextRange, '۲۰ صفحه: تک‌بازهٔ کامل ۱..۲۰');
  ok(!W(21, 1, 1).single && W(21, 1, 1).end === 20 && W(21, 1, 1).nextRange, '۲۱ صفحه: بازهٔ اول ۱..۲۰ + بعدی موجود');
  ok(W(21, 21, 1).start === 21 && W(21, 21, 1).end === 21 && W(21, 21, 1).prevRange,
    '۲۱ صفحه، فعال=۲۱: بازهٔ ۲۱..۲۱ + قبلی موجود');
  ok(W(40, 40, 1).start === 21 && W(40, 40, 1).end === 40, '۴۰ صفحه، فعال=۴۰: بازهٔ دوم ۲۱..۴۰');
  ok(W(41, 41, 1).start === 41 && W(41, 41, 1).end === 41 && W(41, 41, 1).prevRange,
    '۴۱ صفحه: بازهٔ سوم تک‌صفحه‌ای ۴۱');
  ok(W(100, 100, 1).start === 81 && W(100, 100, 1).end === 100, '۱۰۰ صفحه، فعال=۱۰۰: بازهٔ ۸۱..۱۰۰');
  ok(W(100, 1, 1).first === true && W(100, 100, 1).last === true, 'اول/آخر درست گزارش شد');
  /* جابه‌جایی بازه با حفظ شمارهٔ فعال (keepWindow) */
  const k1 = W(45, 25, 21, true);
  ok(k1.start === 21 && k1.activeInside, 'فعال=۲۵ داخل بازهٔ ۲۱..۴۰');
  const k2 = W(45, 25, 1, true);
  ok(k2.start === 1 && k2.end === 20 && !k2.activeInside && k2.active === 25,
    'بازهٔ قبلی (۱..۲۰) ولی شمارهٔ فعال ۲۵ حفظ شد');
  const k3 = W(45, 25, 41, true);
  ok(k3.start === 26 && k3.end === 45 && !k3.activeInside && k3.active === 25,
    'بازهٔ بعدی (۲۶..۴۵) ولی شمارهٔ فعال ۲۵ حفظ شد');
  /* بدون keepWindow: بازه خودش به بلوک فعال برمی‌گردد (گذر از مرز با pgPrev/pgNext) */
  ok(W(45, 25, 1, false).start === 21, 'بدون keepWindow: فعال=۲۵ → بازهٔ ۲۱..۴۰');
  ok(W(45, 20, 21, false).start === 1, 'عبور از مرز (۲۱→۲۰) → بازه به ۱..۲۰ به‌روز شد');
  /* تعداد واقعی صفحات محدود نمی‌شود — تابع فقط نمای کنترل است */
  ok(W(300, 300, 281).end === 300 && W(300, 300, 281).prevRange, '۳۰۰ صفحه هم تا آخر قابل ناوبری است');
}


/* ================= ۱۵) جلد/تاریخ/شماره صفحه/پاصفحه (3.2.0) ================= */
console.log('\n== ۱۵) جلد، تاریخ صفحات بعد، شمارهٔ صفحه و پاصفحه ==');
{
  const pv = V.validateState({ company: { name: 'ت' }, products: [], settings: { preview: {
    showCover: true, showPageNumbers: false, showDatePages: true, coverLayout: 'split',
    coverTitle: '  جلد زمستانی  ', coverImage: 'data:text/html,bad',
  } } }).state.settings.preview;
  ok(pv.showCover === true && pv.showPageNumbers === false && pv.showDatePages === true,
    'تنظیمات جلد/تاریخ/شمارهٔ صفحه ذخیره و بازیابی شد');
  eq(pv.coverLayout, 'split', 'چیدمان جلد معتبر حفظ شد');
  eq(pv.coverTitle, 'جلد زمستانی', 'عنوان جلد پاک‌سازی شد');
  eq(pv.coverImage, '', 'تصویر جلد نامعتبر حذف شد');
  const oldPv = V.validateState({ company: {}, products: [] }).state.settings.preview;
  ok(oldPv.showCover === false && oldPv.showDatePages === false && oldPv.showPageNumbers === true,
    'سازگاری: اسناد قدیمی بدون جلد/تاریخ تکراری و با شمارهٔ صفحه');

  const fcfg = LGThemeCfg.effective({ settings: {} }, 'nowruz', 'a4l');
  const fd = T.DEFAULT_REGIONS.a4l.footer;
  ok(fcfg.footer && fcfg.footer.x === fd.x && fcfg.footer.y === fd.y && fcfg.footer.lh === 1.55,
    'پاصفحهٔ قدیمی = موقعیت پیش‌فرض قالب');
  LGThemeShared.setPath('a4l', 'footer', { x: 0.1, y: 0.9, w: 0.8, h: 0.07, lh: 2.1, gap: 0.8 });
  const moved = LGThemeCfg.effective({ settings: {} }, 'nowruz', 'a4l').footer;
  ok(moved.x === 0.1 && moved.y === 0.9 && moved.w === 0.8 && moved.h === 0.07,
    'مختصات پاصفحه در لایهٔ اندازه ذخیره شد');
  ok(moved.lh === 2.1 && moved.gap === 0.8, 'ارتفاع و فاصلهٔ خطوط پاصفحه مستقل اعمال شد');
  LGThemeShared.removePath('a4l', 'footer');
  ok(LGThemeCfg.effective({ settings: {} }, 'nowruz', 'a4l').footer.x === fd.x,
    'بازگردانی جایگاه پاصفحه');
  LGThemeShared.setPath('a4l', 'footer', { x: 0.9, y: 0.95, w: 0.9, h: 0.1 });
  const guarded = LGThemeCfg.effective({ settings: {} }, 'nowruz', 'a4l').footer;
  ok(guarded.x + guarded.w <= 0.991 && guarded.y + guarded.h <= 0.996,
    'پاصفحه با اسلایدرها بیرون صفحه نمی‌رود');
  LGThemeShared.removePath('a4l', 'footer');

  ok(LGThemeCfg.FONTS.some(f => f.id === 'iransans'),
    'ایران‌سنس در فهرست فونت‌های قابل انتخاب است');
  ok(LGThemeCfg.fontStack('iransans').includes('IRANSans'), 'پشتهٔ ایران‌سنس با جایگزین امن');
  LGThemeShared.setPath('a4l', 'fonts.family', 'iransans');
  eq(LGThemeCfg.effective({ settings: {} }, 'nowruz', 'a4l').fonts.family, 'iransans',
    'انتخاب ایران‌سنس در پیکربندی مؤثر اعمال شد');
  LGThemeShared.removePath('a4l', 'fonts.family');
}

console.log('\n======== نتیجهٔ تست واحد: ' + pass + ' PASS / ' + fail + ' FAIL ========');
process.exit(fail > 0 ? 1 : 0);
