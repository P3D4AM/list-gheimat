/* ------------------------------------------------------------------
 * UI — تب‌ها، فرم‌ها، مدیریت دسته‌ها و محصولات، پیش‌نمایش
 * ------------------------------------------------------------------ */
'use strict';
var VAL = window.PriceValidate;

/* ---------- کمکی ---------- */
function $(id) { return document.getElementById(id); }
function q(sel, root) { return (root || document).querySelector(sel); }
function qa(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }

/* ---------- تب‌ها ---------- */
function switchTab(name) {
  /* (2.1.1 فاز ۱) دفاع در عمق: تب بدون مجوز نمایش — حتی با دست‌کاری DOM —
     باز نمی‌شود؛ مرجع نهایی همچنان Backend است و محتوای API هر تب جداگانه
     مجوز خودش را می‌خواهد. */
  if (window.LG_AUTH && window.LG_AUTH.tabAllowed && !window.LG_AUTH.tabAllowed(name)) {
    name = canTabDefault();
  }
  qa('.tab-btn').forEach(function (b) { b.classList.toggle('active', b.dataset.tab === name); });
  qa('.panel').forEach(function (p) { p.classList.toggle('active', p.id === 'tab-' + name); });
  document.body.classList.toggle('show-doc', name === 'preview');
  if (name === 'preview') { renderDoc(); }
  /* چندکاربره: محتوای تب مدیریت هنگام اولین ورود ساخته می‌شود */
  if (name === 'admin' && window.LG_AUTH) { LG_AUTH.mountAdminPanel(); }
}

/* اولین تب مجاز این کاربر — پنهان‌سازی فقط UX است؛ اعمال مجوز سمت سرور است */
function canTabDefault() {
  var order = ['company', 'cats', 'products', 'preview'];
  if (window.LG_AUTH) {
    for (var i = 0; i < order.length; i++) {
      var btn = document.querySelector('.tab-btn[data-tab="' + order[i] + '"]');
      if (!btn || !btn.hidden) return order[i];
    }
    var adm = document.querySelector('.tab-btn[data-tab="admin"]');
    if (adm && !adm.hidden) return 'admin';
  }
  return 'company';
}

/* ---------- نوار دادهٔ نمونه ---------- */
function renderDemoBar() {
  var bar = $('demoBar');
  var show = state.meta.seeded === 'demo' && !state.meta.demoDismissed;
  bar.style.display = show ? 'flex' : 'none';
}

/* ---------- کارت «داده‌های نمونه» در تنظیمات ---------- */
function renderDemoManage() {
  var box = $('demoStatus');
  if (!box) return;
  var nP = state.products.length, nC = state.categories.length;
  var isDemo = state.meta.seeded === 'demo';
  var chip;
  if (isDemo) chip = '<span class="st-chip demo">' + icon('sparkle', 13) + 'دادهٔ نمونهٔ فعال</span>';
  else if (nP || nC) chip = '<span class="st-chip user">' + icon('check', 13) + 'داده‌های خودتان</span>';
  else chip = '<span class="st-chip none">' + icon('info', 13) + 'بدون داده</span>';
  box.innerHTML = chip +
    '<span>' + U.faDigits(nP) + ' محصول و ' + U.faDigits(nC) + ' دسته‌بندی' +
    (isDemo ? ' — نمونهٔ حوزهٔ تجهیزات پزشکی زیبایی' : '') + '</span>';
}

/* ---------- فرم شرکت ---------- */
var COMPANY_FIELDS = ['name', 'logo', 'tagline', 'phone', 'mobile', 'email', 'website', 'instagram', 'telegram', 'address'];
var FIELD_TITLES = {
  logo: 'لوگوی شرکت', name: 'نام شرکت', tagline: 'زمینهٔ فعالیت / شعار', phone: 'تلفن ثابت', mobile: 'تلفن همراه',
  email: 'ایمیل', website: 'وب‌سایت', instagram: 'اینستاگرام', telegram: 'تلگرام', address: 'آدرس (اختیاری)',
};
function renderCompanyForm() {
  var c = state.company;
  COMPANY_FIELDS.forEach(function (f) {
    if (f !== 'logo') {
      var el = $('f-' + f);
      if (el && document.activeElement !== el) el.value = c[f] || '';
    }
  });
  var box = $('logoBox');
  /* درج لوگو با DOM API (تنظیم property — خروج از صفت ممکن نیست) */
  box.textContent = '';
  if (c.logo && VAL.isImage(c.logo)) {
    var im = document.createElement('img');
    im.src = c.logo;
    im.alt = '';
    box.appendChild(im);
    box.classList.add('has-logo');
  } else {
    var ph = document.createElement('div');
    ph.className = 'ph';
    ph.innerHTML = icon('image', 26) + '<span>کلیک یا رها کردن فایل</span>';
    box.appendChild(ph);
    box.classList.remove('has-logo');
  }
  /* رفع باگ: دکمهٔ انتخاب همیشه در دسترس باشد؛ فقط حذف مشروط است */
  $('logoActions').style.display = 'flex';
  $('logoPick').style.display = 'inline-flex';
  $('logoRemove').style.display = c.logo ? 'inline-flex' : 'none';
  $('f-currency').value = state.settings.currency;
  $('f-docTitle').value = state.settings.docTitle;
  renderDemoBar();
}
function bindCompanyForm() {
  COMPANY_FIELDS.forEach(function (f) {
    if (f === 'logo') return;
    var el = $('f-' + f);
    el.addEventListener('input', function () {
      state.company[f] = el.value.trim();
      persist(); scheduleDocRender();
    });
  });
  $('f-currency').addEventListener('change', function () {
    state.settings.currency = this.value; persist(); renderAll();
  });
  $('f-docTitle').addEventListener('input', function () {
    state.settings.docTitle = this.value; persist(); scheduleDocRender();
  });

  /* آپلود لوگو — همیشه از طریق دکمه، کلیک روی کادر یا کشیدن و رها کردن */
  async function acceptLogo(file) {
    if (!file) return;
    var isImg = /^image\//.test(file.type) || /\.svg$/i.test(file.name || '');
    if (!isImg) { toast('فقط فایل تصویری (PNG، JPG یا SVG)', 'err'); return; }
    try {
      state.company.logo = await processImage(file, { maxDim: 420, quality: 0.88, keepPng: true });
      persist(); renderCompanyForm(); scheduleDocRender();
      toast('لوگو ذخیره شد');
    } catch (e) {
      console.error(e);
      toast('خواندن لوگو ناموفق بود؛ فرمت دیگری (PNG/JPG) را امتحان کنید', 'err', 5000);
    }
  }
  $('logoFile').addEventListener('change', function () {
    var file = this.files[0]; this.value = '';
    acceptLogo(file);
  });
  $('logoPick').addEventListener('click', function () { $('logoFile').click(); });
  $('logoBox').addEventListener('click', function () { $('logoFile').click(); });
  ['dragenter', 'dragover'].forEach(function (ev) {
    $('logoBox').addEventListener(ev, function (e) { e.preventDefault(); e.stopPropagation(); this.classList.add('drag'); });
  });
  ['dragleave', 'drop'].forEach(function (ev) {
    $('logoBox').addEventListener(ev, function (e) { e.preventDefault(); e.stopPropagation(); this.classList.remove('drag'); });
  });
  $('logoBox').addEventListener('drop', function (e) {
    acceptLogo(e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0]);
  });
  $('logoRemove').addEventListener('click', function () {
    state.company.logo = ''; persist(); renderCompanyForm(); scheduleDocRender();
  });
}

/* ---------- دسته‌ها ---------- */
function renderCats() {
  var list = $('catList');
  list.innerHTML = '';
  if (!state.categories.length) {
    list.innerHTML = '<div class="empty-note">هنوز دسته‌ای نساخته‌اید. با فرم بالا اولین دسته را اضافه کنید (مثلاً «نوشیدنی‌ها»).</div>';
  }
  state.categories.forEach(function (c, i) {
    var count = state.products.filter(function (p) { return p.catId === c.id; }).length;
    var row = document.createElement('div');
    row.className = 'cat-row';
    row.innerHTML =
      '<span class="name">' + esc(c.name) + '</span>' +
      '<span class="count">' + count + ' محصول</span>' +
      '<span class="grow"></span>';
    var actions = document.createElement('div');
    actions.style.display = 'flex';
    actions.style.gap = '2px';
    /* (2.1.2 PHASE 5) دکمه‌های پویای هر ردیف فقط با مجوز مستقل ساخته می‌شوند —
       حذفِ واقعی در رندر اولیه و هر رندر مجدد (renderAll) یکسان است */
    var _auth = window.LG_AUTH;
    [['up', 'بالا', i === 0, 'categories.update'], ['down', 'پایین', i === state.categories.length - 1, 'categories.update'], ['edit', 'ویرایش نام', false, 'categories.update'], ['trash', 'حذف', false, 'categories.delete']].forEach(function (b) {
      if (_auth && !_auth.can(b[3])) return; /* بدون مجوز → عنصر اصلاً ساخته نمی‌شود */
      var btn = document.createElement('button');
      btn.className = 'btn-icon'; btn.title = b[1]; btn.disabled = b[2];
      btn.innerHTML = icon(b[0], 15);
      btn.onclick = function () { catAction(b[0], c); };
      actions.appendChild(btn);
    });
    row.appendChild(actions);
    list.appendChild(row);
  });
}
function catAction(action, cat) {
  var i = state.categories.indexOf(cat);
  if (action === 'up' && i > 0) {
    state.categories.splice(i, 1); state.categories.splice(i - 1, 0, cat);
  } else if (action === 'down' && i < state.categories.length - 1) {
    state.categories.splice(i, 1); state.categories.splice(i + 1, 0, cat);
  } else if (action === 'edit') {
    var row = q('.cat-row:nth-child(' + (i + 1) + ')', $('catList'));
    var nameEl = q('.name', row);
    var input = document.createElement('input');
    input.value = cat.name;
    nameEl.replaceWith(input);
    input.focus(); input.select();
    function done() {
      var v = input.value.trim();
      cat.name = v || cat.name;
      persist(); renderAll();
    }
    input.addEventListener('blur', done);
    input.addEventListener('keydown', function (e) { if (e.key === 'Enter') done(); });
    return;
  } else if (action === 'trash') {
    var count = state.products.filter(function (p) { return p.catId === cat.id; }).length;
    confirmDialog('حذف دسته', count
      ? '«' + cat.name + '» شامل ' + U.faDigits(count) + ' محصول است. با حذف دسته، محصولات به «سایر» منتقل می‌شوند. حذف شود؟'
      : 'دستهٔ «' + cat.name + '» حذف شود؟', function () {
      state.products.forEach(function (p) { if (p.catId === cat.id) p.catId = null; });
      state.categories.splice(i, 1);
      persist(); renderAll();
    });
    return;
  }
  persist(); renderAll();
}
function bindCats() {
  /* (2.1.2 PHASE 5) دکمهٔ افزودن دسته بدون مجوز categories.create از DOM حذف
     می‌شود — اتصال حداکثری باید با عنصرِ احتمالاً حذف‌شده سازگار باشد */
  var addBtn = $('catAdd');
  if (addBtn) addBtn.addEventListener('click', function () {
    var inp = $('catName');
    var v = inp.value.trim();
    if (!v) { toast('نام دسته را وارد کنید', 'err'); return; }
    if (state.categories.some(function (c) { return c.name === v; })) { toast('دسته‌ای با این نام وجود دارد', 'err'); return; }
    state.categories.push({ id: uid(), name: v });
    inp.value = '';
    persist(); renderAll();
  });
  var nameInp = $('catName');
  if (nameInp) nameInp.addEventListener('keydown', function (e) { if (e.key === 'Enter' && addBtn) addBtn.click(); });
}

