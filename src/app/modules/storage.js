/* ------------------------------------------------------------------
 * Storage — لایهٔ ذخیره‌سازی دوحالتی (هستهٔ معماری Portable — فاز ۲)
 *
 * دو حالت پشتیبانی می‌شود:
 *   'local'  — ذخیره در LocalStorage مرورگر (تک‌فایل HTML مستقل؛ مثل قبل)
 *   'engine' — ذخیره از طریق موتور محلی (SQLite + پوشهٔ Data)
 *
 * حالت Build با توکن __BUILD_MODE__ هنگام ساخت تعیین می‌شود:
 *   standalone → هرگز probe شبکه‌ای انجام نمی‌شود؛ رفتار دقیقاً مثل قبل.
 *   engine     → /api/health بررسی می‌شود؛ بدون موتور، برنامه باز نمی‌شود
 *                (داده در پوشهٔ Data سالم می‌ماند و LocalStorage دست نمی‌خورد).
 *
 * نکتهٔ امنیتی: دادهٔ ورودی از هر مسیری (localStorage یا پاسخ موتور)
 * هرگز «مطمئن» فرض نمی‌شود؛ خروجی این لایه باز هم از validateState عبور
 * می‌کند (دفاع در عمق — سمت موتور هم اعتبارسنجی مستقل انجام می‌دهد).
 * ------------------------------------------------------------------ */
'use strict';

var LG_STORE_KEY = 'pricelist_fa_v1';      // دادهٔ state (حالت محلی)
var LG_DARK_KEY = 'pricelist_dark_v1';      // تم روشن/تیره (تنظیم ظاهری مرورگر — در هر دو حالت محلی)
var LG_MIGRATED_KEY = 'pricelist_fa_v1_migrated';  // نشان مهاجرت (فقط برای حذف دستی)

