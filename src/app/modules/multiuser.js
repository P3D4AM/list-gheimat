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
    /* (مأموریت GUI ۲.۴) اولین اجرای سرور: به‌جای هدایت به صفحهٔ ورود،
       Wizard راه‌اندازی (بدون CMD/JSON) اجرا می‌شود. */
    var pendingSetup = !!(S && S.engineInfo && S.engineInfo.setupPending);
    return api('GET', 'api/auth/me').then(function (j) {
      setUser(j.user);
      st.booted = true;
      if (st.user.mustChangePassword) forcePasswordChange();
      applyPerms();
      mountAccount();
      watchSharedData();
      return 'server';
    }).catch(function (e) {
      if (e && e.status === 401) {
        if (pendingSetup && window.LG_ADMIN) {
          return LG_ADMIN.maybeWizard().then(function (ran) {
            if (ran) return 'wizard';
            location.href = 'login';
            return 'login';
          });
        }
        location.href = 'login';
        return 'login';
      }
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

  /* ---------------- پنهان‌سازی بر اساس مجوز (بخش ۱۰.۲ + 2.1.1 فاز ۱/۲) ----------------
   * اصل: پنهان‌سازی فقط UX است؛ اعمال واقعی مجوز در Backend است.
   * (2.1.1) نمایش هر تب با مجوز مستقل tabs.* کنترل می‌شود — مستقل از مجوزهای
   * محتوا و عملیات همان تب. ردیف‌ها/کارت‌های تب شرکت نیز مجوز دید مستقل
   * دارند و «پنهان» می‌شوند (نه صرفاً Disabled). */
  var GATES = [
    ['company', 'tabs.company'], ['cats', 'tabs.categories'],
    ['products', 'tabs.products'], ['preview', 'tabs.preview'],
  ];
  var HIDE_GATES = [
    /* کارت‌ها/ردیف‌های تب «شرکت و تنظیمات» — پنهان‌سازی کامل کارت (عنوان+توضیح+محتوا) */
    ['companyCard', 'company.view'],
    ['outputCard', 'settings.output.view'],
    ['demoCard', 'data.demo.view'],
    ['portableCard', 'data.portable.view'],
    /* گزینه‌ها/دکمه‌های عملیاتی — بدون مجوز، دیده نمی‌شوند */
    ['btnBackup', 'products.export'], ['btnRestore', 'products.import'],
    ['demoSeed', 'data.demo.manage'], ['demoZero', 'data.demo.manage'],
    ['zipBackup', 'backup.create'], ['zipRestoreBtn', 'backup.restore'],
    ['legacyWipe', 'backup.restore'],
    ['btnPDF', 'exports.pdf'], ['btnPNG', 'exports.png'], ['btnZIP', 'exports.zip'],
    ['btnPrint', 'exports.print'], ['btnExcel', 'exports.excel'], ['btnPPT', 'exports.pptx'],
    ['btnBackup2', 'products.export'],
  ];
  /* (2.1.2 PHASE 5) دکمه‌های عملیاتیِ بدون مجوز از DOM «حذف» می‌شوند — نه
     صرفاً Disabled (کشف ممیزی 2.1.2). عنصر حذف‌شده در بازسازی DOM و رفرش‌های
     بعدی هم فقط با مجوز برمی‌گردد (صفحهٔ ورود = DOM تازه). دکمه‌های عکس مودال
     محصول هم مجوز مستقل خودشان را می‌خواهند (products.images). */
  var REMOVE_GATES = [
    ['prodNew', 'products.create'], ['catAdd', 'categories.create'],
    ['p-photoPick', 'products.images'], ['p-photoRemove', 'products.images'],
  ];

  /* آیا این تب برای کاربر جاری قابل نمایش است؟ (دفاع در عمق برای switchTab) */
  function tabAllowed(name) {
    var map = {
      company: 'tabs.company', cats: 'tabs.categories',
      products: 'tabs.products', preview: 'tabs.preview',
    };
    if (map[name]) return can(map[name]);
    if (name === 'admin') {
      return can('tabs.admin') && adminHasSection();
    }
    return true;
  }

  function adminHasSection() {
    return !!(can('users.view') || can('roles.view') || can('audit.view') ||
      can('server.status') || can('sessions.view') || can('whatsapp.view'));
  }

  function applyPerms() {
    if (!st.serverMode) return;
    GATES.forEach(function (g) {
      var b = document.querySelector('.tab-btn[data-tab="' + g[0] + '"]');
      if (b) b.hidden = !can(g[1]);
    });
    HIDE_GATES.forEach(function (g) {
      var b = document.getElementById(g[0]);
      if (b) b.hidden = !can(g[1]);
    });
    REMOVE_GATES.forEach(function (g) {
      var b = document.getElementById(g[0]);
      if (b && !can(g[1])) b.remove(); /* حذف واقعی — نه Disabled */
    });
    /* تب مدیریت: مجوز مستقل tabs.admin + دست‌کم یک زیربخش مجاز (خودِ هر
       زیربخش مجوز مشخص خودش را می‌خواهد — مجوز مدیریتی واحد همه را باز نمی‌کند) */
    var adminTab = document.querySelector('.tab-btn[data-tab="admin"]');
    if (adminTab) adminTab.hidden = !(can('tabs.admin') && adminHasSection());
    /* کارت «سرور و شبکه» (فعال‌سازی از حالت Local) در حالت سرور معنا ندارد؛
       در حالت Local بدون مجوز سرور نمایش داده نمی‌شود (server.activation) */
    var lsc = document.getElementById('localServerCard');
    if (lsc && (!can('server.activation') || (window.LGStore && window.LGStore.serverMode))) lsc.hidden = true;
    /* فیلدهای شرکت: بدون company.update فقط خواندنی */
    if (!can('company.update')) {
      ['f-name', 'f-tagline', 'f-phone', 'f-mobile', 'f-email', 'f-website',
        'f-instagram', 'f-telegram', 'f-address', 'logoPick', 'logoRemove'
      ].forEach(function (id) { var el = document.getElementById(id); if (el) el.disabled = true; });
    }
    /* (2.1.1) واحد پول/عنوان سند — مجوز مستقل settings.output.update */
    if (!can('settings.output.update')) {
      ['f-currency', 'f-docTitle'].forEach(function (id) { var el = document.getElementById(id); if (el) el.disabled = true; });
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
    back.classList.add('open');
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
      back.classList.remove('open');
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
        back.classList.remove('open');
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
    back.classList.add('open');

    document.getElementById('conflictTake').onclick = function () {
      back.hidden = true;
      back.classList.remove('open');
      location.reload(); /* آخرین نسخه از سرور + شروع تمیز */
    };

    /* «ادغام و ذخیرهٔ دوباره» (مأموریت ۳.۱): تغییرات هر دو طرف با هم ادغام می‌شود؛
       پذیرفتن Revision جدید به‌تنهایی مجوز بازنویسی اطلاعات قدیمی نیست. */
    document.getElementById('conflictRetry').onclick = function () {
      api('GET', 'api/state').then(function (res) {
        back.hidden = true;
        back.classList.remove('open');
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
    document.getElementById('conflictKeep').onclick = function () { back.hidden = true; back.classList.remove('open'); };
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
    /* (2.1.3 §۶) هر نتیجهٔ نبض بررسی می‌شود — نه فقط گذار وضعیت (رفع باگ کتم‌شده) */
    S.watchPoll(function (info) { if (info) check(info); });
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
    back.className = 'backdrop open';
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

  /* زیرمنوهای بخش مدیریت (مأموریت GUI — ساختار خواسته‌شده):
     مدیریت ← سرور و اشتراک‌گذاری شبکه | کاربران | نقش‌ها و دسترسی‌ها | نشست‌ها | گزارش فعالیت */
  var ADMIN_SECTIONS = [
    ['server', 'سرور و شبکه', 'shield', 'server.status'],
    ['users', 'کاربران', 'building', 'users.view'],
    ['roles', 'نقش‌ها و دسترسی‌ها', 'layers', 'roles.view'],
    ['whatsapp', 'WhatsApp', 'telegram', 'whatsapp.view'],
    ['sessions', 'نشست‌ها', 'eye', 'sessions.view'],
    ['audit', 'گزارش فعالیت', 'calendar', 'audit.view'],
  ];

  function mountAdminPanel() {
    var sec = document.getElementById('tab-admin');
    if (!sec || sec.dataset.mounted) return;
    sec.dataset.mounted = '1';
    var avail = ADMIN_SECTIONS.filter(function (s) { return can(s[3]); });
    if (!avail.length) { sec.innerHTML = ''; return; }
    var nav = '<div class="admin-subnav">' + avail.map(function (s, i) {
      return '<button data-sec="' + s[0] + '"' + (i === 0 ? ' class="active"' : '') + '>' + icon(s[2], 13) + ' ' + s[1] + '</button>';
    }).join('') + '</div>';
    var panels = avail.map(function (s, i) {
      var inner = '';
      if (s[0] === 'server') inner = '<div id="snMount"></div>';
      if (s[0] === 'users') inner = adminUsersCard();
      if (s[0] === 'roles') inner = adminRolesCard();
      if (s[0] === 'whatsapp') inner = '<div id="waMount"></div>';
      if (s[0] === 'sessions') inner = adminSessionsCard();
      if (s[0] === 'audit') inner = adminAuditCard();
      return '<div class="admin-section' + (i === 0 ? ' active' : '') + '" data-panel="' + s[0] + '">' + inner + '</div>';
    }).join('');
    sec.innerHTML = nav + panels;

    /* جابه‌جایی زیربخش‌ها */
    sec.querySelector('.admin-subnav').addEventListener('click', function (e) {
      var b = e.target.closest('button[data-sec]');
      if (!b) return;
      sec.querySelectorAll('.admin-subnav button').forEach(function (x) { x.classList.remove('active'); });
      b.classList.add('active');
      sec.querySelectorAll('.admin-section').forEach(function (x) {
        x.classList.toggle('active', x.dataset.panel === b.dataset.sec);
      });
      /* بازدید = تازه‌سازی داده‌های همان بخش */
      if (b.dataset.sec === 'sessions' && sec._refreshSessions) sec._refreshSessions();
      if (b.dataset.sec === 'audit' && sec._refreshAudit) sec._refreshAudit();
      if (b.dataset.sec === 'users' && sec._refreshUsers) sec._refreshUsers();
      if (b.dataset.sec === 'roles' && sec._refreshRoles) sec._refreshRoles();
      if (b.dataset.sec === 'server' && window.LG_ADMIN) LG_ADMIN.refreshServerBox();
      if (b.dataset.sec === 'whatsapp' && window.LG_WA) LG_WA.refresh();
    });

    bindAdminUsers();
    bindAdminRoles();
    bindAdminSessions();
    bindAdminAudit();
    if (avail.some(function (s) { return s[0] === 'server'; }) && window.LG_ADMIN) {
      LG_ADMIN.mount(document.getElementById('snMount'));
    }
    /* (2.1.0 فاز ۴) پنل WhatsApp — فقط برای دارندگان whatsapp.view */
    if (avail.some(function (s) { return s[0] === 'whatsapp'; }) && window.LG_WA) {
      LG_WA.mount(document.getElementById('waMount'));
    }
  }

  /* ---------- کاربران ---------- */
  function adminUsersCard() {
    return '<div class="card admin-card"><h3>' + icon('building', 14) + ' کاربران</h3>' +
      '<div class="sub">حساب‌های کاربری سرور، نقش‌ها، وضعیت و آخرین فعالیت.</div>' +
      '<div class="admin-toolbar">' +
      '<input type="text" id="auSearch" placeholder="جست‌وجوی نام کاربری/نام نمایشی…">' +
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
        st._users = j.users || [];
        var rows = st._users.map(function (u) {
          return '<tr data-id="' + u.id + '" data-super="' + (u.roleId === 'role-superadmin' ? 1 : 0) + '">' +
            '<td><b>' + escA(u.username) + '</b><div class="dim">' + escA(u.displayName || '') + '</div></td>' +
            '<td>' + escA(u.roleName) + '</td>' +
            '<td>' + (u.active ? '<span class="pill ok">فعال</span>' : '<span class="pill off">غیرفعال</span>') +
            (u.mustChangePassword ? ' <span class="pill">تغییر رمز لازم</span>' : '') + '</td>' +
            '<td>' + faStamp(u.lastLoginAt) + '</td>' +
            '<td>' + faStamp(u.lastActivityAt) + '</td>' +
            '<td class="num">' + (u.activeSessions || 0) + '</td>' +
            '<td class="act">' +
            '<button class="btn-icon" data-act="details" title="جزئیات">' + icon('eye', 14) + '</button> ' +
            '<button class="btn-icon" data-act="edit" title="ویرایش">' + icon('edit', 14) + '</button> ' +
            '<button class="btn-icon" data-act="reset" title="بازنشانی رمز">' + icon('restore', 14) + '</button> ' +
            '<button class="btn-icon" data-act="kill" title="خاتمهٔ نشست‌ها">' + icon('x', 14) + '</button> ' +
            '<button class="btn-icon danger" data-act="del" title="حذف">' + icon('trash', 14) + '</button>' +
            '</td></tr>';
        }).join('');
        document.getElementById('auTbl').innerHTML = '<table class="admin-tbl"><thead><tr><th>کاربر</th><th>نقش</th>' +
          '<th>وضعیت</th><th>آخرین ورود</th><th>آخرین فعالیت</th><th>نشست</th><th>عملیات</th></tr></thead><tbody>' +
          (rows || '<tr><td colspan="7">کاربری نیست</td></tr>') + '</tbody></table>';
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
      var u = (st._users || []).filter(function (x) { return x.id === id; })[0] || {};
      if (act === 'details') userDetails(u);
      if (act === 'edit') userEditor(id);
      if (act === 'reset' && can('users.reset')) {
        LG_ADMIN.confirmDlg('بازنشانی رمز عبور',
          'رمز فعلی کاربر <b>' + escA(u.username) + '</b> بی‌اعتبار می‌شود و رمز موقت تازه ساخته می‌شود. ' +
          'همهٔ نشست‌های او هم خاتمه می‌یابد.',
          'بازنشانی', true, function () {
            api('POST', 'api/admin/users/' + id + '/reset-password').then(function (j) {
              dlg('رمز موقت ساخته شد',
                '<p class="m-msg">این رمز را به کاربر برسانید (فقط همین یک‌بار نمایش داده می‌شود و کاربر باید در اولین ورود آن را عوض کند):</p>' +
                '<input class="temp-pw" readonly value="' + escA(j.tempPassword) + '" onclick="this.select()">', null);
              refresh();
            }).catch(errToast);
          });
      }
      if (act === 'kill' && can('sessions.revoke')) {
        LG_ADMIN.confirmDlg('خاتمهٔ نشست‌های کاربر',
          'کاربر <b>' + escA(u.username) + '</b> از همهٔ دستگاه‌ها خارج می‌شود و باید دوباره وارد شود.',
          'خاتمه', true, function () {
            api('POST', 'api/admin/users/' + id + '/revoke-sessions').then(function () {
              okA('نشست‌های کاربر خاتمه یافت.');
              refresh();
            }).catch(errToast);
          });
      }
      if (act === 'del' && can('users.update')) {
        LG_ADMIN.confirmDlg('حذف کاربر',
          'حساب <b>' + escA(u.username) + '</b> و دسترسی‌هایش حذف می‌شود. این عمل بازگشت ندارد.',
          'حذف کاربر', true, function () {
            api('DELETE', 'api/admin/users/' + id).then(function () {
              okA('کاربر حذف شد.');
              refresh();
            }).catch(errToast);
          });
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
        '<div class="field"><label>نام کاربری</label><input id="au-username" required value="' + escA(u ? u.username : '') + '">' +
        (u ? '<div class="hint">تغییر نام کاربری، همهٔ نشست‌های او را خاتمه می‌دهد و باید دوباره وارد شود.</div>' : '') + '</div>' +
        '<div class="field"><label>نام نمایشی</label><input id="au-display" value="' + escA(u ? u.displayName : '') + '"></div>' +
        (u ? '' : '<div class="field"><label>رمز عبور اولیه (حداقل ۱۲)</label><input id="au-password" type="password" required minlength="12"></div>') +
        '<div class="field"><label>نقش</label><select id="au-role">' + roleOpts + '</select></div>' +
        '<div class="field"><label>وضعیت</label><select id="au-active"><option value="1"' + (!u || u.active ? ' selected' : '') + '>فعال</option><option value="0"' + (u && !u.active ? ' selected' : '') + '>غیرفعال</option></select></div>' +
        '<div class="field"><label class="switch"><input type="checkbox" id="au-must"' + (!u || u.mustChangePassword ? ' checked' : '') + '><span class="sl"></span></label> <span>الزام تغییر رمز در اولین ورود</span></div>' +
        (u ? '<details class="err-detail" style="margin-top:6px"><summary>دسترسی اختصاصی (پیشرفته)</summary>' +
          '<div class="dim">مجوزهای نقش مبنا؛ در صورت نیاز برای همین کاربر استثنا بگذارید. بدون انتخاب = فقط مجوزهای نقش.</div>' +
          '<div id="au-overrides" class="perm-ovr"></div></details>' : '') +
        '<div class="dlg-actions"><button class="btn btn-primary" type="submit">' + icon('save', 13) + ' ذخیره</button></div>' +
        '</form>';
      dlg(u ? 'ویرایش کاربر: ' + u.username : 'کاربر جدید', html, function (root) {
        /* مجوزهای اختصاصی: فهرست کامل با سه حالت (نقش/اجازه/ممنوع) */
        var ovBox = root.querySelector('#au-overrides');
        if (ovBox && can('users.update')) {
          api('GET', 'api/admin/permissions').then(function (pj) {
            var cur = u.overrides || {};
            ovBox.innerHTML = (pj.permissions || []).map(function (pp) {
              var sel = cur[pp.key];
              return '<label class="perm-chip"><select data-ov="' + escA(pp.key) + '">' +
                '<option value="">تابع نقش</option>' +
                '<option value="1"' + (sel === true ? ' selected' : '') + '>اجازه</option>' +
                '<option value="0"' + (sel === false ? ' selected' : '') + '>ممنوع</option>' +
                '</select> ' + escA(pp.description) + '</label>';
            }).join('');
          });
        }
        root.querySelector('#auForm').addEventListener('submit', function (e) {
          e.preventDefault();
          var sub = root.querySelector('#auForm button[type="submit"]');
          LG_ADMIN.busy(sub, true, 'در حال ذخیره…');
          var body = {
            displayName: root.querySelector('#au-display').value.trim(),
            role: root.querySelector('#au-role').value,
            active: root.querySelector('#au-active').value === '1',
            mustChangePassword: root.querySelector('#au-must').checked,
          };
          /* ویرایش: فقط فیلدهای واقعاً تغییرکرده فرستاده می‌شوند — ارسال فیلد
             بدون تغییر (نقش/وضعیت/مجوز) باعث ابطال بی‌دلیل نشست کاربر می‌شود.
             (2.1.1 فاز ۴) نام کاربری سیستمی هم قابل تغییر است — فقط هنگام تغییر واقعی. */
          if (u) {
            var un = root.querySelector('#au-username').value.trim();
            if (un !== u.username) body.username = un;
            if (body.role === u.roleId) delete body.role;
            if (body.active === u.active) delete body.active;
            if (body.mustChangePassword === !!u.mustChangePassword) delete body.mustChangePassword;
          }
          /* مجوزهای اختصاصی: فقط وقتی فرستاده می‌شود که (۱) انتخاب صریحی شده
             باشد یا (۲) کاربر قبلاً استثنا داشته و حالا همه «تابع نقش» شده‌اند.
             فرستادن همیشه‌ای = ابطال بی‌دلیل نشست کاربر (از جمله خودِ مدیر). */
          var ovs = {};
          var touched = false;
          root.querySelectorAll('select[data-ov]').forEach(function (s) {
            if (s.value !== '') { ovs[s.dataset.ov] = s.value === '1'; touched = true; }
          });
          var hasPriorOverrides = u && u.overrides && Object.keys(u.overrides).length > 0;
          var done = function () { sub.disabled = false; root.remove(); if (refreshUsers()) refreshUsers()(); };
          var fail = function (er) { LG_ADMIN.busy(sub, false); errToast(er); };
          if (u) {
            if (touched || hasPriorOverrides) body.permissions = ovs;
            api('PATCH', 'api/admin/users/' + id, body).then(done).catch(fail);
          } else {
            body.username = root.querySelector('#au-username').value.trim();
            body.password = root.querySelector('#au-password').value;
            api('POST', 'api/admin/users', body).then(done).catch(fail);
          }
        });
      });
    });
  }

  function refreshUsers() {
    var sec = document.getElementById('tab-admin');
    return sec && sec._refreshUsers;
  }

  function okA(msg) { if (window.toast) window.toast(msg, 'ok', 4000); }
  function faStamp(iso) {
    if (!iso) return '—';
    try {
      var d = new Date(iso);
      return d.toLocaleDateString('fa-IR') + ' ' + d.toLocaleTimeString('fa-IR', { hour: '2-digit', minute: '2-digit' });
    } catch (e) { return String(iso).replace('T', ' ').slice(0, 16); }
  }

  /* جزئیات کاربر (بخش ۳.۱): مشخصات + سابقهٔ عملیات مدیریتی مرتبط */
  function userDetails(u) {
    if (!u) return;
    var body =
      '<div class="srv-grid">' +
      '<div class="srv-cell"><div class="srv-l">نام کاربری</div><div class="srv-v">' + escA(u.username) + '</div></div>' +
      '<div class="srv-cell"><div class="srv-l">نام نمایشی</div><div class="srv-v">' + escA(u.displayName || '—') + '</div></div>' +
      '<div class="srv-cell"><div class="srv-l">نقش</div><div class="srv-v">' + escA(u.roleName) + '</div></div>' +
      '<div class="srv-cell"><div class="srv-l">وضعیت</div><div class="srv-v">' + (u.active ? 'فعال' : 'غیرفعال') + '</div></div>' +
      '<div class="srv-cell"><div class="srv-l">آخرین ورود</div><div class="srv-v">' + faStamp(u.lastLoginAt) + '</div></div>' +
      '<div class="srv-cell"><div class="srv-l">آخرین فعالیت</div><div class="srv-v">' + faStamp(u.lastActivityAt) + '</div></div>' +
      '<div class="srv-cell"><div class="srv-l">نشست‌های فعال</div><div class="srv-v">' + (u.activeSessions || 0) + '</div></div>' +
      '<div class="srv-cell"><div class="srv-l">تاریخ ایجاد</div><div class="srv-v">' + faStamp(u.createdAt) + '</div></div>' +
      '</div><div class="user-history"></div>';
    dlg('جزئیات کاربر: ' + u.username, body, function (root) {
      /* سابقهٔ عملیات مرتبط با این کاربر از گزارش فعالیت */
      if (can('audit.view')) {
        api('GET', 'api/admin/audit?user=' + encodeURIComponent(u.username) + '&limit=50').then(function (j) {
          var box = root.querySelector('.user-history');
          if (!box) return;
          var rows = (j.logs || []).map(function (l) {
            return '<tr><td>' + faStamp(l.at) + '</td><td dir="ltr">' + escA(l.action) + '</td>' +
              '<td>' + escA(l.result) + '</td><td class="dim">' + escA(l.details || '') + '</td></tr>';
          }).join('');
          box.innerHTML = '<h4 style="margin:14px 0 6px;font-size:12.5px">سابقهٔ عملیات (۵۰ مورد آخر)</h4>' +
            '<table class="admin-tbl"><thead><tr><th>زمان</th><th>عملیات</th><th>نتیجه</th><th>جزئیات</th></tr></thead><tbody>' +
            (rows || '<tr><td colspan="4">رخدادی نیست</td></tr>') + '</tbody></table>';
        }).catch(function () { });
      }
    }, true);
  }

  /* ---------- نقش‌ها + ماتریس مجوزها ---------- */
  function adminRolesCard() {
    return '<div class="card admin-card"><h3>' + icon('layers', 14) + ' نقش‌ها و دسترسی‌ها</h3>' +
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
          whatsapp: 'WhatsApp',
          /* (2.1.1 فاز ۱+۲) گروه‌های تازهٔ ماتریس کامل */
          tabs: 'نمایش تب‌ها', settings: 'تنظیمات خروجی',
          data: 'داده‌ها و پرتابل', engine: 'موتور و ویندوز',
        };
        st._roles = roles;
        var html = '';
        roles.forEach(function (r) {
          var rp = {}; (r.permissions || []).forEach(function (p) { rp[p] = true; });
          html += '<div class="role-card" data-id="' + r.id + '" data-system="' + (r.system ? 1 : 0) + '">' +
            '<div class="role-head"><b>' + escA(r.name) + '</b>' +
            (r.system ? '<span class="pill">سیستمی</span>' : '') +
            (r.userCount ? ' <button class="link-btn" data-act="roleUsers" title="نمایش کاربران این نقش"><span class="dim">' + faNum2(r.userCount) + ' کاربر ▾</span></button>' : '<span class="dim">بدون کاربر</span>') +
            /* (2.1.0 فاز ۳) تغییرنام/حذف برای «همهٔ» نقش‌ها آزاد است؛ محدودیت واقعی سمت سرور است: نقش دارای کاربر حذف نمی‌شود و مجوز مدیر کل تغییرناپذیر است */
            (can('roles.update') ? ' <button class="btn-icon" data-act="editRole" title="ویرایش نام و توضیح">' + icon('edit', 13) + '</button>' : '') +
            (can('roles.delete') ? '<button class="btn-icon danger" data-act="delRole" title="حذف نقش">' + icon('trash', 14) + '</button>' : '') +
            '</div>' +
            (r.description ? '<div class="dim pad8">' + escA(r.description) + '</div>' : '') +
            '<div class="role-user-list" data-role-users="' + r.id + '" hidden></div>';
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
              '<div class="dlg-actions"><button class="btn btn-primary btn-sm" data-act="saveRole">' + icon('save', 12) + ' ذخیرهٔ مجوزها</button></div>';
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
        var sysMsg = card.dataset.system === '1'
          ? '<br><span class="dim">این نقش سیستمی است؛ پس از حذف، در راه‌اندازی‌های بعدی بازنمی‌گردد.</span>'
          : '';
        LG_ADMIN.confirmDlg('حذف نقش',
          'نقش <b>' + escA(card.querySelector('.role-head b').textContent) + '</b> حذف می‌شود. نقش‌هایی که کاربر دارند حذف نمی‌شوند — ابتدا کاربران را به نقش دیگری منتقل کنید.' + sysMsg,
          'حذف نقش', true, function () {
            api('DELETE', 'api/admin/roles/' + card.dataset.id).then(function () {
              okA('نقش حذف شد.'); refresh();
            }).catch(errToast);
          });
        return;
      }
      var edit = e.target.closest('button[data-act="editRole"]');
      if (edit) {
        var card = edit.closest('.role-card');
        roleEditor(card.dataset.id, refresh);
        return;
      }
      var rusers = e.target.closest('[data-act="roleUsers"]');
      if (rusers) {
        var card = rusers.closest('.role-card');
        var box = card.querySelector('[data-role-users]');
        if (box.hidden) {
          var members = (st._users || []).filter(function (u) { return u.roleId === card.dataset.id; });
          box.innerHTML = members.length
            ? '<table class="admin-tbl"><thead><tr><th>کاربر</th><th>وضعیت</th><th>آخرین ورود</th></tr></thead><tbody>' +
              members.map(function (u) {
                return '<tr><td><b>' + escA(u.username) + '</b> <span class="dim">' + escA(u.displayName || '') + '</span></td>' +
                  '<td>' + (u.active ? '<span class="pill ok">فعال</span>' : '<span class="pill off">غیرفعال</span>') + '</td>' +
                  '<td>' + faStamp(u.lastLoginAt) + '</td></tr>';
              }).join('') + '</tbody></table>'
            : '<div class="dim pad8">کاربری با این نقش نیست.</div>';
          box.hidden = false;
        } else { box.hidden = true; }
        return;
      }
      var save = e.target.closest('button[data-act="saveRole"]');
      if (save) {
        var card = save.closest('.role-card');
        var perms = [];
        card.querySelectorAll('input[data-perm]:checked').forEach(function (c) { perms.push(c.dataset.perm); });
        LG_ADMIN.busy(save, true, 'در حال ذخیره…');
        api('PATCH', 'api/admin/roles/' + card.dataset.id, { permissions: perms })
          .then(function () {
            LG_ADMIN.busy(save, false);
            okA('مجوزهای نقش ذخیره شد؛ کاربران این نقش باید دوباره وارد شوند تا اعمال شود.');
            refresh();
          })
          .catch(function (er) { LG_ADMIN.busy(save, false); errToast(er); });
      }
    });
    var newBtn = document.getElementById('arNew');
    if (newBtn && can('roles.create')) newBtn.addEventListener('click', function () {
      roleEditor(null, refresh);
    });
    sec._refreshRoles = refresh;
    refresh();
  }

  function faNum2(n) {
    try { return Number(n || 0).toLocaleString('fa-IR'); } catch (e) { return String(n || 0); }
  }

  /* ایجاد/ویرایش نقش (بخش ۴.۲): نام + توضیح + انتخاب مجوزها از همان ماتریس */
  function roleEditor(id, refresh) {
    var loadRole = id ? api('GET', 'api/admin/roles').then(function (j) {
      return (j.roles || []).filter(function (r) { return r.id === id; })[0];
    }) : Promise.resolve(null);
    Promise.all([loadRole, api('GET', 'api/admin/permissions')]).then(function (res) {
      var r = res[0], perms = res[1].permissions || [];
      var rp = {}; ((r && r.permissions) || []).forEach(function (p) { rp[p] = true; });
      var groups = {};
      perms.forEach(function (pp) {
        var g = pp.key.split('.')[0];
        (groups[g] = groups[g] || []).push(pp);
      });
      var gLabels = {
        categories: 'دسته‌بندی‌ها', products: 'محصولات', pricelists: 'لیست‌های قیمت',
        exports: 'خروجی‌ها', company: 'شرکت و تنظیمات', backup: 'پشتیبان‌گیری',
        users: 'کاربران', roles: 'نقش‌ها', audit: 'گزارش فعالیت', server: 'سرور و شبکه',
        workspace: 'فضای کاری',
      };
      var permHTML = Object.keys(groups).map(function (g) {
        return '<tr><td class="pg">' + (gLabels[g] || g) + '</td><td>' +
          groups[g].map(function (pp) {
            return '<label class="perm-chip"><input type="checkbox" data-perm="' + pp.key + '"' +
              (rp[pp.key] ? ' checked' : '') + '> ' + escA(pp.description) + '</label>';
          }).join('') + '</td></tr>';
      }).join('');
      var isSuper = r && r.id === 'role-superadmin';
      var html = '<form id="arForm">' +
        '<div class="field"><label>نام نقش</label><input id="ar-name" required value="' + escA(r ? r.name : '') + '" placeholder="مثلاً: مسئول قیمت‌گذاری"></div>' +
        '<div class="field"><label>توضیح نقش (اختیاری)</label><input id="ar-desc" value="' + escA(r ? (r.description || '') : '') + '" placeholder="این نقش به چه کسی مناسب است؟"></div>' +
        (isSuper
          ? '<div class="notice warn">مجوزهای «' + escA(r.name) + '» کامل و غیرقابل محدودسازی است — تغییرنام این نقش ایمن است و هیچ خطری ندارد؛ قدرت نقش به شناسهٔ آن گره خورده است.</div>'
          : '<div class="field"><label>مجوزهای نقش</label>' +
            '<table class="perm-tbl"><tbody>' + permHTML + '</tbody></table></div>') +
        '<div class="dlg-actions"><button class="btn btn-primary" type="submit">' + icon('save', 13) + ' ذخیره</button></div>' +
        '</form>';
      dlg(r ? 'ویرایش نقش: ' + r.name : 'نقش جدید', html, function (root) {
        root.querySelector('#arForm').addEventListener('submit', function (e) {
          e.preventDefault();
          var sub = root.querySelector('#arForm button[type="submit"]');
          LG_ADMIN.busy(sub, true, 'در حال ذخیره…');
          var perms2 = [];
          root.querySelectorAll('input[data-perm]:checked').forEach(function (c) { perms2.push(c.dataset.perm); });
          var body = {
            name: root.querySelector('#ar-name').value.trim(),
            description: root.querySelector('#ar-desc').value.trim(),
          };
          if (!isSuper) {
            body.permissions = perms2; /* مجوز مدیر کل تغییرناپذیر است */
          }
          var done = function () { LG_ADMIN.busy(sub, false); root.remove(); refresh(); };
          var fail = function (er) { LG_ADMIN.busy(sub, false); errToast(er); };
          if (r) {
            api('PATCH', 'api/admin/roles/' + id, body).then(done).catch(fail);
          } else {
            api('POST', 'api/admin/roles', body).then(done).catch(fail);
          }
        });
      }, true);
    });
  }

  /* ---------- نشست‌های فعال ---------- */
  function adminSessionsCard() {
    return '<div class="card admin-card"><h3>' + icon('eye', 14) + ' نشست‌های فعال</h3>' +
      '<div class="sub">کاربران متصل، نشانی IP، زمان شروع و انقضا؛ نشست مشکوک را خاتمه دهید.</div>' +
      (can('sessions.revoke') ? '<div class="admin-toolbar">' +
        '<button class="btn btn-outline btn-sm" id="asKillAll">' + icon('x', 13) + ' ابطال همهٔ نشست‌ها (خروج همهٔ کاربران)</button></div>' : '') +
      '<div id="asTbl"></div></div>';
  }

  function bindAdminSessions() {
    var sec = document.getElementById('tab-admin');
    if (!sec.querySelector('#asTbl')) return;
    var refresh = function () {
      return api('GET', 'api/admin/sessions').then(function (j) {
        var rows = (j.sessions || []).map(function (s) {
          return '<tr data-id="' + s.id + '" data-user="' + escA(s.username) + '">' +
            '<td><b>' + escA(s.username) + '</b></td>' +
            '<td dir="ltr">' + escA(s.ip) + '</td><td>' + escA(s.userAgent) + '</td>' +
            '<td>' + faStamp(s.createdAt) + '</td>' +
            '<td>' + faStamp(s.lastSeenAt) + '</td>' +
            '<td>' + faStamp(s.expiresAt) + '</td>' +
            '<td class="act">' +
            '<button class="btn-icon" data-act="killUserSessions" title="خاتمهٔ همهٔ نشست‌های این کاربر">' + icon('x', 14) + '×</button> ' +
            '<button class="btn-icon danger" data-act="killSession" title="خاتمهٔ همین نشست">' + icon('x', 14) + '</button>' +
            '</td></tr>';
        }).join('');
        document.getElementById('asTbl').innerHTML = '<table class="admin-tbl"><thead><tr><th>کاربر</th><th>IP</th><th>مرورگر</th><th>شروع</th><th>آخرین فعالیت</th><th>انقضا</th><th></th></tr></thead><tbody>' +
          (rows || '<tr><td colspan="7">نشست فعالی نیست</td></tr>') + '</tbody></table>';
      });
    };
    document.getElementById('asTbl').addEventListener('click', function (e) {
      var btn = e.target.closest('button[data-act]');
      if (!btn) return;
      var tr = btn.closest('tr');
      if (btn.dataset.act === 'killSession') {
        LG_ADMIN.confirmDlg('خاتمهٔ نشست',
          'نشست <b>' + escA(tr.dataset.user) + '</b> از این دستگاه بسته می‌شود.',
          'خاتمه', true, function () {
            api('DELETE', 'api/admin/sessions/' + tr.dataset.id).then(function () {
              okA('نشست خاتمه یافت.'); refresh();
            }).catch(errToast);
          });
      }
      if (btn.dataset.act === 'killUserSessions') {
        var uname = tr.dataset.user;
        var u = (st._users || []).filter(function (x) { return x.username === uname; })[0];
        if (!u) { errToast('شناسایی کاربر ممکن نشد؛ از بخش کاربران خاتمه دهید.'); return; }
        LG_ADMIN.confirmDlg('خاتمهٔ همهٔ نشست‌های کاربر',
          'کاربر <b>' + escA(uname) + '</b> از همهٔ دستگاه‌ها خارج می‌شود.',
          'خاتمه', true, function () {
            api('POST', 'api/admin/users/' + u.id + '/revoke-sessions').then(function () {
              okA('همهٔ نشست‌های کاربر خاتمه یافت.'); refresh();
            }).catch(errToast);
          });
      }
    });
    var killAll = document.getElementById('asKillAll');
    if (killAll) killAll.addEventListener('click', function () {
      LG_ADMIN.confirmRevokeAll(function () {
        api('DELETE', 'api/admin/sessions').then(function (rj) {
          okA('همهٔ نشست‌ها باطل شد (' + rj.revoked + ' مورد) — چند لحظه دیگر دوباره وارد شوید.');
          setTimeout(function () { location.href = 'login'; }, 2500);
        }).catch(errToast);
      });
    });
    refresh();
    sec._refreshSessions = refresh;
    setInterval(function () {
      var adminBtn = document.querySelector('.tab-btn[data-tab="admin"]');
      if (!adminBtn || adminBtn.hidden) return;
      if (document.querySelector('.admin-subnav button[data-sec="sessions"].active')) refresh();
    }, 15000);
  }

  /* ---------- گزارش فعالیت ---------- */
  function adminAuditCard() {
    return '<div class="card admin-card"><h3>' + icon('calendar', 14) + ' گزارش فعالیت</h3>' +
      '<div class="sub">ورودها، تغییر داده‌ها و عملیات مدیریتی (اطلاعات محرمانه هرگز ثبت نمی‌شود).</div>' +
      '<div class="admin-toolbar">' +
      '<input type="text" id="adUser" placeholder="نام کاربری…">' +
      '<input type="text" id="adAction" placeholder="نوع عملیات (مثل auth یا user)…">' +
      '<input type="date" id="adFrom" title="از تاریخ">' +
      '<input type="date" id="adTo" title="تا تاریخ">' +
      '<select id="adResult"><option value="">همهٔ نتایج</option><option value="ok">موفق</option><option value="failed">ناموفق</option><option value="denied">رد‌شده</option></select>' +
      '<button class="btn btn-outline btn-sm" id="adGo">اعمال فیلتر</button>' +
      '<button class="btn btn-outline btn-sm" id="adCsv" title="خروجی CSV برای اکسل">' + icon('download', 13) + ' خروجی CSV</button>' +
      '</div><div id="adTbl"></div></div>';
  }

  function bindAdminAudit() {
    var sec = document.getElementById('tab-admin');
    if (!sec.querySelector('#adTbl')) return;
    var query = function () {
      var q = new URLSearchParams();
      if (document.getElementById('adUser').value.trim()) q.set('user', document.getElementById('adUser').value.trim());
      if (document.getElementById('adAction').value.trim()) q.set('action', document.getElementById('adAction').value.trim());
      if (document.getElementById('adResult').value) q.set('result', document.getElementById('adResult').value);
      if (document.getElementById('adFrom').value) q.set('from', document.getElementById('adFrom').value);
      if (document.getElementById('adTo').value) q.set('to', document.getElementById('adTo').value + 'T23:59:59Z');
      return q;
    };
    var refresh = function () {
      var q = query();
      q.set('limit', '200');
      return api('GET', 'api/admin/audit?' + q.toString()).then(function (j) {
        var rows = (j.logs || []).map(function (l, i) {
          return '<tr><td>' + faStamp(l.at) + '</td>' +
            '<td><b>' + escA(l.username || '—') + '</b></td><td dir="ltr">' + escA(l.action) + '</td>' +
            '<td>' + (l.result === 'ok' ? '<span class="pill ok">موفق</span>' :
              (l.result === 'denied' ? '<span class="pill off">رد</span>' : '<span class="pill">ناموفق</span>')) + '</td>' +
            '<td class="dim">' + escA((l.details || '').slice(0, 60)) + (l.details && l.details.length > 60 ?
              ' <a href="#" data-det="' + i + '">بیشتر…</a>' : '') + '</td>' +
            '<td dir="ltr">' + escA(l.ip) + '</td></tr>';
        }).join('');
        st._auditLogs = j.logs || [];
        document.getElementById('adTbl').innerHTML = '<table class="admin-tbl"><thead><tr><th>زمان</th><th>کاربر</th><th>عملیات</th><th>نتیجه</th><th>جزئیات</th><th>IP</th></tr></thead><tbody>' +
          (rows || '<tr><td colspan="6">رخدادی نیست</td></tr>') + '</tbody></table>';
      });
    };
    document.getElementById('adGo').addEventListener('click', refresh);
    var csvBtn = document.getElementById('adCsv');
    if (csvBtn) csvBtn.addEventListener('click', function () {
      var q = query();
      q.set('limit', '1000');
      q.set('format', 'csv');
      LG_ADMIN.busy(csvBtn, true, 'در حال ساخت…');
      fetch('api/admin/audit?' + q.toString(), { cache: 'no-store' }).then(function (r) {
        LG_ADMIN.busy(csvBtn, false);
        if (!r.ok) throw new Error('دریافت خروجی ناموفق');
        return r.blob();
      }).then(function (b) {
        var a = document.createElement('a');
        a.href = URL.createObjectURL(b);
        a.download = 'listgheimat-audit.csv';
        a.click();
        setTimeout(function () { URL.revokeObjectURL(a.href); }, 4000);
      }).catch(function (e) { LG_ADMIN.busy(csvBtn, false); errToast(e.message); });
    });
    /* جزئیات کامل یک ردیف */
    document.getElementById('adTbl').addEventListener('click', function (e) {
      var a = e.target.closest('a[data-det]');
      if (!a) return;
      e.preventDefault();
      var l = (st._auditLogs || [])[parseInt(a.dataset.det, 10)];
      if (l) dlg('جزئیات عملیات: ' + l.action,
        '<div class="srv-grid">' +
        '<div class="srv-cell"><div class="srv-l">زمان</div><div class="srv-v">' + faStamp(l.at) + '</div></div>' +
        '<div class="srv-cell"><div class="srv-l">کاربر</div><div class="srv-v">' + escA(l.username || '—') + '</div></div>' +
        '<div class="srv-cell"><div class="srv-l">بخش</div><div class="srv-v">' + escA(l.entity || '—') + '</div></div>' +
        '<div class="srv-cell"><div class="srv-l">نتیجه</div><div class="srv-v">' + escA(l.result) + '</div></div>' +
        '</div><div class="field"><label>جزئیات</label><pre class="err-detail-pre" dir="auto">' + escA(l.details || '') + '</pre></div>', null);
    });
    sec._refreshAudit = refresh;
    refresh();
  }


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
  /* (2.1.1 فاز ۱) دفاع در عمق: switchTab بدون مجوز تب را رد می‌کند */
  st.tabAllowed = tabAllowed;
  st.serverMode = false;
  return st;
})();

window.LG_AUTH = LG_AUTH;