/* ---------- محصولات ---------- */
var prodFilter = { q: '', cat: 'all' };
function renderProducts() {
  var list = $('prodList');
  var items = state.products.filter(function (p) {
    if (prodFilter.cat !== 'all' && p.catId !== prodFilter.cat) return false;
    if (prodFilter.q && (p.name || '').indexOf(prodFilter.q) < 0) return false;
    return true;
  });
  var countEl = $('prodCount');
  countEl.textContent = U.faDigits(state.products.length) + ' محصول';
  list.innerHTML = '';
  if (!state.products.length) {
    list.innerHTML = '<div class="empty-note">هنوز محصولی ثبت نشده است.<br>با دکمهٔ «محصول جدید» شروع کنید.</div>';
    return;
  }
  if (!items.length) {
    list.innerHTML = '<div class="empty-note">موردی با این جست‌وجو پیدا نشد.</div>';
    return;
  }
  var cur = state.settings.currency;
  items.forEach(function (p) {
    var i = state.products.indexOf(p);
    var row = document.createElement('div');
    row.className = 'prod-row';
    var oldP = (p.oldPrice && p.oldPrice > (p.price || 0)) ? '<span class="old">' + U.fmtPriceShort(p.oldPrice, cur) + '</span>' : '';
    var chips = [];
    if (catName(p.catId)) chips.push('<span class="chip">' + icon('tag', 10) + esc(catName(p.catId)) + '</span>');
    else chips.push('<span class="chip gray">بدون دسته</span>');
    if (p.available === false) chips.push('<span class="chip red">ناموجود</span>');
    else chips.push('<span class="chip green">موجود</span>');
    if (p.brand) chips.push('<span class="chip gray">' + icon('gem', 10) + esc(p.brand) + '</span>');
    if (p.warranty) chips.push('<span class="chip gray">' + icon('shield', 10) + 'گارانتی ' + esc(p.warranty) + '</span>');
    row.innerHTML =
      '<div class="prod-main">' +
      '<div class="prod-name">' + esc(p.name || 'بدون نام') + '</div>' +
      '<div class="prod-meta">' + chips.join('') +
      (p.unit ? '<span>' + esc(p.unit) + '</span>' : '') +
      '</div></div>' +
      '<div class="prod-price">' + oldP + U.fmtPrice(p.price, cur) + '</div>';
    /* بندانگشتی عکس با DOM API (خروج از صفت ممکن نیست) */
    var leadEl;
    if (p.photo && VAL.isImage(p.photo)) {
      leadEl = document.createElement('img');
      leadEl.className = 'prod-thumb';
      leadEl.alt = '';
      leadEl.src = p.photo;
    } else {
      leadEl = document.createElement('div');
      leadEl.className = 'prod-thumb ph';
      leadEl.textContent = (p.name || '؟').trim().charAt(0);
    }
    row.insertBefore(leadEl, row.firstChild);
    var actions = document.createElement('div');
    actions.className = 'prod-actions';
    /* (2.1.2 PHASE 5) دکمه‌های پویای هر ردیف فقط با مجوز مستقل ساخته می‌شوند */
    var _auth = window.LG_AUTH;
    [['up', 'بالا', i === 0, 'products.update'], ['down', 'پایین', i === state.products.length - 1, 'products.update'], ['edit', 'ویرایش', false, 'products.update'], ['trash', 'حذف', false, 'products.delete']].forEach(function (b) {
      if (_auth && !_auth.can(b[3])) return; /* بدون مجوز → عنصر اصلاً ساخته نمی‌شود */
      var btn = document.createElement('button');
      btn.className = 'btn-icon'; btn.title = b[1]; btn.disabled = b[2];
      btn.innerHTML = icon(b[0], 15);
      btn.onclick = function () { prodAction(b[0], p); };
      actions.appendChild(btn);
    });
    row.appendChild(actions);
    list.appendChild(row);
  });
  /* فیلتر دسته */
  var sel = $('prodCatFilter');
  sel.innerHTML = '<option value="all">همهٔ دسته‌ها</option>' +
    state.categories.map(function (c) { return '<option value="' + c.id + '">' + esc(c.name) + '</option>'; }).join('');
  sel.value = prodFilter.cat;
  if (sel.selectedIndex < 0) { prodFilter.cat = 'all'; sel.value = 'all'; }
}
function prodAction(action, p) {
  var i = state.products.indexOf(p);
  if (action === 'up' && i > 0) { state.products.splice(i, 1); state.products.splice(i - 1, 0, p); }
  else if (action === 'down' && i < state.products.length - 1) { state.products.splice(i, 1); state.products.splice(i + 1, 0, p); }
  else if (action === 'edit') { openProductModal(p); return; }
  else if (action === 'trash') {
    confirmDialog('حذف محصول', 'محصول «' + (p.name || 'بدون نام') + '» حذف شود؟', function () {
      state.products.splice(i, 1); persist(); renderAll();
    });
    return;
  }
  persist(); renderAll();
}
function bindProducts() {
  /* (2.1.2 PHASE 5) دکمهٔ محصول جدید بدون مجوز products.create حذف می‌شود */
  var newBtn = $('prodNew');
  if (newBtn) newBtn.addEventListener('click', function () { openProductModal(null); });
  $('prodSearch').addEventListener('input', function () { prodFilter.q = this.value.trim(); renderProducts(); });
  $('prodCatFilter').addEventListener('change', function () { prodFilter.cat = this.value; renderProducts(); });
}

