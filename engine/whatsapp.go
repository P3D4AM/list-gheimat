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
        "fmt"
        "io"
        "net/http"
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

type wahaClient struct {
        base   string
        apiKey string
        hc     *http.Client
}

func newWahaClient(cfg WhatsAppConfig) *wahaClient {
        return &wahaClient{
                base:   strings.TrimRight(cfg.BaseURL, "/"),
                apiKey: cfg.APIKey,
                hc:     &http.Client{Timeout: 20 * time.Second},
        }
}

func (c *wahaClient) do(method, path string, body interface{}, out interface{}) (int, error) {
        var rdr io.Reader
        if body != nil {
                b, err := json.Marshal(body)
                if err != nil {
                        return 0, err
                }
                rdr = bytes.NewReader(b)
        }
        req, err := http.NewRequest(method, c.base+path, rdr)
        if err != nil {
                return 0, err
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
                return 0, err
        }
        defer resp.Body.Close()
        if out != nil {
                b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
                if err != nil {
                        return resp.StatusCode, err
                }
                if len(b) > 0 {
                        _ = json.Unmarshal(b, out)
                }
        }
        return resp.StatusCode, nil
}

/* wahaSession — وضعیت نشست: WORKING/SCAN_QR/STARTING/... */
type wahaSession struct {
        Name   string `json:"name"`
        Status string `json:"status"`
}

/* SessionStatus — وضعیت نشست ما؛ خطای شبکه با پیام فارسی برمی‌گردد */
func (c *wahaClient) SessionStatus(session string) (string, error) {
        var sessions []wahaSession
        if _, err := c.do(http.MethodGet, "/api/sessions", nil, &sessions); err != nil {
                return "", fmt.Errorf("اتصال به WAHA ناموفق: %v", err)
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
        code, err := c.do(http.MethodPost, "/api/sessions",
                map[string]interface{}{"name": session}, nil)
        if err != nil {
                return fmt.Errorf("شروع نشست ناموفق: %v", err)
        }
        /* 200/201 = موفق؛ 409 = از قبل هست (برای ما موفق است) */
        if code != http.StatusOK && code != http.StatusCreated && code != http.StatusConflict {
                return fmt.Errorf("شروع نشست ناموفق (کد %d)", code)
        }
        return nil
}

/* QR — تصویر QR برای اسکن؛ دو مسیر رسمی WAHA امتحان می‌شود
(سازگار با نسخه‌های مختلف): /api/sessions/{s}/qr و /api/screenshot/{s} */
func (c *wahaClient) QR(session string) ([]byte, error) {
        for _, p := range []string{
                "/api/sessions/" + session + "/qr?format=image",
                "/api/screenshot/" + session,
        } {
                req, err := http.NewRequest(http.MethodGet, c.base+p, nil)
                if err != nil {
                        return nil, err
                }
                if c.apiKey != "" {
                        req.Header.Set("X-Api-Key", c.apiKey)
                }
                resp, err := c.hc.Do(req)
                if err != nil {
                        continue /* مسیر بعدی را امتحان کن */
                }
                b, rerr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
                resp.Body.Close()
                ct := resp.Header.Get("Content-Type")
                if rerr == nil && resp.StatusCode == http.StatusOK &&
                        (strings.HasPrefix(ct, "image/") || (len(b) > 4 && bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G'}))) {
                        return b, nil
                }
        }
        return nil, fmt.Errorf("QR در دسترس نیست — ابتدا نشست را شروع و وضعیت را SCAN_QR کنید")
}

/* wahaGroup — گروه واقعی حساب */
type wahaGroup struct {
        ID   string `json:"id"`
        Name string `json:"name"`
}

/* Groups — فقط گروه‌های واقعیِ حساب متصل (W2) */
func (c *wahaClient) Groups(session string) ([]wahaGroup, error) {
        var groups []wahaGroup
        code, err := c.do(http.MethodGet, "/api/groups?session="+session, nil, &groups)
        if err != nil {
                return nil, fmt.Errorf("دریافت فهرست گروه‌ها ناموفق: %v", err)
        }
        if code != http.StatusOK {
                return nil, fmt.Errorf("دریافت گروه‌ها ناموفق (کد %d) — نشست باید WORKING باشد", code)
        }
        return groups, nil
}

/* sendResult — پاسخ ارسال؛ id = شناسهٔ پیام WhatsApp */
type sendResult struct {
        ID string `json:"id"`
}

/* SendText — ارسال متن */
func (c *wahaClient) SendText(session, chatID, text string) (string, error) {
        var res sendResult
        code, err := c.do(http.MethodPost, "/api/sendText",
                map[string]interface{}{"session": session, "chatId": chatID, "text": text}, &res)
        if err != nil {
                return "", err
        }
        if code != http.StatusOK && code != http.StatusCreated {
                return "", fmt.Errorf("ارسال متن ناموفق (کد %d)", code)
        }
        return res.ID, nil
}

/* SendImage — ارسال تصویر با زیرنویس (data:image/...;base64) */
func (c *wahaClient) SendImage(session, chatID, dataURL, caption string) (string, error) {
        var res sendResult
        code, err := c.do(http.MethodPost, "/api/sendImage",
                map[string]interface{}{"session": session, "chatId": chatID, "image": dataURL, "caption": caption}, &res)
        if err != nil {
                return "", err
        }
        if code != http.StatusOK && code != http.StatusCreated {
                return "", fmt.Errorf("ارسال تصویر ناموفق (کد %d)", code)
        }
        return res.ID, nil
}

/* SendFile — ارسال فایل (PDF و…) با نام فایل و زیرنویس */
func (c *wahaClient) SendFile(session, chatID, dataURL, filename, caption string) (string, error) {
        var res sendResult
        code, err := c.do(http.MethodPost, "/api/sendFile",
                map[string]interface{}{
                        "session": session, "chatId": chatID, "file": dataURL,
                        "filename": filename, "caption": caption,
                }, &res)
        if err != nil {
                return "", err
        }
        if code != http.StatusOK && code != http.StatusCreated {
                return "", fmt.Errorf("ارسال فایل ناموفق (کد %d)", code)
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
