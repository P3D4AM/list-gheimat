# امنیت شبکه (Network Security)

سیاست‌های امنیتی حالت Server در List Gheimat — مرجع پیاده‌سازی: `engine/servermode.go`، `engine/server.go`، `engine/auth.go`

## ۱. اصل: شبکه خاموش به‌صورت پیش‌فرض

```json
// Data/settings/server.json (پیش‌فرض)
{ "enabled": false, "listen": "127.0.0.1", "port": 47700 }
```

- سرور بدون دخالت مدیر کل فقط روی **Loopback** (127.0.0.1) گوش می‌دهد؛ `bindAddr()` حالت غیرفعال را همیشه به 127.0.0.1 مجبور می‌کند.
- `listen` فقط سه مقدار مجاز دارد: `127.0.0.1`، `0.0.0.0` یا IP یکی از کارت‌های شبکهٔ خودِ ماشین (`isLocalIP` بررسی می‌شود).
- فعال‌سازی شبکه (`network.manage`) تنها مجوزی است که به‌طور پیش‌فرض فقط مدیر کل دارد؛ هر تلاش در Audit Log با `perm.denied` ثبت می‌شود.

## ۲. Host Validation (ضد DNS-rebinding)

هر درخواست با `Host` غیرمجاز → **403**:
- Loopback (`localhost` / `127.0.0.1` / `::1`)
- `publicHost` پیکربندی‌شده (نام DNS داخلی)
- فهرست `allowedHosts`
- وقتی شبکه فعال است: IPهای خودِ سرور (شمارش از Interfaceها)

## ۳. CSRF و Origin

- همهٔ تغییردهنده‌ها (PUT/POST/DELETE/PATCH) با `Origin` غیرهم‌مبدأ → **403**.
- `Sec-Fetch-Site: cross-site` → رد.
- کوکی نشست `SameSite=Lax` + `HttpOnly` (و `Secure` هنگام TLS)؛ نشست هرگز در URL نمی‌آید.

## ۴. احراز هویت همهٔ APIها

| عمومی (بدون ورود) | محافظت‌شده |
|---|---|
| فایل‌های ثابت UI، `/login`، `/setup` (توکن‌دار)، `GET /api/health` (بدون دادهٔ حساس)، `POST /api/auth/login` | **همه‌چیز دیگر**: state، فایل‌ها، پشتیبان‌ها، خروجی‌ها، مدیریت کاربران/نقش‌ها/نشست‌ها/گزارش، تنظیمات سرور |

- بدون نشست معتبر → **401**؛ با نشست ولی بدون مجوز → **403** + ثبت Audit.
- `/api/health` در حالت سرور مسیر Data و شمارش‌ها را فقط برای کاربر واردشده افشا می‌کند.

## ۵. TLS / HTTPS

- در `server.json`:

```json
{ "enabled": true, "listen": "0.0.0.0", "port": 47700,
  "tlsCertFile": "D:\\certs\\listgheimat.crt", "tlsKeyFile": "D:\\certs\\listgheimat.key" }
```

- گواهی و کلید PEM (مثلاً از CA داخلی سازمان یا mkcert برای IP/SAN داخلی).
- با فعال‌بودن TLS، کوکی نشست خودکار `Secure` می‌شود.
- **دسترسی شبکه با HTTP ساده روی داده‌های واقعی توصیه نمی‌شود**؛ در شبکهٔ داخلی آزمایشی ممکن است ولی رمز کاربران روی HTTP شبکه ارسال می‌شود.
- اگر TLS در Reverse Proxy (Caddy/Nginx) خاتمه می‌یابد:
  - موتور روی `127.0.0.1` بماند و پروکسی همان‌جا وصل شود؛
  - `X-Forwarded-For` فقط از پروکسی‌های فهرست‌شده در `trustedProxies` پذیرفته می‌شود؛
  - سرور خودش TLS را فعال نمی‌کند.

### تولید گواهی داخلی (نمونهٔ سریع — شبکهٔ آزمایشی)

```bash
# نام DNS داخلی listgheimat.company.local را به IP سرور در DNS/hosts ثبت کنید؛ سپس:
openssl req -x509 -newkey rsa:2048 -nodes -days 825 \
  -keyout listgheimat.key -out listgheimat.crt \
  -subj "/CN=listgheimat.company.local" \
  -addext "subjectAltName=DNS:listgheimat.company.local,IP:192.168.1.220"
```

