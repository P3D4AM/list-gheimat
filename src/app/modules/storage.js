/* ------------------------------------------------------------------
 * Storage — لایهٔ اتصال به سرور (معماری Server-Only — ۳.۰)
 *
 * ویستورا از ۳.۰ فقط یک محصول سرور-محور دارد: همهٔ داده‌ها از طریق
 * موتور سرور (SQLite + پوشهٔ Data روی رایانهٔ مرکزی) خوانده/نوشته
 * می‌شوند و مرورگر هیچ دادهٔ تجاری را نگه نمی‌دارد.
 *
 * نقش این لایه:
 *   - تشخیص سرور (health) و نگه‌داری آخرین وضعیت
 *   - خواندن/نوشتن state با کنترل هم‌زمانی (revision)
 *   - پایش اتصال سرور (poll هر ۴ ثانیه؛ دو شکست → «قطع»)
 *   - مسیر مهاجرت یک‌بارهٔ دادهٔ قدیمی مرورگر (legacyRaw → api/migrate)
 *   - بکاپ/بازیابی/خروجی JSON
 *
 * نکتهٔ امنیتی: دادهٔ ورودی از هر مسیری هرگز «مطمئن» فرض نمی‌شود؛
 * خروجی این لایه باز هم از validateState عبور می‌کند (دفاع در عمق —
 * سمت سرور هم اعتبارسنجی مستقل انجام می‌دهد).
 * ------------------------------------------------------------------ */
'use strict';

var LG_STORE_KEY = 'pricelist_fa_v1';      /* فقط برای مهاجرت یک‌بارهٔ دادهٔ قدیمی مرورگر */

