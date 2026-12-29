/* ------------------------------------------------------------------
 * AdminUI — «مدیریت ← سرور و اشتراک‌گذاری شبکه» + Wizard راه‌اندازی
 * (مأموریت GUI — بخش ۲ مأموریت جامع اصلاح)
 *
 * وظایف:
 *   - Wizard راه‌اندازی اولیهٔ سرور (۱۰ گام — بدون CMD/JSON):
 *       تشخیص وضعیت ← انتخاب پوشهٔ Data ← بررسی نوشتن/سلامت دیتابیس ←
 *       ساخت اولین مدیرکل ← تنظیم شبکه و پورت ← نمایش آدرس کلاینت‌ها ←
 *       فعال‌سازی دسترسی شبکه ← بررسی فایروال ← پایان و ورود
 *   - بخش سرور و شبکه: وضعیت، تنظیمات شبکه، چرخهٔ حیات
 *     (Restart/Stop/اجرای خودکار/سرویس ویندوز)، تست اتصال، فایروال
 *
 * اصل: Backend مرجع نهایی مجوزهاست؛ UI فقط تجربهٔ کاربری را هموار می‌کند.
 * ------------------------------------------------------------------ */
'use strict';

var LG_ADMIN = (function () {
  var st = { lastServer: null };

  function api(method, path, body) {
    return LG_AUTH.api(method, path, body);
  }
  function esc(s) {
    return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;')
      .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }
  function icon(name, size) { try { return window.icon ? window.icon(name, size || 14) : ''; } catch (e) { return ''; } }
  function okToast(msg) { if (window.toast) window.toast(msg, 'ok', 4000); }
  /* (2.1.4 §۱.۵) خطاها با تفکیک علت نمایش داده می‌شوند — 404 دیگر «خطای شبکه»
   * جلوه داده نمی‌شود؛ متن JSON سرور (مثلاً 409 تعارض تغییر حالت) اولویت دارد. */
  function errToast(errOrMsg) {
    if (!window.toast) return;
    var txt = (errOrMsg instanceof Error || (errOrMsg && typeof errOrMsg === 'object'))
      ? ((window.U && U.httpErrText) ? U.httpErrText(errOrMsg) : String(errOrMsg.message || errOrMsg))
      : String(errOrMsg);
    window.toast(txt, 'err', 6000);
  }

  /* ---------- حالت انجام‌شدن عملیات: دکمه غیرفعال + نشانهٔ چرخش ---------- */
  function busy(btn, on, busyText) {
    if (!btn) return;
    if (on) {
      btn.dataset.label = btn.innerHTML;
      btn.disabled = true;
      btn.innerHTML = '<span class="spin"></span>' + (busyText || 'در حال انجام…');
    } else {
      if (btn.dataset.label) btn.innerHTML = btn.dataset.label;
      btn.disabled = false;
    }
  }

  /* ---------- دیالوگ تأیید (عملیات مخرب) — به‌جای confirm مرورگر ---------- */
  function confirmDlg(title, html, okLabel, danger, ok) {
    var old = document.getElementById('lgConfirm');
    if (old) old.remove();
    var back = document.createElement('div');
    back.className = 'backdrop open';
    back.id = 'lgConfirm';
    back.innerHTML = '<div class="modal" style="width:460px">' +
      '<div class="modal-head"><h3 class="m-title">' + esc(title) + '</h3></div>' +
      '<div class="modal-body"><div class="m-msg" style="font-size:13px;line-height:2.1;color:#374151">' + html + '</div></div>' +
      '<div class="modal-foot">' +
      '<button class="btn btn-ghost" data-r="no">انصراف</button>' +
      '<button class="btn ' + (danger ? 'btn-danger' : 'btn-primary') + '" data-r="yes">' + esc(okLabel) + '</button>' +
      '</div></div>';
    document.body.appendChild(back);
    back.addEventListener('click', function (e) {
      if (e.target === back) back.remove();
      var b = e.target.closest('button');
      if (!b) return;
      if (b.dataset.r === 'yes') { back.remove(); ok && ok(); }
      if (b.dataset.r === 'no') back.remove();
    });
  }

  /* ---------- تأیید ویژهٔ ابطال همهٔ نشست‌ها ---------- */
  function confirmRevokeAll(ok) {
    var old = document.getElementById('lgConfirm');
    if (old) old.remove();
    var back = document.createElement('div');
    back.className = 'backdrop open';
    back.id = 'lgConfirm';
    back.innerHTML = '<div class="modal" style="width:480px">' +
      '<div class="modal-head"><h3 class="m-title">ابطال همهٔ نشست‌های فعال</h3></div>' +
      '<div class="modal-body"><div class="m-msg" style="font-size:13px;line-height:2.1;color:#374151">' +
      'همهٔ کاربران متصل — از جمله خود شما — از سیستم خارج می‌شوند و باید دوباره وارد شوند.<br>' +
      'برای تأیید، عبارت <b>ابطال همه</b> را در کادر بنویسید:' +
      '<input id="cfAllInput" style="width:100%;margin-top:10px" placeholder="ابطال همه">' +
      '</div></div>' +
      '<div class="modal-foot">' +
      '<button class="btn btn-ghost" data-r="no">انصراف</button>' +
      '<button class="btn btn-danger" data-r="yes" disabled>ابطال همهٔ نشست‌ها</button>' +
      '</div></div>';
    document.body.appendChild(back);
    var input = back.querySelector('#cfAllInput');
    var yesBtn = back.querySelector('[data-r="yes"]');
    input.addEventListener('input', function () { yesBtn.disabled = input.value.trim() !== 'ابطال همه'; });
    input.addEventListener('keydown', function (e) { if (e.key === 'Enter' && !yesBtn.disabled) { back.remove(); ok(); } });
    back.addEventListener('click', function (e) {
      if (e.target === back) back.remove();
      var b = e.target.closest('button');
      if (!b) return;
      if (b.dataset.r === 'yes' && !b.disabled) { back.remove(); ok(); }
      if (b.dataset.r === 'no') back.remove();
    });
    setTimeout(function () { input.focus(); }, 50);
  }

  /* ---------- کپی آدرس ---------- */
  function copyText(txt) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(txt).then(function () { okToast('کپی شد: ' + txt); });
    } else {
      var ta = document.createElement('textarea');
      ta.value = txt; document.body.appendChild(ta); ta.select();
      try { document.execCommand('copy'); okToast('کپی شد: ' + txt); } catch (e) { }
      ta.remove();
    }
  }

  /* ---------- بازهٔ CIDR به زبان قابل فهم ---------- */
  function describeCidr(c) {
    try {
      var parts = c.split('/');
      var ip = parts[0], bits = parseInt(parts[1] || '32', 10);
      var isV4 = ip.indexOf(':') < 0;
      if (isV4) {
        var quads = ip.split('.').map(Number);
        var n = ((quads[0] || 0) << 24 | (quads[1] || 0) << 16 | (quads[2] || 0) << 8 | (quads[3] || 0)) >>> 0;
        var mask = bits === 0 ? 0 : (0xFFFFFFFF << (32 - bits)) >>> 0;
        var first = (n & mask) >>> 0, last = (n | (~mask >>> 0)) >>> 0;
        var ipStr = function (v) { return [(v >>> 24) & 255, (v >>> 16) & 255, (v >>> 8) & 255, v & 255].join('.'); };
        var hosts = Math.max(0, Math.pow(2, 32 - bits) - 2);
        return 'از ' + ipStr(first) + ' تا ' + ipStr(last) + ' (' + hosts.toLocaleString('fa-IR') + ' نشانی)';
      }
      return c;
    } catch (e) { return c; }
  }

  /* هشدار دامنهٔ گسترده (بخش ۲.۲) */
  function cidrTooBroad(c) {
    try {
      var bits = parseInt(c.split('/')[1], 10);
      return !isNaN(bits) && bits <= 15; /* /15 و بازتر = تقریباً نصف اینترنت */
    } catch (e) { return false; }
  }

  function faNum(n) {
    try { return Number(n).toLocaleString('fa-IR'); } catch (e) { return String(n); }
  }
  function faTime(sec) {
    sec = Math.max(0, Math.floor(sec || 0));
    var h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60);
    return h > 0 ? (faNum(h) + ' ساعت و ' + faNum(m) + ' دقیقه') : (faNum(m) + ' دقیقه');
  }
  function faDate(iso) {
    if (!iso) return '—';
    try {
      var d = new Date(iso);
      return d.toLocaleDateString('fa-IR') + ' ' + d.toLocaleTimeString('fa-IR', { hour: '2-digit', minute: '2-digit' });
    } catch (e) { return String(iso).replace('T', ' ').slice(0, 16); }
  }

  /* ==================================================================
   * بخش «سرور و اشتراک‌گذاری شبکه» — محتوای زیرمنوی مدیریت
   * ================================================================== */

  function sectionHTML() {
    return '<div class="card admin-card" id="snCard">' +
      '<h3>' + icon('shield', 14) + ' سرور و اشتراک‌گذاری شبکه</h3>' +
      '<div class="sub">وضعیت، تنظیمات شبکه و چرخهٔ اجرای سرور — همه‌چیز از داخل برنامه، بدون خط فرمان.</div>' +
      '<div id="snBox">در حال دریافت وضعیت…</div>' +
      '</div>';
  }

  function mount(root) {
    root.innerHTML = sectionHTML();
    refreshServerBox();
    /* (2.1.0 فاز ۲) هم‌خوانی دائمی با SCM — تازه‌سازی دوره‌ای وضعیت سرویس */
    if (svcLiveTimer) clearInterval(svcLiveTimer);
    svcLiveTimer = setInterval(refreshSvcLive, 5000);
  }

  function refreshServerBox() {
    var box = document.getElementById('snBox');
    if (!box) return Promise.resolve();
    return api('GET', 'api/admin/server').then(function (s) {
      st.lastServer = s;
      renderServerBox(s);
    }).catch(function (e) {
      box.innerHTML = '<div class="dim pad8">دریافت وضعیت سرور ناموفق بود.' +
        '<details class="err-detail"><summary>جزئیات فنی</summary><pre>' + esc(e.message || '') + '</pre></details></div>';
    });
  }

  function renderServerBox(s) {
    var box = document.getElementById('snBox');
    var editable = LG_AUTH.can('network.manage');
    var netOn = !!(s.enabled && s.listen !== '127.0.0.1' && s.listen !== 'localhost');

    /* ---------- ۱) وضعیت (بخش ۲.۱) ---------- */
    var urls = (s.clientUrls || []).map(function (u) {
      return '<div class="client-url">' +
        '<code dir="ltr">' + esc(u.url) + '</code>' +
        '<button class="btn btn-outline btn-sm" data-copy="' + esc(u.url) + '">' + icon('save', 12) + ' کپی</button>' +
        '<span class="dim">(' + esc(u.name || u.ip) + ')</span></div>';
    }).join('');
    var httpWarn = s.tls ? '' :
      '<div class="notice warn">' + icon('info', 12) + ' ارتباط با HTTP رمزنگاری نمی‌شود؛ فقط برای شبکهٔ محلی قابل استفاده است. ' +
      'سرور برای اینترنت عمومی طراحی نشده است.</div>';

    var statusHTML =
      '<div class="notice ' + (s.restartNeeded ? 'warn' : 'ok') + '">' +
      (s.restartNeeded
        ? icon('restore', 12) + ' <b>تغییرات ذخیره شده اما هنوز اعمال نشده است.</b> برای اثرگذاری، سرور را با دکمهٔ «راه‌اندازی مجدد» پایین، ری‌استارت کنید.'
        : icon('check', 12) + ' سرور در حال اجراست و همهٔ تنظیمات اعمال شده‌اند.') + '</div>' +
      (s.lastStartupError ? '<div class="notice err">' + icon('x', 12) + ' <b>آخرین خطای راه‌اندازی:</b><details class="err-detail"><summary>مشاهدهٔ جزئیات</summary><pre>' + esc(s.lastStartupError) + '</pre></details></div>' : '') +
      '<div class="srv-grid">' +
      srvCell('وضعیت سرور', '<span class="pill ok">روشن</span> <span class="dim">(' + modeLabel(s.mode) + ')</span>') +
      srvCell('دسترسی شبکه', netOn ? '<span class="pill ok">روشن — اشتراک‌گذاری فعال</span>' : '<span class="pill">خاموش — فقط همین رایانه</span>') +
      srvCell('نشانی شنود', '<code dir="ltr">' + esc(s.listen) + ':' + faNum(s.port) + '</code>') +
      srvCell('نشست‌های فعال', faNum(s.activeSessions || 0) + ' <a href="#" data-goto="sessions" class="dim">مشاهده</a>') +
      srvCell('نسخه', esc(s.version)) +
      srvCell('مدت فعالیت', faTime(s.uptimeSec)) +
      srvCell('IPهای محلی', localIPsHTML(s)) +
      srvCell('اتصال رمزنگاری‌شده (TLS)', s.tls ? '<span class="pill ok">فعال</span>' : '<span class="pill">غیرفعال (HTTP)</span>') +
      '</div>' +
      (netOn && urls ? '<div class="field"><label>نشانی اتصال کلاینت‌ها (روی رایانه‌های دیگر در شبکهٔ محلی باز کنید)</label>' + urls + '</div>' : '') +
      httpWarn;

    /* ---------- ۲) تنظیمات شبکه (بخش ۲.۲) ---------- */
    var settingsHTML = editable ? settingsForm(s, netOn) :
      '<div class="dim pad8">برای تغییر تنظیمات شبکه به مدیر کل درخواست دهید (مجوز network.manage لازم است).</div>';

    /* ---------- ۳) چرخهٔ حیات (بخش ۲.۳) ---------- */
    var lifeHTML = editable ? lifecycleHTML(s) : '';

    box.innerHTML = statusHTML + settingsHTML + lifeHTML;
    bindServerBox(s, editable);
  }

  function modeLabel(m) {
    if (m === 'service') return 'سرویس ویندوز';
    if (m === 'server-gui') return 'سرور گرافیکی';
    return 'سرور';
  }

  function srvCell(label, val) {
    return '<div class="srv-cell"><div class="srv-l">' + esc(label) + '</div><div class="srv-v">' + val + '</div></div>';
  }

  function localIPsHTML(s) {
    var ips = (s.localIPs || []).filter(function (i) { return i.private; });
    if (!ips.length) return '<span class="dim">کارتی با IP خصوصی یافت نشد</span>';
    return ips.map(function (i) { return '<code dir="ltr">' + esc(i.ip) + '</code>'; }).join(' ');
  }

  function settingsForm(s, netOn) {
    var ifOpts = '<option value="127.0.0.1"' + (!netOn ? ' selected' : '') + '>فقط همین رایانه (127.0.0.1)</option>' +
      '<option value="0.0.0.0"' + (netOn && s.listen === '0.0.0.0' ? ' selected' : '') + '>تمام کارت‌های شبکهٔ مجاز (0.0.0.0)</option>';
    (s.localIPs || []).forEach(function (i) {
      if (!i.private) return;
      ifOpts += '<option value="' + esc(i.ip) + '"' + (netOn && s.listen === i.ip ? ' selected' : '') + '>' +
        esc(i.ip) + ' — کارت ' + esc(i.name) + '</option>';
    });
    var cidrRows = (s.allowedCidrs || []).map(function (c) { return cidrRow(c); }).join('');
    return '<h4 class="sn-sub">تنظیمات شبکه</h4>' +
      '<div class="sn-form">' +
      '<div class="field"><label>وضعیت اشتراک‌گذاری شبکه</label>' +
      '<label class="switch"><input type="checkbox" id="snEnabled"' + (s.enabled ? ' checked' : '') + '><span class="sl"></span></label>' +
      '<span class="dim"> خاموش = فقط از خودِ رایانهٔ سرور قابل دسترسی است</span></div>' +
      '<div class="field"><label>شنود روی</label><select id="snListen">' + ifOpts + '</select>' +
      '<div class="dim" id="snListenHint"></div></div>' +
      '<div class="field"><label>پورت</label><input type="number" id="snPort" min="1024" max="65535" value="' + (s.port || 47700) + '" style="width:130px">' +
      '<div class="dim">بازهٔ مجاز: ۱۰۲۴ تا ۶۵۵۳۵ — پس از تغییر، ری‌استارت لازم است.</div></div>' +
      '<div class="field"><label>محدودهٔ IP مجاز برای اتصال کلاینت‌ها (CIDR)</label>' +
      '<div id="snCidrList">' + (cidrRows || '<div class="dim">خالی = همهٔ IPهای خصوصی شبکهٔ محلی مجازند</div>') + '</div>' +
      '<div class="cidr-add"><input type="text" id="snCidrNew" placeholder="مثلاً 192.168.1.0/24" dir="ltr">' +
      '<button class="btn btn-outline btn-sm" id="snCidrAdd">' + icon('plus', 12) + ' افزودن محدوده</button></div>' +
      '<div class="dim" id="snCidrHint"></div></div>' +
      '<div class="dlg-actions">' +
      '<button class="btn btn-outline btn-sm" id="snTest">' + icon('eye', 12) + ' بررسی اتصال شبکه</button>' +
      '<button class="btn btn-primary btn-sm" id="snSave">' + icon('save', 12) + ' ذخیرهٔ تنظیمات</button>' +
      '</div>' +
      '<div id="snTestBox"></div>' +
      '</div>';
  }

  function cidrRow(c) {
    var tooBroad = cidrTooBroad(c);
    return '<div class="cidr-row" data-cidr="' + esc(c) + '">' +
      '<code dir="ltr">' + esc(c) + '</code>' +
      '<span class="cidr-desc">' + esc(describeCidr(c)) + '</span>' +
      (tooBroad ? '<span class="pill off">دامنهٔ بسیار گسترده</span>' : '') +
      '<button class="btn-icon danger" data-act="delCidr" title="حذف">' + icon('x', 12) + '</button></div>';
  }

  function lifecycleHTML(s) {
    var svc = s.service || {};
    var auto = s.autostart || {};
    var svcHTML;
    if (svc.supported === false) {
      svcHTML = '<div class="dim">سرویس ویندوز در این سیستم‌عامل پشتیبانی نمی‌شود (لینوکس: systemd — راهنمای استقرار).</div>';
    } else {
      /* (2.1.0 فاز ۲/S1) شبکهٔ وضعیت سرویس هر ۵ ثانیه از SCM تازه می‌شود —
         در #snSvcLive رندر می‌شود تا فرم‌ها و ورودی کاربر دست نخورند بمانند */
      var startOpts = [['auto', 'خودکار (با روشن‌شدن ویندوز)'], ['manual', 'دستی (فقط با دکمهٔ شروع)'], ['disabled', 'غیرفعال (اجازهٔ اجرا ندارد)']]
        .map(function (o) { return '<option value="' + o[0] + '"' + (svc.startType === o[0] ? ' selected' : '') + '>' + o[1] + '</option>'; }).join('');
      svcHTML =
        '<div id="snSvcLive">' + renderSvcLive(svc) + '</div>' +
        '<div class="sn-actions">' +
        (svc.installed ? '' : '<button class="btn btn-outline btn-sm" data-svc="install">' + icon('plus', 12) + ' نصب سرویس (نیازمند تأیید مدیر ویندوز)</button>') +
        (svc.installed && !svc.running ? '<button class="btn btn-outline btn-sm" data-svc="start">' + icon('play', 12) + ' شروع سرویس</button>' : '') +
        (svc.installed && svc.running ? '<button class="btn btn-outline btn-sm" data-svc="stop">' + icon('x', 12) + ' توقف سرویس</button>' : '') +
        (svc.installed ? '<button class="btn btn-outline btn-sm" data-svc="repair">' + icon('restore', 12) + ' بازیابی سرویس</button>' +
          '<button class="btn btn-outline btn-sm danger" data-svc="remove">' + icon('trash', 12) + ' حذف سرویس</button>' : '') +
        '</div>' +
        (svc.installed ?
          '<div class="field"><label>نوع شروع سرویس (مستقل از اجرای فعلی — با تأیید مدیر ویندوز)</label>' +
          '<div class="cidr-add"><select id="snSvcStartup">' + startOpts + '</select>' +
          '<button class="btn btn-outline btn-sm" data-svc="set-startup">' + icon('save', 12) + ' اعمال نوع شروع</button></div></div>' : '');
    }
    return '<h4 class="sn-sub">چرخهٔ اجرای سرور</h4>' +
      '<div class="sn-form">' +
      '<div class="sn-actions">' +
      '<button class="btn btn-outline btn-sm" id="snRestart">' + icon('restore', 12) + ' راه‌اندازی مجدد سرور</button>' +
      '<button class="btn btn-danger btn-sm" id="snStop">' + icon('x', 12) + ' توقف سرور</button>' +
      '<button class="btn btn-outline btn-sm" id="snSwitchLocal">' + icon('play', 12) + ' بازگشت به حالت تک‌کاربره</button>' +
      '</div>' +
      '<div class="field"><label>اجرای خودکار سرور هنگام روشن‌شدن ویندوز (ورود کاربر فعلی)</label>' +
      '<label class="switch"><input type="checkbox" id="snAutostart"' + (auto.enabled ? ' checked' : '') + '><span class="sl"></span></label>' +
      '<span class="dim">' + (auto.supported === false ? 'فقط در ویندوز' : (auto.enabled ? 'فعال' : 'غیرفعال')) + '</span></div>' +
      '<h4 class="sn-sub">سرویس ویندوز (اجرای دائمی بدون ورود کاربر)</h4>' +
      svcHTML +
      '<div id="snSvcOpBox"></div>' +
      '</div>';
  }

  /* (2.1.0 فاز ۲) برچسب فارسی وضعیت‌های واقعی SCM — هم‌خوانی کامل با services.msc */
  var svcStateLabels = {
    running: ['در حال اجرا', 'ok'],
    'start-pending': ['در حال شروع…', ''],
    'stop-pending': ['در حال توقف…', ''],
    stopped: ['متوقف', ''],
    paused: ['مکث‌شده', ''],
    'state-': ['نامشخص', 'off']
  };

  function svcStateLabel(state) {
    if (svcStateLabels[state]) return svcStateLabels[state];
    if (state && state.indexOf('state-') === 0) return ['وضعیت ' + state.replace('state-', ''), ''];
    return ['نامشخص', ''];
  }

  var svcStartLabels = { auto: 'خودکار', manual: 'دستی', disabled: 'غیرفعال' };

  /* renderSvcLive — شبکهٔ وضعیت سرویس از SCM (نصب/اجرا/PID/نوع شروع/کد خروج) */
  function renderSvcLive(svc) {
    svc = svc || {};
    var st = svcStateLabel(svc.state);
    var stateCell = !svc.installed
      ? '<span class="pill off">نصب نیست</span>'
      : '<span class="pill ' + st[1] + '">' + (svc.running ? icon('check', 12) + ' ' : '') + st[0] + '</span>' +
        (svc.installed && svc.running && svc.pid ? ' <span class="dim">(PID ' + faNum(svc.pid) + ')</span>' : '') +
        (svc.installed && !svc.running && svc.exitCode ? ' <span class="dim">(کد خروج ' + faNum(svc.exitCode) + ')</span>' : '');
    return '<div class="srv-grid">' +
      srvCell('سرویس ویندوز', stateCell) +
      srvCell('نوع شروع با روشن‌شدن ویندوز',
        svc.installed
          ? (svc.startType ? '<span class="pill' + (svc.startType === 'auto' ? ' ok' : '') + '">' + (svcStartLabels[svc.startType] || svc.startType) + '</span>' : '<span class="dim">نامشخص</span>')
          : '<span class="dim">—</span>') +
      '</div>';
  }

  /* (2.1.0 فاز ۲/S1) تازه‌سازی دوره‌ای وضعیت سرویس (۵ ثانیه) — فقط بخش
     خدماتی؛ فرم/ورودی کاربر هرگز بازنویسی نمی‌شود و حین عملیات در جریان
     یا فوکوس کاربر، رد می‌شود تا UI همیشه هم‌خوانی SCM بماند. */
  var svcLiveTimer = null;
  var svcOpActive = 0;

  function refreshSvcLive() {
    var live = document.getElementById('snSvcLive');
    if (!live) {
      if (svcLiveTimer) { clearInterval(svcLiveTimer); svcLiveTimer = null; }
      return;
    }
    if (svcOpActive > 0) return;
    var act = document.activeElement;
    if (act && live.contains(act)) return; /* کاربر در حال انتخاب/تعامل است */
    api('GET', 'api/admin/server').then(function (s) {
      if (!s) return;
      st.lastServer = s;
      var el = document.getElementById('snSvcLive');
      if (el && s.service) el.innerHTML = renderSvcLive(s.service);
    }).catch(function () { });
  }

  function bindServerBox(s, editable) {
    var box = document.getElementById('snBox');
    if (!box) return;

    /* کپی آدرس‌ها + رفتن به نشست‌ها + عملیات فایروال (فاز ۳ VISTORA §۸) */
    box.addEventListener('click', function (e) {
      var cp = e.target.closest('button[data-copy]');
      if (cp) { copyText(cp.dataset.copy); return; }
      var go = e.target.closest('[data-goto]');
      if (go) {
        e.preventDefault();
        var b = document.querySelector('.admin-subnav button[data-sec="' + go.dataset.goto + '"]');
        if (b) b.click();
      }
      var fwb = e.target.closest('button[data-fw]');
      if (fwb) { firewallAction(fwb.dataset.fw, fwb); return; }
    });

    if (!editable) return;

    /* راهنمای شنود */
    var listenSel = document.getElementById('snListen');
    var hint = document.getElementById('snListenHint');
    var updHint = function () {
      if (!hint) return;
      if (listenSel.value === '0.0.0.0') {
        hint.innerHTML = 'شنود روی همهٔ کارت‌های شبکه؛ اما درخواست‌های بیرون از محدودهٔ مجاز (IP خصوصی یا CIDRهای زیر) در سطح برنامهٔ سرور رد می‌شوند. فایروال را هم فقط برای زیرشبکهٔ داخلی باز کنید.';
      } else if (listenSel.value === '127.0.0.1') {
        hint.innerHTML = 'فقط برنامه‌های همین رایانه به سرور دسترسی دارند.';
      } else {
        hint.innerHTML = 'شنود فقط روی کارت شبکهٔ انتخابی — کلاینت‌ها باید در همان شبکه باشند.';
      }
    };
    if (listenSel) { listenSel.addEventListener('change', updHint); updHint(); }

    /* CIDR */
    var addCidr = function () {
      var input = document.getElementById('snCidrNew');
      var v = (input.value || '').trim();
      if (!v) return;
      if (!/^[0-9a-fA-F:.]+\/\d{1,3}$/.test(v)) { errToast('قالب CIDR درست نیست؛ نمونهٔ درست: 192.168.1.0/24'); return; }
      var list = document.getElementById('snCidrList');
      if (list.querySelector('[data-cidr="' + v + '"]')) { errToast('این محدوده قبلاً اضافه شده است.'); return; }
      if (!list.querySelector('.cidr-row')) list.innerHTML = '';
      list.insertAdjacentHTML('beforeend', cidrRow(v));
      input.value = '';
      updateCidrHint();
    };
    var getCidrs = function () {
      return Array.prototype.map.call(box.querySelectorAll('.cidr-row'), function (r) { return r.dataset.cidr; });
    };
    var updateCidrHint = function () {
      var h = document.getElementById('snCidrHint');
      if (!h) return;
      var cs = getCidrs();
      if (!cs.length) { h.innerHTML = 'خالی = همهٔ IPهای خصوصی (10.x / 172.16-31.x / 192.168.x) مجازند.'; return; }
      h.innerHTML = cs.map(function (c) {
        return esc(c) + ' ← ' + esc(describeCidr(c));
      }).join('<br>');
    };
    var addBtn = document.getElementById('snCidrAdd');
    if (addBtn) addBtn.addEventListener('click', addCidr);
    var cidrInput = document.getElementById('snCidrNew');
    if (cidrInput) cidrInput.addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); addCidr(); } });
    var cidrList = document.getElementById('snCidrList');
    if (cidrList) cidrList.addEventListener('click', function (e) {
      var del = e.target.closest('button[data-act="delCidr"]');
      if (!del) return;
      del.closest('.cidr-row').remove();
      if (!box.querySelector('.cidr-row')) {
        cidrList.innerHTML = '<div class="dim">خالی = همهٔ IPهای خصوصی شبکهٔ محلی مجازند</div>';
      }
      updateCidrHint();
    });
    updateCidrHint();

    /* ذخیرهٔ تنظیمات (بخش ۲.۲ — Restart کنترل‌شده) */
    var saveBtn = document.getElementById('snSave');
    if (saveBtn) saveBtn.addEventListener('click', function () {
      var newPortVal = parseInt(document.getElementById('snPort').value, 10);
      var body = {
        enabled: document.getElementById('snEnabled').checked,
        listen: document.getElementById('snListen').value,
        port: newPortVal,
        allowedCidrs: getCidrs(),
      };
      if (isNaN(body.port) || body.port < 1024 || body.port > 65535) {
        errToast('پورت باید عددی بین ۱۰۲۴ و ۶۵۵۳۵ باشد.'); return;
      }
      busy(saveBtn, true, 'در حال ذخیره…');
      api('PATCH', 'api/admin/server', body).then(function (rj) {
        busy(saveBtn, false);
        if (rj && rj.warnings && rj.warnings.length) {
          errToast(rj.warnings[0]);
        } else {
          okToast('تنظیمات ذخیره شد.');
        }
        if (rj && rj.restartNeeded) {
          confirmDlg('راه‌اندازی مجدد لازم است',
            'تنظیمات ذخیره شد اما برای اعمال، سرور باید ری‌استارت شود.<br>' +
            'همهٔ کاربران متصل چند ثانیه قطع می‌شوند و صفحه به‌طور خودکار برمی‌گردد.',
            'راه‌اندازی مجدد', false, function () { doRestart(newPortVal); });
        }
        refreshServerBox();
      }).catch(function (e) {
        busy(saveBtn, false);
        errToast(e.message || 'ذخیره ناموفق');
      });
    });

    /* تست اتصال شبکه */
    var testBtn = document.getElementById('snTest');
    if (testBtn) testBtn.addEventListener('click', function () {
      var out = document.getElementById('snTestBox');
      busy(testBtn, true, 'در حال بررسی…');
      out.innerHTML = '<div class="dim pad8">' + icon('info', 12) + ' در حال بررسی اتصال…</div>';
      api('POST', 'api/admin/network/test').then(function (rj) {
        busy(testBtn, false);
        renderNetTest(out, rj);
      }).catch(function (e) { busy(testBtn, false); out.innerHTML = ''; errToast(e); });
    });

    /* چرخهٔ حیات */
    var restartBtn = document.getElementById('snRestart');
    if (restartBtn) restartBtn.addEventListener('click', function () {
      confirmDlg('راه‌اندازی مجدد سرور',
        'سرور به‌صورت کنترل‌شده خاموش و دوباره بالا می‌آید.<br>' +
        'کاربران متصل چند ثانیه قطع می‌شوند؛ این صفحه پس از بازگشت، خودکار تازه می‌شود.',
        'راه‌اندازی مجدد', false, doRestart);
    });
    var stopBtn = document.getElementById('snStop');
    if (stopBtn) stopBtn.addEventListener('click', function () {
      confirmDlg('توقف سرور',
        'سرور خاموش می‌شود و این صفحه از دسترس خارج خواهد شد.<br><br>' +
        'برای روشن‌کردن دوباره:<br>' +
        '• اگر سرویس ویندوز نصب است: از «services.msc» یا دکمهٔ شروع سرویس در همین بخش (پس از اجرای دوبارهٔ برنامه)<br>' +
        '• در غیر این صورت: فایل اجرایی VISTORA را روی رایانهٔ سرور دوباره باز کنید',
        'توقف سرور', true, function () {
          api('POST', 'api/admin/server/stop').then(function () {
            document.body.innerHTML = '<div dir="rtl" style="font-family:Vazirmatn,Tahoma,sans-serif;max-width:520px;margin:80px auto;padding:26px;border:1px solid #fcd34d;border-radius:14px;background:#fffbeb;color:#78350f;line-height:2.2;font-size:14px;text-align:center">' +
              '<h2 style="font-size:17px;margin:0 0 10px">سرور متوقف شد</h2>' +
              '<p style="margin:0">برای روشن‌کردن دوباره، فایل اجرایی VISTORA را روی رایانهٔ سرور باز کنید یا سرویس ویندوز را شروع کنید.</p></div>';
          }).catch(function (e) { errToast(e); });
        });
    });

    /* (فاز ۳ VISTORA §۷) بازگشت به حالت تک‌کاربره از داخل UI سرور */
    var switchBtn = document.getElementById('snSwitchLocal');
    if (switchBtn) switchBtn.addEventListener('click', function () {
      confirmDlg('بازگشت به حالت تک‌کاربره',
        'سرور خاموش و همین برنامه با حالت تک‌کاربره (Local) دوباره اجرا می‌شود.<br><br>' +
        '• داده‌ها همان‌اند و دست‌نخورده می‌مانند — نه کپی و نه دیتابیس دومی ساخته نمی‌شود<br>' +
        '• کاربران دیگر شبکه تا فعال‌سازی مجدد سرور، دسترسی نخواهند داشت<br>' +
        '• پس از چند ثانیه، صفحهٔ جدید برنامه خودکار باز می‌شود',
        'بازگشت به حالت تک‌کاربره', true, function () {
          api('POST', 'api/admin/server/switch-local').then(function () {
            document.body.innerHTML = '<div dir="rtl" style="font-family:Vazirmatn,Tahoma,sans-serif;max-width:520px;margin:80px auto;padding:26px;border:1px solid #bfdbfe;border-radius:14px;background:#eff6ff;color:#1e3a8a;line-height:2.2;font-size:14px;text-align:center">' +
              '<h2 style="font-size:17px;margin:0 0 10px">در حال بازگشت به حالت تک‌کاربره…</h2>' +
              '<p style="margin:0">سرور در حال خاموشی تمیز است؛ برنامه با حالت Local دوباره اجرا و مرورگر خودکار باز می‌شود.</p></div>';
          }).catch(function (e) { errToast(e); });
        });
    });

    /* اجرای خودکار */
    var autoChk = document.getElementById('snAutostart');
    if (autoChk) autoChk.addEventListener('change', function () {
      api('PUT', 'api/admin/server/autostart', { enabled: autoChk.checked }).then(function (rj) {
        okToast(autoChk.checked ? 'اجرای خودکار با ورود به ویندوز فعال شد.' : 'اجرای خودکار غیرفعال شد.');
        refreshServerBox();
      }).catch(function (e) { errToast(e); });
    });

    /* سرویس ویندوز — دکمه‌های عملیات (شامل set-startup از فیلد نوع شروع؛ 2.1.0 فاز ۲) */
    box.querySelectorAll('button[data-svc]').forEach(function (b) {
      b.addEventListener('click', function () { serviceAction(b.dataset.svc, b); });
    });
  }

  function doRestart(newPort) {
    api('POST', 'api/admin/server/restart').then(function () {
      okToast('سرور در حال راه‌اندازی مجدد است… چند ثانیه صبر کنید.');
      /* پس از خاموشی، یکی از نشانی‌ها (همین مبدأ یا پورت تازه) را دنبال کن */
      var candidates = [location.origin];
      if (newPort && Number(newPort) !== location.port && Number(newPort) !== 80 && Number(newPort) !== 443) {
        candidates.push(location.protocol + '//' + location.hostname + ':' + newPort);
      }
      var tries = 0;
      var timer = setInterval(function () {
        tries++;
        candidates.forEach(function (origin, i) {
          if (i === 1) {
            /* مبدأ دیگر: پروب no-cors — پاسخ هر نوعی یعنی سرور بالا آمده
               (پروب عادی خطای CORS در Console می‌نویسد) */
            fetch(origin + '/api/health', { mode: 'no-cors', cache: 'no-store' }).then(function () {
              clearInterval(timer);
              location.replace(origin + '/');
            }).catch(function () { });
            return;
          }
          fetch(origin + '/api/health', { cache: 'no-store' }).then(function (r) {
            if (!r.ok) return;
            clearInterval(timer);
            location.reload();
          }).catch(function () { });
        });
        if (tries > 40) { clearInterval(timer); location.reload(); }
      }, 1500);
    }).catch(function (e) { errToast(e); });
  }

  function serviceAction(action, btn) {
    var labels = {
      install: 'نصب سرویس ویندوز', remove: 'حذف سرویس ویندوز',
      start: 'شروع سرویس', stop: 'توقف سرویس', repair: 'بازیابی سرویس',
      'set-startup': 'تغییر نوع شروع سرویس'
    };
    /* (2.1.4 §۲.۱) عملیات هم‌زمان دوم رد می‌شود — بدون فرایند/UAC دومی */
    if (elevBusy) { errToast('یک عملیات مدیریتی دیگر در جریان است؛ تا پایان آن صبر کنید.'); return; }
    var body = { action: action };
    if (action === 'set-startup') {
      var sel = document.getElementById('snSvcStartup');
      if (!sel) return;
      body.startType = sel.value;
      if (!sel.value) { errToast('نوع شروع را انتخاب کنید.'); return; }
      if ((st.lastServer && st.lastServer.service && st.lastServer.service.startType) === sel.value) {
        errToast('نوع شروع سرویس همین است.'); return;
      }
    }
    confirmDlg(labels[action] || action,
      action === 'install'
        ? 'سرویس VISTORA به‌عنوان سرویس واقعی ویندوز (SCM) نصب می‌شود و با روشن‌شدن رایانه، بدون ورود کاربر اجرا می‌شود.<br>پنجرهٔ تأیید مدیر ویندوز (UAC) باز می‌شود — فقط همین عملیات دسترسی مدیر می‌خواهد.'
        : 'این عملیات روی سرویس ویندوز انجام می‌شود و پنجرهٔ تأیید مدیر (UAC) باز می‌شود.',
      'انجام', action === 'remove', function () {
        var out = document.getElementById('snSvcOpBox');
        out.innerHTML = '<div class="dim pad8">در حال ثبت درخواست…</div>';
        api('POST', 'api/admin/server/service', body).then(function (rj) {
          pollElevOp(rj && rj.requestId, labels[action] || action, out);
        }).catch(function (e) {
          out.innerHTML = '';
          errToast(e);
        });
      });
  }

  /* (2.1.0 فاز ۱) دنبال‌کردن عملیات Elevated با شناسهٔ درخواست یکتا و نمایش
     ماشین حالت کامل: pending → uac-requested → running → نتیجهٔ نهایی.
     هیچ نتیجهٔ کهنه‌ای به درخواست جدید نسبت داده نمی‌شود (رفع F1/F2) و
     پنجرهٔ زمانی ۱۶۰ ثانیه است — هم‌اندازهٔ مهلت سرور ۱۵۰ ثانیه (رفع F7).
     (2.1.4 §۲.۱) elevBusy — فقط یک عملیات Elevated هم‌زمان: کلیک دوم تا پایان
     عملیات جاری رد می‌شود (بدون فرایند/UAC دومی). */
  var elevStateMsg = {
    pending: 'درخواست ثبت شد — در آستانهٔ نمایش پنجرهٔ تأیید مدیر…',
    'uac-requested': 'پنجرهٔ تأیید مدیر ویندوز (UAC) باز شده — منتظر پاسخ شما…',
    running: 'عملیات در حال اجراست…'
  };
  var elevBusy = 0;

  function elevStateHTML(st, rj, label) {
    if (st === 'success') {
      return '<div class="notice ok">' + icon('check', 12) + ' «' + esc(label) + '» با موفقیت انجام و راستی‌آزمایی شد.' +
        (rj && rj.detail ? '<div class="dim pad-t4">' + esc(rj.detail) + '</div>' : '') + '</div>';
    }
    if (st === 'failed') {
      return '<div class="notice err">' + icon('x', 12) + ' «' + esc(label) + '» انجام نشد.' +
        (rj && rj.error ? '<div class="dim pad-t4">' + esc(rj.error) + '</div>' : '') + '</div>';
    }
    if (st === 'cancelled') {
      return '<div class="notice err">' + icon('x', 12) + ' پنجرهٔ تأیید مدیر رد شد — «' + esc(label) + '» انجام نشد.</div>';
    }
    if (st === 'timeout') {
      return '<div class="notice err">' + icon('clock', 12) + ' مهلت «' + esc(label) + '» تمام شد — وضعیت را دوباره بررسی کنید.</div>';
    }
    return '<div class="dim pad8">' + (elevStateMsg[st] || st) + '</div>';
  }

  function pollElevOp(reqID, label, out) {
    if (!reqID) {
      out.innerHTML = '';
      errToast('شناسهٔ درخواست دریافت نشد.');
      return;
    }
    if (elevBusy) {
      out.innerHTML = '';
      errToast('یک عملیات مدیریتی دیگر در جریان است؛ تا پایان آن صبر کنید.');
      return;
    }
    elevBusy = 1;
    svcOpActive++;
    var tries = 0;
    var done = false;
    var finish = function () {
      if (done) return;
      done = true;
      elevBusy = 0;
      clearInterval(timer);
      svcOpActive--;
    };
    var timer = setInterval(function () {
      tries++;
      api('GET', 'api/admin/server/service-op?id=' + encodeURIComponent(reqID)).then(function (rj) {
        if (!rj || !rj.available || done) return;
        out.innerHTML = elevStateHTML(rj.state, rj, label);
        if (rj.state === 'success' || rj.state === 'failed' || rj.state === 'cancelled' || rj.state === 'timeout') {
          finish();
          setTimeout(refreshServerBox, 1200);
        }
      }).catch(function () { });
      if (tries > 160) {
        finish();
        out.innerHTML = '<div class="dim pad8">دریافت نتیجهٔ عملیات بیش از حد طول کشید — وضعیت را دوباره بررسی کنید.</div>';
      }
    }, 1000);
  }

  /* ---------- (فاز ۳ VISTORA §۸) افزودن/حذف قاعدهٔ فایروال ویندوز ---------- */
  function firewallAction(action) {
    /* (2.1.4 §۲.۱) عملیات هم‌زمان دوم رد می‌شود */
    if (elevBusy) { errToast('یک عملیات مدیریتی دیگر در جریان است؛ تا پایان آن صبر کنید.'); return; }
    confirmDlg(action === 'add' ? 'افزودن قاعدهٔ فایروال' : 'حذف قاعدهٔ فایروال',
      action === 'add'
        ? 'قاعدهٔ ورودی TCP برای پورت سرور اضافه می‌شود — فقط برای محدودهٔ شبکهٔ محلی (IPهای خصوصی یا CIDRهای تنظیم‌شده).<br>' +
          'پنجرهٔ تأیید مدیر ویندوز (UAC) باز می‌شود — فقط همین عملیات دسترسی مدیر می‌خواهد.'
        : 'قاعدهٔ فایروال برنامه حذف می‌شود و کلاینت‌های شبکهٔ محلی ممکن است دیگر نتوانند وصل شوند.<br>' +
          'پنجرهٔ تأیید مدیر ویندوز (UAC) باز می‌شود.',
      action === 'add' ? 'افزودن قاعده' : 'حذف قاعده', action === 'remove', function () {
        var out = document.getElementById('snFwOpBox') || document.getElementById('wzFwOpBox');
        if (!out) return;
        out.innerHTML = '<div class="dim pad8">در حال ثبت درخواست…</div>';
        api('POST', 'api/admin/network/firewall', { action: action }).then(function (rj) {
          pollElevOp(rj && rj.requestId, action === 'add' ? 'افزودن قاعدهٔ فایروال' : 'حذف قاعدهٔ فایروال', out);
        }).catch(function (e) {
          out.innerHTML = '';
          errToast(e);
        });
      });
  }

  function renderNetTest(out, rj) {
    var rows = (rj.selfTests || []).map(function (t) {
      return '<div class="cidr-row"><code dir="ltr">' + esc(t.ip) + ':' + faNum(rj.port) + '</code>' +
        (t.ok ? '<span class="pill ok">در دسترس</span>' : '<span class="pill off">عدم دسترسی</span>') +
        (t.error && !t.ok ? '<span class="dim">' + esc(t.error) + '</span>' : '') + '</div>';
    }).join('') || '<div class="dim">کارتی با IP خصوصی برای تست یافت نشد.</div>';

    var fw;
    if (rj.firewall && rj.firewall.supported === false) {
      fw = '<div class="dim">بررسی فایروال فقط در خود ویندوز ممکن است.</div>';
    } else if (rj.firewallError) {
      fw = '<div class="dim">' + esc(rj.firewallError) + '</div>';
    } else if (rj.firewall && rj.firewall.found) {
      fw = rj.firewall.action === 'allow' && rj.firewall.enabled !== false
        ? '<span class="pill ok">قاعدهٔ «' + esc(rj.firewall.ruleName) + '» موجود و مجاز است</span>'
        : '<span class="pill off">قاعدهٔ موجود اما غیرفعال/مسدود</span>';
    } else {
      fw = '<span class="pill off">قاعدهٔ فایروال برای پورت ' + faNum(rj.port) + ' یافت نشد</span> ' +
        '<div class="dim">کلاینت‌های دیگر شبکه احتمالاً نمی‌توانند وصل شوند — قاعده را فقط برای زیرشبکهٔ داخلی اضافه کنید:</div>';
    }
    /* دکمه‌های افزودن/حذف قاعده — فقط در ویندوز (فاز ۳ VISTORA §۸) */
    if (!(rj.firewall && rj.firewall.supported === false) && !rj.firewallError) {
      fw += '<div class="sn-actions" style="margin-top:6px">' +
        '<button class="btn btn-outline btn-sm" data-fw="add">' + icon('plus', 12) + ' افزودن قاعدهٔ فایروال (تأیید مدیر ویندوز)</button>' +
        '<button class="btn btn-outline btn-sm danger" data-fw="remove">' + icon('trash', 12) + ' حذف قاعده</button>' +
        '</div>';
    }

    var cidrs = (rj.cidrs || []).map(function (c) {
      return '<div class="cidr-row"><code dir="ltr">' + esc(c.cidr) + '</code><span class="cidr-desc">' + esc(c.from) + ' تا ' + esc(c.to) + '</span></div>';
    }).join('') || '<div class="dim">بدون CIDR تنظیم‌شده — همهٔ IPهای خصوصی مجازند.</div>';

    out.innerHTML = '<div class="sn-test-result">' +
      '<h4>نتیجهٔ بررسی اتصال شبکه</h4>' +
      '<div class="field"><label>خودآزمایی اتصال (از خودِ سرور)</label>' + rows + '</div>' +
      '<div class="field"><label>فایروال ویندوز</label>' + fw + '</div>' +
      '<div id="snFwOpBox" class="pad0"></div>' +
      '<div class="field"><label>محدوده‌های مجاز</label>' + cidrs + '</div>' +
      '<div class="dim">' + esc(rj.note || '') + '</div>' +
      '</div>';
  }

  /* ==================================================================
   * Wizard راه‌اندازی اولیه (بخش ۲.۴)
   * ================================================================== */

  var WZ = { data: null, token: '', step: 0 };

  function maybeWizard() {
    /* شرط: حالت سرور + راه‌اندازی ناتمام (بدون مدیر کل) */
    var S = window.LGStore;
    if (!S || !S.serverMode) return Promise.resolve(false);
    if (!(S.engineInfo && S.engineInfo.setupPending)) return Promise.resolve(false);
    return runWizard();
  }

  function runWizard() {
    return api('GET', 'api/setup/status').then(function (s) {
      if (!s.setupPending) return false;
      WZ.data = s;
      renderWizardShell();
      renderStep(1);
      return true;
    }).catch(function () { return false; });
  }

  function renderWizardShell() {
    var old = document.getElementById('wzBack');
    if (old) old.remove();
    var back = document.createElement('div');
    back.className = 'backdrop wz-back open';
    back.id = 'wzBack';
    back.innerHTML =
      '<div class="modal wz-modal">' +
      '<div class="wz-head"><div class="wz-logo">' + icon('shield', 20) + '</div>' +
      '<div><h3 class="m-title">راه‌اندازی سرور ویستورا</h3>' +
      '<div class="dim">تنها چند گام تا آماده‌شدن سرور برای شبکهٔ محلی شما</div></div></div>' +
      '<div class="wz-steps" id="wzSteps"></div>' +
      '<div class="modal-body wz-body" id="wzBody"></div>' +
      '<div class="modal-foot" id="wzFoot"></div>' +
      '</div>';
    document.body.appendChild(back);
  }

  var WZ_STEPS = [
    'تشخیص وضعیت', 'پوشهٔ داده‌ها', 'بررسی سلامت', 'حساب مدیر کل',
    'شبکه و پورت', 'نشانی کلاینت‌ها', 'بررسی نهایی', 'پایان',
  ];

  function renderSteps(n) {
    WZ.step = n;
    var el = document.getElementById('wzSteps');
    if (!el) return;
    el.innerHTML = WZ_STEPS.map(function (label, i) {
      var idx = i + 1;
      var cls = idx < n ? 'done' : (idx === n ? 'cur' : '');
      return '<div class="wz-step ' + cls + '"><span class="wz-dot">' + (idx < n ? '✓' : faNum(idx)) + '</span>' + esc(label) + '</div>';
    }).join('');
  }

  function wzBody(html) {
    var el = document.getElementById('wzBody');
    el.innerHTML = html;
    return el;
  }
  function wzFoot(html) {
    var el = document.getElementById('wzFoot');
    el.innerHTML = html;
    return el;
  }
  function wzLoading(msg) {
    wzBody('<div class="wz-loading"><span class="spin"></span> ' + esc(msg || 'در حال بررسی…') + '</div>');
    wzFoot('');
  }

  /* گام ۱: تشخیص وضعیت اولیه */
  function renderStep(n) {
    renderSteps(n);
    if (n === 1) {
      wzLoading('در حال بررسی وضعیت اولیهٔ سرور…');
      api('GET', 'api/setup/status').then(function (s) {
        WZ.data = s;
        wzBody('<div class="wz-intro">' +
          '<h4>به راه‌اندازی سرور خوش آمدید</h4>' +
          '<div class="srv-grid">' +
          srvCell('نسخه', esc(s.version)) +
          srvCell('وضعیت راه‌اندازی', s.setupPending ? '<span class="pill off">ناتمام — نیاز به مدیر کل</span>' : '<span class="pill ok">آماده</span>') +
          srvCell('پوشهٔ داده‌ها', '<code dir="ltr" style="font-size:11px">' + esc(s.dataDir) + '</code>') +
          srvCell('سلامت دیتابیس', s.dbOk ? '<span class="pill ok">سالم</span>' : '<span class="pill off">ناسالم</span>') +
          '</div>' +
          '<div class="dim">' + (s.dbOk
            ? 'همه‌چیز برای شروع آماده است. با دکمهٔ «ادامه» پوشهٔ داده‌ها را بررسی یا تغییر دهید.'
            : 'دیتابیس وضعیت خوبی ندارد: ' + esc(s.dbError || '')) + '</div>' +
          '</div>');
        wzFoot('<button class="btn btn-ghost" data-wz="cancel">انصراف</button>' +
          '<button class="btn btn-primary" data-wz="next">ادامه</button>');
      });
    }
    if (n === 2) renderStep2();
    if (n === 3) renderStep3();
    if (n === 4) renderStep4();
    if (n === 5) renderStep5();
    if (n === 6) renderStep6();
    if (n === 7) renderStep7();
    if (n === 8) renderStep8();
  }

  /* گام ۲: انتخاب پوشهٔ Data */
  function renderStep2() {
    var s = WZ.data;
    wzBody('<h4>پوشهٔ داده‌ها</h4>' +
      '<div class="field"><label>مسیر فعلی</label><code dir="ltr" style="font-size:12px">' + esc(s.dataDir) + '</code></div>' +
      '<div class="field"><label>تغییر مسیر (اختیاری)</label>' +
      '<input type="text" id="wzDataDir" dir="ltr" placeholder="' + esc(s.dataDir) + '">' +
      '<div class="dim">تمام داده‌ها (محصولات، عکس‌ها، پشتیبان‌ها) در این پوشه نگه داشته می‌شوند. خالی بگذارید تا همین مسیر استفاده شود.</div></div>' +
      '<div id="wzDataMsg"></div>');
    wzFoot('<button class="btn btn-ghost" data-wz="back">بازگشت</button>' +
      '<button class="btn btn-primary" data-wz="applyData">بررسی و ادامه</button>');
  }

  function wzApplyData(next) {
    var input = document.getElementById('wzDataDir');
    var msg = document.getElementById('wzDataMsg');
    var path = (input.value || '').trim();
    var btn = document.querySelector('#wzFoot [data-wz="applyData"]');
    if (!path || path === WZ.data.dataDir) { next(); return; }
    busy(btn, true, 'در حال بررسی مسیر…');
    api('POST', 'api/setup/data-folder', { path: path }).then(function (rj) {
      busy(btn, false);
      if (rj.restart) {
        msg.innerHTML = '<div class="notice ok">مسیر تأیید شد — سرور با پوشهٔ جدید راه‌اندازی مجدد می‌شود…</div>';
        waitServerBack(rj.dataDir).then(function (s) {
          WZ.data = s;
          okToast('سرور با مسیر دادهٔ جدید بالا آمد.');
          next();
        });
      } else { next(); }
    }).catch(function (e) {
      busy(btn, false);
      msg.innerHTML = '<div class="notice err">' + esc(e.message) + '</div>';
    });
  }

  function waitServerBack(expectDir) {
    return new Promise(function (resolve) {
      var tries = 0;
      var timer = setInterval(function () {
        tries++;
        api('GET', 'api/setup/status').then(function (s) {
          if (!expectDir || s.dataDir === expectDir || s.setupPending === false) {
            clearInterval(timer); resolve(s);
          }
        }).catch(function () { });
        if (tries > 40) { clearInterval(timer); resolve(WZ.data); }
      }, 1000);
    });
  }

  /* گام ۳: بررسی دسترسی نوشتن و سلامت دیتابیس */
  function renderStep3() {
    wzLoading('در حال بررسی دسترسی نوشتن و سلامت دیتابیس…');
    api('GET', 'api/setup/status').then(function (s) {
      WZ.data = s;
      wzBody('<h4>بررسی دسترسی و سلامت</h4>' +
        '<div class="srv-grid">' +
        srvCell('پوشهٔ داده‌ها', '<code dir="ltr" style="font-size:11px">' + esc(s.dataDir) + '</code>') +
        srvCell('سلامت دیتابیس', s.dbOk ? '<span class="pill ok">سالم — آمادهٔ استفاده</span>' : '<span class="pill off">ناسالم</span>') +
        '</div>' +
        (s.dbOk ? '' : '<div class="notice err">' + esc(s.dbError || '') + '</div>'));
      wzFoot('<button class="btn btn-ghost" data-wz="back">بازگشت</button>' +
        '<button class="btn btn-primary" data-wz="next"' + (s.dbOk ? '' : ' disabled') + '>ادامه</button>');
    });
  }

  /* گام ۴: ساخت اولین حساب مدیر کل */
  function renderStep4() {
    wzBody('<h4>ساخت اولین حساب مدیر کل</h4>' +
      '<p class="dim">این حساب کامل‌ترین دسترسی را دارد و فقط از همین رایانهٔ سرور قابل ساخت است.</p>' +
      '<form id="wzAdminForm" class="form-grid">' +
      '<div class="field"><label>نام کاربری</label><input id="wzUser" required pattern="[A-Za-z0-9._\\-]{3,40}" placeholder="مثلاً admin"></div>' +
      '<div class="field"><label>نام نمایشی</label><input id="wzDisplay" placeholder="مثلاً: مدیر فروش"></div>' +
      '<div class="field"><label>رمز عبور (حداقل ۱۲ کاراکتر)</label><input id="wzPass" type="password" required minlength="12" autocomplete="new-password"></div>' +
      '<div class="field"><label>تکرار رمز عبور</label><input id="wzPass2" type="password" required autocomplete="new-password"></div>' +
      '<div id="wzTokenRow" class="field" hidden><label>توکن راه‌اندازی</label>' +
      '<input id="wzToken" dir="ltr" placeholder="توکن چاپ‌شده از --setup-server">' +
      '<div class="dim">این فهرست از راه دور باز شده؛ توکن را از ادمین سرور بگیرید.</div></div>' +
      '</form><div id="wzAdminMsg"></div>');
    wzFoot('<button class="btn btn-ghost" data-wz="back">بازگشت</button>' +
      '<button class="btn btn-primary" data-wz="createAdmin" form="wzAdminForm">ساخت حساب مدیر کل</button>');
    /* توکن: خودکار از Loopback؛ در صورت رد، ورودی دستی */
    api('POST', 'api/setup/token').then(function (rj) {
      WZ.token = rj.token;
    }).catch(function () {
      var row = document.getElementById('wzTokenRow');
      if (row) row.hidden = false;
    });
  }

  function wzCreateAdmin() {
    var u = document.getElementById('wzUser').value.trim();
    var d = document.getElementById('wzDisplay').value.trim();
    var p1 = document.getElementById('wzPass').value;
    var p2 = document.getElementById('wzPass2').value;
    var msg = document.getElementById('wzAdminMsg');
    var token = WZ.token || (document.getElementById('wzToken') ? document.getElementById('wzToken').value.trim() : '');
    if (p1 !== p2) { errToast('تکرار رمز عبور مطابقت ندارد.'); return; }
    if (!token) { errToast('توکن راه‌اندازی هنوز دریافت نشده است؛ چند لحظه صبر کنید.'); return; }
    var btn = document.querySelector('#wzFoot [data-wz="createAdmin"]');
    busy(btn, true, 'در حال ساخت حساب…');
    api('POST', 'api/setup', { token: token, username: u, displayName: d, password: p1 }).then(function () {
      WZ.credentials = { username: u, password: p1 };
      /* ورود بلافاصله پس از ساخت حساب — گام‌های شبکه به نشست مدیر نیاز دارند */
      return fetch('api/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json; charset=utf-8' },
        body: JSON.stringify({ username: u, password: p1 }),
      }).then(function (r) {
        if (!r.ok) throw new Error('ورود پس از ساخت حساب ناموفق بود');
        return r.json();
      });
    }).then(function () {
      busy(btn, false);
      renderStep(5);
    }).catch(function (e) {
      busy(btn, false);
      msg.innerHTML = '<div class="notice err">' + esc(e.message || 'ساخت حساب ناموفق') + '</div>';
      /* توکن ممکن است مصرف/منقضی شده باشد — تلاش برای تولید دوباره */
      api('POST', 'api/setup/token').then(function (rj) { WZ.token = rj.token; }).catch(function () { });
    });
  }

  /* گام ۵: تنظیم اولیهٔ شبکه و پورت */
  function renderStep5() {
    api('GET', 'api/admin/network/interfaces').then(function (rj) {
      var ifaces = (rj.interfaces || []).filter(function (i) { return i.private; });
      WZ.ifaces = ifaces;
      wzBody('<h4>تنظیم شبکه و پورت</h4>' +
        '<div class="sn-form">' +
        '<div class="field"><label>فعال‌سازی اشتراک‌گذاری شبکه (از رایانه‌های دیگر قابل دسترسی شود)</label>' +
        '<label class="switch"><input type="checkbox" id="wzNet" checked><span class="sl"></span></label>' +
        '<div class="dim">اگر خاموش بگذارید، فقط از خودِ رایانهٔ سرور می‌توان به برنامه دسترسی داشت (بعداً از «مدیریت ← سرور و شبکه» روشن می‌شود).</div></div>' +
        '<div class="field"><label>شنود روی</label><select id="wzListen">' +
        '<option value="0.0.0.0">تمام کارت‌های شبکهٔ مجاز (پیشنهادی)</option>' +
        ifaces.map(function (i) { return '<option value="' + esc(i.ip) + '">' + esc(i.ip) + ' — کارت ' + esc(i.name) + '</option>'; }).join('') +
        '</select></div>' +
        '<div class="field"><label>پورت</label><input type="number" id="wzPort" value="' + (WZ.data.port || 47700) + '" min="1024" max="65535" style="width:130px" dir="ltr"></div>' +
        '<div class="field"><label>محدودهٔ IP مجاز کلاینت‌ها (اختیاری — CIDR)</label>' +
        '<input type="text" id="wzCidr" dir="ltr" placeholder="مثلاً 192.168.1.0/24 (خالی = همهٔ IPهای خصوصی)">' +
        '<div class="dim" id="wzCidrHint"></div></div>' +
        '</div><div id="wzNetMsg"></div>');
      wzFoot('<button class="btn btn-ghost" data-wz="back">بازگشت</button>' +
        '<button class="btn btn-primary" data-wz="applyNet">اعمال و ادامه</button>');
      var hint = document.getElementById('wzCidrHint');
      document.getElementById('wzCidr').addEventListener('input', function () {
        var v = this.value.trim();
        hint.textContent = v ? describeCidr(v) : 'خالی = همهٔ IPهای خصوصی شبکهٔ محلی';
      });
    });
  }

  function wzApplyNet() {
    var enabled = document.getElementById('wzNet').checked;
    var listen = document.getElementById('wzListen').value;
    var port = parseInt(document.getElementById('wzPort').value, 10);
    var cidr = (document.getElementById('wzCidr').value || '').trim();
    var msg = document.getElementById('wzNetMsg');
    var btn = document.querySelector('#wzFoot [data-wz="applyNet"]');
    if (isNaN(port) || port < 1024 || port > 65535) { errToast('پورت باید بین ۱۰۲۴ و ۶۵۵۳۵ باشد.'); return; }
    if (cidr && !/^[0-9a-fA-F:.]+\/\d{1,3}$/.test(cidr)) { errToast('قالب CIDR درست نیست؛ نمونه: 192.168.1.0/24'); return; }
    var body = { enabled: enabled, listen: enabled ? listen : '127.0.0.1', port: port };
    if (cidr) body.allowedCidrs = [cidr];
    busy(btn, true, 'در حال اعمال…');
    api('PATCH', 'api/admin/server', body).then(function (rj) {
      busy(btn, false);
      if (rj && rj.warnings && rj.warnings.length) errToast(rj.warnings[0]);
      renderStep(6);
    }).catch(function (e) {
      busy(btn, false);
      msg.innerHTML = '<div class="notice err">' + esc(e.message) + '</div>';
    });
  }

  /* گام ۶: نمایش نشانی اتصال کلاینت‌ها */
  function renderStep6() {
    api('GET', 'api/admin/server').then(function (s) {
      WZ.server = s;
      var urls = (s.clientUrls || []);
      var urlHtml = urls.length
        ? urls.map(function (u) {
          return '<div class="client-url"><code dir="ltr">' + esc(u.url) + '</code>' +
            '<button class="btn btn-outline btn-sm" data-copy="' + esc(u.url) + '">' + icon('save', 12) + ' کپی</button></div>';
        }).join('')
        : '<div class="notice warn">شبکه فعلاً خاموش است؛ نشانی کلاینت‌ها پس از روشن‌کردن اشتراک‌گذاری در همین صفحه نمایش داده می‌شود.</div>';
      wzBody('<h4>نشانی اتصال کلاینت‌ها</h4>' +
        '<p class="dim">این نشانی را روی رایانه‌های دیگرِ شبکهٔ محلی (کلاینت‌ها) در مرورگر باز کنید — نیازی به نصب هیچ برنامه‌ای روی آن‌ها نیست.</p>' +
        urlHtml +
        '<div class="field"><label>فعال‌سازی دسترسی شبکه</label>' +
        '<label class="switch"><input type="checkbox" id="wzNet2"' + (s.enabled ? ' checked' : '') + '><span class="sl"></span></label>' +
        '<span class="dim">می‌توانید بعداً هم از «مدیریت ← سرور و شبکه» تغییرش دهید.</span></div>');
      wzFoot('<button class="btn btn-ghost" data-wz="back">بازگشت</button>' +
        '<button class="btn btn-primary" data-wz="netToggle">اعمال وضعیت شبکه و ادامه</button>');
    });
  }

  function wzNetToggle() {
    var on = document.getElementById('wzNet2').checked;
    var btn = document.querySelector('#wzFoot [data-wz="netToggle"]');
    busy(btn, true, 'در حال اعمال…');
    api('PATCH', 'api/admin/server', { enabled: on, listen: on ? (WZ.server && WZ.server.listen !== '127.0.0.1' ? WZ.server.listen : '0.0.0.0') : '127.0.0.1' })
      .then(function () { busy(btn, false); renderStep(7); })
      .catch(function (e) { busy(btn, false); errToast(e); });
  }

  /* گام ۷: بررسی فایروال و اتصال */
  function renderStep7() {
    wzLoading('در حال بررسی فایروال و اتصال…');
    api('POST', 'api/admin/network/test').then(function (rj) {
      var fw;
      if (rj.firewallError || (rj.firewall && rj.firewall.supported === false)) {
        fw = '<div class="dim">' + esc(rj.firewallError || 'بررسی فایروال فقط در خود ویندوز ممکن است.') + '</div>';
      } else if (rj.firewall && rj.firewall.found) {
        fw = '<span class="pill ok">قاعدهٔ فایروال موجود است</span>';
      } else {
        fw = '<div class="notice warn">قاعدهٔ فایروال برای این پورت یافت نشد — بدون آن، کلاینت‌های شبکهٔ محلی احتمالاً نمی‌توانند وصل شوند.</div>';
      }
      /* دکمهٔ افزودن قاعده در همان ویزارد (فاز ۳ VISTORA §۸) — فقط ویندوز */
      if (!(rj.firewall && rj.firewall.supported === false) && !rj.firewallError &&
          !(rj.firewall && rj.firewall.found)) {
        fw += '<div class="sn-actions" style="margin-top:6px">' +
          '<button class="btn btn-outline btn-sm" data-fw="add">' + icon('plus', 12) + ' افزودن قاعدهٔ فایروال (تأیید مدیر ویندوز)</button>' +
          '</div>' +
          '<div id="wzFwOpBox" class="pad0"></div>';
      }
      var rows = (rj.selfTests || []).map(function (t) {
        return '<div class="cidr-row"><code dir="ltr">' + esc(t.ip) + ':' + faNum(rj.port) + '</code>' +
          (t.ok ? '<span class="pill ok">در دسترس</span>' : '<span class="pill off">عدم دسترسی</span>') + '</div>';
      }).join('') || '<div class="dim">کارتی با IP خصوصی یافت نشد.</div>';
      wzBody('<h4>بررسی فایروال و اتصال</h4>' +
        '<div class="field"><label>خودآزمایی اتصال از کارت‌های شبکه</label>' + rows + '</div>' +
        '<div class="field"><label>فایروال ویندوز</label>' + fw + '</div>' +
        '<div class="dim">' + esc(rj.note || '') + '</div>');
      wzFoot('<button class="btn btn-ghost" data-wz="back">بازگشت</button>' +
        '<button class="btn btn-primary" data-wz="next">پایان راه‌اندازی</button>');
    });
  }

  /* دکمهٔ فایروال داخل ویزارد — همان منطق بخش سرور (delegation روی پنجرهٔ ویزارد) */
  document.addEventListener('click', function (e) {
    var fwb = e.target.closest('#wzBack button[data-fw]');
    if (fwb) { e.stopPropagation(); firewallAction(fwb.dataset.fw); }
  }, true);

  /* گام ۸: پایان — ورود خودکار به داشبورد */
  function renderStep8() {
    wzBody('<div class="wz-done">' + icon('check', 22) +
      '<h4>راه‌اندازی کامل شد</h4>' +
      '<p>حساب مدیر کل ساخته و تنظیمات شبکه ذخیره شد. اکنون با حساب خودتان وارد می‌شوید و به داشبورد مدیریت می‌روید.</p>' +
      '<p class="dim">کاربران و مجوزهایشان را از «مدیریت ← کاربران» بسازید؛ تنظیمات شبکه از «مدیریت ← سرور و اشتراک‌گذاری شبکه».</p></div>');
    wzFoot('<button class="btn btn-primary" data-wz="finish">ورود و رفتن به داشبورد</button>');
  }

  function wzFinish() {
    var btn = document.querySelector('#wzFoot [data-wz="finish"]');
    busy(btn, true, 'در حال ورود…');
    fetch('api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json; charset=utf-8' },
      body: JSON.stringify({ username: WZ.credentials.username, password: WZ.credentials.password }),
    }).then(function (r) {
      if (!r.ok) throw new Error('ورود ناموفق');
      return r.json();
    }).then(function () {
      var back = document.getElementById('wzBack');
      if (back) back.remove();
      location.reload();
    }).catch(function (e) {
      busy(btn, false);
      errToast(e.message + ' — از صفحهٔ ورود استفاده کنید.');
      location.href = 'login';
    });
  }

  /* رویدادهای سراسری Wizard */
  document.addEventListener('click', function (e) {
    var b = e.target.closest('button[data-copy]');
    if (b) { copyText(b.dataset.copy); return; }
    var w = e.target.closest('[data-wz]');
    if (!w) return;
    var act = w.dataset.wz;
    if (act === 'cancel') {
      confirmDlg('خروج از راه‌اندازی', 'راه‌اندازی ناتمام می‌ماند؛ سرور تا ساخت مدیر کل، راه‌اندازی نشده باقی می‌ماند.', 'خروج', true, function () {
        var back = document.getElementById('wzBack');
        if (back) back.remove();
        location.href = 'login';
      });
    }
    if (act === 'next') renderStep(WZ.step + 1);
    if (act === 'back') renderStep(Math.max(1, WZ.step - 1));
    if (act === 'applyData') wzApplyData(function () { renderStep(3); });
    if (act === 'createAdmin') { /* submit از فرم می‌آید */ }
    if (act === 'applyNet') wzApplyNet();
    if (act === 'netToggle') wzNetToggle();
    if (act === 'finish') wzFinish();
  });
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (f && f.id === 'wzAdminForm') {
      e.preventDefault();
      wzCreateAdmin();
    }
  });

  /* ---------------- عمومی ---------------- */
  st.maybeWizard = maybeWizard;
  st.mount = mount;
  st.refreshServerBox = refreshServerBox;
  st.busy = busy;
  st.confirmDlg = confirmDlg;
  st.confirmRevokeAll = confirmRevokeAll;
  st.copyText = copyText;
  st.describeCidr = describeCidr;
  st.esc = esc;
  st.faNum = faNum;
  st.faTime = faTime;
  st.faDate = faDate;
  st.icon = icon;
  st.errToast = errToast;
  st.okToast = okToast;
  return st;
})();

window.LG_ADMIN = LG_ADMIN;