/* ---------- مودال محصول ---------- */
var editingProduct = null;
function openProductModal(p) {
  editingProduct = p;
  var m = $('prodBack');
  m.querySelector('.m-title').textContent = p ? 'ویرایش محصول' : 'محصول جدید';
  $('p-name').value = p ? (p.name || '') : '';
  $('p-code').value = p ? (p.code || '') : '';
  $('p-cat').innerHTML = '<option value="">— بدون دسته —</option>' +
    state.categories.map(function (c) { return '<option value="' + c.id + '">' + esc(c.name) + '</option>'; }).join('');
  $('p-cat').value = p && p.catId && catName(p.catId) ? p.catId : '';
  $('p-price').value = p && p.price != null ? p.price : '';
  $('p-oldPrice').value = p && p.oldPrice != null ? p.oldPrice : '';
  $('p-unit').value = p ? (p.unit || '') : '';
  $('p-brand').value = p ? (p.brand || '') : '';
  $('p-warranty').value = p ? (p.warranty || '') : '';
  $('p-avail').checked = p ? p.available !== false : true;
  $('p-desc').value = p ? (p.desc || '') : '';
  productPhotoData = p ? (p.photo || '') : '';
  renderPhotoPreview();
  priceHint();
  $('prodBack').classList.add('open');
  setTimeout(function () { $('p-name').focus(); }, 60);
}
var productPhotoData = '';
function renderPhotoPreview() {
  var old = $('p-photoPrev');
  var ok = productPhotoData && VAL.isImage(productPhotoData);
  var box;
  if (ok) {
    box = document.createElement('img');
    box.className = 'photo-prev';
    box.title = 'برای تغییر، کلیک کنید';
    box.style.cursor = 'pointer';
    box.src = productPhotoData;
  } else {
    box = document.createElement('div');
    box.className = 'photo-prev ph';
    box.title = 'برای انتخاب، کلیک کنید';
    box.innerHTML = icon('image', 26);
  }
  box.id = 'p-photoPrev';
  old.replaceWith(box);
  /* پس از جایگزینی عنصر، کلیک دوباره متصل می‌شود.
     (2.1.2 PHASE 5) بدون products.images دکمه‌های عکس حذف‌شده‌اند — پیش‌نمایش
     دیده می‌شود ولی کلیک، انتخابگر حذف‌شده را صدا نمی‌زند */
  box.addEventListener('click', function () {
    var f = $('p-photoFile');
    if (f && (!window.LG_AUTH || window.LG_AUTH.can('products.images'))) f.click();
  });
  var rm = $('p-photoRemove');
  if (rm) rm.style.display = ok ? 'inline-flex' : 'none';
}
function priceHint() {
  var cur = state.settings.currency;
  var v = U.enDigits($('p-price').value).replace(/[^\d]/g, '');
  var el = $('p-priceHint');
  if (!v) { el.textContent = ''; return; }
  el.textContent = 'نمایش: ' + U.fmtPrice(+v, cur);
  var ov = U.enDigits($('p-oldPrice').value).replace(/[^\d]/g, '');
  var oel = $('p-oldPriceHint');
  oel.textContent = ov ? 'نمایش: ' + U.fmtPriceShort(+ov, cur) : '';
}
function bindProductModal() {
  ['p-price', 'p-oldPrice'].forEach(function (id) {
    $(id).addEventListener('input', function () {
      this.value = U.enDigits(this.value).replace(/[^\d]/g, '');
      priceHint();
    });
  });
  $('p-photoFile').addEventListener('change', async function () {
    var file = this.files[0]; this.value = '';
    if (!file) return;
    if (!/^image\//.test(file.type)) { toast('فقط فایل تصویری', 'err'); return; }
    try {
      productPhotoData = await processImage(file, { maxDim: 900, quality: 0.80 });
      renderPhotoPreview();
      toast('عکس محصول اضافه شد');
    } catch (e) { toast('خواندن عکس ناموفق بود', 'err'); }
  });
  /* (2.1.2 PHASE 5) بدون products.images این دکمه‌ها از DOM حذف شده‌اند */
  var pickBtn = $('p-photoPick');
  if (pickBtn) pickBtn.addEventListener('click', function () { $('p-photoFile').click(); });
  var rmBtn = $('p-photoRemove');
  if (rmBtn) rmBtn.addEventListener('click', function () { productPhotoData = ''; renderPhotoPreview(); });
  $('p-avail').addEventListener('change', function () {
    $('p-availLabel').textContent = this.checked ? 'موجود در انبار' : 'ناموجود';
  });
  $('p-closeX').addEventListener('click', function () { $('prodBack').classList.remove('open'); });
  $('p-cancel').addEventListener('click', function () { $('prodBack').classList.remove('open'); });
  $('prodBack').addEventListener('click', function (e) { if (e.target === this) this.classList.remove('open'); });
  $('p-save').addEventListener('click', function () {
    var name = $('p-name').value.trim();
    if (!name) { toast('نام محصول را وارد کنید', 'err'); $('p-name').focus(); return; }
    var priceRaw = U.enDigits($('p-price').value).replace(/[^\d]/g, '');
    var oldRaw = U.enDigits($('p-oldPrice').value).replace(/[^\d]/g, '');
    if (!priceRaw) { toast('قیمت محصول را وارد کنید', 'err'); $('p-price').focus(); return; }
    var price = +priceRaw, oldPrice = oldRaw ? +oldRaw : null;
    if (oldPrice && oldPrice <= price) {
      toast('«قیمت پیش از تخفیف» باید بیشتر از قیمت فعلی باشد', 'err');
      return;
    }
    var data = {
      name: name, catId: $('p-cat').value || null,
      price: price, oldPrice: oldPrice,
      unit: $('p-unit').value.trim(),
      brand: $('p-brand').value.trim(),
      warranty: $('p-warranty').value.trim(),
      code: $('p-code').value.trim(),
      available: $('p-avail').checked,
      desc: $('p-desc').value.trim(),
      photo: productPhotoData,
    };
    if (editingProduct) Object.assign(editingProduct, data);
    else state.products.push(Object.assign({ id: uid() }, data));
    $('prodBack').classList.remove('open');
    persist(); renderAll();
    toast(editingProduct ? 'محصول به‌روزرسانی شد' : 'محصول اضافه شد');
  });
}

/* ---------- پیش‌نمایش — موتور قالب حرفه‌ای ---------- */
var activePageIdx = 1;
var bgImportFmt = null;

var LAYOUT_NAMES = { table: 'جدولی', cards: 'کارتی', editorial: 'مجله‌ای' };

/* گالری تم‌ها — بندانگشتی واقعی از تصویر اصلی هر تم (Background/) */
function renderTplGallery() {
  var g = $('tplGallery');
  var html = '';
  var seasonPick = T.seasonalPickId ? T.seasonalPickId() : null;
  T.all().forEach(function (t) {
    var active = state.settings.template === t.id;
    var thumb = T.thumbOf(t.id);
    var bgStyle = thumb
      ? 'background-image:url(\'' + thumb + '\')'
      : 'background:' + T.fallbackBgCss(t);
    /* v1.5.0 (بخش ۵): برچسب «پیشنهاد فصل» فقط روی تم فصل جاری — ترتیب گالری:
       چهار فصل اول، بعد مناسبتی‌ها، بعد تجاری؛ انتخاب تمی ترتیب را عوض نمی‌کند */
    var seasonChip = (seasonPick && t.id === seasonPick)
      ? '<span class="tpl-chip season" title="تم فصل جاری از تقویم شمسی — پیش‌فرض لیست‌های جدید">پیشنهاد فصل</span>'
      : '';
    html += '<button type="button" class="tpl-card' + (active ? ' active' : '') + '" data-tpl="' + t.id + '" title="' + esc(t.desc) + '">' +
      '<span class="tpl-thumb" style="' + bgStyle + '"></span>' +
      '<span class="tpl-info"><span class="tpl-name">' + esc(t.name) + seasonChip +
      (t.dark ? '<span class="tpl-chip dark">تیره</span>' : '') + '</span>' +
      '<span class="tpl-desc">' + esc(t.desc) + '</span>' +
      '<span class="tpl-chips"><span class="tpl-chip">' + (LAYOUT_NAMES[t.layouts.preferred] || '') + '</span>' +
      '<span class="tpl-chip">' + U.faDigits(t.formats.length) + ' قالب‌بندی</span></span>' +
      '</span></button>';
  });
  g.innerHTML = html;
}

function syncAdvancedInputs() {
  var pv = state.settings.preview || (state.settings.preview = {});
  var set = function (id, val) {
    var el = $(id);
    if (el && document.activeElement !== el) el.value = val;
  };
  set('a-docTitle', state.settings.docTitle || '');
  set('a-promo', pv.promo || '');
  set('a-coverTitle', pv.coverTitle || '');
  set('a-coverSubtitle', pv.coverSubtitle || '');
  set('a-coverLayout', pv.coverLayout || 'center');
  ['showBrand', 'showWarranty', 'showUnit', 'showCode', 'showImages', 'showDate', 'showDatePages', 'showPageNumbers', 'currencyWord', 'showCover', 'coverShowLogo', 'coverShowDate'].forEach(function (k) {
    var el = $('a-' + k);
    var defaultOff = k === 'showCode' || k === 'showDatePages' || k === 'showCover';
    if (el) el.checked = defaultOff ? pv[k] === true : pv[k] !== false;
  });
  qa('.cover-setting').forEach(function (el) { el.disabled = pv.showCover !== true; });
  var coverRemove = $('a-coverImageRemove');
  if (coverRemove) coverRemove.hidden = !pv.coverImage;
  ['fontScale', 'density', 'contentPad'].forEach(function (k) {
    var v0 = pv[k] == null ? 1 : pv[k];
    set('a-' + k, v0);
    var v = $('v-' + k);
    if (v) v.textContent = '×' + U.faDigits(String(Math.round(v0 * 100) / 100));
  });
}

function renderBgSlots() {
  var tpl = T.safe(state.settings.template);
  var box = $('bgSlots');
  var slot = (state.settings.backgrounds || {})[tpl.id] || {};
  var html = '';
  T.FORMAT_KEYS.forEach(function (fk) {
    var f = T.fmt(fk);
    var has = !!slot[fk];
    var styleAttr = has ? ' class="bprev has" style="background-image:url(\'' + slot[fk] + '\')"' : ' class="bprev"';
    html += '<div class="bg-slot" data-fmt="' + fk + '">' +
      '<div' + styleAttr + '>' +
      (has ? '' : icon('image', 18) + '<span>تصویر اصلی تم</span>') + '</div>' +
      '<div class="bname"><span>' + f.name + '</span><span style="font-size:9px;color:#94a3b8;direction:ltr">' + f.rw + '×' + f.rh + '</span></div>' +
      '<div class="bbtns">' +
      (has
        ? '<button class="btn btn-outline btn-sm" data-act="replace">جایگزینی</button>' +
        '<button class="btn btn-danger btn-sm" data-act="remove">حذف</button>'
        : '<button class="btn btn-outline btn-sm" data-act="import">تصویر سفارشی</button>') +
      '</div></div>';
  });
  box.innerHTML = html;
}

/* ================= استودیوی تم — پیکربندی مستقل تم×قالب‌بندی ================= */

/* قالب‌بندی نمایش زندهٔ مقادیر اسلایدرها */
var ST_FMT = {
  pct: function (v) { return U.faDigits(String(Math.round(v * 100))) + '٪'; },
  x: function (v) { return '×' + U.faDigits(String(Math.round(v * 100) / 100)); },
  px: function (v) { return U.faDigits(String(Math.round(v * 100) / 100)) + 'px'; },
  n: function (v) { return U.faDigits(String(Math.round(v * 100) / 100)); },
};

/* (3.1.2) کنترل‌های بی‌اثر در چیدمان/اندازهٔ فعلی — کلاس na + برچسب دلیل */
function stNa(spec) {
  return spec && spec.na ? ' na" data-na="' + (spec.naText || 'در چیدمان فعلی بی‌اثر') : '';
}
function stRange(spec, val) {
  var f = ST_FMT[spec.fmtKey || 'n'];
  return '<div class="st-ctl' + stNa(spec) + '"><label><span class="st-ltxt">' + spec.label + '</span><span class="st-val" data-val="' + spec.path + '">' + f(val) + '</span></label>' +
    '<input type="range" data-path="' + spec.path + '" data-fmt="' + (spec.fmtKey || 'n') + '" min="' + spec.min + '" max="' + spec.max +
    '" step="' + spec.step + '" value="' + val + '"></div>';
}
function stColor(spec, val) {
  return '<div class="st-ctl st-color' + stNa(spec) + '"><label><span class="st-ltxt">' + spec.label + '</span></label>' +
    '<input type="color" data-path="' + spec.path + '" value="' + val + '"></div>';
}
function stCheck(spec, val) {
  return '<div class="st-ctl st-check' + stNa(spec) + '"><label class="switch"><input type="checkbox" data-path="' + spec.path + '"' + (val ? ' checked' : '') + '><span class="sl"></span></label><span class="st-ltxt">' + spec.label + '</span></div>';
}
function stSelect(spec, val) {
  var opts = spec.opts.map(function (o) {
    return '<option value="' + o[0] + '"' + (o[0] === val ? ' selected' : '') + '>' + o[1] + '</option>';
  }).join('');
  return '<div class="st-ctl' + stNa(spec) + '"><label><span class="st-ltxt">' + spec.label + '</span></label>' +
    '<select data-path="' + spec.path + '">' + opts + '</select></div>';
}

var BG_SPECS = [
  { path: 'bg.opacity', label: 'شفافیت تصویر پس‌زمینه', min: 0, max: 1, step: 0.01, fmtKey: 'pct' },
  { path: 'bg.zoom', label: 'بزرگ‌نمایی', min: 1, max: 3, step: 0.05, fmtKey: 'x' },
];
var REGION_SPECS = [
  { path: 'x', label: 'موقعیت افقی بلوک محتوا', min: 0.02, max: 0.98, step: 0.01, fmtKey: 'pct' },
  { path: 'y', label: 'موقعیت عمودی بلوک محتوا', min: 0.02, max: 0.98, step: 0.01, fmtKey: 'pct' },
  { path: 'w', label: 'عرض بلوک محتوا', min: 0.3, max: 0.96, step: 0.01, fmtKey: 'pct' },
  { path: 'h', label: 'ارتفاع بلوک محتوا', min: 0.2, max: 0.92, step: 0.01, fmtKey: 'pct' },
];

function renderThemeStudio() {
  var root = $('themeStudio');
  if (!root) return;
  var tpl = T.safe(state.settings.template);
  var fk = state.settings.format;
  var cfg = LGThemeCfg.effective(state, tpl.id, fk);
  if (!cfg) { root.innerHTML = ''; return; }
  var su = cfg.surface, tb = cfg.table, fo = cfg.fonts, bg = cfg.bg;
  var R = LGThemeCfg.RANGES;
  var autoCols = !tb.cols;
  var html = '';

  html += '<div class="st-head">' +
    '<div class="st-title">' + icon('image', 14) + ' استودیوی تم <b>' + esc(tpl.name) + '</b> — ' + esc(T.fmt(fk).name) +
    '<span class="st-note">تنظیمات در سطح «اندازهٔ خروجی» بین همهٔ تم‌های هم‌اندازه به‌اشتراک گذاشته می‌شود؛ جای تصویر مخصوص همین تم است.</span></div>' +
    '<div class="st-actions">' +
    '<button class="btn btn-outline btn-sm" data-st="layer-history">' + icon('clock', 13) + ' تاریخچه</button>' +
    '<button class="btn btn-outline btn-sm" data-st="reset-fmt">بازگردانی تنظیمات این اندازه (همهٔ تم‌ها)</button>' +
    '<button class="btn btn-ghost btn-sm" data-st="reset-theme">بازگردانی جای تصویر این تم</button>' +
    '</div></div>';

  /* --- پس‌زمینه --- */
  html += '<div class="st-group"><h4>' + icon('image', 12) + ' پس‌زمینه</h4>';
  BG_SPECS.forEach(function (s) { html += stRange(s, bg[s.path.split('.')[1]]); });
  html += stSelect({ path: 'bg.fit', label: 'حالت جاگیری تصویر', opts: [['cover', 'کاور (پرکردن صفحه)'], ['contain', 'کامل دیده شود']] }, bg.fit);
  html += stRange({ path: 'bg.x', label: 'موقعیت افقی تصویر', min: 0, max: 1, step: 0.01, fmtKey: 'pct' }, bg.x);
  html += stRange({ path: 'bg.y', label: 'موقعیت عمودی تصویر', min: 0, max: 1, step: 0.01, fmtKey: 'pct' }, bg.y);
  html += '<div class="st-hint">با ابزار «جابه‌جایی ← پس‌زمینه» می‌توانید تصویر را مستقیم روی پیش‌نمایش بکشید. شفافیت فقط تصویر را کم‌رنگ می‌کند؛ متن و قیمت‌ها هرگز شفاف نمی‌شوند.</div>';
  html += '<div class="st-mount" id="bgSlotsMount"></div></div>';

  /* --- سطح جدول --- */
  /* (3.1.2) کنترل‌های بی‌اثر در چیدمان/اندازهٔ فعلی کم‌رنگ و قفل می‌شوند تا
     تصور «خراب بودن» پیش نیاید؛ با تغییر چیدمان/اندازه فعال می‌شوند */
  var lay = state.settings.layout;
  var isTbl = lay === 'table';
  var isMob = T.isMobileFormat(fk);
  html += '<div class="st-group"><h4>' + icon('table', 12) + ' سطح جدول و کارت‌ها</h4>';
  html += stColor({ path: 'surface.fill', label: 'رنگ سطح (پشت جدول/کارت‌ها)' }, su.fill);
  html += stRange({ path: 'surface.fillAlpha', label: 'شفافیت سطح', min: R.fillAlpha[0], max: R.fillAlpha[1], step: 0.02, fmtKey: 'pct' }, su.fillAlpha);
  html += stColor({ path: 'surface.headFill', label: 'رنگ سرستون' }, su.headFill);
  html += stColor({ path: 'surface.headText', label: 'رنگ متن سرستون' }, su.headText);
  html += stColor({ path: 'surface.text', label: 'رنگ متن سطرها' }, su.text);
  html += stColor({ path: 'surface.line', label: 'رنگ خطوط' }, su.line);
  html += stRange({ path: 'surface.lineW', label: 'ضخامت خطوط', min: R.lineW[0], max: R.lineW[1], step: 0.25, fmtKey: 'px' }, su.lineW);
  html += stCheck({ path: 'surface.vlines', label: 'خطوط عمودی بین ستون‌ها', na: !isTbl || isMob, naText: 'فقط جدول‌های ستوندار A4' }, su.vlines);
  html += stCheck({ path: 'surface.zebra', label: 'سطرهای یک‌درمیان (راه‌راه)', na: !isTbl, naText: 'فقط چیدمان جدولی' }, su.zebra);
  html += stColor({ path: 'surface.zebraFill', label: 'رنگ سطر راه‌راه', na: !isTbl, naText: 'فقط چیدمان جدولی' }, su.zebraFill);
  html += stRange({ path: 'surface.radius', label: 'گردی گوشه‌ها', min: R.radius[0], max: R.radius[1], step: 1, fmtKey: 'px' }, su.radius);
  html += stRange({ path: 'surface.rowGap', label: 'فاصلهٔ بین سطرها', min: R.rowGap[0], max: R.rowGap[1], step: 0.5, fmtKey: 'px', na: !isTbl, naText: 'فقط چیدمان جدولی' }, su.rowGap);
  html += stRange({ path: 'surface.rowH', label: 'ارتفاع سطرها', min: R.rowH[0], max: R.rowH[1], step: 0.05, fmtKey: 'x', na: !isTbl, naText: 'فقط چیدمان جدولی' }, su.rowH);
  html += stRange({ path: 'surface.padX', label: 'فاصلهٔ متن از لبهٔ خانه', min: R.padX[0], max: R.padX[1], step: 0.05, fmtKey: 'x', na: !isTbl, naText: 'فقط چیدمان جدولی' }, su.padX);
  /* فاز ۴ VISTORA (§۱۲): فاصلهٔ مستقل افقی/عمودی کارت‌ها — فقط چیدمان کارتی/مجله‌ای */
  html += stRange({ path: 'surface.cardGapH', label: 'فاصلهٔ افقی کارت‌ها', min: R.cardGapH[0], max: R.cardGapH[1], step: 1, fmtKey: 'px', na: isTbl || isMob, naText: 'فقط چیدمان کارتی/مجله‌ای (A4)' }, su.cardGapH);
  html += stRange({ path: 'surface.cardGapV', label: 'فاصلهٔ عمودی کارت‌ها', min: R.cardGapV[0], max: R.cardGapV[1], step: 1, fmtKey: 'px', na: isTbl && !isMob, naText: 'در جدول A4 از «فاصلهٔ بین سطرها» استفاده کنید' }, su.cardGapV);
  html += '<div class="st-hint">کنترل‌های کم‌رنگ در چیدمان/اندازهٔ فعلی کاربرد ندارند و قفل‌اند؛ با تغییر چیدمان (پیش‌نمایش) فعال می‌شوند. «سطرهای یک‌درمیان»، «خطوط عمودی»، «فاصلهٔ سطرها»، «ارتفاع سطرها» و «فاصلهٔ متن از لبهٔ خانه» در چیدمان جدولی (A4 و ردیف‌های کارتی موبایل) اثر دارند؛ «گردی گوشه‌ها» و «ضخامت خطوط» همه‌جا اثر دارند.</div>';
  html += '</div>';

  /* --- ساختار جدول --- */
  html += '<div class="st-group"><h4>' + icon('layers', 12) + ' ساختار جدول</h4>';
  html += stCheck({ path: '#autoCols', label: 'انتخاب خودکار ستون‌ها بر اساس داده‌ها' }, autoCols);
  var curCols = tb.cols || [];
  html += '<div class="st-cols">';
  LGThemeCfg.COLS.forEach(function (c) {
    var on = curCols.indexOf(c.id) >= 0;
    html += '<label class="st-col"><input type="checkbox" data-col="' + c.id + '"' + (on ? ' checked' : '') + (autoCols ? '' : '') + '>' + c.name + '</label>';
  });
  html += '</div>';
  var ws = tb.widths || {};
  (tb.cols || []).forEach(function (cid) {
    if (cid === 'name' || cid === 'price') return;
    html += stRange({ path: '#w-' + cid, label: 'عرض ستون «' + LGThemeCfg.colName(cid) + '»', min: 0.4, max: 6, step: 0.1, fmtKey: 'x' }, ws[cid] || 1);
  });
  html += stSelect({ path: 'table.alignH', label: 'تراز افقی متن سطرها', opts: LGThemeCfg.ALIGNS.map(function (a) { return [a, { auto: 'خودکار', right: 'راست‌چین', center: 'وسط‌چین', left: 'چپ‌چین' }[a]]; }) }, tb.alignH);
  html += stSelect({ path: 'table.alignV', label: 'تراز عمودی متن', opts: LGThemeCfg.VALIGNS.map(function (a) { return [a, { top: 'بالا', middle: 'وسط', bottom: 'پایین' }[a]]; }) }, tb.alignV);
  html += stSelect({ path: 'table.wrap', label: 'متن‌های طولانی', opts: LGThemeCfg.WRAPS.map(function (w) { return [w, { wrap: 'شکستن به خط بعد', truncate: 'بریدن با سه‌نقطه' }[w]]; }) }, tb.wrap);
  html += '</div>';

  /* --- قیمت --- */
  html += '<div class="st-group"><h4>' + icon('tag', 12) + ' قیمت و تخفیف</h4>';
  html += stCheck({ path: 'table.price.highlight', label: 'برجسته‌سازی قیمت نهایی' }, tb.price.highlight);
  html += stColor({ path: 'table.price.color', label: 'رنگ قیمت' }, tb.price.color);
  html += stCheck({ path: 'table.price.showOld', label: 'نمایش قیمت قبل از تخفیف' }, tb.price.showOld);
  html += stCheck({ path: 'table.price.showOff', label: 'نمایش درصد تخفیف' }, tb.price.showOff);
  html += stCheck({ path: 'table.price.separator', label: 'جداکنندهٔ هزارگان' }, tb.price.separator);
  html += '</div>';

  /* --- پاصفحهٔ قابل جابه‌جایی (3.2.0) --- */
  var ft = cfg.footer || {}, fd = T.DEFAULT_REGIONS[fk].footer;
  html += '<div class="st-group"><h4>' + icon('file', 12) + ' جایگاه و فاصلهٔ خطوط پاصفحه</h4>';
  html += stRange({ path: 'footer.y', label: 'موقعیت عمودی پاصفحه', min: R.footPos[0], max: R.footPos[1], step: 0.005, fmtKey: 'pct' }, ft.y == null ? fd.y : ft.y);
  html += stRange({ path: 'footer.x', label: 'موقعیت افقی پاصفحه', min: R.footPos[0], max: R.footPos[1], step: 0.005, fmtKey: 'pct' }, ft.x == null ? fd.x : ft.x);
  html += stRange({ path: 'footer.w', label: 'عرض پاصفحه', min: R.footW[0], max: R.footW[1], step: 0.005, fmtKey: 'pct' }, ft.w == null ? fd.w : ft.w);
  html += stRange({ path: 'footer.h', label: 'ارتفاع پاصفحه', min: R.footH[0], max: R.footH[1], step: 0.005, fmtKey: 'pct' }, ft.h == null ? fd.h : ft.h);
  html += stRange({ path: 'footer.lh', label: 'ارتفاع خطوط پاصفحه', min: R.footLh[0], max: R.footLh[1], step: 0.05, fmtKey: 'n' }, ft.lh);
  html += stRange({ path: 'footer.gap', label: 'فاصلهٔ بین خطوط پاصفحه', min: R.footGap[0], max: R.footGap[1], step: 0.05, fmtKey: 'x' }, ft.gap);
  html += '<button class="btn btn-outline btn-sm" data-st="reset-footer">بازگردانی جایگاه پاصفحه</button>';
  html += '<div class="st-hint">همچنین با ابزار «جابه‌جایی ← پاصفحه» می‌توانید آن را مستقیم روی پیش‌نمایش بکشید. شمارهٔ صفحه از تنظیمات محتوا خاموش/روشن می‌شود.</div></div>';

  /* --- فونت --- */
  html += '<div class="st-group"><h4>' + icon('file', 12) + ' فونت و اندازه‌ها</h4>';
  html += stSelect({ path: 'fonts.family', label: 'خانوادهٔ فونت', opts: LGThemeCfg.FONTS.map(function (f) { return [f.id, f.name]; }) }, fo.family);
  html += stRange({ path: 'fonts.lh', label: 'ارتفاع خط (فاصلهٔ سطرها)', min: R.lh[0], max: R.lh[1], step: 0.05, fmtKey: 'n' }, fo.lh);
  html += stRange({ path: 'fonts.title', label: 'اندازهٔ عنوان اصلی', min: R.scale[0], max: R.scale[1], step: 0.05, fmtKey: 'x' }, fo.title);
  html += stRange({ path: 'fonts.head', label: 'اندازهٔ سرستون/عنوان دسته', min: R.scale[0], max: R.scale[1], step: 0.05, fmtKey: 'x' }, fo.head);
  html += stRange({ path: 'fonts.product', label: 'اندازهٔ نام محصول', min: R.scale[0], max: R.scale[1], step: 0.05, fmtKey: 'x' }, fo.product);
  html += stRange({ path: 'fonts.price', label: 'اندازهٔ قیمت', min: R.scale[0], max: R.scale[1], step: 0.05, fmtKey: 'x' }, fo.price);
  html += stRange({ path: 'fonts.desc', label: 'اندازهٔ توضیحات', min: R.scale[0], max: R.scale[1], step: 0.05, fmtKey: 'x' }, fo.desc);
  html += stRange({ path: 'fonts.foot', label: 'اندازهٔ پانویس', min: R.scale[0], max: R.scale[1], step: 0.05, fmtKey: 'x' }, fo.foot);
  html += stColor({ path: 'fonts.colorTitle', label: 'رنگ عنوان‌ها' }, fo.colorTitle);
  html += stColor({ path: 'fonts.colorText', label: 'رنگ متن' }, fo.colorText);
  html += stColor({ path: 'fonts.colorPrice', label: 'رنگ قیمت (اگر برجسته‌سازی روشن باشد)' }, fo.colorPrice);
  html += stSelect({ path: 'fonts.align', label: 'تراز کلی متن‌ها', opts: LGThemeCfg.ALIGNS.map(function (a) { return [a, { auto: 'خودکار', right: 'راست‌چین', center: 'وسط‌چین', left: 'چپ‌چین' }[a]]; }) }, fo.align);
  html += '</div>';

  /* --- (3.1.2) سرصفحه و پاصفحه: فونت و تراز مستقل --- */
  var famOpts = [{ id: '', name: 'همان فونت کلی' }].concat(LGThemeCfg.FONTS).map(function (f) { return [f.id, f.name]; });
  var alOpts = LGThemeCfg.ALIGNS.map(function (a) { return [a, { auto: 'خودکار', right: 'راست‌چین', center: 'وسط‌چین', left: 'چپ‌چین' }[a]]; });
  html += '<div class="st-group"><h4>' + icon('file', 12) + ' سرصفحه و پاصفحه</h4>';
  html += stSelect({ path: 'fonts.familyTitle', label: 'فونت عنوان سند', opts: famOpts }, fo.familyTitle || '');
  html += stSelect({ path: 'fonts.alignTitle', label: 'تراز عنوان سند', opts: alOpts }, fo.alignTitle);
  html += stSelect({ path: 'fonts.familyCo', label: 'فونت نام شرکت و شعار', opts: famOpts }, fo.familyCo || '');
  html += stSelect({ path: 'fonts.alignCo', label: 'تراز نام شرکت و شعار', opts: alOpts }, fo.alignCo);
  html += stSelect({ path: 'fonts.familyFoot', label: 'فونت پانویس (پاصفحه)', opts: famOpts }, fo.familyFoot || '');
  html += stSelect({ path: 'fonts.alignFoot', label: 'تراز پانویس', opts: alOpts }, fo.alignFoot);
  html += '<div class="st-hint">پانویس بلند خودکار زیر هم می‌شکند و از کادر بیرون نمی‌زند. «همان فونت کلی» یعنی تبعیت از «خانوادهٔ فونت» بالا؛ اندازهٔ پانویس و عنوان از «فونت و اندازه‌ها» تنظیم می‌شود.</div>';
  html += '</div>';

  /* --- بلوک محتوا --- */
  var rg = cfg.region || T.DEFAULT_REGIONS[fk].content;
  html += '<div class="st-group"><h4>' + icon('grid', 12) + ' جای بلوک محتوا</h4>';
  REGION_SPECS.forEach(function (s) { html += stRange(s, rg[s.path]); });
  html += '<button class="btn btn-outline btn-sm" data-st="reset-region">بازگردانی جای اولیه</button>';
  html += '<div class="st-hint">یا با ابزار «جابه‌جایی ← بلوک محتوا» روی پیش‌نمایش بکشید. مختصات به‌صورت نسبی ذخیره می‌شود تا در PDF و PNG یکسان بماند.</div>';
  html += '</div>';

  /* نجات اسلات‌های پس‌زمینه قبل از بازنویسی innerHTML (شنونده‌های گره زنده می‌مانند) */
  var slots = document.getElementById('bgSlots');
  if (slots && slots.parentNode) slots.parentNode.removeChild(slots);
  root.innerHTML = html;
  var mount = $('bgSlotsMount');
  if (mount) {
    if (!slots) {   /* مسیر دفاعی: قبل از bindPreview صدا زده شده باشد */
      slots = document.createElement('div');
      slots.id = 'bgSlots';
      slots.className = 'bg-slots';
    }
    mount.appendChild(slots);
  }
}

function renderPreviewControls() {
  renderTplGallery();
  qa('#formatSeg button').forEach(function (b) {
    b.classList.toggle('active', b.dataset.format === state.settings.format);
  });
  var tpl = T.safe(state.settings.template);
  qa('#layoutSeg button').forEach(function (b) {
    var ok = tpl.layouts.supported.indexOf(b.dataset.layout) >= 0;
    b.disabled = !ok;
    b.classList.toggle('active', ok && state.settings.layout === b.dataset.layout);
  });
  syncAdvancedInputs();
  renderBgSlots();
  renderThemeStudio();
}

/* ناوبری صفحات — v1.4.0 (Section ۳):
 * حداکثر ۲۰ شماره هم‌زمان + بازهٔ ۲۰تایی قبلی/بعدی + اول/آخر + ورود مستقیم.
 * این کنترل فقط «نمایش» است؛ موتور صفحه‌بندی همهٔ صفحات واقعی را می‌سازد
 * (۴۵ صفحهٔ واقعی = ۴۵ صفحه در PDF/PNG/ZIP). keepWindow=true فقط برای
 * دکمه‌های بازه: بازه جابه‌جا می‌شود ولی شمارهٔ صفحهٔ فعال همان می‌ماند. */
var navWinStart = 1;
function pageNavRefresh(total, keepWindow) {
  var ind = $('pgInd');
  if (!ind) return;
  if (activePageIdx > total) activePageIdx = total;
  if (activePageIdx < 1) activePageIdx = 1;
  var w = U.pageWindowState(total, activePageIdx, navWinStart, !!keepWindow);
  navWinStart = w.start;
  ind.textContent = 'صفحهٔ ' + U.faDigits(activePageIdx) + ' از ' + U.faDigits(total);
  if ($('pgPrev')) $('pgPrev').disabled = w.first;
  if ($('pgNext')) $('pgNext').disabled = w.last;
  var first = $('pgFirst'), last = $('pgLast'), rp = $('pgRangePrev'), rn = $('pgRangeNext'), gt = $('pgGoto');
  if (first) { first.hidden = w.single; first.disabled = w.first; }
  if (last) { last.hidden = w.single; last.disabled = w.last; }
  if (rp) { rp.hidden = !w.prevRange; rp.disabled = !w.prevRange; }
  if (rn) { rn.hidden = !w.nextRange; rn.disabled = !w.nextRange; }
  if (gt) gt.hidden = w.single;
  var nums = $('pgNums');
  if (nums) {
    var html = '';
    for (var i = w.start; i <= w.end; i++) {
      html += '<button type="button" class="pg-num' + (i === activePageIdx ? ' active' : '') + '" data-pg="' + i + '" title="صفحهٔ ' + U.faDigits(i) + '">' + U.faDigits(i) + '</button>';
    }
    nums.innerHTML = html;
    var act = nums.querySelector('.pg-num.active');
    if (act) nums.scrollLeft = Math.max(0, act.offsetLeft - (nums.clientWidth - act.offsetWidth) / 2);
  }
}
function navTotal() { return docRoot ? docRoot.querySelectorAll('.page').length : 1; }
function gotoPage(i) {
  var pages = docRoot.querySelectorAll('.page');
  if (!pages.length) return;
  activePageIdx = Math.max(1, Math.min(i, pages.length));
  pages[activePageIdx - 1].scrollIntoView({ behavior: 'smooth', block: 'start' });
  pageNavRefresh(pages.length);
}
function navShiftRange(delta) {
  navWinStart = Math.max(1, navWinStart + delta * U.PAGENAV_MAX);
  pageNavRefresh(navTotal(), true);
}

function ensurePreviewSettings() {
  if (!state.settings.preview) state.settings.preview = {};
  if (!state.settings.backgrounds) state.settings.backgrounds = {};
}

/* ---------- پنل کناری تنظیمات (v1.4.0 — Section ۲) ----------
 * کشویی سمت راست؛ پیش‌نمایش زنده کنار آن می‌ماند و در فضای باقی‌مانده
 * مقیاس می‌گیرد. اسکرول پنل مستقل است (overscroll contain).
 * (2.1.3 §۳) وضعیت باز/بسته ترجیح کاربر است — در حالت engine روی سرور
 * ذخیره می‌شود (user_prefs)؛ localStorage فقط در Build مستقل باقی است. */
var PANEL_KEY = 'lg_studio_panel_v1';
function setStudioPanel(open) {
  document.body.classList.toggle('panel-open', !!open);
  var bd = $('panelBackdrop');
  if (bd) {
    bd.hidden = !open;
    requestAnimationFrame(function () { bd.classList.toggle('show', !!open); });
  }
  var st = $('advState');
  if (st) st.textContent = open ? 'بستن' : 'نمایش';
  if (window.LGUiPrefs && Store.mode === 'engine') LGUiPrefs.save('studioPanel', !!open);
  else { try { localStorage.setItem(PANEL_KEY, open ? '1' : '0'); } catch (e) { } }
  /* مقیاس پیش‌نمایش: فوری + یک‌بار پس از پایان انیمیشن ۰٫۲۴ ثانیه‌ای */
  updatePreviewScale();
  clearTimeout(setStudioPanel._t);
  setStudioPanel._t = setTimeout(updatePreviewScale, 280);
}

function bindPreview() {
  /* ظرف اسلات‌های پس‌زمینهٔ سفارشی — داخل استودیوی تم جابه‌جا می‌شود */
  if (!$('bgSlots')) {
    var slots = document.createElement('div');
    slots.id = 'bgSlots';
    slots.className = 'bg-slots';
    document.body.appendChild(slots);
  }
  $('tplGallery').addEventListener('click', function (e) {
    var card = e.target.closest ? e.target.closest('.tpl-card') : null;
    if (!card) return;
    state.settings.template = card.dataset.tpl;
    state.settings.layout = T.safeLayoutFor(T.safe(state.settings.template), state.settings.layout);
    persist(); renderAll();
  });
  qa('#formatSeg button').forEach(function (b) {
    b.addEventListener('click', function () {
      state.settings.format = b.dataset.format;
      state.settings.mobile = T.isMobileFormat(b.dataset.format);   /* mirror: هر دو فرمت موبایل */
      persist(); renderAll();
    });
  });
  qa('#layoutSeg button').forEach(function (b) {
    b.addEventListener('click', function () {
      if (b.disabled) return;
      state.settings.layout = b.dataset.layout;
      persist(); renderAll();
    });
  });
  $('pgPrev').addEventListener('click', function () { gotoPage(activePageIdx - 1); });
  $('pgNext').addEventListener('click', function () { gotoPage(activePageIdx + 1); });
  /* v1.4.0 (Section ۳): ناوبری بازه‌ای + اول/آخر + شماره‌ها + ورود مستقیم */
  $('pgFirst').addEventListener('click', function () { navWinStart = 1; gotoPage(1); });
  $('pgLast').addEventListener('click', function () { navWinStart = Math.max(1, navTotal() - (U.PAGENAV_MAX - 1)); gotoPage(navTotal()); });
  $('pgRangePrev').addEventListener('click', function () { navShiftRange(-1); });
  $('pgRangeNext').addEventListener('click', function () { navShiftRange(1); });
  $('pgNums').addEventListener('click', function (e) {
    var b = e.target.closest ? e.target.closest('button[data-pg]') : null;
    if (!b) return;
    gotoPage(parseInt(b.dataset.pg, 10) || 1);
  });
  var pgGoto = $('pgGoto');
  pgGoto.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    var v = parseInt(U.enDigits(pgGoto.value).replace(/[^\d]/g, ''), 10) || 0;
    if (v >= 1) gotoPage(v);
    pgGoto.value = ''; pgGoto.blur();
  });
  pgGoto.addEventListener('blur', function () { pgGoto.value = ''; });

  /* v1.4.0 (Section ۲): پنل کناری «تنظیمات محتوا و استودیوی تم» — کشویی کنار پیش‌نمایش */
  $('advToggle').addEventListener('click', function () {
    setStudioPanel(!document.body.classList.contains('panel-open'));
  });
  $('panelClose').addEventListener('click', function () { setStudioPanel(false); });
  $('panelBackdrop').addEventListener('click', function () { setStudioPanel(false); });
  window.addEventListener('resize', function () {
    /* در اندازه‌های کوچک، پنل Drawer است؛ اگر پشت بسته شد به‌روزرسانی کن */
    if (document.body.classList.contains('panel-open')) updatePreviewScale();
  });
  $('a-docTitle').addEventListener('input', function () {
    state.settings.docTitle = this.value;
    var f = $('f-docTitle'); if (f && document.activeElement !== f) f.value = this.value;
    persist(); scheduleDocRender();
  });
  $('a-promo').addEventListener('input', function () {
    ensurePreviewSettings();
    state.settings.preview.promo = this.value;
    persist(); scheduleDocRender();
  });
  ['showBrand', 'showWarranty', 'showUnit', 'showCode', 'showImages', 'showDate', 'showDatePages', 'showPageNumbers', 'currencyWord', 'showCover', 'coverShowLogo', 'coverShowDate'].forEach(function (k) {
    $('a-' + k).addEventListener('change', function () {
      ensurePreviewSettings();
      state.settings.preview[k] = this.checked;
      persist(); scheduleDocRender(); syncAdvancedInputs();
    });
  });
  ['coverTitle', 'coverSubtitle'].forEach(function (k) {
    $('a-' + k).addEventListener('input', function () {
      ensurePreviewSettings();
      state.settings.preview[k] = this.value;
      persist(); scheduleDocRender();
    });
  });
  $('a-coverLayout').addEventListener('change', function () {
    ensurePreviewSettings();
    state.settings.preview.coverLayout = this.value;
    persist(); scheduleDocRender();
  });
  var coverFile = document.createElement('input');
  coverFile.type = 'file'; coverFile.accept = 'image/*'; coverFile.style.display = 'none';
  document.body.appendChild(coverFile);
  $('a-coverImageBtn').addEventListener('click', function () { coverFile.click(); });
  coverFile.addEventListener('change', function () {
    var f = this.files && this.files[0]; this.value = '';
    if (!f) return;
    if (!/^image\//i.test(f.type)) { toast('فقط فایل تصویری مجاز است', 'err'); return; }
    showOverlay('در حال بهینه‌سازی تصویر جلد…');
    processImage(f, { maxDim: 1600, quality: 0.82, keepPng: true }).then(function (d) {
      ensurePreviewSettings();
      state.settings.preview.coverImage = d;
      persist(); hideOverlay(); renderAll();
      toast('تصویر جلد ثبت شد');
    }).catch(function () { hideOverlay(); toast('خواندن تصویر جلد ناموفق بود', 'err'); });
  });
  $('a-coverImageRemove').addEventListener('click', function () {
    ensurePreviewSettings();
    state.settings.preview.coverImage = '';
    persist(); renderAll();
  });
  ['fontScale', 'density', 'contentPad'].forEach(function (k) {
    $('a-' + k).addEventListener('input', function () {
      ensurePreviewSettings();
      state.settings.preview[k] = Math.round(parseFloat(this.value) * 100) / 100;
      var v = $('v-' + k);
      if (v) v.textContent = '×' + U.faDigits(String(state.settings.preview[k]));
      persist(); scheduleDocRender();
    });
  });

  /* مدیریت پس‌زمینه: وارد/جایگزینی/حذف برای هر قالب‌بندیِ قالب فعلی */
  var file = document.createElement('input');
  file.type = 'file';
  file.accept = 'image/*';
  file.style.display = 'none';
  file.id = 'bgFile';
  document.body.appendChild(file);
  $('bgSlots').addEventListener('click', function (e) {
    var btn = e.target.closest ? e.target.closest('button[data-act]') : null;
    if (!btn) return;
    var slot = e.target.closest('.bg-slot');
    var fmtKey = slot ? slot.dataset.fmt : null;
    var tpl = T.safe(state.settings.template);
    ensurePreviewSettings();
    if (btn.dataset.act === 'remove') {
      if (state.settings.backgrounds[tpl.id]) {
        delete state.settings.backgrounds[tpl.id][fmtKey];
        persist(); renderAll();
        toast('پس‌زمینه حذف شد — جایگزین امن فعال شد');
      }
      return;
    }
    bgImportFmt = fmtKey;
    file.click();
  });
  file.addEventListener('change', function () {
    var f = this.files && this.files[0];
    this.value = '';
    if (!f || !bgImportFmt) return;
    if (!/^image\//i.test(f.type)) { toast('فقط فایل تصویری مجاز است', 'err'); return; }
    showOverlay('در حال پردازش پس‌زمینه…');
    processImage(f, { maxDim: 1800, quality: 0.82 }).then(function (d) {
      var tpl = T.safe(state.settings.template);
      ensurePreviewSettings();
      if (!state.settings.backgrounds[tpl.id]) state.settings.backgrounds[tpl.id] = {};
      state.settings.backgrounds[tpl.id][bgImportFmt] = d;
      persist(); renderAll(); hideOverlay();
      toast('پس‌زمینه ثبت شد');
    }).catch(function () {
      hideOverlay(); toast('خواندن تصویر ناموفق بود', 'err');
    });
  });

  $('btnPDF').addEventListener('click', exportPDF);
  $('btnPNG').addEventListener('click', exportPNG);
  $('btnZIP').addEventListener('click', exportZIP);
  $('btnPrint').addEventListener('click', printDoc);
  $('btnExcel').addEventListener('click', exportXLSX);
  $('btnPPT').addEventListener('click', exportPPTX);
  $('btnBackup2').addEventListener('click', backupJSON);

  /* ابزار جابه‌جایی — درگ پس‌زمینه/بلوک محتوا روی پیش‌نمایش (Section ۵) */
  qa('#dragSeg button').forEach(function (b) {
    b.addEventListener('click', function () {
      dragMode = b.dataset.drag;
      qa('#dragSeg button').forEach(function (x) { x.classList.toggle('active', x === b); });
      document.body.classList.toggle('dragmode', dragMode !== 'off');
      var hint = $('dragHint');
      if (hint) hint.textContent = dragMode === 'bg'
        ? 'روی صفحهٔ پیش‌نمایش بکشید تا موقعیت تصویر پس‌زمینه جابه‌جا شود. برای جابه‌جایی افقی/عمودی اول بزرگ‌نمایی یا حالت تصویر را تغییر دهید.'
        : dragMode === 'content'
          ? 'روی صفحهٔ پیش‌نمایش بکشید تا بلوک جدول/محتوا جابه‌جا شود.'
          : 'روی صفحهٔ پیش‌نمایش بکشید تا پاصفحه جابه‌جا شود.';
    });
  });
  bindDocDrag();
  bindThemeStudio();
}

/* ---------- استودیوی تم: رویدادها ---------- */
var persistT = null;
function schedulePersist() { clearTimeout(persistT); persistT = setTimeout(persist, 450); }

/* (2.1.3 §۲) نوشتن استودیو دو مسیر دارد:
 *   مسیر اشتراکی (۴۰ مسیر) → لایهٔ اندازه در LGThemeShared + ذخیرهٔ سرور خودش
 *   مسیر استثنا (bg.zoom/fit/x/y) → themeConfig + persist کل state */
function studioApply(path, value) {
  var fk = state.settings.format;
  if (LGThemeCfg.isSharedPath(path)) {
    LGThemeShared.setPath(fk, path, value);
    scheduleDocRender();
  } else {
    var tpl = T.safe(state.settings.template);
    LGThemeCfg.setVal(state, tpl.id, fk, path, value);
    scheduleDocRender(); schedulePersist();
  }
}

function collectStudioCols() {
  var cols = [];
  qa('#themeStudio [data-col]').forEach(function (el) {
    if (el.checked) cols.push(el.dataset.col);
  });
  return cols.length ? cols : null;
}

function bindThemeStudio() {
  var root = $('themeStudio');
  if (!root) return;
  root.addEventListener('input', function (e) {
    var el = e.target;
    var path = el.getAttribute && el.getAttribute('data-path');
    if (!path) return;
    if (path.charAt(0) === '#') {
      if (path.indexOf('#w-') === 0) {
        var col = path.slice(3);
        var fk0 = state.settings.format;
        var cfg0 = LGThemeCfg.effective(state, T.safe(state.settings.template).id, fk0);
        var w = (cfg0.table.widths) || {};
        w[col] = parseFloat(el.value);
        LGThemeShared.setPath(fk0, 'table.widths', w);
        scheduleDocRender();
        var disp = root.querySelector('[data-val="' + path + '"]');
        if (disp) disp.textContent = ST_FMT.x(parseFloat(el.value));
      }
      return;
    }
    var val;
    if (el.type === 'range') val = parseFloat(el.value);
    else if (el.type === 'checkbox') val = el.checked;
    else val = el.value;
    /* اسلایدرهای جای بلوک محتوا — مسیرهای لخت x/y/w/h → region لایهٔ اشتراکی (§۲) */
    if (['x', 'y', 'w', 'h'].indexOf(path) >= 0) {
      var cfgR = LGThemeCfg.effective(state, T.safe(state.settings.template).id, state.settings.format);
      var rr = (cfgR && cfgR.region) || T.DEFAULT_REGIONS[state.settings.format].content;
      var reg = { x: rr.x, y: rr.y, w: rr.w, h: rr.h };
      reg[path] = parseFloat(el.value);
      LGThemeShared.setPath(state.settings.format, 'region', reg);
      scheduleDocRender();
      var dR = root.querySelector('[data-val="' + path + '"]');
      if (dR) dR.textContent = ST_FMT.pct(parseFloat(el.value));
      return;
    }
    studioApply(path, val);
    if (el.type === 'range') {
      var d2 = root.querySelector('[data-val="' + path + '"]');
      if (d2) d2.textContent = (ST_FMT[el.getAttribute('data-fmt') || 'n'])(val);
    }
  });
  root.addEventListener('change', function (e) {
    var el = e.target;
    var path = el.getAttribute && el.getAttribute('data-path');
    var tpl = T.safe(state.settings.template);
    var fk = state.settings.format;
    if (path === '#autoCols') {
      /* روشن: ستون‌ها خودکار؛ خاموش: ساختار صریح از ستون‌های فعلی (§۲: اشتراکی) */
      var seed;
      if (el.checked) seed = null;
      else {
        var ctx = buildRenderCtx();
        seed = tableColsFor(ctx, docGroups());
      }
      LGThemeShared.setPath(fk, 'table.cols', seed);
      renderDoc(); renderThemeStudio();
      return;
    }
    if (el.hasAttribute && el.hasAttribute('data-col')) {
      LGThemeShared.setPath(fk, 'table.cols', collectStudioCols());
      renderDoc(); renderThemeStudio();
      return;
    }
    if (el.type === 'color' || el.tagName === 'SELECT') {
      studioApply(path, el.value);
    }
  });
  root.addEventListener('click', function (e) {
    var btn = e.target.closest ? e.target.closest('[data-st]') : null;
    if (!btn) return;
    var tpl = T.safe(state.settings.template);
    var fk = state.settings.format;
    if (btn.dataset.st === 'reset-fmt') {
      /* (2.1.3 §۲) بازگردانی «لایهٔ اشتراکی این اندازه» — همهٔ تم‌های هم‌اندازه */
      confirmDialog('بازگردانی تنظیمات این اندازه',
        'تنظیمات استودیوی تم برای این اندازهٔ خروجی به پیش‌فرض تم‌ها برمی‌گردد. این کار روی همهٔ تم‌های هم‌اندازه و همهٔ همکاران اعمال می‌شود. ادامه می‌دهید؟',
        function () {
          LGThemeShared.resetLayer(fk);
          renderAll();
        });
    } else if (btn.dataset.st === 'reset-theme') {
      /* بازگردانی استثناهای per-theme (موقعیت تصویر همین تم) */
      LGThemeCfg.resetTheme(state, tpl.id);
      persist(); renderAll(); toast('موقعیت تصویر این تم در همهٔ قالب‌بندی‌ها بازگردانی شد');
    } else if (btn.dataset.st === 'reset-region') {
      LGThemeShared.removePath(fk, 'region');
      renderDoc(); renderThemeStudio();
    } else if (btn.dataset.st === 'reset-footer') {
      LGThemeShared.removePath(fk, 'footer');
      renderDoc(); renderThemeStudio();
    } else if (btn.dataset.st === 'layer-history') {
      showThemeLayerHistory(fk);
    }
  });
}

/* ---------- تاریخچهٔ لایهٔ اندازه + بازگردانی نسخهٔ قدیمی (2.1.3 §۷) ---------- */
function showThemeLayerHistory(fk) {
  if (Store.mode !== 'engine') { toast('تاریخچه فقط در نسخهٔ موتور/سرور فعال است.'); return; }
  var sk = LGThemeShared.sizeKeyOf(fk);
  var parts = sk.split('x');
  fetch('api/theme-settings/' + parts[0] + '/' + parts[1] + '/history', { headers: { 'Accept': 'application/json' } })
    .then(function (r) { if (!r.ok) throw new Error('HTTP ' + r.status); return r.json(); })
    .then(function (j) {
      var items = (j && j.items) || [];
      if (!items.length) { toast('هنوز نسخه‌ای ثبت نشده است.'); return; }
      var rows = items.slice(0, 12).map(function (it) {
        var who = it.updatedByName || it.updatedBy || '—';
        var when = it.updatedAt ? U.faDigits(String(it.updatedAt).replace('T', ' ').slice(0, 16)) : '—';
        var src = it.source === 'migrate' ? ' (مهاجرت)' : it.source === 'restore' ? ' (بازگردانی)' : '';
        return '<tr><td>' + U.faDigits(String(it.version)) + '</td><td>' + esc(who) + '</td><td>' + when + src + '</td>' +
          '<td><button class="btn btn-outline btn-sm" data-ver="' + it.version + '">بازگردانی</button></td></tr>';
      }).join('');
      var old = document.getElementById('lgHistDlg');
      if (old) old.remove();
      var back = document.createElement('div');
      back.className = 'backdrop open';
      back.id = 'lgHistDlg';
      back.innerHTML = '<div class="modal modal-wide"><div class="modal-head"><h3 class="m-title">تاریخچهٔ تنظیمات این اندازه — ' +
        esc(T.fmt(fk).name) + '</h3><button class="btn-icon x" id="lgHistX">' + icon('x', 14) + '</button></div>' +
        '<div class="modal-body mu-dlg-body"><p class="m-msg" style="font-size:13px">هر ذخیره یک نسخهٔ قابل‌بازگشت ثبت می‌کند؛ بازگردانی خودش نسخهٔ جدید می‌سازد (تاریخچه حفظ می‌شود).</p>' +
        '<table class="admin-tbl"><thead><tr><th>نسخه</th><th>تغییردهنده</th><th>زمان</th><th></th></tr></thead><tbody>' + rows + '</tbody></table></div></div>';
      document.body.appendChild(back);
      document.getElementById('lgHistX').addEventListener('click', function () { back.remove(); });
      back.addEventListener('click', function (e) { if (e.target === back) back.remove(); });
      back.addEventListener('click', function (e) {
        var b = e.target.closest ? e.target.closest('[data-ver]') : null;
        if (!b) return;
        var ver = parseInt(b.dataset.ver, 10);
        back.remove();
        fetch('api/theme-settings/' + parts[0] + '/' + parts[1] + '/restore', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json; charset=utf-8' },
          body: JSON.stringify({ version: ver }),
        }).then(function (r) {
          return r.json().then(function (j2) {
            if (!r.ok) throw new Error((j2 && j2.error) || 'HTTP ' + r.status);
            return j2;
          });
        })
          .then(function () { return LGThemeShared.load(); })
          .then(function () {
            renderAll();
            toast('نسخهٔ ' + U.faDigits(String(ver)) + ' بازگردانی شد', 'ok');
          })
          .catch(function (err) { toast('بازگردانی ناموفق: ' + (err && err.message ? err.message : 'خطا'), 'err', 6000); });
      });
    })
    .catch(function (err) { toast('خواندن تاریخچه ناموفق: ' + (err && err.message ? err.message : 'خطا'), 'err', 6000); });
}

