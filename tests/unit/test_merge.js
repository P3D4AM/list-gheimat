/* تست واحد منطق ادغام سه‌طرفهٔ multiuser.js (مأموریت ۳.۱)
   اجرا: node tests/unit/test_merge.js */
'use strict';
const fs = require('fs');
const os = require('os');
const path = require('path');

const src = fs.readFileSync(path.join(__dirname, '../../src/app/modules/multiuser.js'), 'utf8');
/* استخراج توابع خالص ادغام (بدون DOM) */
function grab(name) {
  const start = src.indexOf('function ' + name + '(');
  if (start < 0) throw new Error('not found: ' + name);
  let i = src.indexOf('{', start), depth = 0, end = i;
  for (; i < src.length; i++) {
    if (src[i] === '{') depth++;
    else if (src[i] === '}') { depth--; if (depth === 0) { end = i; break; } }
  }
  return src.slice(start, end + 1);
}
const mod = new Function(
  grab('sameJSON') + grab('mergeRecords') + grab('mergeFields') + grab('buildMergedState') +
  'return { sameJSON, mergeRecords, mergeFields, buildMergedState };'
)();
const M = { sameJSON: mod.sameJSON, merge: mod.buildMergedState };

let pass = 0, fail = 0;
function ok(cond, name) {
  if (cond) { pass++; }
  else { fail++; console.error('FAIL:', name); }
}

const base = {
  v: 3,
  company: { name: 'شرکت الف', phone: '021', address: 'تهران' },
  settings: { currency: 'toman', template: 'nowruz' },
  categories: [
    { id: 'c1', name: 'دسته ۱' },
    { id: 'c2', name: 'دسته ۲' },
  ],
  products: [
    { id: 'p1', name: 'محصول ۱', price: 100, photo: '' },
    { id: 'p2', name: 'محصول ۲', price: 200, photo: '' },
    { id: 'p3', name: 'محصول ۳', price: 300, photo: '' },
  ],
  meta: {},
};

/* سناریو ۱: تغییرات موازی بدون هم‌پوشانی → ادغام خودکار کامل، بدون تعارض */
{
  const mine = JSON.parse(JSON.stringify(base));
  const theirs = JSON.parse(JSON.stringify(base));
  mine.products[0].price = 150;          /* من: قیمت p1 */
  theirs.products[1].price = 250;       /* او: قیمت p2 */
  mine.company.phone = '0912';          /* من: تلفن */
  theirs.company.address = 'شیراز';     /* او: آدرس */
  mine.products.push({ id: 'p9', name: 'جدید من', price: 10, photo: '' });
  theirs.products.push({ id: 'p8', name: 'جدید او', price: 20, photo: '' });

  const r = M.merge(base, mine, theirs, {});
  ok(r.conflicts.length === 0, 'S1: بدون تعارض');
  const p = {}; r.merged.products.forEach((x) => { p[x.id] = x; });
  ok(p.p1.price === 150 && p.p2.price === 250, 'S1: قیمت‌های موازی هر دو اعمال شد');
  ok(p.p3 && p.p3.price === 300, 'S1: رکورد دست‌نخورده حفظ شد');
  ok(p.p9 && p.p8, 'S1: افزودنی‌های هر دو طرف حفظ شد');
  ok(r.merged.company.phone === '0912' && r.merged.company.address === 'شیراز', 'S1: فیلدهای موازی شرکت');
  ok(r.merged.products.length === 5, 'S1: تعداد محصولات ادغام = ۵');
}

/* سناریو ۲: هر دو همان فیلد را متفاوت تغییر داده‌اند → تعارض واقعی */
{
  const mine = JSON.parse(JSON.stringify(base));
  const theirs = JSON.parse(JSON.stringify(base));
  mine.products[0].price = 111;
  theirs.products[0].price = 222;

  const rDefault = M.merge(base, mine, theirs, {});
  ok(rDefault.conflicts.length === 1 && rDefault.conflicts[0].id === 'p1', 'S2: تعارض p1 شناسایی شد');
  ok(rDefault.merged.products.find((p) => p.id === 'p1') && rDefault.merged.products.find((p) => p.id === 'p1').price === 111,
    'S2: پیش‌فرض مطمئن = نسخهٔ من حفظ می‌شود (بازنویسی مخفیانه ندارد و خودکار انتخاب همکار نمی‌کند)');

  const rMine = M.merge(base, mine, theirs, { 'محصول': 'mine' });
  ok(rMine.merged.products.find((p) => p.id === 'p1').price === 111, 'S2: انتخاب «نسخهٔ من» اعمال شد');

  const rTheirs = M.merge(base, mine, theirs, { 'محصول': 'theirs' });
  ok(rTheirs.merged.products.find((p) => p.id === 'p1').price === 222, 'S2: انتخاب «نسخهٔ همکار» اعمال شد');
}

