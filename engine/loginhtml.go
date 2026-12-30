// loginhtml.go — صفحهٔ ورود سرور (RTL فارسی — بخش ۴.۱ مأموریت)
package main

import (
        "net/http"
)

const loginHTML = `<!DOCTYPE html>
<html lang="fa" dir="rtl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>ورود — ویستورا</title>
<style>
  body{font-family:Vazirmatn,Tahoma,sans-serif;background:#0f172a;color:#e2e8f0;display:flex;min-height:100vh;align-items:center;justify-content:center;margin:0}
  .card{background:#1e293b;border:1px solid #334155;border-radius:14px;padding:32px;width:min(400px,92vw);box-shadow:0 20px 60px rgba(0,0,0,.4)}
  .logo{font-size:15px;color:#7dd3fc;margin-bottom:4px}
  h1{font-size:20px;margin:0 0 6px}
  p.sub{color:#94a3b8;font-size:13px;margin:0 0 20px;line-height:1.9}
  label{display:block;font-size:13px;margin:14px 0 6px;color:#cbd5e1}
  .row{position:relative}
  input{width:100%;box-sizing:border-box;background:#0f172a;border:1px solid #334155;color:#e2e8f0;border-radius:8px;padding:10px 12px;font-size:14px;font-family:inherit}
  input:focus{outline:none;border-color:#38bdf8}
  .toggle{position:absolute;left:8px;top:50%;transform:translateY(-50%);background:none;border:none;color:#64748b;cursor:pointer;font-size:12px;padding:4px}
  button{margin-top:22px;width:100%;background:#0ea5e9;color:#04263a;border:none;border-radius:8px;padding:12px;font-size:15px;font-weight:700;cursor:pointer;font-family:inherit}
  button:disabled{opacity:.6;cursor:wait}
  .err{color:#f87171;font-size:13px;margin-top:12px;min-height:18px;line-height:1.8}
  .foot{margin-top:16px;font-size:12px;color:#475569;text-align:center}
</style>
</head>
<body>
<form class="card" id="f" autocomplete="on">
  <div class="logo">VISTORA — سرور مشترک</div>
  <h1>ورود به ویستورا</h1>
  <p class="sub">برای دسترسی به داده‌های مشترک، با حساب کاربری خود وارد شوید.</p>
  <label>نام کاربری</label>
  <input id="u" required autocomplete="username" spellcheck="false" autofocus>
  <label>رمز عبور</label>
  <div class="row">
    <input id="p" type="password" required autocomplete="current-password">
    <button type="button" class="toggle" id="t">نمایش</button>
  </div>
  <button type="submit">ورود</button>
  <div class="err" id="m"></div>
  <div class="foot">نشست شما روی این سرور حفظ می‌شود و از مرورگر شما فقط یک کوکی امن استفاده می‌گردد.</div>
</form>
<script>
document.getElementById('t').addEventListener('click', function () {
  var p = document.getElementById('p');
  var show = p.type === 'password';
  p.type = show ? 'text' : 'password';
  this.textContent = show ? 'پنهان' : 'نمایش';
});
document.getElementById('f').addEventListener('submit', function (e) {
  e.preventDefault();
  var m = document.getElementById('m');
  var b = document.querySelector('button[type=submit]');
  b.disabled = true; m.textContent = 'در حال بررسی…';
  fetch('api/auth/login', {method:'POST', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({username:document.getElementById('u').value.trim(),
      password:document.getElementById('p').value})})
  .then(function(r){ return r.json().then(function(j){ if(!r.ok) throw new Error(j.error||('HTTP '+r.status)); return j; }); })
  .then(function(j){
    /* تغییر رمز اجباری → مستقیم به همان صفحهٔ اصلی (اپ خودش فرم تغییر رمز را نشان می‌دهد) */
    m.textContent = '';
    location.href = j.user && j.user.mustChangePassword ? './?welcome=1' : './';
  })
  .catch(function(err){
    var msg = (err && err.message) ? err.message : '';
    if (/fetch|network/i.test(msg)) {
      msg = 'ارتباط با سرور برقرار نشد. چند لحظه دیگر دوباره تلاش کنید یا میان‌بر ویستورا را اجرا کنید.';
    }
    m.textContent = msg || 'خطای نامشخص';
    b.disabled = false;
  });
});
</script>
</body>
</html>`

func (a *App) handleLoginPage(w http.ResponseWriter, r *http.Request) {
        if n, _ := a.Store.countActiveSuperAdmins(); n == 0 {
                http.Redirect(w, r, "/setup", http.StatusFound)
                return
        }
        w.Header().Set("Content-Type", "text/html; charset=utf-8")
        w.Header().Set("Cache-Control", "no-store")
        _, _ = w.Write([]byte(loginHTML))
}
