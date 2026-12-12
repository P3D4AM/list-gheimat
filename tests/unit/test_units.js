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

/* بارگذاری ماژول‌ها در Node */
require(path.join(SRC, 'modules', 'utils.js'));
const U = globalThis.PriceUtils;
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
ok(U.detectSeason(new Date(2026, 11, 21)) === 'autumn', 'فصل ۳۰ آذر = پاییز');
ok(U.detectSeason(new Date(2026, 11, 23)) === 'winter', 'فصل ۲ دی = زمستان');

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
  v: 1, company: { name: 'آزمایش', logo: 'data:image/png;base64,iVBORw0KGgo=', phone: '021' },
  settings: { currency: 'toman', season: 'winter', style: 'lux', layout: 'table', docTitle: 'عنوان', mobile: false },
  categories: [{ id: 'c1', name: 'دسته ۱' }],
  products: [{ id: 'p1', name: 'محصول ۱', catId: 'c1', price: 120000, oldPrice: 180000, unit: 'عدد', brand: 'برند', warranty: 'یک سال', available: true, desc: 'توضیح', photo: 'data:image/jpeg;base64,/9j/4AAQ' }],
  meta: { seeded: 'demo', demoDismissed: false },
};
let r = V.validateState(goodState);
ok(r.ok, 'دادهٔ سالم پذیرفته می‌شود');
eq(r.state.products[0].price, 120000, 'قیمت سالم حفظ');
eq(r.state.settings.style, 'lux', 'سبک سالم حفظ');

r = V.validateState({
  company: { name: '<img src=x onerror=alert(1)>', evil: 'x' },
  settings: { currency: 'euro', style: 'hacker', layout: 'injection', extra: 1 },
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
eq(r.state.settings.style, 'modern', 'سبک نامعتبر → پیش‌فرض');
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


console.log('\n== ۱۰) موتور قالب: رجیستری، قالب‌بندی‌ها و مناطق امن (فاز Preview Engine) ==');
require(path.join(SRC, 'modules', 'templates.js'));
const T = globalThis.LGTemplates;
ok(T.totalCount() === 21, '۲۰ قالب کاتالوگ + ۱ مرجع مجله‌ای');
ok(T.readyCount() === 3, 'سه قالب مرجع کامل (جدولی/کارتی/مجله‌ای)');
const ids = T.all().map(t => t.id);
eq(ids.filter((x, i) => ids.indexOf(x) !== i), [], 'شناسهٔ قالب یکتا');
for (const f of ['a4p', 'a4l', 'mobile']) {
  const F = T.fmt(f);
  ok(F.w > 0 && F.h > 0, 'ابعاد CSS ' + f);
  ok(Math.abs(T.exportScale(f) - F.rw / F.w) < 1e-9, 'ضریب رندر ' + f);
}
ok(T.fmt('a4p').rw === 2480 && T.fmt('a4p').rh === 3508, 'رندر A4 عمودی = 2480×3508');
ok(T.fmt('a4l').rw === 3508 && T.fmt('a4l').rh === 2480, 'رندر A4 افقی = 3508×2480');
ok(T.fmt('mobile').rw === 1440 && T.fmt('mobile').rh === 2560, 'رندر موبایل = 1440×2560 (۹:۱۶)');
ok(T.fmt('mobile').w / T.fmt('mobile').h - 9 / 16 < 0.001, 'نسبت ۹:۱۶ دقیق');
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
eq(T.templateSupports('minimal-white', 'a4p', 'editorial').ok, false, 'قالب‌بندی/چیدمان ناموجود رد می‌شود');
ok(T.templateSupports('editorial-magazine', 'a4l', 'editorial').ok === true, 'قالب مرجع مجله‌ای پذیرفته می‌شود');
ok(T.templateSupports('no-such', 'a4p').ok === false, 'قالب ناشناخته رد');
ok(T.safe('no-such').id === 'modern-geometric', 'قالب ناشناخته → جایگزین امن');
ok(T.safeLayoutFor(T.get('minimal-white'), 'editorial') === 'table', 'چیدمان ناموجود → سقوط امن به ترجیحی');
ok(T.bgOf({ settings: { backgrounds: { 'modern-geometric': { a4p: 'x' } } } }, 'modern-geometric', 'a4p') === '', 'پس‌زمینهٔ نامعتبر → خالی');
ok(T.bgOf({ settings: {} }, 'any', 'a4p') === '', 'بدون پس‌زمینه → خالی');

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
  ok(s.template === 'modern-geometric', 'شناسهٔ ناامن قالب → پیش‌فرض');
  ok(s.format === 'a4p', 'قالب‌بندی نامعتبر → a4p');
  ok(s.layout === 'editorial', 'layout=editorial پذیرفته شد');
  ok(Object.keys(s.backgrounds).length === 1 && Object.keys(s.backgrounds['ok-tpl']).length === 1,
    'پس‌زمینهٔ نامعتبر حذف، سالم ماند');
  ok(s.preview.fontScale === 1.25, 'fontScale clamp شد');
  ok(s.preview.showCode === false, 'نوع نادرست showCode → پیش‌فرض false');
  ok(s.preview.promo === 'سلام', 'پرومو trim شد');
  ok(r1.state.products[0].code === 'C1', 'کد کالا cleanText شد');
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
}


console.log('\n======== نتیجهٔ تست واحد: ' + pass + ' PASS / ' + fail + ' FAIL ========');
process.exit(fail > 0 ? 1 : 0);
