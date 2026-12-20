/* ------------------------------------------------------------------
 * ThemeStore — لایهٔ اشتراکی تنظیمات تم بر اساس اندازهٔ خروجی (2.1.3 §۲/§۶)
 *
 * مالکیت: سرور = تنها منبع حقیقت. لایهٔ هر اندازه (مثل 2480x3508) بین همهٔ
 * تم‌های همان اندازه به‌اشتراک گذاشته می‌شود و Version مستقل دارد
 * (Optimistic Concurrency لایه‌ای — دو اندازهٔ متفاوت هرگز تضاد نمی‌گیرند).
 *
 * حالت‌ها:
 *   engine  — GET/PUT /api/theme-settings (ذخیره فقط پس از تأیید سرور؛ 409 = تعارض)
 *   local   — Build تک‌فایل مستقل (خارج از انتشار): همان منطق، ذخیره در
 *             localStorage — استثنای مستند ممیزی (بدون بک‌اند قابل‌حل نیست)
 *
 * این ماژول در Node (تست واحد) هم بدون DOM کار می‌کند.
 * ------------------------------------------------------------------ */
'use strict';
var LG_TS_G = (typeof window !== 'undefined') ? window : globalThis;

var LGThemeShared = (function (g) {
  'use strict';

  var LOCAL_KEY = 'lg_theme_shared_v1';   /* فقط Build مستقل */
  var st = {
    mode: 'local',                        /* 'engine' | 'local' — از LGStore.detect */
    layers: {},                           /* sizeKey → { settings:{}, version:N } */
    globalVersion: 0,
    ready: false,
    saveTimers: {},                       /* sizeKey → timer — debounce «هر لایه مستقل» */
    dirty: false,                         /* درگ/ویرایش در جریان → همگام‌سازی خودکار به تعویق */
    pendingSave: false,                   /* قطع موتور → ارسال پس از اتصال */
    myEdits: {},                          /* sizeKey → { path: value } — برای «بارگذاری آخرین نسخه + اعمال دوباره» (§۵) */
    onChange: null,                        /* callback(layersChanged) برای رندر مجدد */
    retryOnce: {},                        /* sizeKey → true (یک تلاش خودکار پس از 409) */
  };

  /* ---------- اندازهٔ خروجی (آینهٔ engine/themesettings.go) ---------- */
  var SIZES = { a4p: [2480, 3508], a4l: [3508, 2480], mobile95: [1440, 3120], mobile: [1440, 2560] };
  function sizeKeyOf(fmtKey) {
    var s = SIZES[fmtKey];
    return s ? s[0] + 'x' + s[1] : null;
  }

  /* ---------- HTTP ---------- */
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

  /* ---------- بارگذاری ---------- */
  function applyServerLayers(res) {
    var incoming = (res && res.layers) || {};
    var next = {};
    Object.keys(incoming).forEach(function (sk) {
      var l = incoming[sk] || {};
      next[sk] = { settings: l.settings || {}, version: typeof l.version === 'number' ? l.version : 0 };
    });
    st.layers = next;
    if (res && typeof res.globalVersion === 'number') st.globalVersion = res.globalVersion;
    st.ready = true;
  }

  function load() {
    if (st.mode === 'engine') {
      return api('GET', 'api/theme-settings').then(function (res) {
        applyServerLayers(res);
        return true;
      });
    }
    /* Build مستقل — همان منطق، رسانهٔ محلی */
    try {
      var raw = g.localStorage ? g.localStorage.getItem(LOCAL_KEY) : null;
      applyServerLayers(raw ? JSON.parse(raw) : { layers: {} });
    } catch (e) { st.layers = {}; st.ready = true; }
    return Promise.resolve(true);
  }

  /* ---------- ذخیره (فقط پس از تأیید سرور — §۵) ---------- */
  function saveNow(sk) {
    var layer = st.layers[sk];
    if (!layer) return Promise.resolve(true);
    if (st.mode !== 'engine') {
      try { g.localStorage.setItem(LOCAL_KEY, JSON.stringify({ layers: st.layers, globalVersion: st.globalVersion })); } catch (e) { }
      return Promise.resolve(true);
    }
    var parts = sk.split('x');
    return api('PUT', 'api/theme-settings/' + parts[0] + '/' + parts[1], {
      settings: layer.settings, version: layer.version,
    }).then(function (res) {
      layer.version = (res && typeof res.version === 'number') ? res.version : layer.version + 1;
      if (res && typeof res.globalVersion === 'number') st.globalVersion = res.globalVersion;
      delete st.retryOnce[sk];
      st.dirty = false;
      st.pendingSave = false;
      return true;
    }).catch(function (e) {
      if (e && e.status === 409) {
        /* §۵: بارگذاری آخرین نسخه + اعمال دوبارهٔ تغییر خودمان (یک‌بار خودکار) */
        var latest = (e.body && e.body.latest) || null;
        if (latest && typeof latest.version === 'number') {
          layer.settings = latest.settings || {};
          layer.version = latest.version;
          var edits = st.myEdits[sk] || {};
          var n = 0;
          Object.keys(edits).forEach(function (p) { setPathInLayer(layer, p, edits[p]); n++; });
          if (n && !st.retryOnce[sk]) {
            st.retryOnce[sk] = true;
            return saveNow(sk);
          }
        }
        if (g.toast) g.toast('تنظیمات این اندازه توسط کاربر دیگری تغییر کرد؛ آخرین نسخه بارگذاری شد — تغییر خود را دوباره اعمال کنید.', 'err', 6500);
        st.dirty = false;
        fireChange();
        return false;
      }
      /* قطع موتور — بدون موفقیت کاذب؛ صف + ادامه پس از اتصال (§۶) */
      var S = g.LGStore;
      if (S && S.engineStatus === 'disconnected') {
        st.pendingSave = true;
        return false;
      }
      if (e && e.status === 401 && S && S.serverMode) { location.href = 'login'; return false; }
      if (e && e.status === 403 && g.toast) {
        g.toast((e.body && e.body.error) || 'شما مجوز ذخیرهٔ این تغییر را ندارید.', 'err', 6000);
        return false;
      }
      if (g.toast) g.toast('ذخیرهٔ تنظیمات تم ناموفق بود؛ دوباره تلاش می‌شود.', 'err', 6000);
      scheduleSave(sk, 3000);
      return false;
    });
  }

  /* debounce هر لایه مستقل است — ویرایش پیاپی دو اندازه نباید ذخیرهٔ دیگری را لغو کند */
  function scheduleSave(sk, ms) {
    clearTimeout(st.saveTimers[sk]);
    st.saveTimers[sk] = setTimeout(function () { saveNow(sk); }, ms == null ? 450 : ms);
  }

  /* ---------- نوشتن مسیر در لایه ---------- */
  function setPathInLayer(layer, path, value) {
    var parts = path.split('.');
    var node = layer.settings;
    for (var i = 0; i < parts.length - 1; i++) {
      if (!node[parts[i]] || typeof node[parts[i]] !== 'object') node[parts[i]] = {};
      node = node[parts[i]];
    }
    var key = parts[parts.length - 1];
    if (value === null || value === undefined) delete node[key];
    else node[key] = value;
  }

  function ensureLayer(sk) {
    if (!st.layers[sk]) st.layers[sk] = { settings: {}, version: 0 };
    return st.layers[sk];
  }

  /* ---------- API عمومی نوشتن ---------- */
  /* fmtKey ← مسیر مثل 'fonts.lh' یا 'region' (شیء کامل) */
  function setPath(fmtKey, path, value) {
    var sk = sizeKeyOf(fmtKey);
    if (!sk) return false;
    var layer = ensureLayer(sk);
    setPathInLayer(layer, path, value);
    if (!st.myEdits[sk]) st.myEdits[sk] = {};
    st.myEdits[sk][path] = value === undefined ? null : value;
    st.dirty = true;
    scheduleSave(sk);
    return true;
  }

  /* حذف مسیر (مثل region یا table.cols خودکار) */
  function removePath(fmtKey, path) {
    return setPath(fmtKey, path, null);
  }

  /* بازگردانی کامل لایهٔ یک اندازه (دکمهٔ «بازگردانی تنظیمات اشتراکی») */
  function resetLayer(fmtKey) {
    var sk = sizeKeyOf(fmtKey);
    if (!sk) return false;
    var layer = ensureLayer(sk);
    layer.settings = {};
    st.myEdits[sk] = {};
    st.dirty = true;
    scheduleSave(sk, 0);
    return true;
  }

  /* ---------- خواندن ---------- */
  function layerFor(fmtKey) {
    var sk = sizeKeyOf(fmtKey);
    if (!sk) return null;
    var l = st.layers[sk];
    return l ? l.settings : null;
  }

  function fireChange() { if (st.onChange) { try { st.onChange(); } catch (e) { } } }

  /* ---------- همگام‌سازی خودکار (§۶ — نبض /api/health) ---------- */
  /* موتور نسخهٔ کلی را در health می‌آورد؛ تغییر = کسی ذخیره کرده.
     حالت عادی: بارگذاری بی‌صدا + رندر (بدون reload/خروج/پاک‌کردن کش).
     درگ یا ویرایش ذخیره‌نشده: تعویق تا پایان تعامل (بنر لازم نیست — این
     تنظیمات نمایشی‌اند و ذخیره ۴۵۰ms بعد انجام می‌شود). */
  var syncBusy = false;
  function syncCheck(infoThemeVersion) {
    if (st.mode !== 'engine') return;
    if (typeof infoThemeVersion !== 'number' || infoThemeVersion === st.globalVersion) return;
    if (syncBusy) return;
    if (st.dirty || st.pendingSave) return;   /* تغییرات محلی در جریان — پس از ذخیره خودش می‌رسد */
    syncBusy = true;
    api('GET', 'api/theme-settings').then(function (res) {
      applyServerLayers(res);
      fireChange();
    }).catch(function () { }).then(function () { syncBusy = false; });
  }

  /* اتصال مجدد موتور → ذخیرهٔ معلق لایه را بفرست (idempotent با version) */
  function flushPending() {
    if (!st.pendingSave) return;
    st.pendingSave = false;
    Object.keys(st.layers).forEach(function (sk) {
      if (st.dirty) saveNow(sk);
    });
  }

  /* ---------- مهاجرت دادهٔ قدیمی Build مستقل (فقط حالت local) ---------- */
  /* state خام قدیمی ممکن است themeConfig با مسیرهای اشتراکی داشته باشد؛
     پیش از validateState (که آنها را حذف می‌کند) به لایهٔ محلی منتقل می‌شوند —
     قاعدهٔ قطعی: مقدار تم فعال، وگرنه اولین تم مرتب‌شده (هم‌ارز Go). */
  function migrateLegacyRaw(rawState) {
    if (st.mode !== 'local') return false;
    try {
      if (!rawState || !rawState.settings) return false;
      var tc = rawState.settings.themeConfig;
      if (!tc || typeof tc !== 'object') return false;
      var active = rawState.settings.template || '';
      var perSize = {};
      var themeIds = Object.keys(tc).sort();
      themeIds.forEach(function (tid) {
        var slot = tc[tid] || {};
        Object.keys(slot).forEach(function (fk) {
          var sk = sizeKeyOf(fk);
          if (!sk) return;
          var cfg = slot[fk] || {};
          Object.keys(cfg).forEach(function (group) {
            var gm = cfg[group];
            if (!gm || typeof gm !== 'object') return;
            Object.keys(gm).forEach(function (key) {
              var shared = LG_TS_G.LGThemeCfg ? LG_TS_G.LGThemeCfg.isSharedPath(group + '.' + key) : (group !== 'bg' || key === 'opacity');
              if (shared) {
                if (!perSize[sk]) perSize[sk] = {};
                if (!perSize[sk][group + '.' + key]) perSize[sk][group + '.' + key] = [];
                perSize[sk][group + '.' + key].push({ theme: tid, value: gm[key] });
              }
            });
          });
        });
      });
      if (!Object.keys(perSize).length) return false;
      Object.keys(perSize).forEach(function (sk) {
        var layer = ensureLayer(sk);
        layer.version = Math.max(layer.version, 1);
        Object.keys(perSize[sk]).forEach(function (path) {
          var entries = perSize[sk][path];
          var winner = entries[0], conflicted = false;
          for (var i = 1; i < entries.length; i++) {
            if (JSON.stringify(entries[i].value) !== JSON.stringify(winner.value)) conflicted = true;
          }
          if (conflicted) {
            winner = entries[0];
            for (var j = 0; j < entries.length; j++) if (entries[j].theme === active) winner = entries[j];
          }
          setPathInLayer(layer, path, winner.value);
        });
      });
      try { g.localStorage.setItem(LOCAL_KEY, JSON.stringify({ layers: st.layers, globalVersion: st.globalVersion })); } catch (e) { }
      return true;
    } catch (e) { return false; }
  }

  return {
    sizeKeyOf: sizeKeyOf,
    load: load, setPath: setPath, removePath: removePath, resetLayer: resetLayer,
    layerFor: layerFor, syncCheck: syncCheck, flushPending: flushPending,
    migrateLegacyRaw: migrateLegacyRaw,
    get layers() { return st.layers; },
    get globalVersion() { return st.globalVersion; },
    get ready() { return st.ready; },
    set mode(v) { st.mode = v; },
    get mode() { return st.mode; },
    set onChange(fn) { st.onChange = fn; },
    set dirty(v) { st.dirty = v; },
    get dirty() { return st.dirty; },
    _st: st,
  };
})(LG_TS_G);

LG_TS_G.LGThemeShared = LGThemeShared;
