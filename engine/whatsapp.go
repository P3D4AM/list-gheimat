// whatsapp.go — اتصال به WAHA (WhatsApp HTTP API) — مأموریت 2.1.0 فاز ۴
//
// تصمیم معماری: docs/WHATSAPP-ENGINE-EVALUATION.md
// WAHA سرویس جانبی Self-hosted است (Docker روی سرور/NAS یا همان رایانه)؛
// موتور فقط REST می‌زند → صفر وابستگی جدید در باینری Go.
//
// این فایل: پیکربندی + کلاینت WAHA + تولید متن لیست از دادهٔ زنده + پیوست‌ها.
// زمان‌بند و Idempotency: whatsapp_sched.go
package main

import (
        "bytes"
        "encoding/base64"
        "encoding/json"
        "errors"
        "fmt"
        "io"
        "log"
        "net/http"
        "net/url"
        "os"
        "path/filepath"
        "strings"
        "time"
)

/* ---------- پیکربندی (settings/whatsapp.json) ---------- */

type WhatsAppConfig struct {
        Enabled       bool   `json:"enabled"`
        BaseURL       string `json:"baseUrl"`
        APIKey        string `json:"apiKey"`
        Session       string `json:"session"`
        GraceMinutes  int    `json:"graceMinutes"` /* جبران اجرای عقب‌افتاده (دقیقه) */
}

func defaultWhatsAppConfig() WhatsAppConfig {
        return WhatsAppConfig{
                Enabled:      false,
                BaseURL:     "http://127.0.0.1:3000",
                Session:     "vistora",
                GraceMinutes: 120,
        }
}

func whatsappConfigPath(root string) string {
        return filepath.Join(root, "settings", "whatsapp.json")
}

func loadWhatsAppConfig(root string) (WhatsAppConfig, error) {
        cfg := defaultWhatsAppConfig()
        b, err := os.ReadFile(whatsappConfigPath(root))
        if err != nil {
                if os.IsNotExist(err) {
                        return cfg, nil
                }
                return cfg, err
        }
        if err := json.Unmarshal(b, &cfg); err != nil {
                return defaultWhatsAppConfig(), nil /* فایل خراب = پیش‌فرض صادقانه */
        }
        if cfg.BaseURL == "" {
                cfg.BaseURL = defaultWhatsAppConfig().BaseURL
        }
        if cfg.Session == "" {
                cfg.Session = defaultWhatsAppConfig().Session
        }
        if cfg.GraceMinutes <= 0 {
                cfg.GraceMinutes = 120
        }
        return cfg, nil
}

func saveWhatsAppConfig(root string, cfg WhatsAppConfig) error {
        b, err := json.MarshalIndent(cfg, "", "  ")
        if err != nil {
                return err
        }
        if err := os.MkdirAll(filepath.Join(root, "settings"), 0o755); err != nil {
                return err
        }
        return os.WriteFile(whatsappConfigPath(root), b, 0o600)
}

/* ---------- کلاینت WAHA ---------- */

/*
همهٔ مسیرها مطابق API رسمی WAHA (docs: waha.devlike.pro):
  GET  /api/sessions                   — فهرست نشست‌ها + وضعیت
  POST /api/sessions                   — ساخت/شروع نشست (idempotent؛ 409 = از قبل هست)
  GET  /api/{session}/auth/qr          — تصویر QR اتصال
  GET  /api/screenshot/{session}       — اسکرین‌شات/QR (مسیر کلاسیک)
  GET  /api/{session}/groups           — فهرست گروه‌های واقعی حساب
  POST /api/sendText|sendImage|sendFile — ارسال (session در بدنه)
*/

type wahaClient struct {
        base   string
        apiKey string
        hc     *http.Client
        lg     *log.Logger /* لاگ تشخیصی اختیاری؛ کلید API هرگز لاگ نمی‌شود */
}

/* normalizeWahaBase — نرمال‌سازی Base URL کاربر:
   حذف اسلش انتهایی و حذف «/api» انتهایی (جلوگیری از /api/api/…) */