/* ---------- جابه‌جایی درگ روی پیش‌نمایش ---------- */
var dragMode = 'off';
var dragState = null;
function bindDocDrag() {
  var root = document.getElementById('docRoot');
  root.addEventListener('pointerdown', function (e) {
    if (dragMode === 'off' || e.button !== 0) return;
    var page = e.target.closest ? e.target.closest('.page') : null;
    if (!page) return;
    e.preventDefault();
    dragState = { page: page, lastX: e.clientX, lastY: e.clientY, mode: dragMode };
    document.body.classList.add('dragging');
  });
  document.addEventListener('pointermove', function (e) {
    if (!dragState) return;
    var dx = e.clientX - dragState.lastX, dy = e.clientY - dragState.lastY;
    dragState.lastX = e.clientX; dragState.lastY = e.clientY;
    if (!dx && !dy) return;
    applyDrag(dragState, dx, dy);
  });
  function endDrag() {
    if (!dragState) return;
    dragState = null;
    document.body.classList.remove('dragging');
    /* (2.1.3 §۲) درگ بلوک محتوا → لایهٔ اشتراکی (ذخیرهٔ خودش)؛
       درگ پس‌زمینه → استثنای per-theme (persist state). هر دو مسیر ذخیرهٔ
       خودش را دارند؛ اینجا فقط رندر نهایی. */
    renderDoc(); renderThemeStudio();
  }
  document.addEventListener('pointerup', endDrag);
  document.addEventListener('pointercancel', endDrag);
}
/* تبدیل درگ ماوس به تغییر مختصات نسبی — مستقل از رزولوشن (پیش‌نمایش = خروجی) */
function applyDrag(d, dxPx, dyPx) {
  var page = d.page;
  var scale = (page.getBoundingClientRect().width / page.offsetWidth) || 1;
  var dx = dxPx / scale, dy = dyPx / scale;
  var ctx = buildRenderCtx();
  var tpl = ctx.tpl, fk = ctx.format;
  if (d.mode === 'bg') {
    var cfg = LGThemeCfg.effective(state, tpl.id, fk);
    var bw = ctx.f.w, bh = ctx.f.h;
    var ar = (tpl.imgW && tpl.imgH) ? (tpl.imgW / tpl.imgH) : (bw / bh);
    var zoom = cfg.bg.zoom || 1;
    var dispW, dispH;
    if (cfg.bg.fit === 'contain') { dispW = Math.min(bw, bh * ar); dispH = Math.min(bh, bw / ar); }
    else { dispW = Math.max(bw, bh * ar); dispH = Math.max(bh, bw / ar); }
    dispW *= zoom; dispH *= zoom;
    var slackX = dispW - bw, slackY = dispH - bh;
    var nx = cfg.bg.x, ny = cfg.bg.y;
    if (slackX > 0.5) nx = LGThemeCfg.clamp(cfg.bg.x - dx / slackX, 0, 1, cfg.bg.x);
    if (slackY > 0.5) ny = LGThemeCfg.clamp(cfg.bg.y - dy / slackY, 0, 1, cfg.bg.y);
    LGThemeCfg.setVal(state, tpl.id, fk, 'bg.x', nx);
    LGThemeCfg.setVal(state, tpl.id, fk, 'bg.y', ny);
    var pos = (nx * 100) + '% ' + (ny * 100) + '%';
    var img = page.querySelector('.bg-layer img.bg-img');
    if (img) { img.style.objectPosition = pos; img.style.transformOrigin = pos; }
  } else if (d.mode === 'content') {
    /* (2.1.3 §۲) بلوک محتوا = تنظیم اشتراکی اندازه → لایهٔ L2 */
    var cfg2 = LGThemeCfg.effective(state, tpl.id, fk);
    var rr = cfg2.region || T.DEFAULT_REGIONS[fk].content;
    var bw2 = ctx.f.w, bh2 = ctx.f.h;
    var nx2 = LGThemeCfg.clamp(rr.x + dx / bw2, 0.02, Math.max(0.02, 0.99 - rr.w), rr.x);
    var ny2 = LGThemeCfg.clamp(rr.y + dy / bh2, 0.02, Math.max(0.02, 0.985 - rr.h), rr.y);
    var reg = { x: Math.round(nx2 * 100) / 100, y: Math.round(ny2 * 100) / 100, w: rr.w, h: rr.h };
    LGThemeShared.setPath(fk, 'region', reg);
    var el = page.querySelector('.rg-content');
    if (el) {
      el.style.left = Math.round(bw2 * reg.x) + 'px';
      el.style.top = Math.round(bh2 * reg.y) + 'px';
    }
  } else if (d.mode === 'footer') {
    var cfgF = LGThemeCfg.effective(state, tpl.id, fk);
    var fr = cfgF.footer || {}, baseF = T.DEFAULT_REGIONS[fk].footer;
    var oldX = fr.x == null ? baseF.x : fr.x, oldY = fr.y == null ? baseF.y : fr.y;
    var fw = fr.w == null ? baseF.w : fr.w, fh = fr.h == null ? baseF.h : fr.h;
    var nextF = {
      x: Math.round(LGThemeCfg.clamp(oldX + dx / ctx.f.w, 0.02, Math.max(0.02, 0.99 - fw), oldX) * 100) / 100,
      y: Math.round(LGThemeCfg.clamp(oldY + dy / ctx.f.h, 0.02, Math.max(0.02, 0.995 - fh), oldY) * 100) / 100,
      w: fw, h: fh, lh: fr.lh, gap: fr.gap,
    };
    LGThemeShared.setPath(fk, 'footer', nextF);
    var footEl = page.querySelector('.rg-foot');
    if (footEl) { footEl.style.left = Math.round(ctx.f.w * nextF.x) + 'px'; footEl.style.top = Math.round(ctx.f.h * nextF.y) + 'px'; }
  }
}

