// setuphtml.go — صفحات راه‌اندازی و ورود (RTL فارسی — بدون وابستگی بیرونی)
package main

const setupHTML = `<!DOCTYPE html>
<html lang="fa" dir="rtl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>راه‌اندازی سرور لیست قیمت‌ساز</title>
<style>
  body{font-family:Vazirmatn,Tahoma,sans-serif;background:#0f172a;color:#e2e8f0;display:flex;min-height:100vh;align-items:center;justify-content:center;margin:0}
  .card{background:#1e293b;border:1px solid #334155;border-radius:14px;padding:32px;width:min(420px,92vw);box-shadow:0 20px 60px rgba(0,0,0,.4)}
  h1{font-size:20px;margin:0 0 8px}
  p.sub{color:#94a3b8;font-size:13px;margin:0 0 20px;line-height:1.9}
  label{display:block;font-size:13px;margin:14px 0 6px;color:#cbd5e1}
  input{width:100%;box-sizing:border-box;background:#0f172a;border:1px solid #334155;color:#e2e8f0;border-radius:8px;padding:10px 12px;font-size:14px;font-family:inherit}
  input:focus{outline:none;border-color:#38bdf8}
  .hint{font-size:12px;color:#64748b;margin-top:4px}
  button{margin-top:22px;width:100%;background:#0ea5e9;color:#04263a;border:none;border-radius:8px;padding:12px;font-size:15px;font-weight:700;cursor:pointer;font-family:inherit}
  button:disabled{opacity:.6;cursor:wait}
  .err{color:#f87171;font-size:13px;margin-top:12px;min-height:18px;line-height:1.8}
  .ok{color:#34d399}
  code.dir{direction:ltr;text-align:left;display:block;background:#0f172a;border-radius:6px;padding:6px 10px;font-size:12px;color:#94a3b8}
</style>
</head>
<body>
<form class="card" id="f" autocomplete="off">
  <h1>راه‌اندازی سرور لیست قیمت‌ساز</h1>
  <p class="sub">این صفحه فقط تا زمان ساخت «اولین مدیر کل» فعال است.
  توکن راه‌اندازی را از خروجی دستور <code class="dir">ListGheimat --setup-server</code> بگیرید.</p>
  <label>توکن راه‌اندازی (یک‌بارمصرف)</label>
  <input id="t" required autocomplete="off" spellcheck="false">
  <label>نام کاربری مدیر کل</label>
  <input id="u" required autocomplete="off" spellcheck="false">
  <div class="hint">حروف/رقم/نقطه/خط تیره؛ مثال: admin-hq</div>
  <label>نام نمایشی (اختیاری)</label>
  <input id="d" autocomplete="off">
  <label>رمز عبور (حداقل ۱۲ کاراکتر)</label>
  <input id="p" type="password" required minlength="12" autocomplete="new-password">
  <button type="submit">ساخت مدیر کل و شروع</button>
  <div class="err" id="m"></div>
</form>
<script>
document.getElementById('f').addEventListener('submit', function (e) {
  e.preventDefault();
  var m = document.getElementById('m');
  var b = document.querySelector('button');
  b.disabled = true; m.className='err'; m.textContent='در حال ساخت حساب…';
  fetch('api/setup', {method:'POST', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({token:document.getElementById('t').value.trim(),
      username:document.getElementById('u').value.trim(),
      displayName:document.getElementById('d').value.trim(),
      password:document.getElementById('p').value})})
  .then(function(r){ return r.json().then(function(j){ if(!r.ok) throw new Error(j.error||('HTTP '+r.status)); return j; }); })
  .then(function(){
    m.className='err ok'; m.textContent='مدیر کل ساخته شد. در حال انتقال به صفحهٔ ورود…';
    setTimeout(function(){ location.href='login'; }, 900);
  })
  .catch(function(err){ m.textContent=err.message; b.disabled=false; });
});
</script>
</body>
</html>`

const setupMissingHTML = `<!DOCTYPE html>
<html lang="fa" dir="rtl"><head><meta charset="utf-8"><title>راه‌اندازی ناقص</title>
<style>body{font-family:Vazirmatn,Tahoma,sans-serif;background:#0f172a;color:#e2e8f0;display:flex;min-height:100vh;align-items:center;justify-content:center;margin:0}
.card{background:#1e293b;border:1px solid #334155;border-radius:14px;padding:32px;width:min(480px,92vw)}
code{direction:ltr;display:block;background:#0f172a;border-radius:6px;padding:8px 12px;font-size:13px;color:#7dd3fc;margin:8px 0}</style></head>
<body><div class="card"><h1>راه‌اندازی سرور ناقص است</h1>
<p>هنوز مدیر کلی برای این سرور ساخته نشده و توکن راه‌اندازی‌ای ثبت نشده است.
روی رایانهٔ سرور این دستور را اجرا کنید:</p>
<code>ListGheimat --setup-server</code>
<p>سپس همین صفحه را دوباره باز کنید و توکن تولیدشده را وارد کنید.</p></div></body></html>`