func normalizeWahaBase(u string) string {
        u = strings.TrimRight(strings.TrimSpace(u), "/")
        for strings.HasSuffix(u, "/api") {
                u = strings.TrimSuffix(u, "/api")
                u = strings.TrimRight(u, "/")
        }
        return u
}

func newWahaClient(cfg WhatsAppConfig) *wahaClient {
        return &wahaClient{
                base:   normalizeWahaBase(cfg.BaseURL),
                apiKey: cfg.APIKey,
                hc:     &http.Client{Timeout: 20 * time.Second},
        }
}

func (c *wahaClient) logf(format string, args ...interface{}) {
        if c.lg != nil {
                c.lg.Printf(format, args...)
        }
}

/* waTrunc — کوتاه‌کردن متن پاسخ برای پیام/لاگ */
func waTrunc(s string, n int) string {
        s = strings.TrimSpace(s)
        if len(s) > n {
                return s[:n] + "…"
        }
        return s
}

/* do — اجرای درخواست؛ خروجی: کد وضعیت، متن کامل پاسخ، خطای سطح شبکه.
   بدنهٔ پاسخ همیشه خوانده می‌شود تا متن خطای واقعی WAHA در پیام‌ها بیاید.
   لاگ تشخیصی فقط برای درخواست‌های ناموفق: endpoint + نشست + کد + متن خطا
   (بدون هیچ اطلاعات حساسی — کلید API فقط در Header است و هرگز لاگ نمی‌شود). */
func (c *wahaClient) do(method, path, session string, body, out interface{}) (int, string, error) {
        var rdr io.Reader
        if body != nil {
                b, err := json.Marshal(body)
                if err != nil {
                        return 0, "", err
                }
                rdr = bytes.NewReader(b)
        }
        req, err := http.NewRequest(method, c.base+path, rdr)
        if err != nil {
                return 0, "", err
        }
        req.Header.Set("Accept", "application/json")
        if body != nil {
                req.Header.Set("Content-Type", "application/json")
        }
        if c.apiKey != "" {
                req.Header.Set("X-Api-Key", c.apiKey)
        }
        resp, err := c.hc.Do(req)
        if err != nil {
                c.logf("waha: session=%s %s %s → خطای شبکه: %v", session, method, path, err)
                return 0, "", err
        }
        defer resp.Body.Close()
        b, rerr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
        if rerr != nil {
                return resp.StatusCode, "", rerr
        }
        if out != nil && len(b) > 0 {
                _ = json.Unmarshal(b, out)
        }
        if resp.StatusCode >= 400 {
                c.logf("waha: session=%s %s %s → HTTP %d — %s",
                        session, method, path, resp.StatusCode, waTrunc(string(b), 200))
        }
        return resp.StatusCode, string(b), nil
}

/* wahaNetError — خطای اتصال/شبکه با علت روشن (مثلاً WAHA خاموش است) */
func wahaNetError(action string, err error) error {
        return fmt.Errorf("%s ناموفق: سرویس WAHA در دسترس نیست — نشانی Base URL را بررسی کنید و مطمئن شوید WAHA روشن است (%v)",
                action, err)
}

/* wahaHTTPError — خطای HTTP با علت دقیق فارسی؛ شامل endpoint و متن پاسخ WAHA.
   404 هرگز به‌اشتباه «WORKING نبودن نشست» گزارش نمی‌شود. */
func wahaHTTPError(action string, code int, endpoint, body string) error {
        var reason string
        switch {
        case code == http.StatusUnauthorized || code == http.StatusForbidden:
                reason = "کلید API نامعتبر یا احراز هویت در WAHA ناموفق"
        case code == http.StatusNotFound:
                reason = "مسیر API یا نشست موردنظر در WAHA پیدا نشد"
        case code >= 500:
                reason = "خطای داخلی سرویس WAHA"
        default:
                reason = "پاسخ غیرمنتظره از WAHA"
        }
        msg := fmt.Sprintf("%s ناموفق (کد %d) — %s", action, code, reason)
        if endpoint != "" {
                msg += " [" + endpoint + "]"
        }
        if t := waTrunc(body, 200); t != "" {
                msg += " — پاسخ WAHA: " + t
        }
        return errors.New(msg)
}