var LGStore = (function (g) {
  var MODE = '__BUILD_MODE__';   /* 'standalone' | 'engine' — در Build جایگزین می‌شود */
  var st = {
    mode: 'local',              /* بعد از detect: 'local' | 'engine' */
    ready: false,               /* detect تمام شده؟ */
    engineInfo: null,           /* پاسخ /api/health در حالت engine */
    serverMode: false,          /* (2.1.4 §۱.۲) آخرین حالت واقعی موتور از health — در هر نبض تازه می‌شود */
    STORE_KEY: LG_STORE_KEY,
    DARK_KEY: LG_DARK_KEY,
    MIGRATED_KEY: LG_MIGRATED_KEY,
  };

  /* ---------- ابزار HTTP (فقط حالت engine) ---------- */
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

  /* ---------- تشخیص حالت ---------- */
  /* standalone: بدون هیچ درخواست شبکه‌ای → 'local' (رفتار قدبی، بایت‌به‌بایت).
     engine: health-check؛ در صورت نبود موتور → خطای مها (داده در خطر نیست). */
  st.detect = function () {
    if (MODE !== 'engine') { st.mode = 'local'; st.ready = true; return Promise.resolve('local'); }
    return api('GET', 'api/health').then(function (info) {
      st.mode = 'engine';
      st.engineInfo = info || {};
      st.serverMode = !!(info && info.mode === 'server');
      st.ready = true;
      return 'engine';
    }).catch(function (e) {
      st.ready = true;
      throw new Error('موتور محلی پاسخ نمی‌دهد (' + (e && e.message ? e.message : 'خطای شبکه') + '). ' +
        'داده‌های شما در پوشهٔ Data محفوظ است؛ فایل اجرایی VISTORA را دوباره باز کنید.');
    });
  };

  /* ---------- خواندن state ---------- */
  /* خروجی: state تاییدشده یا null (بدون دادهٔ قبلی) — نسخهٔ هم‌زمانی در st.stateRevision
     (مأموریت ۳.۱) st.baseState = نمای مرجع «آخرین نسخهٔ مورد توافق» برای ادغام سه‌طرفه
     هنگام تعارض: تغییرات من و دیگری نسبت به همین پایه محاسبه می‌شود. */
  st.stateRevision = -1;
  st.baseState = null;
  st.cloneState = function (s) {
    try { return JSON.parse(JSON.stringify(s)); } catch (e) { return null; }
  };
  st.load = function () {
    if (st.mode === 'engine') {
      return api('GET', 'api/state').then(function (res) {
        if (typeof res.revision === 'number') st.stateRevision = res.revision;
        if (!res || !res.state) { st.baseState = null; return null; }
        var out = VAL.validateState(res.state);
        if (!out.ok) return null;   /* دفاع در عمق: موتور هم اعتبارسنجی کرده */
        st.baseState = st.cloneState(out.state);
        return out.state;
      });
    }
    /* حالت محلی — منطق دقیقاً همان نسخهٔ قبل + (2.1.3 §۹) مهاجرت یک‌بارهٔ
       مسیرهای اشتراکی themeConfig قدیمی به لایهٔ محلی، پیش از اعتبارسنجی
       (پس از validateState این مسیرها حذف می‌شوند — بدون این مهاجرت گم می‌شدند) */
    return new Promise(function (resolve) {
      var out = null;
      try {
        var raw = g.localStorage ? g.localStorage.getItem(LG_STORE_KEY) : null;
        if (raw) {
          var parsed = JSON.parse(raw);
          if (g.LGThemeShared && typeof g.LGThemeShared.migrateLegacyRaw === 'function') {
            try { g.LGThemeShared.migrateLegacyRaw(parsed); } catch (e) { }
          }
          var res = VAL.validateState(parsed);
          if (res.ok) {
            if (res.report.dropped > 0) {
              try { console.warn('دادهٔ ذخیره‌شده دارای ' + res.report.dropped + ' مورد نامعتبر بود که حذف شد.'); } catch (e) { }
            }
            out = res.state;
          }
        }
      } catch (e) { out = null; }
      resolve(out);
    });
  };

  /* ---------- نوشتن state ---------- */
  /* کنترل هم‌زمانی (Optimistic Concurrency) — (2.1.3 §۸) در «کل حالت engine»
     فعال است (نه فقط سرور): دو تب مرورگر همان کاربر هم نمی‌توانند بی‌خبر
     همدیگر را بازنویسی کنند. تعارض = err.conflict=true + err.latestRevision؛
     UI دیالوگ «بارگذاری نسخهٔ جدید» نشان می‌دهد (بخش ۱۰.۴). */
  st.save = function (s) {
    if (st.mode === 'engine') {
      var body = { state: s };
      if (typeof st.stateRevision === 'number' && st.stateRevision >= 0) {
        body.revision = st.stateRevision;
      }
      return api('PUT', 'api/state', body).then(function (res) {
        if (res && typeof res.revision === 'number') st.stateRevision = res.revision;
        /* (مأموریت ۳.۱) ذخیرهٔ موفق = توافق جدید؛ نمای مرجع ادغام تازه شود */
        st.baseState = st.cloneState(s);
        return true;
      });
    }
    return new Promise(function (resolve, reject) {
      try {
        g.localStorage.setItem(LG_STORE_KEY, JSON.stringify(s));
        resolve(true);
      } catch (e) {
        e.quota = true;
        reject(e);
      }
    });
  };

  /* ---------- دادهٔ قدیمی مرورگر (مهاجرت — فقط حالت engine) ---------- */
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

  /* ---------- بکاپ کامل ZIP (فقط حالت engine) ---------- */
  st.backupZip = function () { return api('POST', 'api/backup', {}); };
  st.restoreZip = function (file) {
    return fetch('api/restore', { method: 'POST', body: file })
      .then(function (r) { return r.json().then(function (j) { if (!r.ok) throw new Error(j.error || 'HTTP ' + r.status); return j; }); });
  };
  /* بکاپ JSON کامل (عکس‌ها درون‌سازی‌شده) — در حالت engine موتور می‌سازد؛
     در حالت محلی همان خروجی قدیم (عکس‌ها از قبل Data URL هستند) */
  st.exportStateJson = function (state) {
    if (st.mode === 'engine') {
      return fetch('api/export/json').then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      });
    }
    return Promise.resolve({ app: 'pricelist-fa', v: 1, exportedAt: new Date().toISOString(), state: state });
  };

  /* ---------- نبض موتور ---------- */
  /* v1.5.0 (بخش ۲): نبض فقط «سیگنال پایش» است — موتور با قطع نبض بسته نمی‌شود؛
     خروج کامل فقط از منوی ترِی یا «--exit» رخ می‌دهد. */
  st.startHeartbeat = function () {
    if (st.mode !== 'engine') return;
    var beat = function () {
      try {
        if (navigator.sendBeacon) navigator.sendBeacon('api/heartbeat', '');
        else fetch('api/heartbeat', { method: 'POST', body: '' }).catch(function () { });
      } catch (e) { }
    };
    beat();
    setInterval(beat, 5000);
    g.addEventListener('pagehide', beat);
    /* v1.5.0: برگشت از پس‌زمینه/خواب سیستم → فوراً نبض بده (مرورگرها
       تب‌های پس‌زمینه را کند می‌کنند؛ نبض فقط پایش است، بقا موتور به آن بسته نیست) */
    g.addEventListener('visibilitychange', function () { if (!document.hidden) beat(); });
  };

  /* ---------- پایش موتور + اتصال مجدد خودکار (بخش ۲) ----------
   * هر ۴ ثانیه /api/health؛ دو شکست پی‌درپی → «قطع»، موفقیت → «وصل».
   * گذار وضعیت به onChange(status, info) گزارش می‌شود؛ UI نوار «در حال اتصال
   * مجدد» را نشان می‌دهد و با برگشتن موتور (کرش/ریکاوری) خودکار ادامه می‌دهد —
   * بدون بازکردن دوبارهٔ EXE.
   * (2.1.1 فاز ۵ — رفع باگ) پشتیبانی از «چند شنونده»: در حالت سرور دو
   * مصرف‌کننده (نوار قطع موتور + پایشگر دادهٔ مشترک) وجود دارد؛ پیاده‌سازی
   * قبلی فقط یک فراخوان را نگه می‌داشت و گذار وضعیت به شنوندهٔ دیگر نمی‌رسید —
   * یعنی نوار قطعی گاهی هرگز نمایش داده نمی‌شد و ذخیرهٔ معلق (flushPendingSave)
   * با برگشت موتور ادامه پیدا نمی‌کرد.
   * (2.1.4 §۱.۲) — serverMode در هر نبض از health تازه می‌شود (نه فقط detect اولیه)؛
   * تغییر واقعی حالت Local↔Server به شنوندهٔ watchMode اعلام می‌شود تا UI بتواند
   * Bootstrap مجدد کند. engineStatus اولیه «connecting» است تا اولین پاسخ. */
  st.engineStatus = 'connecting';
  var engineListeners = [];
  var modeListeners = [];
  st.watchMode = function (cb) {
    if (st.mode !== 'engine') return;
    modeListeners.push(cb);
  };
  st.engineModeNow = function () { return !!st.serverMode; };
  /* (2.1.3 §۶) watchPoll — شنوندهٔ «هر نتیجهٔ نبض» (نه فقط گذار وضعیت).
     همگام‌سازی خودکار لایهٔ اشتراکی و بنر دادهٔ مشترک به نسخه‌های داخل
     /api/health نگاه می‌کنند؛ با گذار-تنها، در اتصال پایدار هرگز صدا زده
     نمی‌شدند (رفع باگ کتم‌شدهٔ ۲.۱.۱ + مبنای §۶ مأموریت ۲.۱.۳). */
  var pollListeners = [];
  st.watchPoll = function (onInfo) {
    if (st.mode !== 'engine') return;
    pollListeners.push(onInfo);
    ensureEnginePoll();
  };
  st.watchEngine = function (onChange) {
    if (st.mode !== 'engine') return;
    engineListeners.push(onChange);
    ensureEnginePoll();
  };
  var enginePollTimer = null;
  function ensureEnginePoll() {
    if (enginePollTimer || st.mode !== 'engine') return;
    var fails = 0;
    var report = function (status, info) {
      if (st.engineStatus === status) return;
      var prev = st.engineStatus;
      st.engineStatus = status;
      engineListeners.forEach(function (cb) {
        try { cb(status, info || null, prev); } catch (e) { }
      });
    };
    var applyModeFromInfo = function (info) {
      var modeNow = !!(info && info.mode === 'server');
      var prevMode = !!st.serverMode;
      st.serverMode = modeNow;
      if (prevMode !== modeNow) {
        modeListeners.forEach(function (cb) {
          try { cb(modeNow); } catch (e) { }
        });
      }
    };
    var poll = function () {
      api('GET', 'api/health').then(function (info) {
        fails = 0;
        st.engineInfo = info || st.engineInfo;
        applyModeFromInfo(info || st.engineInfo);
        report('connected', info);
        pollListeners.forEach(function (cb) {
          try { cb(info || null); } catch (e) { }
        });
      }).catch(function (e) {
        /* در حالت سرور، 401 یعنی نشست منقضی شده → صفحهٔ ورود */
        if (st.serverMode && e && e.status === 401) { location.href = 'login'; return; }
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

  /* ---------- تنظیمات موتور (بخش ۴: اجرای خودکار با ویندوز) ---------- */
  st.prefs = function () { return api('GET', 'api/prefs'); };
  st.setPrefs = function (body) { return api('PUT', 'api/prefs', body); };

  return st;
})(typeof window !== 'undefined' ? window : globalThis);

/* نام‌های قدبی برای سازگاری با بقیهٔ ماژول‌ها */
var STORE_KEY = LG_STORE_KEY;
