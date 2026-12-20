/* ------------------------------------------------------------------
 * Help — مرکز راهنمای داخلی فارسی (بخش ۶ v1.5.0 · 2.1.1 فاز ۳)
 *
 * ویژگی‌ها:
 *   - کاتالوگ موضوعات از «منبع واحد» engine/help_topics.json:
 *       · حالت استندالون: همان کاتالوگ در Build درون‌خطی می‌شود.
 *       · حالت موتور/سرور: GET api/help/catalog — در حالت سرور
 *         «فیلترشده بر اساس مجوزهای مؤثر کاربر»؛ موضوع غیرمجاز نه در
 *         فهرست می‌آید، نه در جست‌وجو، نه با لینک مستقیم باز می‌شود.
 *         پنهان‌سازی صرفاً سمت JS کافی نیست؛ سرور محتوا را ارسال نمی‌کند.
 *   - هر موضوع Metadata مجوز دارد (all/any) — نگاشت کامل:
 *         docs/VISTORA-2.1.1-HELP-PERMISSION-MAPPING.md
 *   - جست‌وجو با نرمال‌سازی فارسی (ی/ك/نیم‌فاصله/ارقام) — فقط موضوعات مجاز
 *   - راهنمای زمینه‌ای: دکمه‌های «؟» (خود کارت/قابلیت با مجوزش پنهان می‌شود)
 *   - آموزش اولین اجرا (Onboarding) هم‌گام با تب‌های قابل مشاهدهٔ کاربر
 *   - تصاویر واقعی از خود برنامه (assets/help-shots — تعبیه‌شده در Build)
 * ------------------------------------------------------------------ */