/* wahaSession — وضعیت نشست: WORKING/SCAN_QR/STARTING/... */
type wahaSession struct {
        Name   string `json:"name"`
        Status string `json:"status"`
}

/* SessionStatus — وضعیت نشست ما؛ خطای شبکه و خطای HTTP با پیام دقیق فارسی */
func (c *wahaClient) SessionStatus(session string) (string, error) {
        const ep = "GET /api/sessions"
        var sessions []wahaSession
        code, body, err := c.do(http.MethodGet, "/api/sessions", session, nil, &sessions)
        if err != nil {
                return "", wahaNetError("دریافت وضعیت نشست", err)
        }
        if code != http.StatusOK {
                return "", wahaHTTPError("دریافت وضعیت نشست", code, ep, body)
        }
        for _, s := range sessions {
                if s.Name == session {
                        return s.Status, nil
                }
        }
        return "", fmt.Errorf("نشست «%s» در WAHA ساخته نشده — از دکمهٔ «شروع نشست» استفاده کنید", session)
}

/* StartSession — ساخت/شروع نشست (idempotent) */
func (c *wahaClient) StartSession(session string) error {
        const ep = "POST /api/sessions"
        code, body, err := c.do(http.MethodPost, "/api/sessions", session,
                map[string]interface{}{"name": session}, nil)
        if err != nil {
                return wahaNetError("شروع نشست", err)
        }
        /* 200/201 = ساخته/شروع شد؛ 409 = از قبل موجود (برای ما موفق است) */
        if code != http.StatusOK && code != http.StatusCreated && code != http.StatusConflict {
                return wahaHTTPError("شروع نشست", code, ep, body)
        }
        return nil
}

/* QR — تصویر QR برای اسکن؛ مسیر رسمی WAHA (2023.12+) و مسیر کلاسیک
   به‌ترتیب امتحان می‌شوند: /api/{session}/auth/qr سپس /api/screenshot/{session} */