/* ---------- خروج از حالت نمونه / شروع از صفر ---------- */
function bindMisc() {
  $('demoKeep').addEventListener('click', function () {
    state.meta.demoDismissed = true; persist(); renderDemoBar();
  });
  $('demoClear').addEventListener('click', function () {
    confirmDialog('شروع از صفر', 'همهٔ داده‌های نمونه پاک شود تا اطلاعات واقعی خودتان را وارد کنید؟', function () {
      state = blankState();
      state.meta.seeded = 'cleared';
      state.meta.demoDismissed = true;
      persist(); renderAll();
      switchTab('company');
      toast('همه‌چیز پاک شد؛ از تب «شرکت» شروع کنید');
    });
  });

  /* کارت «داده‌های نمونه و شروع از صفر» در تب تنظیمات */
  $('demoSeed').addEventListener('click', function () {
    confirmDialog('بازگرداندن دادهٔ نمونه',
      'اطلاعات فعلی (شرکت، دسته‌ها و محصولات) با دادهٔ نمونهٔ حوزهٔ تجهیزات پزشکی زیبایی جایگزین می‌شود. ادامه می‌دهید؟',
      async function () {
        /* تنظیمات نمایشی انتخابی کاربر حفظ می‌شود (تم/قالب‌بندی/چیدمان/پیکربندی تم) */
        var keep = {
          currency: state.settings.currency, layout: state.settings.layout,
          template: state.settings.template, format: state.settings.format,
          themeConfig: state.settings.themeConfig,
        };
        state = await seedDemo();
        Object.assign(state.settings, keep);
        state.meta.demoDismissed = true;
        persist(); renderAll();
        toast('داده‌های نمونه بازگردانده شد');
      });
  });
  $('demoZero').addEventListener('click', function () {
    confirmDialog('شروع از صفر',
      'همهٔ داده‌ها (شرکت، دسته‌ها و محصولات) پاک شود تا از صفر شروع کنید؟ هر وقت خواستید می‌توانید دادهٔ نمونه را از همین بخش برگردانید.',
      function () {
        state = blankState();
        state.meta.seeded = 'cleared';
        state.meta.demoDismissed = true;
        persist(); renderAll();
        toast('همه‌چیز پاک شد؛ از فرم بالا شروع کنید');
      });
  });
  $('btnBackup').addEventListener('click', backupJSON);
  $('btnRestore').addEventListener('click', function () { $('restoreFile').click(); });
  $('restoreFile').addEventListener('change', function () {
    var f = this.files[0]; this.value = '';
    if (f) restoreJSON(f);
  });
  /* v1.5.0: مرکز راهنما + آموزش اولین اجرا — همهٔ اتصال‌ها در help.js */
  $('confirmCancel').addEventListener('click', function () { $('confirmBack').classList.remove('open'); });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') { $('prodBack').classList.remove('open'); $('confirmBack').classList.remove('open'); setStudioPanel(false); }
  });
  qa('.tab-btn').forEach(function (b) { b.addEventListener('click', function () { switchTab(b.dataset.tab); }); });
}