var LGStore = (function (g) {
  var st = {
    mode: 'engine',            /* Server-Only: همیشه engine (سرور) */
    ready: false,              /* detect تمام شده؟ */
    engineInfo: null,          /* آخرین پاسخ /api/health */
    serverMode: true,          /* Server-Only: همیشه سرور */
    STORE_KEY: LG_STORE_KEY,
  };

  /* ---------- ابزار HTTP ---------- */
  /* خطا همیشه err.status دارد تا UI بتواند 401/403/409 را تشخیص دهد */
  function api(method, path, body) {
    return fetch(path, {
      method: method,
      headers: { 'Content-Type': 'application/json; charset=utf-8' },
      body: body === undefined ? undefined : JSON.stringify(body),
    }).then(function (r) {
      if (!r.ok) return r.text().then(function (t) {
        var msg = '', parsed = null;
        try { parsed = JSON.parse(t); msg = (parsed || {}).error || t; } catch (e) { msg = t; }
        var err = new Error('HTTP ' + r.status + (msg ? ': ' + String(msg).slice(0, 200) : ''));
        err.status = r.status;
        err.body = parsed;
        throw err;
      });
      return r.json();
    });
  }

  /* ---------- تشخیص سرور ---------- */
  /* health-check؛ در صورت نبود سرور → خطای مها (داده روی سرور در خطر نیست).
     (۳.۰) نشانی سرور همان جایی است که صفحه از آن سرو شده — همیشه هم‌مبدأ. */
  st.detect = function () {
    return api('GET', 'api/health').then(function (info) {
      st.mode = 'engine';
      st.engineInfo = info || {};
      st.serverMode = !!(info && info.mode === 'server');
      st.ready = true;
      return 'engine';
    }).catch(function (e) {
      st.ready = true;
      throw new Error('سرور VISTORA پاسخ نمی‌دهد (' + (e && e.message ? e.message : 'خطای شبکه') + '). ' +
        'داده‌های شما روی سرور محفوظ است؛ اتصال شبکه را بررسی کنید یا با مدیر سرور تماس بگیرید.');
    });
  };

  /* ---------- خواندن state ---------- */
  /* خروجی: state تاییدشده یا null (بدون دادهٔ قبلی) — نسخهٔ هم‌زمانی در st.stateRevision
     st.baseState = نمای مرجع «آخرین نسخهٔ مورد توافق» برای ادغام سه‌طرفه هنگام تعارض */
  st.stateRevision = -1;
  st.baseState = null;
  st.cloneState = function (s) {
    try { return JSON.parse(JSON.stringify(s)); } catch (e) { return null; }
  };
  st.load = function () {
    return api('GET', 'api/state').then(function (res) {
      if (typeof res.revision === 'number') st.stateRevision = res.revision;
      if (!res || !res.state) { st.baseState = null; return null; }
      var out = VAL.validateState(res.state);
      if (!out.ok) return null;   /* دفاع در عمق: سرور هم اعتبارسنجی کرده */
      st.baseState = st.cloneState(out.state);
      return out.state;
    });
  };

  /* ---------- نوشتن state ---------- */
  /* کنترل هم‌زمانی (Optimistic Concurrency): دو کاربر/تب هم‌زمان نمی‌توانند
     بی‌خبر همدیگر را بازنویسی کنند. تعارض = err.conflict=true + err.latestRevision؛
     UI دیالوگ «بارگذاری نسخهٔ جدید» نشان می‌دهد. */
  st.save = function (s) {
    var body = { state: s };
    if (typeof st.stateRevision === 'number' && st.stateRevision >= 0) {
      body.revision = st.stateRevision;
    }
    return api('PUT', 'api/state', body).then(function (res) {
      if (res && typeof res.revision === 'number') st.stateRevision = res.revision;
      /* ذخیرهٔ موفق = توافق جدید؛ نمای مرجع ادغام تازه شود */
      st.baseState = st.cloneState(s);
      return true;
    });
  };

  /* ---------- دادهٔ قدیمی مرورگر (مهاجرت یک‌بارهٔ کنترل‌شده — ۳.۰ فاز ۸) ---------- */
  st.legacyRaw = function () {
    try {
      var raw = g.localStorage ? g.localStorage.getItem(LG_STORE_KEY) : null;
      return raw ? { raw: raw, parsed: JSON.parse(raw) } : null;
    } catch (e) { return null; }
  };
  st.migrationStatus = function () { return api('GET', 'api/migration/status'); };
  st.migrateLegacy = function (rawState) { return api('POST', 'api/migrate', { state: rawState }); };
  /* حذف نسخهٔ مرورگری — فقط با تصمیم صریح کاربر و بعد از مهاجرت موفق */
  st.wipeLegacy = function () {
    try {
      g.localStorage.removeItem(LG_STORE_KEY);
      return true;
    } catch (e) { return false; }
  };

  /* ---------- بکاپ کامل ZIP ---------- */
  st.backupZip = function () { return api('POST', 'api/backup', {}); };
  st.restoreZip = function (file) {
    return fetch('api/restore', { method: 'POST', body: file })
      .then(function (r) { return r.json().then(function (j) { if (!r.ok) throw new Error(j.error || 'HTTP ' + r.status); return j; }); });
  };
  st.restoreStatus = function (id) {
    return fetch('api/restore/status?id=' + encodeURIComponent(id))
      .then(function (r) { return r.json().then(function (j) { if (!r.ok) throw new Error(j.error || 'HTTP ' + r.status); return j; }); });
  };
  /* بکاپ JSON کامل (عکس‌های درون‌سازی‌شده) — سرور می‌سازد */
  st.exportStateJson = function () {
    return fetch('api/export/json').then(function (r) {
      if (!r.ok) throw new Error('HTTP ' + r.status);
      return r.json();
    });
  };

  /* ---------- پایش اتصال سرور ---------- */
  /* هر ۴ ثانیه /api/health؛ دو شکست پی‌درپی → «قطع»، موفقیت → «وصل».
     گذار وضعیت به onChange(status, info, prevStatus) گزارش می‌شود؛ UI بنر
     «سرور در دسترس نیست» را نشان می‌دهد و با برگشتن سرور خودکار ادامه می‌دهد.
     پشتیبانی از «چند شنونده»: نوار قطعی + پایشگر دادهٔ مشترک هر دو خبردار می‌شوند.
     watchPoll — شنوندهٔ «هر نتیجهٔ نبض» (نه فقط گذار وضعیت) برای همگام‌سازی
     خودکار لایهٔ اشتراکی تم و بنر دادهٔ مشترک. */
  st.engineStatus = 'connecting';
  var engineListeners = [];
  var pollListeners = [];
  st.watchPoll = function (onInfo) {
    pollListeners.push(onInfo);
    ensureEnginePoll();
  };
  st.watchEngine = function (onChange) {
    engineListeners.push(onChange);
    ensureEnginePoll();
  };
  var enginePollTimer = null;
  function ensureEnginePoll() {
    if (enginePollTimer) return;
    var fails = 0;
    var report = function (status, info) {
      if (st.engineStatus === status) return;
      var prev = st.engineStatus;
      st.engineStatus = status;
      engineListeners.forEach(function (cb) {
        try { cb(status, info || null, prev); } catch (e) { }
      });
    };
    var poll = function () {
      api('GET', 'api/health').then(function (info) {
        fails = 0;
        st.engineInfo = info || st.engineInfo;
        st.serverMode = !!(info && info.mode === 'server');
        report('connected', info);
        pollListeners.forEach(function (cb) {
          try { cb(info || null); } catch (e) { }
        });
      }).catch(function (e) {
        /* 401 یعنی نشست منقضی شده → صفحهٔ ورود */
        if (e && e.status === 401) { location.href = 'login'; return; }
        fails++;
        if (fails >= 2) report('disconnected', null);
      });
    };
    poll();
    enginePollTimer = setInterval(poll, 4000);
    /* برگشت از خواب/فوکوس/شبکه: بلافاصله چک کن */
    g.addEventListener('focus', poll);
    g.addEventListener('online', poll);
    g.addEventListener('visibilitychange', function () { if (!document.hidden) poll(); });
  };

  return st;
})(typeof window !== 'undefined' ? window : globalThis);

/* نام‌های قدیمی برای سازگاری با بقیهٔ ماژول‌ها */
var STORE_KEY = LG_STORE_KEY;