func (c *wahaClient) QR(session string) ([]byte, error) {
        s := url.PathEscape(session)
        var lastErr error
        for _, p := range []string{
                "/api/" + s + "/auth/qr",
                "/api/screenshot/" + s,
        } {
                req, err := http.NewRequest(http.MethodGet, c.base+p, nil)
                if err != nil {
                        return nil, err
                }
                req.Header.Set("Accept", "image/png")
                if c.apiKey != "" {
                        req.Header.Set("X-Api-Key", c.apiKey)
                }
                resp, err := c.hc.Do(req)
                if err != nil {
                        lastErr = err
                        continue /* مسیر بعدی را امتحان کن */
                }
                b, rerr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
                code := resp.StatusCode
                ct := resp.Header.Get("Content-Type")
                resp.Body.Close()
                if rerr == nil && code == http.StatusOK &&
                        (strings.HasPrefix(ct, "image/") || (len(b) > 4 && bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G'}))) {
                        return b, nil
                }
                c.logf("waha: session=%s GET %s → HTTP %d — %s", session, p, code, waTrunc(string(b), 200))
        }
        if lastErr != nil {
                return nil, wahaNetError("دریافت QR", lastErr)
        }
        return nil, fmt.Errorf("دریافت QR ناموفق — ابتدا نشست را شروع کنید و تا وضعیت SCAN_QR صبر کنید [GET /api/%s/auth/qr]", s)
}

/* wahaGroup — گروه واقعی حساب؛ بعضی موتورهای WAHA به‌جای name از subject می‌فرستند */
type wahaGroup struct {
        ID      string `json:"id"`
        Name    string `json:"name"`
        Subject string `json:"subject"`
}

func (g wahaGroup) DisplayName() string {
        if strings.TrimSpace(g.Name) != "" {
                return g.Name
        }
        return g.Subject
}

/* Groups — فقط گروه‌های واقعیِ حساب متصل (W2).
   مسیر رسمی WAHA: GET /api/{session}/groups (نشست از تنظیمات، در URL) */
func (c *wahaClient) Groups(session string) ([]wahaGroup, error) {
        path := "/api/" + url.PathEscape(session) + "/groups"
        ep := "GET " + path
        var groups []wahaGroup
        code, body, err := c.do(http.MethodGet, path, session, nil, &groups)
        if err != nil {
                return nil, wahaNetError("دریافت گروه‌ها", err)
        }
        if code != http.StatusOK {
                return nil, wahaHTTPError("دریافت گروه‌ها", code, ep, body)
        }
        return groups, nil
}

/* sendResult — پاسخ ارسال؛ id = شناسهٔ پیام WhatsApp */
type sendResult struct {
        ID string `json:"id"`
}

/* SendText — ارسال متن */
func (c *wahaClient) SendText(session, chatID, text string) (string, error) {
        const ep = "POST /api/sendText"
        var res sendResult
        code, body, err := c.do(http.MethodPost, "/api/sendText", session,
                map[string]interface{}{"session": session, "chatId": chatID, "text": text}, &res)
        if err != nil {
                return "", wahaNetError("ارسال متن", err)
        }
        if code != http.StatusOK && code != http.StatusCreated {
                return "", wahaHTTPError("ارسال متن", code, ep, body)
        }
        return res.ID, nil
}

/* SendImage — ارسال تصویر با زیرنویس (data:image/...;base64) */
func (c *wahaClient) SendImage(session, chatID, dataURL, caption string) (string, error) {
        const ep = "POST /api/sendImage"
        var res sendResult
        code, body, err := c.do(http.MethodPost, "/api/sendImage", session,
                map[string]interface{}{"session": session, "chatId": chatID, "image": dataURL, "caption": caption}, &res)
        if err != nil {
                return "", wahaNetError("ارسال تصویر", err)
        }
        if code != http.StatusOK && code != http.StatusCreated {
                return "", wahaHTTPError("ارسال تصویر", code, ep, body)
        }
        return res.ID, nil
}

/* SendFile — ارسال فایل (PDF و…) با نام فایل و زیرنویس */
func (c *wahaClient) SendFile(session, chatID, dataURL, filename, caption string) (string, error) {
        const ep = "POST /api/sendFile"
        var res sendResult
        code, body, err := c.do(http.MethodPost, "/api/sendFile", session,
                map[string]interface{}{
                        "session": session, "chatId": chatID, "file": dataURL,
                        "filename": filename, "caption": caption,
                }, &res)
        if err != nil {
                return "", wahaNetError("ارسال فایل", err)
        }
        if code != http.StatusOK && code != http.StatusCreated {
                return "", wahaHTTPError("ارسال فایل", code, ep, body)
        }
        return res.ID, nil
}

/* ---------- پیوست‌ها (Data/whatsapp/payloads) ---------- */

const waPayloadDir = "whatsapp/payloads"

func waPayloadPath(root, name string) string {
        return filepath.Join(root, waPayloadDir, filepath.Base(name))
}

/* waSavePayload — ذخیرهٔ امن: فقط نام‌های ساده؛ حداکثر ۱۵MB؛ نوع PDF/PNG/JPG */
func waSavePayload(root, filename string, data []byte) (string, error) {
        name := filepath.Base(strings.TrimSpace(filename))
        if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
                return "", fmt.Errorf("نام فایل نامعتبر")
        }
        if len(data) > 15<<20 {
                return "", fmt.Errorf("حجم پیوست بیش از ۱۵ مگابایت است")
        }
        ext := strings.ToLower(filepath.Ext(name))
        ct := ""
        switch ext {
        case ".pdf":
                ct = "application/pdf"
        case ".png":
                ct = "image/png"
        case ".jpg", ".jpeg":
                ct = "image/jpeg"
        default:
                return "", fmt.Errorf("فقط PDF/PNG/JPG مجاز است")
        }
        if err := os.MkdirAll(filepath.Join(root, waPayloadDir), 0o755); err != nil {
                return "", err
        }
        if err := os.WriteFile(waPayloadPath(root, name), data, 0o644); err != nil {
                return "", err
        }
        _ = ct
        return name, nil
}