/* سناریو ۳: تغییر قیمت بدون تغییر تعداد رکوردها — ردیف‌های سناریوی ۳.۴ مأموریت */
{
  const mine = JSON.parse(JSON.stringify(base));
  const theirs = JSON.parse(JSON.stringify(base));
  mine.products[2].price = 999; /* فقط مقدار عوض شده؛ تعداد ثابت */
  const r = M.merge(base, mine, theirs, {});
  ok(r.conflicts.length === 0, 'S3: بدون تعارض');
  ok(r.merged.products.find((p) => p.id === 'p3').price === 999, 'S3: تغییر مقداری من اعمال شد');
}

/* سناریو ۴: حذف در برابر ویرایش → تعارض؛ حذف در برابر بدون تغییر → حذف */
{
  const mine = JSON.parse(JSON.stringify(base));
  const theirs = JSON.parse(JSON.stringify(base));
  mine.products = mine.products.filter((p) => p.id !== 'p2'); /* حذف p2 */
  mine.categories = mine.categories.filter((c) => c.id !== 'c2'); /* حذف c2 */
  theirs.products[0].price = 777;   /* او p1 را ویرایش کرد */

  const r = M.merge(base, mine, theirs, {});
  ok(!r.merged.products.some((p) => p.id === 'p2'), 'S4: حذف بدون تغییرِ طرف مقابل → حذف');
  ok(!r.merged.categories.some((c) => c.id === 'c2'), 'S4: حذف دسته بدون تغییر طرف مقابل → حذف');
  ok(r.merged.products.find((p) => p.id === 'p1') && r.merged.products.find((p) => p.id === 'p1').price === 777,
    'S4: ویرایش همکار (بدون تغییر من) → اعمال شد');
}

/* سناریو ۵: تعارض شرکت/تنظیمات + انتخاب بخش */
{
  const mine = JSON.parse(JSON.stringify(base));
  const theirs = JSON.parse(JSON.stringify(base));
  mine.company.name = 'شرکت من';
  theirs.company.name = 'شرکت او';
  mine.settings.currency = 'usd';
  const r = M.merge(base, mine, theirs, {});
  ok(r.conflicts.some((c) => c.section === 'اطلاعات شرکت'), 'S5: تعارض شرکت');
  const r2 = M.merge(base, mine, theirs, { 'اطلاعات شرکت': 'theirs' });
  ok(r2.merged.company.name === 'شرکت او', 'S5: انتخاب نسخهٔ همکار برای شرکت');
  ok(r2.merged.company.phone === '021', 'S5: فیلدهای بدون تعارض حفظ شدند');
  const r3 = M.merge(base, mine, theirs, { 'اطلاعات شرکت': 'mine' });
  ok(r3.merged.company.name === 'شرکت من', 'S5: انتخاب نسخهٔ من برای شرکت');
}

/* سناریو ۶: هر دو یک مقدار → یک نسخه (بدون تعارض) */
{
  const mine = JSON.parse(JSON.stringify(base));
  const theirs = JSON.parse(JSON.stringify(base));
  mine.products[0].price = 500;
  theirs.products[0].price = 500;
  const r = M.merge(base, mine, theirs, {});
  ok(r.conflicts.length === 0, 'S6: تغییر هم‌ارزش = بدون تعارض');
  ok(r.merged.products.find((p) => p.id === 'p1').price === 500, 'S6: مقدار مشترک');
}

console.log(`\nmerge tests: ${pass} PASS, ${fail} FAIL`);
process.exit(fail ? 1 : 0);
