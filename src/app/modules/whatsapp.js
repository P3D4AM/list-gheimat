/* ------------------------------------------------------------------
 * whatsapp.js — (مأموریت 2.1.0 فاز ۴) پنل مدیریت WhatsApp از WAHA
 *
 * فقط در حالت سرور و با مجوز whatsapp.view (ویرایش‌ها: whatsapp.manage):
 *  ۱) اتصال: پیکربندی WAHA + وضعیت نشست + شروع نشست + QR اسکن
 *  ۲) زمان‌بندی: کارهای روزانه/هفتگی/ماهانه روی «گروه‌های واقعی» حساب؛
 *     محتوا = متن خودکار از دادهٔ زنده یا پیوست PDF/PNG بارگذاری‌شده
 *  ۳) ارسال فوری (آزمایشی) + گزارش ارسال‌ها (Idempotency سمت سرور)
 * ------------------------------------------------------------------ */
'use strict';

var LG_WA = (function () {
  var st = {};
  var api = function (m, p, b) { return LG_AUTH.api(m, p, b); };
  var can = function (k) { return LG_AUTH.can(k); };
  function icon(n, s) { try { return window.icon ? window.icon(n, s || 14) : ''; } catch (e) { return ''; } }
  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }
  function faN(n) { try { return Number(n || 0).toLocaleString('fa-IR'); } catch (e) { return String(n || 0); } }

  var WD_LABELS = { 6: 'شنبه', 0: 'یکشنبه', 1: 'دوشنبه', 2: 'سه‌شنبه', 3: 'چهارشنبه', 4: 'پنجشنبه', 5: 'جمعه' };

  function toast(msg, isErr) {
    try {
      if (isErr && LG_ADMIN && LG_ADMIN.errToast) return LG_ADMIN.errToast(msg);
      if (LG_ADMIN && LG_ADMIN.okToast) return LG_ADMIN.okToast(msg);
    } catch (e) { }
    var d = document.createElement('div');
    d.textContent = msg;
    d.style.cssText = 'position:fixed;z-index:9999;top:16px;left:16px;padding:10px 14px;border-radius:8px;background:' +
      (isErr ? '#fee2e2;color:#991b1b' : '#dcfce7;color:#14532d') + ';font-size:13px';
    document.body.appendChild(d);
    setTimeout(function () { d.remove(); }, 3200);
  }

  /* ---------- ساختار پنل ---------- */

  function mount(root) {
    root.innerHTML =
      '<div class="card admin-card"><h3>' + icon('telegram', 14) + ' ارسال خودکار WhatsApp</h3>' +
      '<div class="sub">ارسال لیست قیمت به گروه‌های واقعی واتساپ — روزانه، هفتگی یا ماهانه؛ از طریق WAHA (راهنمای استقرار: docs/WHATSAPP-ENGINE-EVALUATION.md).</div>' +
      '<div id="waBox">در حال دریافت وضعیت…</div>' +
      '</div>';
    refresh();
  }

  function refresh() {
    var box = document.getElementById('waBox');
    if (!box) return;
    api('GET', 'api/admin/whatsapp/status').then(function (s) {
      api('GET', 'api/admin/whatsapp/config').then(function (cfg) {
        render(box, s || {}, cfg || {});
      });
    }).catch(function (e) {
      box.innerHTML = '<div class="dim pad8">دریافت وضعیت ناموفق: ' + esc(e.message) + '</div>';
    });
  }

  function statusPill(s) {
    if (!s.enabled) return '<span class="pill off">غیرفعال</span>';
    if (!s.connected) return '<span class="pill off">WAHA در دسترس نیست</span>' +
      (s.error ? '<div class="dim">' + esc(s.error) + '</div>' : '');
    if (s.ready) return '<span class="pill ok">متصل و آماده ارسال</span>';
    return '<span class="pill">نشست: ' + esc(s.sessionStatus || '...') + ' — برای اتصال، QR را اسکن کنید</span>';
  }

  function render(box, s, cfg) {
    var editable = can('whatsapp.manage');
    var html = '<h4 class="sn-sub">اتصال</h4><div class="sn-form">' +
      '<div class="srv-grid">' +
      '<div class="srv-cell"><div class="srv-l">وضعیت</div><div class="srv-v">' + statusPill(s) + '</div></div>' +
      '<div class="srv-cell"><div class="srv-l">نشست WAHA</div><div class="srv-v"><code dir="ltr">' + esc(cfg.session || '') + '</code></div></div>' +
      '</div>';
    if (editable) {
      html += '<div class="field"><label>نشانی WAHA (روی همان رایانه یا سرور شبکه)</label>' +
        '<input id="waUrl" dir="ltr" value="' + esc(cfg.baseUrl || '') + '" placeholder="http://127.0.0.1:3000">' +
        '<div class="dim">راهنمای نصب WAHA: docker run -p 3000:3000/tcp devlikeapro/waha</div></div>' +
        '<div class="field"><label>نام نشست WAHA (Session Name)</label>' +
        '<input id="waSession" dir="ltr" value="' + esc(cfg.session || 'vistora') + '" placeholder="vistora">' +
        '<div class="dim">نام نشستی که در WAHA ساخته‌اید — همهٔ درخواست‌ها (وضعیت، QR، گروه‌ها، ارسال) از همین نام استفاده می‌کنند.</div></div>' +
        '<div class="field"><label>کلید API (اختیاری — اگر در WAHA فعال کرده‌اید)</label>' +
        '<input id="waKey" dir="ltr" value="' + esc(cfg.apiKey || '') + '" placeholder="در صورت تنظیم، همین مقدار حفظ می‌شود"></div>' +
        '<div class="field"><label>فعال‌سازی</label>' +
        '<label class="switch"><input type="checkbox" id="waEnabled"' + (cfg.enabled ? ' checked' : '') + '><span class="sl"></span></label>' +
        '<span class="dim">هشدار: WhatsApp اجازهٔ کلاینت غیررسمی نمی‌دهد؛ خطر مسدودی حساب با شماست.</span></div>' +
        '<div class="dlg-actions">' +
        '<button class="btn btn-primary btn-sm" id="waSave">' + icon('save', 12) + ' ذخیرهٔ تنظیمات</button>' +
        '<button class="btn btn-outline btn-sm" id="waStartSession">' + icon('play', 12) + ' شروع نشست</button>' +
        (s.enabled && s.connected && !s.ready
          ? '<button class="btn btn-outline btn-sm" id="waShowQr">' + icon('image', 12) + ' نمایش QR اتصال</button>' : '') +
        '</div><div id="waQrBox" class="pad8"></div>';
    }
    html += '</div>' +
      '<h4 class="sn-sub">زمان‌بندی ارسال</h4><div id="waJobsBox">…</div>' +
      '<h4 class="sn-sub">گزارش ارسال‌ها</h4><div id="waLogBox">…</div>';
    box.innerHTML = html;
    if (editable) bindConfig(box);
    loadJobs();
    loadLog();
  }

  function bindConfig(box) {
    var save = document.getElementById('waSave');
    if (save) save.addEventListener('click', function () {
      var sessEl = document.getElementById('waSession');
      var body = {
        enabled: document.getElementById('waEnabled').checked,
        baseUrl: (document.getElementById('waUrl').value || '').trim(),
        apiKey: (document.getElementById('waKey').value || '').trim(),
        session: sessEl ? (sessEl.value || '').trim() : '',
        graceMinutes: 120,
      };
      api('PUT', 'api/admin/whatsapp/config', body).then(function () {
        toast('تنظیمات WhatsApp ذخیره شد.');
        refresh();
      }).catch(function (e) { toast(e.message, true); });
    });
    var start = document.getElementById('waStartSession');
    if (start) start.addEventListener('click', function () {
      api('POST', 'api/admin/whatsapp/start-session').then(function () {
        toast('نشست شروع شد — چند ثانیه بعد وضعیت را نوسازی کنید.');
        setTimeout(refresh, 2500);
      }).catch(function (e) { toast(e.message, true); });
    });
    var qr = document.getElementById('waShowQr');
    if (qr) qr.addEventListener('click', function () {
      var box2 = document.getElementById('waQrBox');
      box2.innerHTML = '<img alt="QR" style="max-width:260px;border:1px solid #ddd;border-radius:8px" src="api/admin/whatsapp/qr?_=' + Date.now() + '">' +
        '<div class="dim">با واتساپِ شمارهٔ موردنظر این QR را اسکن کنید (واتساپ ← دستگاه‌های متصل).</div>';
    });
  }

  /* ---------- کارها ---------- */

  function kindLabel(k) {
    return { daily: 'روزانه', weekly: 'هفتگی', monthly: 'ماهانه' }[k] || k;
  }
  function statusLabel(st) {
    return {
      sent: 'ارسال شد', failed: 'خطا', missed: 'از دست رفت (فرصت گذشته)',
      skipped: 'رد شد', sending: 'در حال ارسال',
    }[st] || st || '—';
  }

  function jobDesc(j) {
    var d = kindLabel(j.kind) + ' ساعت ' + esc(j.time);
    if (j.kind === 'weekly') {
      d += ' (' + (j.weekdays || []).map(function (w) { return WD_LABELS[w] || w; }).join('، ') + ')';
    }
    if (j.kind === 'monthly') d += ' (روز ' + faN(j.monthDay) + ' ماه)';
    return d;
  }

  function loadJobs() {
    var box = document.getElementById('waJobsBox');
    if (!box) return;
    api('GET', 'api/admin/whatsapp/jobs').then(function (j) {
      var jobs = j.jobs || [], payloads = j.payloads || [];
      var editable = can('whatsapp.manage');
      var html = '<table class="admin-tbl"><thead><tr><th>عنوان</th><th>مقصد</th><th>زمان‌بندی</th><th>محتوا</th><th>آخرین ارسال</th><th></th></tr></thead><tbody>';
      if (!jobs.length) {
        html += '<tr><td colspan="6" class="dim">کاری تعریف نشده — با دکمهٔ «کار جدید» اولین ارسال خودکار را بسازید.</td></tr>';
      }
      jobs.forEach(function (jb) {
        html += '<tr data-id="' + esc(jb.id) + '" data-enabled="' + (jb.enabled ? 1 : 0) + '">' +
          '<td><b>' + esc(jb.title || '—') + '</b> ' + (jb.enabled ? '<span class="pill ok">فعال</span>' : '<span class="pill off">غیرفعال</span>') + '</td>' +
          '<td>' + esc(jb.chatName || jb.chatId) + '</td>' +
          '<td>' + jobDesc(jb) + '</td>' +
          '<td>' + (jb.payloadMode === 'attachment'
            ? 'پیوست: ' + esc(jb.attachment || '—')
            : 'متن خودکار از دادهٔ زنده') + '</td>' +
          '<td>' + statusLabel(jb.lastStatus) + (jb.lastRunAt ? '<div class="dim">' + esc(jb.lastRunAt.replace('T', ' ').slice(0, 16)) + '</div>' : '') + '</td>' +
          '<td class="act">' + (editable
            ? '<button class="btn-icon" data-act="runJob" title="ارسال آزمایشی همین حالا">' + icon('telegram', 14) + '</button> ' +
              '<button class="btn-icon" data-act="editJob" title="ویرایش زمان‌بندی">' + icon('edit', 14) + '</button> ' +
              '<button class="btn-icon" data-act="toggleJob" title="' + (jb.enabled ? 'غیرفعال‌کردن' : 'فعال‌کردن') + '">' + icon(jb.enabled ? 'x' : 'check', 14) + '</button> ' +
              '<button class="btn-icon danger" data-act="delJob" title="حذف">' + icon('trash', 14) + '</button>'
            : '') + '</td></tr>';
      });
      html += '</tbody></table>';
      if (editable) {
        html += '<div class="admin-toolbar"><button class="btn btn-primary btn-sm" id="waNewJob">' + icon('plus', 14) + ' کار جدید</button></div>';
      }
      box.innerHTML = html;
      if (editable) bindJobs(payloads);
    }).catch(function (e) {
      box.innerHTML = '<div class="dim pad8">' + esc(e.message) + '</div>';
    });
  }

  function bindJobs(payloads) {
    var box = document.getElementById('waJobsBox');
    var newBtn = document.getElementById('waNewJob');
    /* #waNewJob هر بار با innerHTML تازه ساخته می‌شود — شنونده‌اش تازه است؛
       اما #waJobsBox خودش ماندگار است: شنوندهٔ مشترک فقط «یک بار» نصب می‌شود
       وگرنه هر نوسازی جدول، کلیک‌ها (و ارسال‌های فوری!) را تکراری اجرا می‌کند. */
    if (newBtn) newBtn.addEventListener('click', function () { jobEditor(null, payloads); });
    if (!box || box.dataset.jobsBound) return;
    box.dataset.jobsBound = '1';
    box.addEventListener('click', function (e) {
      var btn = e.target.closest('button[data-act]');
      if (!btn) return;
      var tr = btn.closest('tr');
      var id = tr.dataset.id;
      if (btn.dataset.act === 'runJob') {
        api('POST', 'api/admin/whatsapp/jobs/' + id + '/run').then(function (rj) {
          if (rj && rj.ok) {
            toast('پیام آزمایشی ارسال شد (شناسهٔ پیام: ' + esc(rj.messageId || '') + ').');
          } else {
            toast('ارسال ناموفق: ' + esc((rj && rj.error) || ''), true);
          }
          loadJobs(); loadLog();
        }).catch(function (er) { toast(er.message, true); });
      }
      if (btn.dataset.act === 'editJob') {
        jobEditor(id, payloads);
        return;
      }
      if (btn.dataset.act === 'toggleJob') {
        var enable = tr.dataset.enabled !== '1';
        api('PATCH', 'api/admin/whatsapp/jobs/' + id, { enabled: enable }).then(function () {
          toast(enable ? 'کار فعال شد.' : 'کار غیرفعال شد.');
          loadJobs();
        }).catch(function (er) { toast(er.message, true); });
      }
      if (btn.dataset.act === 'delJob') {
        LG_ADMIN.confirmDlg('حذف کار ارسال', 'این کار زمان‌بندی‌شده حذف می‌شود؛ تاریخچهٔ ارسال‌هایش هم پاک می‌شود.',
          'حذف', true, function () {
            api('DELETE', 'api/admin/whatsapp/jobs/' + id).then(function () {
              toast('کار حذف شد.');
              loadJobs(); loadLog();
            }).catch(function (er) { toast(er.message, true); });
          });
      }
    });
  }

  /* ---------- ویرایشگر کار (گروه‌های واقعی + زمان‌بندی + محتوا) ---------- */

  function waGroupIDValid(id) {
    return typeof id === 'string' && id.length >= 7 && id.length <= 128 &&
      /^[0-9]+(?:-[0-9]+)?@g\.us$/.test(id);
  }
  function waGroupById(groups, id) {
    if (!waGroupIDValid(id)) return null;
    for (var i = 0; i < groups.length; i++) {
      var gr = groups[i];
      if (gr && gr.id === id && waGroupIDValid(gr.id)) return gr;
    }
    return null;
  }
  function waGroupName(gr) {
    return String((gr && (gr.name || gr.subject)) || (gr && gr.id) || '').trim();
  }
  /* انتخاب تنها منبع حقیقت Payload است؛ DOM همیشه از همین State ساخته می‌شود. */
  function waSetGroupSelection(ed, id) {
    var gr = waGroupById(ed.groups, id);
    ed.chatId = gr ? gr.id : '';
    ed.chatName = gr ? waGroupName(gr) : '';
    ed.groupMissing = !!id && !gr;
    return !!gr;
  }
  function waGroupOptionsHtml(ed) {
    return ed.groups.filter(function (gr) {
      return gr && waGroupIDValid(gr.id);
    }).map(function (gr) {
      return '<option value="' + esc(gr.id) + '" data-name="' + esc(waGroupName(gr)) + '"' +
        (ed.chatId === gr.id ? ' selected' : '') + '>' + esc(waGroupName(gr)) + ' — ' + esc(gr.id) + '</option>';
    }).join('');
  }
  function waSyncGroupUI(ed, root) {
    var sel = root.querySelector('#wj-group');
    if (!sel) return;
    sel.innerHTML = '<option value="">— انتخاب گروه —</option>' + waGroupOptionsHtml(ed);
    sel.value = ed.chatId;
    var msg = root.querySelector('#wj-group-msg');
    var text = '';
    if (!waGroupOptionsHtml(ed)) text = 'گروهی یافت نشد — نشست WhatsApp را متصل (WORKING) کنید و فهرست را تازه کنید.';
    else if (ed.groupMissing) text = 'گروه قبلی دیگر در فهرست حساب موجود نیست؛ گروه دیگری انتخاب کنید.';
    else if (!ed.chatId) text = 'برای ذخیرهٔ زمان‌بندی، یک گروه را انتخاب کنید.';
    if (msg) { msg.textContent = text; msg.hidden = !text; }
    sel.setCustomValidity(ed.chatId ? '' : 'انتخاب یک گروه واقعی برای ذخیره لازم است.');
  }

  function jobEditor(id, payloads) {
    api('GET', 'api/admin/whatsapp/groups').then(function (g) {
      var groups = (g && g.groups) || [];
      var loadJob = id ? api('GET', 'api/admin/whatsapp/jobs').then(function (j) {
        return (j.jobs || []).filter(function (x) { return x.id === id; })[0] || null;
      }) : Promise.resolve(null);
      return loadJob.then(function (jb) {
        var ed = { groups: groups, job: jb, chatId: '', chatName: '', groupMissing: false, saving: false };
        waSetGroupSelection(ed, jb ? jb.chatId : '');
        var groupOpts = waGroupOptionsHtml(ed);
        var wdOpts = ['6', '0', '1', '2', '3', '4', '5'].map(function (w) {
          return '<label class="perm-chip"><input type="checkbox" data-wd="' + w + '"' +
            (jb && (jb.weekdays || []).indexOf(w) >= 0 ? ' checked' : '') + '> ' + WD_LABELS[w] + '</label>';
        }).join('');
        var payloadOpts = (payloads || []).map(function (p) {
          return '<option value="' + esc(p.name) + '"' + (jb && jb.attachment === p.name ? ' selected' : '') + '>' +
            esc(p.name) + ' (' + Math.ceil((p.size || 0) / 1024) + 'KB)</option>';
        }).join('');
        var html = '<form id="waJobForm">' +
          '<div class="field"><label>عنوان کار</label><input id="wj-title" required value="' + esc(jb ? jb.title : '') + '" placeholder="مثلاً: لیست صبحگاهی مشتریان"></div>' +
          '<div class="field"><label>گروه مقصد (فقط گروه‌های واقعی حساب متصل)</label>' +
          '<select id="wj-group" required><option value="">— انتخاب گروه —</option>' + groupOpts + '</select>' +
          '<div class="dim" id="wj-group-msg" hidden></div>' +
          '<button type="button" class="btn btn-outline btn-sm" id="wj-refresh-groups">تازه‌کردن فهرست گروه‌ها</button></div>' +
          '<div class="field"><label>نوع زمان‌بندی</label><select id="wj-kind">' +
          ['daily', 'weekly', 'monthly'].map(function (k) {
            return '<option value="' + k + '"' + (jb && jb.kind === k ? ' selected' : '') + '>' + kindLabel(k) + '</option>';
          }).join('') + '</select></div>' +
          '<div class="field"><label>ساعت ارسال</label><input id="wj-time" dir="ltr" required value="' + esc(jb ? jb.time : '08:30') + '" placeholder="08:30"></div>' +
          '<div class="field" id="wj-weekdays-f"><label>روزهای هفته</label>' + wdOpts + '</div>' +
          '<div class="field" id="wj-monthday-f" hidden><label>روز ماه (۱ تا ۲۸)</label>' +
          '<input type="number" id="wj-monthday" min="1" max="28" value="' + (jb ? (jb.monthDay || 1) : 1) + '"></div>' +
          '<div class="field"><label>محتوا</label><select id="wj-pmode">' +
          '<option value="text"' + (!jb || jb.payloadMode === 'text' ? ' selected' : '') + '>متن خودکار از دادهٔ زندهٔ برنامه</option>' +
          '<option value="attachment"' + (jb && jb.payloadMode === 'attachment' ? ' selected' : '') + '>پیوست PDF/PNG/JPG بارگذاری‌شده</option></select></div>' +
          '<div class="field" id="wj-attach-f" hidden><label>فایل پیوست</label>' +
          '<select id="wj-attach"><option value="">— انتخاب فایل —</option>' + payloadOpts + '</select>' +
          '<div class="cidr-add"><input type="file" id="wj-file" accept=".pdf,.png,.jpg,.jpeg">' +
          '<button type="button" class="btn btn-outline btn-sm" id="wj-upload">' + icon('upload', 12) + ' بارگذاری فایل جدید</button></div>' +
          '<div class="dim">پیوست = همان خروجی PDF/تصویری که از برنامه می‌گیرید (مثلاً از دکمهٔ خروجی PDF)؛ متن پیام همیشه از دادهٔ روز تولید می‌شود.</div></div>' +
          '<div class="field"><label>سربرگ متن پیام (اختیاری — برای حالت «متن خودکار»)</label>' +
          '<input id="wj-header" value="' + esc(jb ? (jb.header || '') : '') + '" placeholder="مثلاً: لیست قیمت‌های امروز ما"></div>' +
          '<div class="field"><label>زیرنویس پیوست (اختیاری)</label>' +
          '<input id="wj-caption" value="' + esc(jb ? (jb.caption || '') : '') + '" placeholder="مثلاً: PDF کامل محصولات"></div>' +
          '<div class="dlg-actions"><button class="btn btn-primary" type="submit">' + icon('save', 13) + ' ذخیره</button></div>' +
          '<div class="dim" id="wj-save-error" role="alert" hidden></div>' +
          '</form>';
        var title = jb ? 'ویرایش کار: ' + jb.title : 'کار ارسال جدید';
        var mountDlg = function (root) {
          var kindSel = root.querySelector('#wj-kind');
          var syncKind = function () {
            root.querySelector('#wj-weekdays-f').hidden = kindSel.value !== 'weekly';
            root.querySelector('#wj-monthday-f').hidden = kindSel.value !== 'monthly';
            root.querySelector('#wj-attach-f').hidden = root.querySelector('#wj-pmode').value !== 'attachment';
          };
          kindSel.addEventListener('change', syncKind);
          root.querySelector('#wj-pmode').addEventListener('change', syncKind);
          var groupSel = root.querySelector('#wj-group');
          groupSel.addEventListener('change', function () {
            waSetGroupSelection(ed, groupSel.value);
            waSyncGroupUI(ed, root);
          });
          var refreshGroups = root.querySelector('#wj-refresh-groups');
          refreshGroups.addEventListener('click', function () {
            refreshGroups.disabled = true;
            api('GET', 'api/admin/whatsapp/groups').then(function (g) {
              ed.groups = (g && g.groups) || [];
              waSetGroupSelection(ed, ed.chatId);
              waSyncGroupUI(ed, root);
              toast(ed.groupMissing ? 'گروه انتخاب‌شده حذف شده است؛ گروه دیگری انتخاب کنید.' : 'فهرست گروه‌ها تازه شد.');
            }).catch(function (er) {
              var msg = root.querySelector('#wj-group-msg');
              if (msg) { msg.textContent = 'تازه‌کردن فهرست گروه‌ها ناموفق بود: ' + er.message; msg.hidden = false; }
              toast('تازه‌کردن گروه‌ها ناموفق بود: ' + er.message, true);
            }).finally(function () { refreshGroups.disabled = false; });
          });
          var up = root.querySelector('#wj-upload');
          if (up) up.addEventListener('click', function () {
            var fi = root.querySelector('#wj-file');
            if (!fi || !fi.files.length) { toast('ابتدا فایل را انتخاب کنید.', true); return; }
            var fd = new FormData();
            fd.append('file', fi.files[0], fi.files[0].name);
            fetch('api/admin/whatsapp/payload', { method: 'POST', body: fd })
              .then(function (r) { return r.json().then(function (j) { return { ok: r.ok, j: j }; }); })
              .then(function (res) {
                if (!res.ok) throw new Error((res.j && res.j.error) || 'بارگذاری ناموفق');
                var sel = root.querySelector('#wj-attach');
                var o = document.createElement('option');
                o.value = res.j.name; o.textContent = res.j.name + ' (تازه)';
                o.selected = true;
                sel.appendChild(o);
                toast('فایل بارگذاری شد.');
              }).catch(function (er) { toast(er.message, true); });
          });
          root.querySelector('#waJobForm').addEventListener('submit', function (e) {
            e.preventDefault();
            if (ed.saving) return;
            waSetGroupSelection(ed, groupSel.value);
            waSyncGroupUI(ed, root);
            if (!ed.chatId || !waGroupIDValid(ed.chatId)) {
              toast('برای ذخیرهٔ زمان‌بندی، ابتدا یک گروه واقعی را انتخاب کنید.', true);
              groupSel.reportValidity();
              groupSel.focus();
              return;
            }
            var saveBtn = root.querySelector('#waJobForm button[type="submit"]');
            var errorBox = root.querySelector('#wj-save-error');
            var body = {
              title: root.querySelector('#wj-title').value.trim(),
              chatId: ed.chatId,
              chatName: ed.chatName,
              kind: root.querySelector('#wj-kind').value,
              time: root.querySelector('#wj-time').value.trim(),
              weekdays: Array.prototype.map.call(root.querySelectorAll('input[data-wd]:checked'), function (c) { return c.dataset.wd; }),
              monthDay: parseInt(root.querySelector('#wj-monthday').value || '1', 10),
              payloadMode: root.querySelector('#wj-pmode').value,
              attachment: root.querySelector('#wj-attach') ? root.querySelector('#wj-attach').value : '',
              caption: root.querySelector('#wj-caption').value.trim(),
              header: root.querySelector('#wj-header').value.trim(),
              enabled: jb ? jb.enabled : true,
            };
            ed.saving = true;
            saveBtn.disabled = true;
            saveBtn.textContent = 'در حال ذخیره…';
            errorBox.hidden = true;
            var request = jb ? api('PATCH', 'api/admin/whatsapp/jobs/' + jb.id, body)
              : api('POST', 'api/admin/whatsapp/jobs', body);
            request.then(function () {
              toast('زمان‌بندی با موفقیت ذخیره شد.');
              root.remove();
              loadJobs();
            }).catch(function (er) {
              errorBox.textContent = er.message || 'ذخیرهٔ زمان‌بندی ناموفق بود.';
              errorBox.hidden = false;
              toast(errorBox.textContent, true);
            }).finally(function () {
              ed.saving = false;
              saveBtn.disabled = false;
              saveBtn.innerHTML = icon('save', 13) + ' ذخیره';
            });
          });
          waSyncGroupUI(ed, root);
          syncKind();
        };
        /* دیالوگ مستقل با الگوی مشترک برنامه (confirmDlg مخصوص «تأیید» است نه فرم) */
        var oldDlg = document.getElementById('waJobDlg');
        if (oldDlg) oldDlg.remove();
        var back = document.createElement('div');
        back.className = 'backdrop open';
        back.id = 'waJobDlg';
        back.innerHTML = '<div class="modal modal-wide">' +
          '<div class="modal-head"><h3 class="m-title">' + esc(title) + '</h3>' +
          '<button class="btn-icon x" id="waJobDlgX" type="button">' + icon('x', 14) + '</button></div>' +
          '<div class="modal-body">' + html + '</div></div>';
        document.body.appendChild(back);
        document.getElementById('waJobDlgX').addEventListener('click', function () { back.remove(); });
        back.addEventListener('click', function (e) { if (e.target === back) back.remove(); });
        mountDlg(back);
      });
    }).catch(function (e) {
      toast('گروه‌ها دریافت نشد: ' + e.message, true);
    });
  }


  function loadLog() {
    var box = document.getElementById('waLogBox');
    if (!box) return;
    api('GET', 'api/admin/whatsapp/log').then(function (j) {
      var rows = (j.log || []).map(function (l) {
        return '<tr><td>' + esc(l.at.replace('T', ' ').slice(0, 19)) + '</td>' +
          '<td>' + esc(l.occurrence) + '</td>' +
          '<td>' + (l.ok ? '<span class="pill ok">' + statusLabel(l.status) + '</span>' : '<span class="pill off">' + statusLabel(l.status) + '</span>') + '</td>' +
          '<td dir="ltr" class="dim">' + esc(l.messageId || '') + '</td>' +
          (l.error ? '<td class="dim">' + esc(l.error) + '</td>' : '<td></td>') + '</tr>';
      }).join('');
      box.innerHTML = rows
        ? '<table class="admin-tbl"><thead><tr><th>زمان</th><th>رخداد</th><th>وضعیت</th><th>شناسهٔ پیام</th><th>خطا</th></tr></thead><tbody>' + rows + '</tbody></table>'
        : '<div class="dim pad8">هنوز ارسالی ثبت نشده است.</div>';
    }).catch(function (e) {
      box.innerHTML = '<div class="dim pad8">' + esc(e.message) + '</div>';
    });
  }

  st.mount = mount;
  st.refresh = refresh;
  return st;
})();

window.LG_WA = LG_WA;