/* waLoadPayload — خواندن پیوست + data URL + نوع ارسال (image/file) */
func waLoadPayload(root, name string) (dataURL, sendKind, filename string, err error) {
        p := waPayloadPath(root, name)
        b, err := os.ReadFile(p)
        if err != nil {
                return "", "", "", fmt.Errorf("پیوست «%s» یافت نشد", name)
        }
        filename = filepath.Base(name)
        switch strings.ToLower(filepath.Ext(name)) {
        case ".png":
                return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b), "image", filename, nil
        case ".jpg", ".jpeg":
                return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b), "image", filename, nil
        default:
                return "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(b), "file", filename, nil
        }
}

/* ---------- تولید متن لیست قیمت از دادهٔ زنده (بدون مرورگر) ---------- */

/*
whatsappListText — پیام متنی تمیز از دادهٔ فعلی دیتابیس:
سربرگ شرکت + دسته‌ها + نام و قیمت محصولات. اعداد فارسی؛ به‌روزِ لحظهٔ ارسال.
(پیام متنی WhatsApp خودش RTL را درست نمایش می‌دهد.)
*/
func (a *App) whatsappListText(header string) string {
        st, err := a.Store.LoadState()
        if err != nil {
                return header + "\n\n(داده در دسترس نیست)"
        }
        var b strings.Builder
        if h := strings.TrimSpace(header); h != "" {
                b.WriteString(h + "\n\n")
        } else if st.Company.Name != "" {
                title := st.Settings.DocTitle
                if title == "" {
                        title = "لیست قیمت"
                }
                b.WriteString(st.Company.Name + " — " + title + "\n")
                b.WriteString(fmt.Sprintf("به‌روزرسانی: %s\n", faDateNow()))
        }
        if st.Settings.DocTitle != "" && st.Company.Name != "" && strings.TrimSpace(header) == "" {
                /* سربرگ پیش‌فرض کافی است */
        }
        cats := map[string]string{}
        for _, c := range st.Categories {
                cats[c.ID] = c.Name
        }
        n := 0
        for _, c := range st.Categories {
                rows := []string{}
                for _, p := range st.Products {
                        if p.CatID == nil || *p.CatID != c.ID {
                                continue
                        }
                        line := "• " + p.Name
                        if p.Unit != "" {
                                line += " (" + p.Unit + ")"
                        }
                        if p.Price != nil {
                                line += " : " + faPrice(*p.Price) + " " + currencyLabel(st.Settings.Currency)
                        } else {
                                line += " : تماس بگیرید"
                        }
                        if !p.Available {
                                line += " — ناموجود"
                        }
                        rows = append(rows, line)
                }
                if len(rows) == 0 {
                        continue
                }
                n += len(rows)
                b.WriteString("\n▦ " + c.Name + "\n")
                b.WriteString(strings.Join(rows, "\n"))
                b.WriteString("\n")
        }
        if n == 0 {
                b.WriteString("\n(محصولی ثبت نشده است)")
        }
        if st.Company.Phone != "" || st.Company.Mobile != "" {
                b.WriteString("\n☎ " + nonEmpty(st.Company.Mobile, st.Company.Phone))
        }
        return b.String()
}

func nonEmpty(a, b string) string {
        if strings.TrimSpace(a) != "" {
                return a
        }
        return b
}

func currencyLabel(cur string) string {
        switch cur {
        case "toman":
                return "تومان"
        case "rial":
                return "ریال"
        case "usd":
                return "دلار"
        case "eur":
                return "یورو"
        }
        if cur == "" {
                return "تومان"
        }
        return cur
}

/* faPrice — عدد گروه‌بندی‌شده با جداکنندهٔ هزارگان */
func faPrice(v float64) string {
        s := fmt.Sprintf("%.0f", v)
        parts := []string{}
        for len(s) > 3 {
                parts = append([]string{s[len(s)-3:]}, parts...)
                s = s[:len(s)-3]
        }
        parts = append([]string{s}, parts...)
        return strings.Join(parts, ",")
}

/* faDateNow — تاریخ شمسی امروز به فارسی (jalali.go موجود است) */
func faDateNow() string {
        jy, jm, jd := jalaliYMD(time.Now())
        return fmt.Sprintf("%d/%02d/%02d", jy, jm, jd)
}
