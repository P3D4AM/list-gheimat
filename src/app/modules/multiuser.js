/* ------------------------------------------------------------------
 * Multiuser — لایهٔ چندکاربرهٔ UI (حالت Server — بخش ۱۰ مأموریت)
 *
 * وظایف:
 *   - bootstrap: در حالت سرور، /api/auth/me → 401 = هدایت به صفحهٔ ورود
 *   - مجوزها: LG_AUTH.can(key) + پنهان‌سازی منوها/دکمه‌ها (تجربهٔ کاربری؛
 *     اعمال واقعی مجوز در Backend است — پنهان‌کردن دکمه کنترل نیست)
 *   - منوی حساب: نام/نقش، تغییر رمز، نشست‌ها، خروج
 *   - تعارض ویرایش (409): دیالوگ «بارگذاری آخرین نسخه»
 *   - بنر دادهٔ مشترک: تغییرات دیگران (Polling سبک روی health)
 *   - پنل مدیریت: کاربران، نقش‌ها + ماتریس مجوزها، نشست‌ها، گزارش، سرور
 * در حالت پرتابل/محلی این ماژول هیچ اثری ندارد.
 * ------------------------------------------------------------------ */
'use strict';

var LG_AUTH = (function () {
  var st = { user: null, perms: {}, serverMode: false, booted: false };

  function api(method, path, body) {
    return fetch(path, {
      method: method,
      headers: { 'Content-Type': 'application/json; charset=utf-8' },
      body: body === undefined ? undefined : JSON.stringify(body),
    }).then(function (r) {
      return r.text().then(function (t) {
        var parsed = null;
        try { parsed = t ? JSON.parse(t) : null; } catch (e) { }
        if (!r.ok) {
          var err = new Error((parsed && parsed.error) || ('HTTP ' + r.status));
          err.status = r.status; err.body = parsed;
          throw err;
        }
        return parsed;
      });
    });
  }

  /* ---------------- Bootstrap ---------------- */
  function bootstrap() {
    var S = window.LGStore;
    st.serverMode = !!(S && S.serverMode);
    if (!st.serverMode) { st.booted = true; return Promise.resolve('local'); }
    return api('GET', 'api/auth/me').then(function (j) {
      setUser(j.user);
      st.booted = true;
      if (st.user.mustChangePassword) forcePasswordChange();
      applyPerms();
      mountAccount();
      watchSharedData();
      return 'server';
    }).catch(function (e) {
      if (e && e.status === 401) { location.href = 'login'; return 'login'; }
      throw e;
    });
  }

  function setUser(u) {
    st.user = u || null;
    st.perms = {};
    if (u && u.permissions) u.permissions.forEach(function (p) { st.perms[p] = true; });
    if (u && u.isSuperAdmin) st.perms.__super = true;
  }

  function can(key) {
    if (!st.serverMode) return true; /* حالت محلی: تک‌کاربره، همه‌چیز آزاد */
    if (st.perms.__super) return true;
    return !!st.perms[key];
  }

  /* ---------------- پنهان‌سازی بر اساس مجوز (بخش ۱۰.۲) ---------------- */
  var GATES = [
    ['company', 'company.view'], ['cats', 'categories.view'],
    ['products', 'products.view'], ['preview', 'pricelists.view'],
  ];
  var BTN_GATES = [
    ['btnBackup', 'products.export'], ['btnRestore', 'products.import'],
    ['prodNew', 'products.create'], ['catAdd', 'categories.create'],
    ['btnPDF', 'exports.pdf'], ['btnPNG', 'exports.png'], ['btnZIP', 'exports.zip'],
    ['btnPrint', 'exports.print'], ['btnExcel', 'exports.excel'], ['btnPPT', 'exports.pptx'],
    ['btnBackup2', 'products.export'],
    ['demoSeed', 'products.update'], ['demoZero', 'products.update'],
    ['zipBackup', 'backup.create'], ['zipRestoreBtn', 'backup.restore'],
    ['legacyWipe', 'backup.restore'],
  ];

  function applyPerms() {
    if (!st.serverMode) return;
    GATES.forEach(function (g) {
      var b = document.querySelector('.tab-btn[data-tab="' + g[0] + '"]');
      if (b) b.hidden = !can(g[1]);
    });
    BTN_GATES.forEach(function (g) {
      var b = document.getElementById(g[0]);
      if (b) b.disabled = !can(g[1]);
    });
    /* فیلدهای شرکت: بدون company.update فقط خواندنی */
    if (!can('company.update')) {
      ['f-name', 'f-tagline', 'f-phone', 'f-mobile', 'f-email', 'f-website',
        'f-instagram', 'f-telegram', 'f-address', 'logoPick', 'logoRemove', 'f-currency', 'f-docTitle'
      ].forEach(function (id) { var el = document.getElementById(id); if (el) el.disabled = true; });
    }
    /* تب مدیریت: با هر مجوز مدیریتی */
    var adminTab = document.querySelector('.tab-btn[data-tab="admin"]');
    if (adminTab) {
      adminTab.hidden = !(can('users.view') || can('roles.view') || can('audit.view') || can('server.status'));
    }
  }

  /* ---------------- منوی حساب (بخش ۱۰.۱) ---------------- */
  function mountAccount() {
    var bar = document.querySelector('.topbar-actions');
    if (!bar || document.getElementById('accountChip')) return;
    var chip = document.createElement('div');
    chip.className = 'account';
    chip.id = 'accountChip';
    /* (مأموریت ۵ — XSS) نام نمایشی و نام کاربری از دیتابیس/درخواست می‌آیند؛
       هرگز HTML قابل اعتماد نیستند — Escape کامل */
    chip.innerHTML =
      '<button class="acc-btn" id="accBtn">' + escA(st.user.displayName || st.user.username) +
      ' <span class="acc-role">' + escA(st.user.roleName) + '</span> ▾</button>' +
      '<div class="acc-menu" id="accMenu" hidden>' +
      '<div class="acc-me">' + escA(st.user.username) + ' — نقش: ' + escA(st.user.roleName) + '</div>' +
      '<button class="acc-item" id="accPw">تغییر رمز عبور</button>' +
      '<button class="acc-item" id="accSessions">نشست‌های من</button>' +
      '<button class="acc-item danger" id="accLogout">خروج از حساب</button>' +
      '</div>';
    bar.insertBefore(chip, bar.firstChild);

    document.getElementById('accBtn').addEventListener('click', function (e) {
      e.stopPropagation();
      var m = document.getElementById('accMenu');
      m.hidden = !m.hidden;
    });
    document.addEventListener('click', function () {
      var m = document.getElementById('accMenu');
      if (m) m.hidden = true;
    });
    document.getElementById('accPw').addEventListener('click', function () {
      document.getElementById('accMenu').hidden = true;
      openPwModal(false);
    });
    document.getElementById('accSessions').addEventListener('click', function () {
      document.getElementById('accMenu').hidden = true;
      openMySessions();
    });
    document.getElementById('accLogout').addEventListener('click', function () {
      api('POST', 'api/auth/logout').then(function () { location.href = 'login'; });
    });
  }

  function escA(s) {
    return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }

  /* ---------------- تغییر رمز ---------------- */
  function openPwModal(forced) {
    var back = document.getElementById('pwBack');
    if (!back) return;
    back.dataset.forced = forced ? '1' : '';
    back.hidden = false;
    document.getElementById('pwMsg').textContent = forced
      ? 'برای ادامه باید رمز عبور اولیهٔ خود را تغییر دهید (حداقل ۱۲ کاراکتر).'
      : 'رمز عبور فعلی و رمز جدید (حداقل ۱۲ کاراکتر) را وارد کنید.';
    setTimeout(function () { document.getElementById('pwCur').focus(); }, 60);
  }

  function bindPwModal() {
    var back = document.getElementById('pwBack');
    if (!back) return;
    document.getElementById('pwClose').addEventListener('click', function () {
      if (back.dataset.forced === '1') return; /* اجباری: نبستنی */
      back.hidden = true;
    });
    document.getElementById('pwForm').addEventListener('submit', function (e) {
      e.preventDefault();
      var cur = document.getElementById('pwCur').value;
      var next = document.getElementById('pwNext').value;
      var msg = document.getElementById('pwMsg');
      if (next.length < 12) { msg.textContent = 'رمز جدید باید حداقل ۱۲ کاراکتر باشد.'; return; }
      if (next !== document.getElementById('pwNext2').value) { msg.textContent = 'تکرار رمز جدید یکسان نیست.'; return; }
      api('POST', 'api/auth/password', { current: cur, next: next }).then(function () {
        back.hidden = true;
        if (window.toast) toast('رمز عبور تغییر کرد؛ سایر نشست‌های شما بسته شد.', 'ok');
        if (back.dataset.forced === '1') {
          back.dataset.forced = '';
          st.user.mustChangePassword = false;
        }
      }).catch(function (e) {
        msg.textContent = (e && e.message) || 'تغییر رمز ناموفق بود.';
      });
    });
  }

  function forcePasswordChange() { openPwModal(true); }

  /* ---------------- نشست‌های من ---------------- */
  function openMySessions() {
    api('GET', 'api/auth/sessions').then(function (j) {
      var rows = (j.sessions || []).map(function (s) {
        return '<tr><td>' + (s.current ? '<b>این دستگاه</b>' : '—') + '</td><td dir="ltr">' + escA(s.ip) +
          '</td><td>' + escA(s.userAgent) + '</td><td>' + escA((s.lastSeenAt || '').replace('T', ' ').slice(0, 16)) + '</td></tr>';
      }).join('');
      dlg('نشست‌های فعال من', '<table class="admin-tbl"><thead><tr><th>فعال</th><th>IP</th><th>مرورگر</th><th>آخرین فعالیت</th></tr></thead><tbody>' +
        (rows || '<tr><td colspan="4">نشستی نیست</td></tr>') + '</tbody></table>' +
        '<div class="dlg-actions"><button class="btn btn-danger" id="killAllSessions">خروج از همهٔ دستگاه‌ها</button></div>', function (root) {
          root.querySelector('#killAllSessions').addEventListener('click', function () {
            api('POST', 'api/auth/logout-all').then(function () { location.href = 'login'; });
          });
        });
    });
  }

  /* ---------------- تعارض ویرایش — ادغام سه‌طرفه (مأموریت ۳.۱) ----------------
   *
   * «ذخیرهٔ دوبارهٔ من» دیگر نسخهٔ قدیمی را کورکورانه روی دادهٔ دیگران نمی‌نویسد.
   *
   * الگوریتم: base = آخرین نسخهٔ مورد توافق (LGStore.baseState)، mine = state
   * جاری این صفحه، theirs = آخرین state سرور. برای هر رکورد/فیلد:
   *   - فقط یکی تغییر داده → همان تغییر برنده (ادغام خودکار)
   *   - هیچ‌کدام تغییر نداده → مقدار base
   *   - هر دو تغییر داده → تعارض واقعی؛ کاربر بخش‌های درگیر را می‌بیند و برای
   *     هر بخش «نسخهٔ من» یا «نسخهٔ همکار» را انتخاب می‌کند (ادغام کنترل‌شده).
   * هیچ دادهٔ ذخیره‌شده‌ای بدون هشدار روشن حذف نمی‌شود. */

  function sameJSON(a, b) {
    try { return JSON.stringify(a) === JSON.stringify(b); } catch (e) { return false; }
  }

  /* ادغام دو مجموعه رکورد (products/categories) بر پایهٔ base */
  function mergeRecords(baseList, myList, theirList, key, label, conflicts, auto) {
    var out = [], seen = {};
    var baseMap = {}, myMap = {}, theirMap = {};
    (baseList || []).forEach(function (r) { baseMap[r[key]] = r; });
    (myList || []).forEach(function (r) { myMap[r[key]] = r; });
    (theirList || []).forEach(function (r) { theirMap[r[key]] = r; });
    var ids = {};
    Object.keys(baseMap).concat(Object.keys(myMap), Object.keys(theirMap)).forEach(function (id) { ids[id] = true; });
    Object.keys(ids).forEach(function (id) {
      var b = baseMap[id], m = myMap[id], t = theirMap[id];
      if (m && t) {
        if (sameJSON(m, t)) { out.push(m); seen[id] = true; return; }
        if (sameJSON(b, m)) { out.push(t); seen[id] = true; auto.push(label + ' «' + (t.name || id) + '» توسط همکار'); return; }
        if (sameJSON(b, t)) { out.push(m); seen[id] = true; auto.push(label + ' «' + (m.name || id) + '» توسط شما'); return; }
        /* هر دو تغییر داده‌اند */
        conflicts.push({ section: label, id: id, name: (m.name || t.name || id) });
        out.push(null); /* جای‌نگهدار — با انتخاب کاربر پر می‌شود */
        seen[id] = '__CONFLICT__' + (conflicts.length - 1);
        return;
      }
      if (m && !t) {
        if (b && sameJSON(b, m)) return; /* من دست نزده‌ام و او حذف کرده → حذف */
        out.push(m); seen[id] = true; auto.push(label + ' «' + (m.name || id) + '» (جدید/ویرایش شما)'); return;
      }
      if (t && !m) {
        if (b && sameJSON(b, t)) return; /* او دست نزده و من حذف کرده‌ام → حذف */
        out.push(t); seen[id] = true; auto.push(label + ' «' + (t.name || id) + '» (جدید/ویرایش همکار)'); return;
      }
      /* هر دو حذف کرده‌اند → حذف */
    });
    return { out: out, seen: seen };
  }

  /* ادغام فیلد به فیلد یک شیء (company/settings) */
  function mergeFields(baseO, myO, theirO, label, conflicts, auto) {
    var out = {}, keys = {};
    Object.keys(baseO || {}).concat(Object.keys(myO || {}), Object.keys(theirO || {})).forEach(function (k) { keys[k] = true; });
    Object.keys(keys).forEach(function (k) {
      var b = (baseO || {})[k], m = (myO || {})[k], t = (theirO || {})[k];
      if (sameJSON(m, t)) { out[k] = m; return; }
      if (sameJSON(b, m)) { if (t !== undefined) auto.push(label + ': ' + k + ' توسط همکار'); out[k] = t; return; }
      if (sameJSON(b, t)) { if (m !== undefined) auto.push(label + ': ' + k + ' توسط شما'); out[k] = m; return; }
      conflicts.push({ section: label, id: k, name: k });
      out[k] = undefined; /* با انتخاب کاربر پر می‌شود */
    });
    return out;
  }

  /* ساخت state ادغام‌شده با انتخاب‌های کاربر برای بخش‌های درگیر */
  function buildMergedState(base, mine, theirs, choices) {
    var conflicts = [], auto = [];
    var merged = {
      v: Math.max(mine.v || 1, theirs.v || 1),
      company: {}, settings: {}, categories: [], products: [],
      meta: mine.meta || theirs.meta || {},
    };
    /* محصولات و دسته‌ها */
    var cats = mergeRecords(base.categories, mine.categories, theirs.categories, 'id', 'دسته‌بندی', conflicts, auto);
    var prods = mergeRecords(base.products, mine.products, theirs.products, 'id', 'محصول', conflicts, auto);
    merged.categories = cats.out.filter(function (r) { return r; });
    merged.products = prods.out.filter(function (r) { return r; });
    /* شرکت و تنظیمات */
    merged.company = mergeFields(base.company || {}, mine.company || {}, theirs.company || {}, 'اطلاعات شرکت', conflicts, auto);
    merged.settings = mergeFields(base.settings || {}, mine.settings || {}, theirs.settings || {}, 'تنظیمات/قالب', conflicts, auto);

    /* اعمال انتخاب کاربر روی بخش‌های درگیر */
    conflicts.forEach(function (c) {
      var pick = choices[c.section] || 'mine';
      if (c.section === 'محصول') {
        var src = pick === 'mine' ? mine.products : theirs.products;
        var rec = (src || []).filter(function (r) { return r.id === c.id; })[0];
        if (rec) merged.products.push(rec);
      } else if (c.section === 'دسته‌بندی') {
        var src = pick === 'mine' ? mine.categories : theirs.categories;
        var rec = (src || []).filter(function (r) { return r.id === c.id; })[0];
        if (rec) merged.categories.push(rec);
      } else {
        var src = pick === 'mine' ? (mine[c.section === 'اطلاعات شرکت' ? 'company' : 'settings'])
                                 : (theirs[c.section === 'اطلاعات شرکت' ? 'company' : 'settings']);
        if (src && src[c.id] !== undefined) {
          if (c.section === 'اطلاعات شرکت') merged.company[c.id] = src[c.id];
          else merged.settings[c.id] = src[c.id];
        }
      }
    });
    return { merged: merged, conflicts: conflicts, auto: auto };
  }

  function handleConflict(latestRevision) {
    var back = document.getElementById('conflictBack');
    if (!back) return;
    back.hidden = false;

    document.getElementById('conflictTake').onclick = function () {
      back.hidden = true;
      location.reload(); /* آخرین نسخه از سرور + شروع تمیز */
    };

    /* «ادغام و ذخیرهٔ دوباره» (مأموریت ۳.۱): تغییرات هر دو طرف با هم ادغام می‌شود؛
       پذیرفتن Revision جدید به‌تنهایی مجوز بازنویسی اطلاعات قدیمی نیست. */
    document.getElementById('conflictRetry').onclick = function () {
      api('GET', 'api/state').then(function (res) {
        back.hidden = true;
        var S = window.LGStore;
        if (!res || !res.state || !S || !S.baseState || !window.state) {
          /* پایه‌ای برای ادغام نیست (مثلاً اولین بار) → انتخاب صریح و هشدار روشن */
          showNoBaseWarning(latestRevision);
          return;
        }
        var base = S.baseState;
        var mine = window.state;
        var theirsRaw = res.state;
        var vres = window.PriceValidate.validateState(theirsRaw);
        if (!vres.ok) { location.reload(); return; }
        var theirs = vres.state;
        var build = function (choices) { return buildMergedState(base, mine, theirs, choices); };
        var first = build({});
        if (first.conflicts.length === 0) {
          applyMerged(first, latestRevision);
          return;
        }
        /* تعارض واقعی → نمایش رکوردهایی که هر دو تغییر داده‌اند + انتخاب کنترل‌شده */
        showConflictResolution(first, build, latestRevision);
      }).catch(function () { /* سرور در دسترس نیست → همان دیالوگ بماند */ back.hidden = false; });
    };
    document.getElementById('conflictKeep').onclick = function () { back.hidden = true; };
  }

  /* اعمال state ادغام‌شده و ذخیره با Revision جدید */
  function applyMerged(build, latestRevision) {
    var S = window.LGStore;
    if (typeof latestRevision === 'number') S.stateRevision = latestRevision;
    window.state = build.merged;
    if (window.renderAll) renderAll();
    if (build.auto && build.auto.length && window.toast) {
      toast('ادغام شد: ' + build.auto.slice(0, 3).join('، ') + (build.auto.length > 3 ? '…' : ''), 'ok', 4500);
    }
    if (window.persist) window.persist();
  }

  /* دیالوگ تعارض واقعی: بخش‌های درگیر + انتخاب نسخه در هر بخش (مأموریت ۳.۱) */
  function showConflictResolution(build, buildWith, latestRevision) {
    var bySection = {};
    build.conflicts.forEach(function (c) {
      (bySection[c.section] = bySection[c.section] || []).push(c.name);
    });
    var rows = Object.keys(bySection).map(function (sec) {
      var names = bySection[sec].slice(0, 6).join('، ') + (bySection[sec].length > 6 ? '…' : '');
      return '<tr><td>' + escA(sec) + '</td><td>' + escA(names) + '</td>' +
        '<td class="cf-choice" data-section="' + escA(sec) + '">' +
        '<label><input type="radio" name="cf-' + escA(sec) + '" value="mine" checked> نسخهٔ من</label> ' +
        '<label><input type="radio" name="cf-' + escA(sec) + '" value="theirs"> نسخهٔ همکار</label></td></tr>';
    }).join('');
    var autoNote = build.auto.length
      ? '<p class="m-msg" style="font-size:12.5px;color:#059669">ادغام خودکار: ' + escA(build.auto.slice(0, 4).join('؛ ')) + (build.auto.length > 4 ? '…' : '') + '</p>'
      : '';
    dlg('تعارض واقعی — تعیین تکلیف بخش‌های درگیر',
      autoNote +
      '<p class="m-msg" style="font-size:13px">هر دو شما این موارد را تغییر داده‌اید. برای هر بخش انتخاب کنید کدام نسخه نگه داشته شود — بقیهٔ تغییراتِ بدون تعارض، خودکار ادغام شده‌اند:</p>' +
      '<table class="admin-tbl"><thead><tr><th>بخش</th><th>موارد درگیر</th><th>انتخاب</th></tr></thead><tbody>' + rows + '</tbody></table>',
      function (root) {
        /* دکمهٔ ذخیره داخل همین ریشه ساخته و بسته می‌شود تا ترتیب ساخت تضمین شود */
        var acts = document.createElement('div');
        acts.className = 'dlg-actions';
        acts.innerHTML = '<button class="btn btn-primary" id="cfSave">ادغام و ذخیره</button>';
        root.querySelector('.modal-body').appendChild(acts);
        acts.querySelector('#cfSave').addEventListener('click', function () {
          var choices = {};
          root.querySelectorAll('.cf-choice').forEach(function (td) {
            var sec = td.dataset.section;
            var sel = td.querySelector('input:checked');
            if (sel) choices[sec] = sel.value;
          });
          var final = buildWith(choices);
          root.remove();
          applyMerged(final, latestRevision);
        });
      });
  }

  /* بدون پایهٔ ادغام: بازنویسی فقط با هشدار روشن و تصمیم صریح (مأموریت ۳.۱) */
  function showNoBaseWarning(latestRevision) {
    dlg('بازنویسی داده‌های همکار',
      '<p class="m-msg" style="color:#b91c1c">ادغام خودکار برای این وضعیت ممکن نیست (پایهٔ مقایسه در این نشست موجود نیست).</p>' +
      '<p class="m-msg" style="font-size:13px">اگر ادامه دهید، تغییرات ذخیره‌شدهٔ همکار شما روی سرور <b>جایگزین</b> می‌شود و قابل بازگشت نیست. پیشنهاد: «بارگذاری آخرین نسخه» و اعمال دوبارهٔ تغییرات.</p>' +
      '<div class="dlg-actions"><button class="btn btn-ghost" id="nbCancel">انصراف</button>' +
      '<button class="btn btn-danger" id="nbForce">بازنویسی با مسئولیت خودم</button></div>',
      function (root) {
        root.querySelector('#nbCancel').addEventListener('click', function () { root.remove(); });
        root.querySelector('#nbForce').addEventListener('click', function () {
          root.remove();
          var S = window.LGStore;
          if (typeof latestRevision === 'number') S.stateRevision = latestRevision;
          if (window.persist) window.persist();
        });
      });
  }

  /* ---------------- بنر دادهٔ مشترک بر پایهٔ Revision (مأموریت ۳.۴) ----------------
   * تشخیص تغییرات دیگران از روی «شمارهٔ نسخهٔ سرور» است، نه تعداد رکوردها؛
   * تغییر قیمت/توضیحات/تنظیمات/شرکت هم دیده می‌شود. Polling اضافه‌ای لازم نیست:
   * همان نبض /api/health موجود (هر ۴ ثانیه) Revision را هم می‌آورد. */
  function watchSharedData() {
    var S = window.LGStore;
    if (!S || !S.watchEngine) return;
    var knownRevision = null;
    var check = function (info) {
      if (!info || typeof info.revision !== 'number') return;
      if (knownRevision === null) { knownRevision = info.revision; return; }
      if (info.revision !== knownRevision) {
        var mine = (typeof S.stateRevision === 'number') ? S.stateRevision : -2;
        knownRevision = info.revision;
        /* نسخهٔ سرور از نسخهٔ محلی ما جلو زده → کسی دیگر ذخیره کرده است.
           اگر خودمان همین الان ذخیره کردیم، stateRevision هم تازه شده و بنری نمایش داده نمی‌شود. */
        if (info.revision !== mine) {
          var b = document.getElementById('sharedBar');
          if (b) b.hidden = false;
        }
      }
    };
    S.watchEngine(function (status, info) { if (status === 'connected') check(info); });
    var bar = document.createElement('div');
    bar.id = 'sharedBar';
    bar.className = 'engine-banner shared';
    bar.hidden = true;
    bar.innerHTML = '' + icon('info', 14) + ' <b>داده‌های مشترک توسط کاربر دیگری به‌روز شده است.</b>' +
      ' <button class="btn btn-ghost btn-sm" id="sharedReload">بارگذاری نسخهٔ جدید</button>' +
      ' <span>(تغییرات ذخیره‌نشدهٔ شما با بارگذاری مجدد از بین می‌رود)</span>';
    var eng = document.getElementById('engineBanner');
    if (eng && eng.parentNode) eng.parentNode.insertBefore(bar, eng);
    bar.addEventListener('click', function (e) {
      if (e.target && e.target.id === 'sharedReload') location.reload();
    });
  }

  /* ---------------- دیالوگ عمومی ---------------- */
  function dlg(title, html, onMount, wide) {
    var old = document.getElementById('muDlg');
    if (old) old.remove();
    var back = document.createElement('div');
    back.className = 'backdrop';
    back.id = 'muDlg';
    back.innerHTML = '<div class="modal' + (wide ? ' modal-wide' : '') + '">' +
      '<div class="modal-head"><h3 class="m-title">' + escA(title) + '</h3>' +
      '<button class="btn-icon x" id="muDlgX">' + icon('x', 14) + '</button></div>' +
      '<div class="modal-body mu-dlg-body">' + html + '</div></div>';
    document.body.appendChild(back);
    document.getElementById('muDlgX').addEventListener('click', function () { back.remove(); });
    back.addEventListener('click', function (e) { if (e.target === back) back.remove(); });
    if (onMount) onMount(back);
    return back;
  }

  /* ================= پنل مدیریت (بخش ۶) ================= */

  function mountAdminPanel() {
    var sec = document.getElementById('tab-admin');
    if (!sec || sec.dataset.mounted) return;
    sec.dataset.mounted = '1';
    var roles = can('roles.view'), users = can('users.view'),
      audit = can('audit.view'), server = can('server.status');
    var html = '<div class="admin-wrap">';
    if (users) html += adminUsersCard();
    if (roles) html += adminRolesCard();
    if (can('sessions.view')) html += adminSessionsCard();
    if (audit) html += adminAuditCard();
    if (server) html += adminServerCard();
    html += '</div>';
    sec.innerHTML = html;
    bindAdminUsers();
    bindAdminRoles();
    bindAdminSessions();
    bindAdminAudit();
    bindAdminServer();
  }

  /* ---------- کاربران ---------- */
  function adminUsersCard() {
    return '<div class="card admin-card"><h3>' + icon('building', 14) + ' کاربران و دسترسی‌ها</h3>' +
      '<div class="sub">کاربران سرور، نقش‌ها و وضعیت حساب‌ها.</div>' +
      '<div class="admin-toolbar">' +
      '<input type="text" id="auSearch" placeholder="جست‌وجوی نام کاربری…">' +
      '<select id="auRole"><option value="">همهٔ نقش‌ها</option></select>' +
      '<select id="auStatus"><option value="">همه</option><option value="active">فعال</option><option value="inactive">غیرفعال</option></select>' +
      '<button class="btn btn-primary btn-sm" id="auNew">' + icon('plus', 14) + ' کاربر جدید</button>' +
      '</div><div id="auTbl"></div></div>';
  }

  function bindAdminUsers() {
    var sec = document.getElementById('tab-admin');
    if (!sec.querySelector('#auTbl')) return;
    var refresh = function () {
      api('GET', 'api/admin/roles').then(function (rj) {
        var sel = document.getElementById('auRole');
        (rj.roles || []).forEach(function (r) {
          if (!sel.querySelector('option[value="' + r.id + '"]')) {
            var o = document.createElement('option'); o.value = r.id; o.textContent = r.name;
            sel.appendChild(o);
          }
        });
      });
      var q = new URLSearchParams({
        q: document.getElementById('auSearch').value || '',
        role: document.getElementById('auRole').value || '',
        status: document.getElementById('auStatus').value || '',
      }).toString();
      return api('GET', 'api/admin/users?' + q).then(function (j) {
        var rows = (j.users || []).map(function (u) {
          return '<tr data-id="' + u.id + '" data-super="' + (u.roleId === 'role-superadmin' ? 1 : 0) + '">' +
            '<td><b>' + escA(u.username) + '</b><div class="dim">' + escA(u.displayName || '') + '</div></td>' +
            '<td>' + escA(u.roleName) + '</td>' +
            '<td>' + (u.active ? '<span class="pill ok">فعال</span>' : '<span class="pill off">غیرفعال</span>') + '</td>' +
            '<td>' + escA((u.lastLoginAt || '—').replace('T', ' ').slice(0, 16)) + '</td>' +
            '<td class="num">' + (u.activeSessions || 0) + '</td>' +
            '<td class="act">' +
            '<button class="btn-icon" data-act="edit" title="ویرایش">' + icon('edit', 14) + '</button> ' +
            '<button class="btn-icon" data-act="reset" title="بازنشانی رمز">' + icon('restore', 14) + '</button> ' +
            '<button class="btn-icon" data-act="kill" title="خاتمهٔ نشست‌ها">' + icon('x', 14) + '</button> ' +
            '<button class="btn-icon danger" data-act="del" title="حذف">' + icon('trash', 14) + '</button>' +
            '</td></tr>';
        }).join('');
        document.getElementById('auTbl').innerHTML = '<table class="admin-tbl"><thead><tr><th>کاربر</th><th>نقش</th>' +
          '<th>وضعیت</th><th>آخرین ورود</th><th>نشست</th><th>عملیات</th></tr></thead><tbody>' +
          (rows || '<tr><td colspan="6">کاربری نیست</td></tr>') + '</tbody></table>';
      });
    };
    ['auSearch', 'auRole', 'auStatus'].forEach(function (id) {
      var el = document.getElementById(id);
      if (el) el.addEventListener('change', refresh);
    });
    document.getElementById('auSearch').addEventListener('input', debounce(refresh, 350));
    var newBtn = document.getElementById('auNew');
    if (newBtn && can('users.create')) newBtn.addEventListener('click', function () { userEditor(null); });
    else if (newBtn) newBtn.disabled = true;

    document.getElementById('auTbl').addEventListener('click', function (e) {
      var btn = e.target.closest('button[data-act]');
      if (!btn) return;
      var tr = btn.closest('tr');
      var id = tr.dataset.id;
      var act = btn.dataset.act;
      if (act === 'edit') userEditor(id);
      if (act === 'reset' && can('users.reset')) {
        api('POST', 'api/admin/users/' + id + '/reset-password').then(function (j) {
          dlg('بازنشانی رمز عبور',
            '<p class="m-msg">رمز موقت برای تحویل به کاربر (فقط همین‌جا نمایش داده می‌شود و کاربر باید در اولین ورود آن را عوض کند):</p>' +
            '<input class="temp-pw" readonly value="' + escA(j.tempPassword) + '" onclick="this.select()">', null);
        }).catch(errToast);
      }
      if (act === 'kill' && can('sessions.revoke')) {
        api('POST', 'api/admin/users/' + id + '/revoke-sessions').then(refresh).then(function () { toastA('نشست‌های کاربر خاتمه یافت.'); }).catch(errToast);
      }
      if (act === 'del' && can('users.update')) {
        if (!window.confirm('این کاربر حذف شود؟ این عمل بازگشت ندارد.')) return;
        api('DELETE', 'api/admin/users/' + id).then(refresh).catch(errToast);
      }
    });
    sec._refreshUsers = refresh;
    refresh();
  }

  function userEditor(id) {
    var loadUser = id ? api('GET', 'api/admin/users').then(function (j) {
      return (j.users || []).filter(function (u) { return u.id === id; })[0];
    }) : Promise.resolve(null);
    Promise.all([loadUser, api('GET', 'api/admin/roles')]).then(function (res) {
      var u = res[0], roles = res[1].roles || [];
      var roleOpts = roles.filter(function (r) { return r.id !== 'role-superadmin' || st.user.isSuperAdmin; })
        .map(function (r) { return '<option value="' + r.id + '"' + (u && u.roleId === r.id ? ' selected' : '') + '>' + escA(r.name) + '</option>'; }).join('');
      var html = '<form id="auForm" class="form-grid">' +
        '<div class="field"><label>نام کاربری</label><input id="au-username" required ' + (u ? 'disabled' : '') + ' value="' + escA(u ? u.username : '') + '"></div>' +
        '<div class="field"><label>نام نمایشی</label><input id="au-display" value="' + escA(u ? u.displayName : '') + '"></div>' +
        (u ? '' : '<div class="field"><label>رمز عبور اولیه (حداقل ۱۲)</label><input id="au-password" type="password" required minlength="12"></div>') +
        '<div class="field"><label>نقش</label><select id="au-role">' + roleOpts + '</select></div>' +
        '<div class="field"><label>وضعیت</label><select id="au-active"><option value="1"' + (!u || u.active ? ' selected' : '') + '>فعال</option><option value="0"' + (u && !u.active ? ' selected' : '') + '>غیرفعال</option></select></div>' +
        '</form>';
      dlg(u ? 'ویرایش کاربر: ' + u.username : 'کاربر جدید', html, function (root) {
        root.querySelector('#auForm').addEventListener('submit', function (e) {
          e.preventDefault();
          var body = {
            displayName: root.querySelector('#au-display').value.trim(),
            role: root.querySelector('#au-role').value,
            active: root.querySelector('#au-active').value === '1',
          };
          var done = function () { root.remove(); if (refreshUsers()) refreshUsers()(); };
          if (u) {
            api('PATCH', 'api/admin/users/' + id, body).then(done).catch(errToast);
          } else {
            body.username = root.querySelector('#au-username').value.trim();
            body.password = root.querySelector('#au-password').value;
            api('POST', 'api/admin/users', body).then(done).catch(errToast);
          }
        });
      });
    });
  }

  function refreshUsers() {
    var sec = document.getElementById('tab-admin');
    return sec && sec._refreshUsers;
  }

  /* ---------- نقش‌ها + ماتریس مجوزها ---------- */
  function adminRolesCard() {
    return '<div class="card admin-card"><h3>' + icon('layers', 14) + ' نقش‌ها و ماتریس مجوزها</h3>' +
      '<div class="sub">نقش‌های سیستمی و سفارشی؛ مجوز هر نقش مستقل تنظیم می‌شود و بلافاصله سمت سرور اعمال می‌شود.</div>' +
      '<div class="admin-toolbar"><button class="btn btn-primary btn-sm" id="arNew">' + icon('plus', 14) + ' نقش جدید</button></div>' +
      '<div id="arWrap"></div></div>';
  }

  function bindAdminRoles() {
    var sec = document.getElementById('tab-admin');
    if (!sec.querySelector('#arWrap')) return;
    var refresh = function () {
      return Promise.all([api('GET', 'api/admin/roles'), api('GET', 'api/admin/permissions')]).then(function (res) {
        var roles = res[0].roles || [], perms = res[1].permissions || [];
        var groups = {};
        perms.forEach(function (p) {
          var g = p.key.split('.')[0];
          (groups[g] = groups[g] || []).push(p);
        });
        var gLabels = {
          categories: 'دسته‌بندی‌ها', products: 'محصولات', pricelists: 'لیست‌های قیمت',
          exports: 'خروجی‌ها', company: 'شرکت و تنظیمات', backup: 'پشتیبان‌گیری',
          users: 'کاربران', roles: 'نقش‌ها', audit: 'گزارش فعالیت', server: 'سرور',
        };
        var html = '';
        roles.forEach(function (r) {
          var rp = {}; (r.permissions || []).forEach(function (p) { rp[p] = true; });
          html += '<div class="role-card" data-id="' + r.id + '" data-system="' + (r.system ? 1 : 0) + '">' +
            '<div class="role-head"><b>' + escA(r.name) + '</b>' +
            (r.system ? '<span class="pill">سیستمی</span>' : '') +
            '<span class="dim">' + (r.userCount || 0) + ' کاربر</span>' +
            (r.id !== 'role-superadmin' && !r.system && can('roles.delete') ? '<button class="btn-icon danger" data-act="delRole" title="حذف نقش">' + icon('trash', 14) + '</button>' : '') +
            '</div>';
          if (r.id === 'role-superadmin') {
            html += '<div class="dim pad8">مدیر کل به‌طور پیش‌فرض همهٔ مجوزها را دارد و قابل محدودسازی نیست.</div>';
          } else {
            html += '<table class="perm-tbl"><thead><tr><th>بخش</th><th>مجوزها</th></tr></thead><tbody>';
            Object.keys(groups).forEach(function (g) {
              html += '<tr><td class="pg">' + (gLabels[g] || g) + '</td><td>';
              groups[g].forEach(function (p) {
                html += '<label class="perm-chip"><input type="checkbox" data-perm="' + p.key + '"' +
                  (rp[p.key] ? ' checked' : '') + '> ' + escA(p.description) + '</label>';
              });
              html += '</td></tr>';
            });
            html += '</tbody></table>' +
              '<div class="dlg-actions"><button class="btn btn-primary btn-sm" data-act="saveRole">ذخیرهٔ مجوزها</button></div>';
          }
          html += '</div>';
        });
        document.getElementById('arWrap').innerHTML = html;
      });
    };

    document.getElementById('arWrap').addEventListener('change', function () { /* انتخاب‌ها روی دکمهٔ ذخیره اعمال می‌شوند */ });
    document.getElementById('arWrap').addEventListener('click', function (e) {
      var del = e.target.closest('button[data-act="delRole"]');
      if (del) {
        var card = del.closest('.role-card');
        if (!window.confirm('این نقش حذف شود؟')) return;
        api('DELETE', 'api/admin/roles/' + card.dataset.id).then(refresh).catch(errToast);
        return;
      }
      var save = e.target.closest('button[data-act="saveRole"]');
      if (save) {
        var card = save.closest('.role-card');
        var perms = [];
        card.querySelectorAll('input[data-perm]:checked').forEach(function (c) { perms.push(c.dataset.perm); });
        api('PATCH', 'api/admin/roles/' + card.dataset.id, { permissions: perms })
          .then(function () { toastA('مجوزهای نقش ذخیره شد؛ نشست‌های اعضا برای اعمال تازه می‌شود.'); })
          .catch(errToast);
      }
    });
    var newBtn = document.getElementById('arNew');
    if (newBtn && can('roles.create')) newBtn.addEventListener('click', function () {
      var html = '<form id="arForm"><div class="field"><label>نام نقش</label><input id="ar-name" required placeholder="مثلاً: مسئول قیمت‌گذاری"></div></form>';
      dlg('نقش جدید', html, function (root) {
        root.querySelector('#arForm').addEventListener('submit', function (e) {
          e.preventDefault();
          api('POST', 'api/admin/roles', { name: root.querySelector('#ar-name').value.trim(), permissions: [] })
            .then(function () { root.remove(); refresh(); }).catch(errToast);
        });
      });
    });
    sec._refreshRoles = refresh;
    refresh();
  }

  /* ---------- نشست‌های فعال ---------- */
  function adminSessionsCard() {
    return '<div class="card admin-card"><h3>' + icon('eye', 14) + ' نشست‌های فعال سرور</h3>' +
      '<div class="sub">کاربران متصل، نشانی IP و آخرین فعالیت؛ نشست مشکوک را خاتمه دهید.</div>' +
      '<div id="asTbl"></div></div>';
  }

  function bindAdminSessions() {
    var sec = document.getElementById('tab-admin');
    if (!sec.querySelector('#asTbl')) return;
    var refresh = function () {
      return api('GET', 'api/admin/sessions').then(function (j) {
        var rows = (j.sessions || []).map(function (s) {
          return '<tr data-id="' + s.id + '"><td><b>' + escA(s.username) + '</b></td>' +
            '<td dir="ltr">' + escA(s.ip) + '</td><td>' + escA(s.userAgent) + '</td>' +
            '<td>' + escA((s.lastSeenAt || '').replace('T', ' ').slice(0, 16)) + '</td>' +
            '<td class="act"><button class="btn-icon danger" data-act="killSession" title="خاتمه">' + icon('x', 14) + '</button></td></tr>';
        }).join('');
        document.getElementById('asTbl').innerHTML = '<table class="admin-tbl"><thead><tr><th>کاربر</th><th>IP</th><th>مرورگر</th><th>آخرین فعالیت</th><th></th></tr></thead><tbody>' +
          (rows || '<tr><td colspan="5">نشست فعالی نیست</td></tr>') + '</tbody></table>';
      });
    };
    document.getElementById('asTbl').addEventListener('click', function (e) {
      var btn = e.target.closest('button[data-act="killSession"]');
      if (!btn) return;
      var tr = btn.closest('tr');
      api('DELETE', 'api/admin/sessions/' + tr.dataset.id).then(refresh).catch(errToast);
    });
    refresh();
    setInterval(function () {
      if (document.querySelector('.tab-btn[data-tab="admin"]').classList.contains('active')) refresh();
    }, 15000);
  }

  /* ---------- گزارش فعالیت ---------- */
  function adminAuditCard() {
    return '<div class="card admin-card"><h3>' + icon('calendar', 14) + ' گزارش فعالیت کاربران</h3>' +
      '<div class="sub">ورودها، تغییر داده‌ها و عملیات مدیریتی (اطلاعات محرمانه هرگز ثبت نمی‌شود).</div>' +
      '<div class="admin-toolbar">' +
      '<input type="text" id="adUser" placeholder="نام کاربری…">' +
      '<input type="text" id="adAction" placeholder="نوع عملیات (مثل auth یا user)…">' +
      '<button class="btn btn-outline btn-sm" id="adGo">اعمال فیلتر</button></div>' +
      '<div id="adTbl"></div></div>';
  }

  function bindAdminAudit() {
    var sec = document.getElementById('tab-admin');
    if (!sec.querySelector('#adTbl')) return;
    var refresh = function () {
      var q = new URLSearchParams();
      if (document.getElementById('adUser').value.trim()) q.set('user', document.getElementById('adUser').value.trim());
      if (document.getElementById('adAction').value.trim()) q.set('action', document.getElementById('adAction').value.trim());
      q.set('limit', '200');
      return api('GET', 'api/admin/audit?' + q.toString()).then(function (j) {
        var rows = (j.logs || []).map(function (l) {
          return '<tr><td>' + escA((l.at || '').replace('T', ' ').slice(0, 19)) + '</td>' +
            '<td><b>' + escA(l.username || '—') + '</b></td><td dir="ltr">' + escA(l.action) + '</td>' +
            '<td>' + escA(l.result) + '</td><td class="dim">' + escA(l.details || '') + '</td>' +
            '<td dir="ltr">' + escA(l.ip) + '</td></tr>';
        }).join('');
        document.getElementById('adTbl').innerHTML = '<table class="admin-tbl"><thead><tr><th>زمان</th><th>کاربر</th><th>عملیات</th><th>نتیجه</th><th>جزئیات</th><th>IP</th></tr></thead><tbody>' +
          (rows || '<tr><td colspan="6">رخدادی نیست</td></tr>') + '</tbody></table>';
      });
    };
    document.getElementById('adGo').addEventListener('click', refresh);
    sec._refreshAudit = refresh;
    refresh();
  }

  /* ---------- سرور ---------- */
  function adminServerCard() {
    return '<div class="card admin-card"><h3>' + icon('shield', 14) + ' وضعیت و تنظیمات سرور</h3>' +
      '<div id="srvBox">در حال دریافت…</div></div>';
  }

  function bindAdminServer() {
    var sec = document.getElementById('tab-admin');
    if (!sec.querySelector('#srvBox')) return;
    var refresh = function () {
      return api('GET', 'api/admin/server').then(function (s) {
        var editable = st.user.isSuperAdmin;
        var html = '<div class="srv-grid">' +
          srvCell('نسخهٔ موتور', escA(s.version)) +
          srvCell('شنود', escA(s.listen) + ':' + s.port) +
          srvCell('حالت شبکه', s.enabled && s.listen !== '127.0.0.1' ? '<span class="pill ok">روی شبکهٔ محلی</span>' : '<span class="pill">فقط همین رایانه (Loopback)</span>') +
          srvCell('TLS (HTTPS)', s.tls ? '<span class="pill ok">فعال</span>' : '<span class="pill off">غیرفعال</span>') +
          srvCell('نشانی کلاینت‌ها', s.enabled && s.listen !== '127.0.0.1'
            ? ('<code dir="ltr">' + (s.tls ? 'https' : 'http') + '://<آدرس-IP-سرور>:' + s.port + '</code>') : '—') +
          srvCell('زمان روشن بودن', Math.floor(s.uptimeSec / 3600) + ' ساعت و ' + Math.floor((s.uptimeSec % 3600) / 60) + ' دقیقه') +
          '</div>';
        if (editable) {
          html += '<div class="admin-toolbar">' +
            '<label class="switch"><input type="checkbox" id="srvEnabled"' + (s.enabled ? ' checked' : '') + '><span class="sl"></span></label> ' +
            '<span>فعال‌سازی دسترسی شبکه (پس از تغییر، سرور را ری‌استرت کنید)</span></div>' +
            '<div class="dim pad8">هشدار: با فعال‌سازی شبکه، رنجینگ روی ' + (s.listen === '127.0.0.1' ? '0.0.0.0 (همهٔ کارت‌های شبکه)' : escA(s.listen)) + ' می‌ماند؛ فایروال ویندوز را مطابق راهنمای استقرار تنظیم کنید. برای استفاده از اینترنت عمومی به‌جای شبکهٔ محلی، از VPN استفاده کنید.</div>' +
            '<div class="dlg-actions"><button class="btn btn-primary btn-sm" id="srvSave">ذخیرهٔ تنظیمات شبکه</button></div>';
        }
        sec.querySelector('#srvBox').innerHTML = html;
        var saveBtn = sec.querySelector('#srvSave');
        if (saveBtn) saveBtn.addEventListener('click', function () {
          var body = { enabled: sec.querySelector('#srvEnabled').checked, listen: s.enabled ? s.listen : '0.0.0.0' };
          if (body.enabled === false) body.listen = '127.0.0.1';
          api('PATCH', 'api/admin/server', body).then(function (r) {
            toastA(r.restartNeeded ? 'ذخیره شد — برای اعمال، سرویس سرور را ری‌استرت کنید.' : 'ذخیره شد.');
            refresh();
          }).catch(errToast);
        });
      });
    };
    sec._refreshServer = refresh;
    refresh();
  }

  function srvCell(label, val) {
    return '<div class="srv-cell"><div class="srv-l">' + label + '</div><div class="srv-v">' + val + '</div></div>';
  }

  /* ---------------- ابزار ---------------- */
  function errToast(e) { toastA((e && e.message) || 'خطای نامشخص'); }
  function toastA(msg) { if (window.toast) window.toast(msg, 'err', 5000); }
  function debounce(fn, ms) {
    var t = null;
    return function () {
      clearTimeout(t);
      t = setTimeout(fn, ms || 300);
    };
  }

  /* ---------------- عمومی ---------------- */
  st.api = api;
  st.bootstrap = bootstrap;
  st.can = can;
  st.applyPerms = applyPerms;
  st.mountAccount = mountAccount;
  st.handleConflict = handleConflict;
  st.mountAdminPanel = mountAdminPanel;
  st.bindPwModal = bindPwModal;
  st.openPwModal = openPwModal;
  st.serverMode = false;
  return st;
})();

window.LG_AUTH = LG_AUTH;