'use strict';
var LGHelp = (function (g) {
  var SHOTS = g.LGHelpShots || {};

  var OB_KEY = 'pricelist_help_onboard_v1';
  /* (2.1.3 §۳) onboarding = ترجیح کاربر روی سرور در حالت engine؛
     localStorage فقط در Build مستقل (خارج از انتشار). */
  function engineMode() {
    try { return !!(g.LGStore && g.LGStore.mode === 'engine'); } catch (e) { return false; }
  }
  function onboarded() {
    if (engineMode() && g.LGUiPrefs) {
      var v = g.LGUiPrefs.get('onboarding');
      if (v !== null && v !== undefined) return !!v;
      /* مهاجرت یک‌بارهٔ مقدار قدیمی مرورگر → سرور */
      try {
        if (g.localStorage && g.localStorage.getItem(OB_KEY) === '1') { markOnboarded(); return true; }
      } catch (e) { }
      return false;
    }
    try { return g.localStorage && g.localStorage.getItem(OB_KEY) === '1'; } catch (e) { return false; }
  }
  function markOnboarded() {
    if (engineMode() && g.LGUiPrefs) { g.LGUiPrefs.save('onboarding', true); return; }
    try { g.localStorage && g.localStorage.setItem(OB_KEY, '1'); } catch (e) { }
  }

  /* ---------- کاتالوگ (2.1.1) ----------
   * INLINE_CATALOG در حالت استندالون با Build درون‌خطی می‌شود؛ در حالت
   * engine مقدار null است و بارگذاری از API انجام می‌شود. */
  var INLINE_CATALOG = __HELP_CATALOG__;

  var GROUPS = [];
  var TOPICS = [];
  var catalogError = null;

  function can(perm) {
    try {
      return !!(g.LG_AUTH && g.LG_AUTH.can) ? g.LG_AUTH.can(perm) : true;
    } catch (e) { return true; }
  }

  /* بارگذاری کاتالوگ؛ در حالت سرور فهرستِ مجاز از API می‌آید (سرور فیلتر
     کرده)؛ در حالت استندالون/محلی کاتالوگ کامل است. */
  function loadCatalog() {
    if (INLINE_CATALOG) {
      applyCatalog(INLINE_CATALOG);
      return Promise.resolve(true);
    }
    return fetch('api/help/catalog', { headers: { 'Accept': 'application/json' } })
      .then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      })
      .then(function (c) { applyCatalog(c); return true; })
      .catch(function (e) { catalogError = e && e.message ? e.message : 'خطا'; return false; });
  }

  function applyCatalog(c) {
    GROUPS = (c && c.groups) || [];
    TOPICS = (c && c.topics) || [];
    catalogError = null;
  }

  /* دفاع دوم سمت کلاینت (سرور مرجع است): در حالت سرور هر موضوعی که
     نتوان دید — حتی اگر ناخواسته در فهرست بود — این‌جا هم کنار می‌رود. */
  function topicVisible(t) {
    if (!t) return false;
    if (!g.LGStore || !g.LGStore.serverMode) return true; /* استندالون/محلی: همه */
    var A = g.LG_AUTH;
    if (!A || !A.can) return true;
    if (A.can('__super')) return true;
    var all = (t.perm && t.perm.all) || [];
    for (var i = 0; i < all.length; i++) if (!A.can(all[i])) return false;
    var any = (t.perm && t.perm.any) || [];
    if (any.length) {
      for (var j = 0; j < any.length; j++) if (A.can(any[j])) return true;
      return false;
    }
    return true;
  }

  function allowedTopics() {
    return TOPICS.filter(topicVisible);
  }

  /* ---------- نرمال‌سازی فارسی برای جست‌وجو ---------- */
  function normFa(s) {
    return String(s || '').toLowerCase()
      .replace(/\u200c/g, ' ')            /* نیم‌فاصله → فاصله */
      .replace(/[\u064a\u0640]/g, '\u06cc') /* ي/کشیده → ی */
      .replace(/\u0643/g, '\u06a9')       /* ك → ک */
      .replace(/[\u0660-\u0669]/g, function (d) { return String(d.charCodeAt(0) - 0x0660); })
      .replace(/[\u06f0-\u06f9]/g, function (d) { return String(d.charCodeAt(0) - 0x06f0); })
      .replace(/\s+/g, ' ')
      .trim();
  }

  function searchText(t) {
    if (!t._search) t._search = normFa(t.title + ' ' + t.kw + ' ' + t.body.replace(/<[^>]+>/g, ' '));
    return t._search;
  }

  /* جست‌وجو: امتیاز = عنوان > کلیدواژه > متن؛ فقط موضوعاتِ مجازِ این کاربر */
  function search(q) {
    var pool = allowedTopics();
    q = normFa(q);
    if (!q) return pool.slice();
    var words = q.split(' ').filter(Boolean);
    return pool.map(function (t) {
      var title = normFa(t.title), kw = normFa(t.kw), text = searchText(t);
      var score = 0;
      words.forEach(function (w) {
        if (title.indexOf(w) >= 0) score += 5;
        if (kw.indexOf(w) >= 0) score += 3;
        if (text.indexOf(w) >= 0) score += 1;
      });
      return { t: t, score: score };
    }).filter(function (r) { return r.score > 0; })
      .sort(function (a, b) { return b.score - a.score; })
      .map(function (r) { return r.t; });
  }

  function topicById(id) {
    for (var i = 0; i < TOPICS.length; i++) if (TOPICS[i].id === id) return TOPICS[i];
    return null;
  }

  function relatedOf(t) {
    var ids = [];
    allowedTopics().forEach(function (o) { if (o.g === t.g && o.id !== t.id) ids.push(o.id); });
    return ids.slice(0, 4);
  }

  /* ---------- رندر ---------- */
  function esc(s) {
    return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }

  function listHtml(results, activeId) {
    var html = '';
    GROUPS.forEach(function (gr) {
      var items = results.filter(function (t) { return t.g === gr.id; });
      if (!items.length) return;
      html += '<div class="hp-group">' + esc(gr.title) + '</div>';
      items.forEach(function (t) {
        html += '<button type="button" class="hp-item' + (t.id === activeId ? ' active' : '') + '" data-topic="' + t.id + '">' +
          (SHOTS[t.shot] ? '<img class="hp-item-thumb" src="' + SHOTS[t.shot] + '" alt="">' : '') +
          '<span>' + esc(t.title) + '</span></button>';
      });
    });
    if (!html) html = '<div class="hp-empty">موضوعی پیدا نشد — عبارت دیگری امتحان کنید.</div>';
    return html;
  }

  function contentHtml(t) {
    var rel = relatedOf(t);
    var relHtml = rel.length
      ? '<div class="hp-related"><span>موضوع‌های مرتبط:</span> ' +
        rel.map(function (id) {
          var o = topicById(id);
          return '<button type="button" class="hp-link" data-topic="' + o.id + '">' + esc(o.title) + '</button>';
        }).join(' ') + '</div>'
      : '';
    return '<h3 class="hp-title">' + esc(t.title) + '</h3>' +
      (SHOTS[t.shot] ? '<img class="hp-shot" src="' + SHOTS[t.shot] + '" alt="نمای واقعی برنامه">' : '') +
      '<div class="hp-body">' + t.body + '</div>' + relHtml;
  }

  var currentTopic = 'start';
  var lastResults = [];

  function renderList() {
    var list = document.getElementById('helpList');
    if (list) list.innerHTML = listHtml(lastResults, currentTopic);
  }
  function renderContent() {
    var t = topicById(currentTopic);
    /* (2.1.1) لینک مستقیم به موضوع غیرمجاز → رد؛ اولین موضوع مجاز جای آن */
    if (!t || !topicVisible(t)) t = allowedTopics()[0];
    if (!t) {
      var el0 = document.getElementById('helpContent');
      if (el0) el0.innerHTML = '<div class="hp-empty">' + esc(catalogError
        ? 'بارگذاری راهنما ناموفق بود (' + catalogError + ')'
        : 'موضوعی برای نمایش وجود ندارد.') + '</div>';
      return;
    }
    currentTopic = t.id;
    var el = document.getElementById('helpContent');
    if (el) {
      el.innerHTML = contentHtml(t);
      el.scrollTop = 0;
    }
  }

  function refreshAll() {
    lastResults = allowedTopics().slice();
    currentTopic = (topicById(currentTopic) && topicVisible(topicById(currentTopic)))
      ? currentTopic
      : (lastResults.length ? lastResults[0].id : 'start');
    renderList();
    renderContent();
  }

  function open(id) {
    var t = topicById(id);
    /* (2.1.1) موضوع غیرمجاز/ناموجود → رد و بازگشت به نخستین موضوع مجاز */
    if (!t || !topicVisible(t)) t = allowedTopics()[0];
    currentTopic = t ? t.id : 'start';
    document.getElementById('helpSearch').value = '';
    lastResults = allowedTopics().slice();
    renderList();
    renderContent();
    var back = document.getElementById('helpBack');
    if (back) back.classList.add('open');
    var inp = document.getElementById('helpSearch');
    if (inp) inp.focus();
  }

  /* راهنمای زمینه‌ای: ؟ کنار امکانات */
  function openContextual(id) {
    open(id);
    var back = document.getElementById('helpBack');
    if (back && !back.classList.contains('open')) back.classList.add('open');
  }

  function onSearchInput() {
    var q = this.value || '';
    lastResults = search(q);
    currentTopic = lastResults.length ? lastResults[0].id : currentTopic;
    renderList();
    renderContent();
  }

  /* ---------- Onboarding (آموزش اولین اجرا) — هم‌گام با مجوزها ----------
   * perm: هر گام با مجوز دیدن همان بخش فیلتر می‌شود؛ گام عمومی = []. */
  var OB_STEPS = [
    {
      title: 'خوش آمدید 👋',
      perm: [],
      body: 'ویستورا، برنامهٔ آفلاین ساخت لیست قیمت و کاتالوگ است — بدون اینترنت، بدون حساب کاربری. این آموزش را می‌توانید همین حالا رد کنید و بعداً از «مرکز راهنما» دوباره ببینید.'
    },
    {
      title: '۱) شرکت و دسته‌ها',
      perm: { any: ['tabs.company', 'tabs.categories'] },
      body: 'در تب «شرکت و تنظیمات» نام، لوگو و تماس‌های خود را وارد کنید و واحد پول (تومان/ریال/دلار/یورو) را انتخاب کنید. در تب «دسته‌بندی‌ها» دسته‌های محصولات را بسازید.'
    },
    {
      title: '۲) محصولات',
      perm: { any: ['tabs.products'] },
      body: 'در تب «محصولات» کالاهای خود را با عکس، قیمت، تخفیف، برند، گارانتی و موجودی اضافه کنید. همه‌چیز خودکار ذخیره می‌شود.'
    },
    {
      title: '۳) طراحی با پیش‌نمایش زنده',
      perm: { any: ['tabs.preview'] },
      body: 'در تب «پیش‌نمایش و خروجی» یکی از ۱۳ تم تصویری را انتخاب کنید (تم فصل جاری پیشنهاد می‌شود). قالب‌بندی (A4/موبایل 9:19.5) و چیدمان (جدولی/کارتی/مجله‌ای) را تعیین کنید و با پنل کناری، استودیوی تم را همان‌جا کنار پیش‌نمایش تنظیم کنید.'
    },
    {
      title: '۴) خروجی و پشتیبان',
      perm: { any: ['tabs.preview', 'products.export'] },
      body: 'PDF، PNG، ZIP تصاویر، Excel، PowerPoint یا چاپ — پیش‌نمایش دقیقاً همان خروجی است. برای اطمینان، از «پشتیبان‌گیری» استفاده کنید. در نسخهٔ پرتابر، موتور محلی با آیکون کنار ساعت فعال می‌ماند و بستن مرورگر چیزی را از بین نمی‌برد.'
    },
  ];

  function stepVisible(s) {
    if (!s || !s.perm) return true;
    var any = s.perm.any || [];
    if (!any.length) return true;
    for (var i = 0; i < any.length; i++) if (can(any[i])) return true;
    return false;
  }
  function visibleSteps() { return OB_STEPS.filter(stepVisible); }

  function renderOnboard(step) {
    var steps = visibleSteps();
    var s = steps[step];
    var back = document.getElementById('onboardBack');
    if (!back || !s) { closeOnboard(); return; }
    back.classList.add('open');
    var dots = steps.map(function (_, i) {
      return '<span class="ob-dot' + (i === step ? ' on' : '') + (i < step ? ' done' : '') + '"></span>';
    }).join('');
    document.getElementById('obTitle').textContent = s.title;
    document.getElementById('obBody').textContent = s.body;
    document.getElementById('obDots').innerHTML = dots;
    document.getElementById('obPrev').hidden = step === 0;
    document.getElementById('obNext').textContent = (step === steps.length - 1) ? 'شروع می‌کنم' : 'بعدی';
    back.dataset.step = String(step);
  }

  function closeOnboard() {
    markOnboarded();
    var back = document.getElementById('onboardBack');
    if (back) back.classList.remove('open');
  }

  function showOnboarding() { renderOnboard(0); }
  function onboardingSeen() { return onboarded(); }

  /* ---------- نصب/نمایش مرکز راهنما ---------- */
  function mount() {
    var back = document.getElementById('helpBack');
    if (!back) return;

    /* ساختار مرکز راهنما داخل مودال */
    var head = back.querySelector('.modal-head');
    if (head && !document.getElementById('helpSearch')) {
      head.innerHTML = '<h3 class="m-title">مرکز راهنما</h3>' +
        '<div class="hp-search"><input type="text" id="helpSearch" placeholder="جست‌وجو در راهنما… (مثلاً: پشتیبان، تم، PDF)">' +
        '<button type="button" class="hp-replay" id="obReplay" title="نمایش آموزش اولین اجرا">آموزش اولین اجرا</button></div>' +
        '<button class="btn-icon x" id="helpClose">' + (typeof icon === 'function' ? icon('x', 14) : '×') + '</button>';
    }

    var bodyEl = back.querySelector('.modal-body');
    if (bodyEl && !document.getElementById('helpList')) {
      bodyEl.innerHTML = '<div class="hp-wrap">' +
        '<div class="hp-side" id="helpList"></div>' +
        '<div class="hp-main" id="helpContent"></div>' +
        '</div>';
    }

    var btnOpen = document.getElementById('btnHelp');
    if (btnOpen) btnOpen.addEventListener('click', function () { open('start'); });
    var btnClose = document.getElementById('helpClose');
    if (btnClose) btnClose.addEventListener('click', function () { back.classList.remove('open'); });
    back.addEventListener('click', function (e) { if (e.target === back) back.classList.remove('open'); });

    var search = document.getElementById('helpSearch');
    if (search) search.addEventListener('input', onSearchInput);

    /* کلیک‌های موضوع/لینک مرتبط (delegate) */
    bodyEl.addEventListener('click', function (e) {
      var b = e.target.closest ? e.target.closest('[data-topic]') : null;
      if (b) { currentTopic = b.dataset.topic; renderList(); renderContent(); }
    });

    /* راهنمای زمینه‌ای — دکمه‌های «؟» */
    document.addEventListener('click', function (e) {
      var c = e.target.closest ? e.target.closest('.ctx-help') : null;
      if (c && c.dataset.help) { e.preventDefault(); e.stopPropagation(); openContextual(c.dataset.help); }
    });

    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && back.classList.contains('open')) back.classList.remove('open');
    });

    var replay = document.getElementById('obReplay');
    if (replay) replay.addEventListener('click', function () {
      back.classList.remove('open');
      showOnboarding();
    });

    /* Onboarding: فقط اولین اجرا */
    var obBack = document.getElementById('onboardBack');
    if (obBack && !obBack.dataset.bound) {
      obBack.dataset.bound = '1';
      obBack.addEventListener('click', function (e) {
        var steps = visibleSteps();
        var step = parseInt(this.dataset.step || '0', 10);
        if (e.target.closest && e.target.closest('#obNext')) {
          if (step >= steps.length - 1) closeOnboard();
          else renderOnboard(step + 1);
        } else if (e.target.closest && e.target.closest('#obPrev')) {
          renderOnboard(Math.max(0, step - 1));
        } else if ((e.target.closest && e.target.closest('#obSkip')) || e.target === this) {
          closeOnboard();
        }
      });
    }

    /* (2.1.1) بارگذاری کاتالوگ (درون‌خطی در استندالون؛ API در موتور/سرور)
       سپس رندر. اگر جلسه منقضی شود (401) صفحه ورود جایگزین می‌شود. */
    loadCatalog().then(function () {
      currentTopic = 'start';
      refreshAll();
      var noOnboard = false;
      try { noOnboard = /[?&]no-onboarding/.test(g.location.search || ''); } catch (e) { }
      if (!onboarded() && !noOnboard) showOnboarding();
    });
  }

  return {
    mount: mount,
    open: open,
    openContextual: openContextual,
    search: search,
    showOnboarding: showOnboarding,
    onboardingSeen: onboardingSeen,
    topicById: topicById,
    topics: TOPICS,
    groups: GROUPS,
    visibleSteps: visibleSteps,
    allowedTopics: allowedTopics,
    loadCatalog: loadCatalog,
    catalogError: function () { return catalogError; },
  };
})(typeof window !== 'undefined' ? window : globalThis);