/* ---------- کارت داده‌های سرور: بکاپ کامل ZIP / بازیابی / وضعیت ---------- */
var RESTORE_STORAGE_KEY = 'vistora.restore.id';
function restorePhaseLabel(phase) {
  var labels = {
    validating: 'اعتبارسنجی فایل', preparing: 'آماده‌سازی', stopping_service: 'توقف سرویس',
    waiting_for_shutdown: 'آزادسازی فایل‌های داده', creating_pre_restore_backup: 'ساخت پشتیبان پیش از بازیابی',
    swapping_data: 'تعویض داده‌ها', verifying_database: 'بررسی دیتابیس', starting_service: 'راه‌اندازی سرویس',
    waiting_for_health: 'بررسی آماده‌بودن سرور', rolling_back: 'بازگرداندن نسخهٔ قبلی'
  };
  return labels[phase] || 'در حال انجام';
}
function clearPendingRestore() {
  try { sessionStorage.removeItem(RESTORE_STORAGE_KEY); } catch (e) { }
}
function pollRestoreStatus(id) {
  if (!id) return;
  Store.restoreStatus(id).then(function (r) {
    if (r.state === 'completed') {
      clearPendingRestore();
      showOverlay('بازیابی کامل شد و سرور آماده است. همهٔ نشست‌ها باطل شده‌اند؛ به صفحهٔ ورود منتقل می‌شوید…');
      setTimeout(function () { location.href = 'login'; }, 1800);
      return;
    }
    if (r.state === 'failed' || r.state === 'recovery_required') {
      /* شناسه حفظ می‌شود تا نتیجه پس از Reload/Restart هم قابل خواندن باشد. */
      hideOverlay();
      var msg = 'بازیابی ناموفق — مرحله: ' + restorePhaseLabel(r.failedPhase || r.state) + '.';
      if (r.error) msg += '\n' + r.error;
      if (r.rollbackStatus === 'completed') msg += '\nنسخهٔ قبلی واقعاً بازگردانده و صحت‌سنجی شد.';
      if (r.rollbackStatus === 'failed' || r.state === 'recovery_required') {
        msg += '\nنیاز به بازیابی اضطراری است؛ هیچ نسخهٔ سالمی حذف نشده است.';
        if (r.oldDataPath) msg += '\nنسخهٔ سالم: ' + r.oldDataPath;
        if (r.preRestore) msg += '\nپشتیبان: ' + r.preRestore;
      } else if (r.rollbackStatus === 'not_needed') {
        msg += '\nداده‌ها پیش از تعویض متوقف شدند.';
      }
      if (r.rollbackError) msg += '\nجزئیات Rollback: ' + r.rollbackError;
      toast(msg, 'err', 14000);
      return;
    }
    showOverlay('بازیابی در حال انجام است: ' + restorePhaseLabel(r.state) + '…\nسرور موقتاً در دسترس نیست؛ این پنجره وضعیت را دنبال می‌کند.');
    setTimeout(function () { pollRestoreStatus(id); }, 1600);
  }).catch(function () {
    showOverlay('سرور در حال توقف/راه‌اندازی مجدد است؛ اتصال و وضعیت بازیابی دوباره بررسی می‌شود…');
    setTimeout(function () { pollRestoreStatus(id); }, 2500);
  });
}