گواهی Root سازمانی را در کلاینت‌ها (فایرفاکس/کروم) نصب کنید تا خطای «نامعتبر» نگیرید.

## ۶. فایروال (ویندوز)

فقط پورت سرور را برای شبکهٔ داخلی باز کنید:

```bat
netsh advfirewall firewall add rule name="ListGheimat Server" dir=in action=allow ^
  protocol=TCP localport=47700 remoteip=LocalSubnet profile=private
```

- `remoteip=LocalSubnet` دسترسی را به زیرشبکهٔ محلی محدود می‌کند؛ برای محدودهٔ خاص: `remoteip=192.168.1.0/24`
- پورت را روی پروفایل Public باز نکنید.

## ۷. محدودسازی‌های داخلی

- Rate Limit ورود: ۵ شکست → قفل ۱۵ دقیقه (برای هر IP) + تأخیر افزایشی تا ۳ ثانیه.
- پیام خطای ورود برای «کاربر ناموجود» و «رمز غلط» یکسان است (ضد User Enumeration).
- طول بدنهٔ state حداکثر ۶۴MB؛ سایر بدنه‌ها ۴–۳۲KB.
- سرو فایل‌ها فقط از پیشوندهای مجاز Data (`filesServeAllowed`) با نام‌های امن (`relPathSafe`) — Path Traversal مسدود است.
- `X-Content-Type-Options: nosniff`، `X-Frame-Options: DENY`، `Referrer-Policy: no-referrer`، `Cache-Control: no-store` روی همهٔ پاسخ‌ها.

## ۸. اینترنت عمومی

سرویس برای **شبکهٔ محلی** طراحی شده. برای دسترسی از بیرون، VPN سازمانی را به کار ببرید و سرویس را روی اینترنت عمومی منتشر نکنید.

## محدودسازی واقعی شبکهٔ محلی (مأموریت اصلاح v1.6.0 — بخش ۹)

دیوارِ واقعی بر مبنای **IP کلاینت** است (نه صرفاً Host Header — «داخلی بودن» از IP می‌آید):

- شبکهٔ خاموش (پیش‌فرض): شنود فقط `127.0.0.1` — هر درخواستی از خود دستگاه.
- شبکهٔ روشن روی IP خصوصی ماشین یا `0.0.0.0`:
  - Loopback همیشه مجاز.
  - **بدون تنظیم CIDR**: فقط محدوده‌های خصوصی (RFC1918: `10/8`، `172.16/12`، `192.168/16` و IPv6 ULA `fc00::/7`) پذیرفته می‌شوند؛ IP عمومی → `403 forbidden: local network only`.
  - **با `allowedCidrs`** در `Data/settings/server.json` (یا پنل مدیریت): فقط Loopback + همان CIDRها.
  - CIDR خراب در بارگذاری نادیده گرفته می‌شود و پیش‌فرض امن می‌ماند (تنظیم خراب = دیوارِ بسته، نه باز).
- `listen` فقط `127.0.0.1`، `localhost`، `0.0.0.0` یا IP همین ماشین می‌پذیرد؛ bind به `0.0.0.0` در پنل با هشدار روشن همراه است.

### فایروال ویندوز — فقط زیرشبکهٔ داخلی

```powershell
# فقط برای زیرشبکهٔ 192.168.1.0/24 باز کنید (پورت سرور 47700):
New-NetFirewallRule -DisplayName "ListGheimat LAN" -Direction Inbound `
  -Action Allow -Protocol TCP -LocalPort 47700 -RemoteAddress 192.168.1.0/24
```

اینترنت عمومی و انتشار سرور روی IP عمومی **خارج از محدودهٔ پشتیبانی** است؛ برای دسترسی از بیرون از VPN استفاده کنید.

## سیاست صریح HTTP (تصمیم مدیرکل)

- این محصول برای **شبکهٔ داخلی شرکت/شبکهٔ محلی** است؛ HTTPS/TLS الزامی نیست و پیش‌فرض HTTP است (قابل تنظیم با گواهی PEM از `server.json → tlsCertFile/tlsKeyFile`).
- **هشدار شفاف: HTTP رمزنگاری نمی‌کند.** رمز عبور (Login)، کوکی نشست و کل داده‌ها در شبکهٔ غیرقابل‌اعتماد قابل شنود هستند. سرور را فقط در شبکهٔ داخلی قابل اعتماد یا پشت VPN به کار بگیرید.