function bindPortableCard() {
  var zb = $('zipBackup'), zr = $('zipRestoreBtn'), zf = $('zipRestoreFile'), lw = $('legacyWipe');
  if (!zb) return;
  try { var pendingRestore = sessionStorage.getItem(RESTORE_STORAGE_KEY); if (pendingRestore) pollRestoreStatus(pendingRestore); } catch (e) { }
  zb.addEventListener('click', async function () {
    if (!state.products.length) { toast('ابتدا حداقل یک محصول اضافه کنید.', 'err'); return; }
    showOverlay('در حال ساخت پشتیبان کامل…');
    try {
      var r = await Store.backupZip();
      toast('پشتیبان کامل ساخته شد و در پوشهٔ Data/backups ذخیره شد: ' + r.name, 'ok', 6000);
      try {
        var resp = await fetch('api/backups/' + encodeURIComponent(r.name));
        if (resp.ok) downloadBlob(await resp.blob(), 'application/zip', r.name);
      } catch (e) { }
      refreshDataStatus();
    } catch (e) { toast('ساخت پشتیبان ناموفق: ' + (e && e.message ? e.message : 'خطا'), 'err', 6000); }
    hideOverlay();
  });
  zr.addEventListener('click', function () { zf.click(); });
  zf.addEventListener('change', function () {
    var f = this.files[0]; this.value = '';
    if (!f) return;
    confirmDialog('بازیابی کامل',
      'کل اطلاعات فعلی با محتوای فایل ZIP جایگزین می‌شود. قبل از جایگزینی، از اطلاعات فعلی به‌صورت خودکار بکاپ گرفته می‌شود و در صورت خطا همه‌چیز به حالت قبل برمی‌گردد. ادامه می‌دهید؟',
      async function () {
        showOverlay('در حال اعتبارسنجی و بازیابی…');
        try {
          var r = await Store.restoreZip(f);
          if (!r.restoreId) throw new Error('شناسهٔ عملیات بازیابی دریافت نشد');
          try { sessionStorage.setItem(RESTORE_STORAGE_KEY, r.restoreId); } catch (e) { }
          showOverlay('بازیابی در حال انجام است؛ سرور موقتاً متوقف می‌شود…');
          pollRestoreStatus(r.restoreId);
          return;
        } catch (e) {
          toast('بازیابی ناموفق: ' + (e && e.message ? e.message : 'خطا'), 'err', 8000);
        }
        hideOverlay();
      });
  });
  lw.addEventListener('click', function () {
    confirmDialog('حذف نسخهٔ مرورگری',
      'داده‌های قدیمی مرورگر (پیش از مهاجرت) حذف شود؟ اطلاعات اصلی شما در پوشهٔ Data سالم می‌ماند.',
      function () {
        if (Store.wipeLegacy()) { lw.hidden = true; toast('نسخهٔ مرورگری حذف شد'); }
      });
  });
}

/* ---------- تم روشن/تیرهٔ خود برنامه ---------- */
var DARK_KEY = 'pricelist_dark_v1';
function applyDarkMode(on) {
  document.body.classList.toggle('dark', !!on);
  var b = $('btnDark');
  if (b) {
    b.innerHTML = (on ? icon('sun', 14) + 'روشن' : icon('moon', 14) + 'تیره');
    b.title = on ? 'رفتن به تم روشن' : 'رفتن به تم تیره';
  }
  /* (۳.۰) ترجیح روی سرور ذخیره می‌شود (هر کاربر مستقل). */
  if (window.LGUiPrefs) LGUiPrefs.save('dark', !!on);
}

/* ---------- تازه‌سازی کامل ---------- */
function renderAll() {
  applyThemeAccent();
  renderCompanyForm();
  renderCats();
  renderProducts();
  renderPreviewControls();
  renderDoc();
  renderDemoBar();
  renderDemoManage();
}

/* ---------- مهاجرت دادهٔ مرورگر → موتور (فاز ۲ — فقط حالت engine) ---------- */
/* پیشنهاد مهاجرت پیش از seed؛ نسخهٔ مرورگری تا تصمیم کاربر دست‌نخورده می‌ماند */
function offerMigration() {
  var legacy = Store.legacyRaw();
  if (!legacy || !legacy.parsed) return Promise.resolve(false);
  var res = VAL.validateState(legacy.parsed);
  if (!res.ok || !res.state) return Promise.resolve(false);
  var nImgs = (res.state.company.logo ? 1 : 0) + res.state.products.filter(function (p) { return p.photo; }).length;
  var msg = 'در این مرورگر اطلاعات قدیمی شما پیدا شد: ' + U.faDigits(res.state.products.length) + ' محصول، ' +
    U.faDigits(res.state.categories.length) + ' دسته و ' + U.faDigits(nImgs) + ' عکس.\n' +
    'به پایگاه دادهٔ پوشهٔ Data (SQLite) منتقل شود؟\n\n' +
    'نسخهٔ مرورگری تا پایان مهاجرت دست‌نخورده می‌ماند و بعداً هم می‌توانید از دکمهٔ «حذف نسخهٔ مرورگری» پاکش کنید.';
  return new Promise(function (resolve) {
    confirmDialog('انتقال اطلاعات از مرورگر', msg, function () {
      Store.migrateLegacy(legacy.parsed).then(function (r) {
        var extra = (r.imported && r.imported.dropped) ? ' — ' + U.faDigits(r.imported.dropped) + ' مورد نامعتبر حذف شد' : '';
        toast('مهاجرت انجام شد: ' + U.faDigits(r.imported.products) + ' محصول و ' + U.faDigits(r.imported.images) + ' عکس به پایگاه دادهٔ Data منتقل شد' + extra, 'ok', 6000);
        resolve(true);
      }).catch(function (e) {
        toast('مهاجرت ناموفق بود: ' + (e && e.message ? e.message : 'خطا') + ' — نسخهٔ مرورگری دست‌نخورده است.', 'err', 8000);
        resolve(false);
      });
    }, 'منتقل کن');
  });
}

/* (۳.۰ Server-Only) راه‌اندازی رابط وضعیت سرور — چیپ اتصال + بنر قطع.
 * پنهان‌سازی کارت‌ها بر عهدهٔ applyPerms (مجوزهای سرور) است. */
function applyEngineMode() {
  initEngineStatusUI();
  refreshDataStatus();
}

/* ---------- v1.5.0 (بخش ۲ و ۴): وضعیت زندهٔ موتور + اتصال مجدد خودکار ---------- */
function initEngineStatusUI() {
  var badge0 = document.getElementById('serverBadge');
  if (badge0) badge0.hidden = false;
  updateEngineChip('connecting');
  Store.watchEngine(function (status, info, prevStatus) {
    updateEngineChip(status, info);
    var banner = document.getElementById('serverBanner');
    if (status === 'disconnected') {
      if (banner) banner.hidden = false;
    } else {
      if (banner) banner.hidden = true;
      /* «اتصال مجدد» فقط وقتی معنا دارد که قبلاً قطع بوده — نه وصل‌شدن اولیه */
      if (prevStatus === 'disconnected') {
        toast('اتصال سرور دوباره برقرار شد.', 'ok', 2600);
      }
      refreshDataStatus();
      flushPendingSave();
      /* (2.1.3 §۶) لایهٔ اشتراکی هم ذخیرهٔ معلق دارد — ارسال idempotent با version */
      if (typeof LGThemeShared !== 'undefined') LGThemeShared.flushPending();
    }
  });
}

function updateEngineChip(status, info) {
  var badge = document.getElementById('serverBadge');
  if (!badge) return;
  info = info || Store.engineInfo || {};
  if (status === 'connecting') {
    badge.textContent = '· متصل به سرور — در حال بررسی…';
    badge.classList.remove('engine-down');
    badge.title = 'در حال برقراری ارتباط با سرور VISTORA…';
  } else if (status === 'disconnected') {
    badge.textContent = '· سرور در دسترس نیست';
    badge.classList.add('engine-down');
    badge.title = 'سرور موقتاً پاسخ نمی‌دهد؛ اتصال خودکار دوباره برقرار می‌شود. داده‌ها روی سرور سالم‌اند.';
  } else {
    badge.textContent = '· متصل به سرور';
    badge.classList.remove('engine-down');
    var up = info.uptimeSec ? Math.floor(info.uptimeSec / 60) : null;
    badge.title = 'متصل به سرور VISTORA روی پورت ' + (info.port || '—')
      + (up !== null ? ' (مجموع ' + U.faDigits(up) + ' دقیقه)' : '')
      + '. همهٔ داده‌ها روی سرور مرکزی ذخیره می‌شوند.';
  }
}

function refreshDataStatus() {
  Store.migrationStatus().then(function (s) {
    var el = document.getElementById('dataStatus');
    if (!el || !s) return;
    var c = s.counts || {};
    var txt = U.faDigits(c.products || 0) + ' محصول، ' + U.faDigits(c.categories || 0) + ' دسته، ' + U.faDigits(c.files || 0) + ' فایل عکس — آخرین پشتیبان سرور: ' + (s.lastBackup ? s.lastBackup : '—');
    el.textContent = txt;
    /* دکمهٔ «حذف نسخهٔ مرورگری»: فقط وقتی مهاجرت انجام شده و هنوز دادهٔ
       قدیمی در localStorage همین مرورگر هست (سرور localStorage را نمی‌بیند). */
    var lw = document.getElementById('legacyWipe');
    if (lw) lw.hidden = !(s.done && Store.legacyRaw());
  }).catch(function () { });
}

/* ---------- راه‌اندازی ---------- */
/* (2.1.3 §۳) ترجیحات ظاهر UI (تم تیره / پنل استودیو / راهنما) از سرور می‌آیند —
 * در حالت engine هیچ خواندن/نوشتنِ localStorage باقی نمانده است.
 * (2.1.3 §۶) تغییرات لایهٔ اشتراکی توسط دیگران → رندر خودکار (بدون reload). */
var LGUiPrefs = (function () {
  var cache = { dark: null, studioPanel: null, onboarding: null };
  function api(method, path, body) {
    return fetch(path, {
      method: method,
      headers: { 'Content-Type': 'application/json; charset=utf-8' },
      body: body === undefined ? undefined : JSON.stringify(body),
    }).then(function (r) { return r.ok ? r.json() : null; }).catch(function () { return null; });
  }
  return {
    load: function () {
      if (Store.mode !== 'engine') return Promise.resolve(cache);
      return api('GET', 'api/ui-prefs').then(function (j) {
        var p = (j && j.prefs) || {};
        if (typeof p['ui.dark'] === 'boolean') cache.dark = p['ui.dark'];
        if (typeof p['ui.studioPanel'] === 'boolean') cache.studioPanel = p['ui.studioPanel'];
        if (typeof p['ui.onboarding'] === 'boolean') cache.onboarding = p['ui.onboarding'];
        return cache;
      });
    },
    save: function (k, v) {
      cache[k] = v;
      var body = {};
      body[k === 'dark' ? 'dark' : k === 'studioPanel' ? 'studioPanel' : 'onboarding'] = v;
      api('PUT', 'api/ui-prefs', body);
    },
    get: function (k) { return cache[k]; },
  };
})();

(async function init() {
  /* تشخیص سرور — همیشه هم‌مبدأ (Server-Only) */
  try { await Store.detect(); }
  catch (e) {
    document.body.innerHTML = '<div dir="rtl" style="font-family:Vazirmatn,Tahoma,sans-serif;max-width:600px;margin:60px auto;padding:26px;border:1px solid #fca5a5;border-radius:14px;background:#fef2f2;color:#7f1d1d;line-height:2.2;font-size:14px"><h2 style="font-size:17px;margin:0 0 10px">سرور VISTORA در دسترس نیست</h2><p style="margin:0">' + (e && e.message ? String(e.message) : 'خطای نامشخص') + '</p></div>';
    throw e;
  }
  /* (2.1.3 §۲) لایهٔ اشتراکی تنظیمات تم — پیش از داده، هم‌زمان با bootstrap */
  LGThemeShared.mode = Store.mode;
  try { await LGThemeShared.load(); } catch (e) { /* بدون لایه، پیش‌فرض تم‌ها معتبرند */ }
  LGThemeShared.onChange = function () {
    /* تغییر توسط کاربر دیگر → رندر خودکار (§۶: بدون reload/خروج/پاک‌کردن کش) */
    renderDoc(); renderThemeStudio();
    if (window.renderPreviewControls) renderPreviewControls();
  };
  /* چندکاربره: در حالت سرور، هویت/مجوز کاربر قبل از داده‌ها (بخش ۱۰).
     (مأموریت GUI ۲.۴) اگر Wizard راه‌اندازی اولیه فعال شد، بارگذاری داده‌ها
     و نظرسنجی موتور به بعد از پایان Wizard موکول می‌شود (پایان Wizard = Reload). */
  var bootMode = await LG_AUTH.bootstrap();
  if (bootMode === 'wizard') return;
  /* (2.1.3 §۶) نظارت همگام‌سازی لایهٔ اشتراکی — هر نتیجهٔ نبض (نه فقط گذار)
     بررسی می‌شود تا تغییرات دیگر کاربران خودکار برسند */
  if (window.LGStore) {
    LGStore.watchPoll(function (info) {
      if (info) LGThemeShared.syncCheck(info.themeSettingsVersion);
    });
    LGThemeShared.flushPending(); /* اتصال مجدد → ذخیرهٔ معلق */
  }
  /* (۳.۰) ترجیحات UI از سرور */
  await LGUiPrefs.load();
  state = await loadState();
  if (!state) {
    var migrated = await offerMigration();   /* مهاجرت یک‌بارهٔ دادهٔ قدیمی همین مرورگر */
    if (migrated) state = await loadState();
    if (!state) {
      state = await seedDemo();
      try { await Store.save(state); } catch (e) { }
    }
  }
  /* پارامترهای URL برای تولید نمونه: ?print=1&template=nowruz&format=a4p&layout=table
   * شناسهٔ تم‌های قدیمی به‌طور خودکار روی تم جدید مهاجرت می‌شوند */
  var params = new URLSearchParams(location.search);
  var tplP = params.get('template');
  if (tplP && /^[a-z0-9][a-z0-9\-]*$/.test(tplP)) state.settings.template = T.safe(tplP).id;
  var fmtP = params.get('format');
  if (fmtP && T.FORMAT_KEYS.indexOf(fmtP) >= 0) {
    state.settings.format = fmtP;
    state.settings.mobile = T.isMobileFormat(fmtP);
  }
  var layP = params.get('layout');
  if (layP === 'table' || layP === 'cards' || layP === 'editorial') state.settings.layout = layP;
  if (params.get('print') === '1') {
    document.body.classList.add('printonly');
    document.body.insertAdjacentHTML('beforeend',
      '<div class="print-hint">برای ذخیرهٔ PDF: Ctrl+P را بزنید و مقصد «Save as PDF» را انتخاب کنید</div>');
  }

  bindCompanyForm(); bindCats(); bindProducts(); bindProductModal(); bindPreview(); bindMisc(); bindPortableCard();

  /* تم روشن/تیرهٔ برنامه (2.1.3 §۳: از سرور؛ بار اول از تنظیمات سیستم) */
  var savedDark = LGUiPrefs.get('dark');
  if (savedDark === null) {
    try { var legacyDark = localStorage.getItem(DARK_KEY); if (legacyDark === '1' || legacyDark === '0') savedDark = legacyDark === '1'; } catch (e) { }
  }
  applyDarkMode(savedDark !== null ? savedDark
    : !!(window.matchMedia && matchMedia('(prefers-color-scheme: dark)').matches));
  $('btnDark').addEventListener('click', function () {
    applyDarkMode(!document.body.classList.contains('dark'));
  });

  /* آیکون‌های داخل قالب */
  qa('[data-icon]').forEach(function (el) {
    el.innerHTML = icon(el.dataset.icon, el.dataset.size ? +el.dataset.size : 15);
    el.style.display = 'inline-flex';
  });
  /* VISTORA — نشان برند: V سفید + نقطهٔ قیمت (هم‌هندسهٔ آیکون رسمی) */
  $('brandMark').innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><path d="M6 7.7 L12 17 L18 7.7" fill="none" stroke="#fff" stroke-width="3.1" stroke-linecap="round" stroke-linejoin="round"/><circle cx="12" cy="6.75" r="1.5" fill="#fff"/></svg>';
  $('previewNote').textContent = 'پیش‌نمایش همان خروجی واقعی است: همان تم تصویری، پس‌زمینه، فونت، جدول و صفحه‌بندی در PDF/PNG/ZIP/PowerPoint می‌رود. تنظیمات استودیوی تم در سطح «اندازهٔ خروجی» بین همهٔ تم‌های هم‌اندازه به‌اشتراک گذاشته می‌شود (A4 عمودی، A4 افقی، موبایل ۹:۱۹٫۵ و ۹:۱۶ هرکدام مستقل) و همهٔ همکاران همان تنظیمات را می‌بینند؛ جای تصویر پس‌زمینه مخصوص هر تم است. با دکمهٔ «تنظیمات محتوا و استودیوی تم» پنل کناری کنار همین پیش‌نمایش باز می‌شود. برای PDF با متن قابل جست‌وجو از «چاپ» استفاده کنید.';

  /* v1.4.0: بازگرداندن وضعیت پنل کناری (2.1.3 §۳: از سرور) */
  var savedPanel = LGUiPrefs.get('studioPanel');
  if (savedPanel === null) {
    try { if (localStorage.getItem(PANEL_KEY) === '1') savedPanel = true; } catch (e) { }
  }
  if (savedPanel) setStudioPanel(true);

  renderAll();
  /* چندکاربره: پنهان‌سازی بر اساس مجوزها + فرم‌های مودال */
  LG_AUTH.applyPerms();
  LG_AUTH.bindPwModal();
  switchTab(canTabDefault());
  document.title = 'ویستورا — استودیوی محصول و کاتالوگ';
  /* v1.5.0 (بخش ۶): مرکز راهنما + آموزش اولین اجرا */
  if (window.LGHelp) window.LGHelp.mount();
  applyEngineMode(); /* چیپ وضعیت سرور + پایش اتصال */
})();
