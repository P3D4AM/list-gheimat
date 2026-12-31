// whatsappapi.go — APIهای مدیریت WhatsApp (مأموریت 2.1.0 فاز ۴)
//
//      GET    /api/admin/whatsapp/status          — وضعیت اتصال (whatsapp.view)
//      POST   /api/admin/whatsapp/start-session  — ساخت/شروع نشست (whatsapp.manage)
//      GET    /api/admin/whatsapp/qr              — تصویر QR برای اسکن (whatsapp.manage)
//      GET    /api/admin/whatsapp/groups         — گروه‌های واقعی حساب (whatsapp.view)
//      GET    /api/admin/whatsapp/config         — پیکربندی (whatsapp.view)
//      PUT    /api/admin/whatsapp/config         — ذخیرهٔ پیکربندی (whatsapp.manage)
//      GET    /api/admin/whatsapp/jobs           — فهرست کارها + گزارش ارسال (whatsapp.view)
//      POST   /api/admin/whatsapp/jobs           — کار جدید (whatsapp.manage)
//      PATCH  /api/admin/whatsapp/jobs/{id}      — ویرایش (whatsapp.manage)
//      DELETE /api/admin/whatsapp/jobs/{id}      — حذف (whatsapp.manage)
//      POST   /api/admin/whatsapp/jobs/{id}/run   — ارسال فوری همین حالا (whatsapp.manage)
//      POST   /api/admin/whatsapp/payload         — بارگذاری پیوست PDF/PNG/JPG (whatsapp.manage)
//      GET    /api/admin/whatsapp/log            — گزارش ارسال‌ها (whatsapp.view)
package main

import (
        "encoding/json"
        "io"
        "net/http"
        "os"
        "path/filepath"
        "regexp"
        "strings"
        "time"
)

/* ---------- وضعیت ---------- */

func (a *App) handleWAStatus(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("whatsapp.view", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                cfg, _ := loadWhatsAppConfig(a.Root)
                out := map[string]interface{}{
                        "enabled": cfg.Enabled, "baseUrl": cfg.BaseURL,
                        "session": cfg.Session, "configured": cfg.BaseURL != "",
                }
                if !cfg.Enabled {
                        out["connected"] = false
                        writeJSON(w, 200, out)
                        return
                }
                cli := newWahaClient(cfg)
                cli.lg = a.logg
                st, err := cli.SessionStatus(cfg.Session)
                if err != nil {
                        out["connected"] = false
                        out["error"] = err.Error()
                } else {
                        out["connected"] = true
                        out["sessionStatus"] = st
                        out["ready"] = st == "WORKING"
                }
                writeJSON(w, 200, out)
        }).ServeHTTP(w, r)
}

func (a *App) handleWAStartSession(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("whatsapp.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                cfg, _ := loadWhatsAppConfig(a.Root)
                if !cfg.Enabled {
                        writeErr(w, 400, "ابتدا WhatsApp را در تنظیمات فعال کنید.")
                        return
                }
                ip, _ := clientMeta(r)
                cli := newWahaClient(cfg)
                cli.lg = a.logg
                if err := cli.StartSession(cfg.Session); err != nil {
                        a.Store.audit(u.ID, u.Username, "whatsapp.start", "whatsapp", "", ip, "failed", err.Error())
                        writeErr(w, 502, err.Error())
                        return
                }
                a.Store.audit(u.ID, u.Username, "whatsapp.start", "whatsapp", "", ip, "ok", cfg.Session)
                writeJSON(w, 200, map[string]interface{}{"ok": true})
        }).ServeHTTP(w, r)
}

/* QR — تصویر PNG از WAHA؛ مرورگر مستقیم <img> می‌گذارد */
func (a *App) handleWAQR(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("whatsapp.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                cfg, _ := loadWhatsAppConfig(a.Root)
                if !cfg.Enabled {
                        writeErr(w, 400, "ابتدا WhatsApp را در تنظیمات فعال کنید.")
                        return
                }
                cli := newWahaClient(cfg)
                cli.lg = a.logg
                png, err := cli.QR(cfg.Session)
                if err != nil {
                        writeErr(w, 502, err.Error())
                        return
                }
                w.Header().Set("Content-Type", "image/png")
                w.Header().Set("Cache-Control", "no-store")
                _, _ = w.Write(png)
        }).ServeHTTP(w, r)
}

/* گروه‌های واقعی حساب */
func (a *App) handleWAGroups(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("whatsapp.view", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                cfg, _ := loadWhatsAppConfig(a.Root)
                if !cfg.Enabled {
                        writeErr(w, 400, "ابتدا WhatsApp را در تنظیمات فعال کنید.")
                        return
                }
                cli := newWahaClient(cfg)
                cli.lg = a.logg
                groups, err := cli.Groups(cfg.Session)
                if err != nil {
                        /* 502 = خطای سرویس بالادستی (WAHA)؛ متن خطا دقیق است:
                           علت واقعی (کلید/مسیر/نشست/شبکه) + endpoint + پاسخ WAHA */
                        writeErr(w, 502, err.Error())
                        return
                }
                /* name نرمال: بعضی موتورهای WAHA به‌جای name از subject می‌فرستند */
                for i := range groups {
                        if groups[i].Name == "" {
                                groups[i].Name = groups[i].DisplayName()
                        }
                }
                a.waRememberGroups(cfg, groups)
                writeJSON(w, 200, map[string]interface{}{"groups": groups})
        }).ServeHTTP(w, r)
}

/* ---------- پیکربندی ---------- */

func (a *App) handleWAConfig(w http.ResponseWriter, r *http.Request) {
        switch r.Method {
        case http.MethodGet:
                a.requirePerm("whatsapp.view", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        cfg, _ := loadWhatsAppConfig(a.Root)
                        cfg.APIKey = maskedAPIKey(cfg.APIKey)
                        writeJSON(w, 200, cfg)
                }).ServeHTTP(w, r)
        case http.MethodPut:
                a.requirePerm("whatsapp.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        body, _ := readBody(r, 8192)
                        var p WhatsAppConfig
                        if jsonDecode(body, &p) != nil || p.BaseURL == "" || p.Session == "" {
                                writeErr(w, 400, "نشانی WAHA و نام نشست لازم است.")
                                return
                        }
                        if p.GraceMinutes <= 0 || p.GraceMinutes > 24*60 {
                                p.GraceMinutes = 120
                        }
                        if !strings.HasPrefix(p.BaseURL, "http://") && !strings.HasPrefix(p.BaseURL, "https://") {
                                writeErr(w, 400, "نشانی WAHA باید با http:// یا https:// شروع شود.")
                                return
                        }
                        /* کلید نمایش‌داده‌شده را خالی نفرست — مقدار قبلی حفظ شود */
                        old, _ := loadWhatsAppConfig(a.Root)
                        if p.APIKey == "" || strings.Contains(p.APIKey, "•") {
                                p.APIKey = old.APIKey
                        }
                        if err := saveWhatsAppConfig(a.Root, p); err != nil {
                                writeErr(w, 500, "ذخیرهٔ تنظیمات ناموفق: "+err.Error())
                                return
                        }
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "whatsapp.config", "whatsapp", "", ip, "ok",
                                "enabled="+boolStr(p.Enabled))
                        writeJSON(w, 200, map[string]interface{}{"ok": true})
                }).ServeHTTP(w, r)
        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}

func maskedAPIKey(k string) string {
        if k == "" {
                return ""
        }
        if len(k) <= 6 {
                return "••••"
        }
        return k[:3] + "••••" + k[len(k)-3:]
}

/* ---------- کارهای زمان‌بندی‌شده ---------- */

type waJobOut struct {
        ID          string   `json:"id"`
        Title       string   `json:"title"`
        ChatID      string   `json:"chatId"`
        ChatName    string   `json:"chatName"`
        Kind        string   `json:"kind"`
        TimeHHMM    string   `json:"time"`
        Weekdays    []string `json:"weekdays"`
        MonthDay    int      `json:"monthDay"`
        PayloadMode string   `json:"payloadMode"`
        Attachment  string   `json:"attachment"`
        Caption     string   `json:"caption"`
        Header      string   `json:"header"`
        Enabled     bool     `json:"enabled"`
        LastRunAt   string   `json:"lastRunAt"`
        LastStatus  string   `json:"lastStatus"`
        LastMsgID   string   `json:"lastMessageId"`
}

func jobToOut(j waJob) waJobOut {
        var wd []string
        for _, p := range strings.Split(j.Weekdays, ",") {
                if p = strings.TrimSpace(p); p != "" {
                        wd = append(wd, p)
                }
        }
        return waJobOut{
                ID: j.ID, Title: j.Title, ChatID: j.ChatID, ChatName: j.ChatName,
                Kind: j.Kind, TimeHHMM: j.TimeHHMM, Weekdays: wd, MonthDay: j.MonthDay,
                PayloadMode: j.PayloadMode, Attachment: j.Attachment, Caption: j.Caption,
                Header: j.Header, Enabled: j.Enabled, LastRunAt: j.LastRunAt,
                LastStatus: j.LastStatus, LastMsgID: j.LastMsgID,
        }
}

var waGroupIDRe = regexp.MustCompile(`^[0-9]+(?:-[0-9]+)?$`)

/* گروه WhatsApp فقط با JID گروه پذیرفته می‌شود؛ @ به‌تنهایی کافی نیست.
   نمونهٔ معتبر: 120363123456789-123456789@g.us (یا شناسهٔ سادهٔ تست 1203@g.us). */
func validWAGroupID(id string) bool {
        if len(id) < 7 || len(id) > 128 || !strings.HasSuffix(id, "@g.us") {
                return false
        }
        local := strings.TrimSuffix(id, "@g.us")
        return waGroupIDRe.MatchString(local)
}

/* کش ۳۰ ثانیه‌ای: GET groups و ذخیره‌های پیاپی یک درخواست WAHA دارند.
   تغییر BaseURL/Session/APIKey کش را بی‌اعتبار می‌کند. */
func (a *App) waRememberGroups(cfg WhatsAppConfig, groups []wahaGroup) {
        a.waGroupMu.Lock()
        defer a.waGroupMu.Unlock()
        a.waGroupCfg = cfg
        a.waGroups = append([]wahaGroup(nil), groups...)
        a.waGroupsAt = time.Now()
        a.waGroupsReady = true
}

func (a *App) waValidateJobDestination(j *waJob) (int, string) {
        cfg, _ := loadWhatsAppConfig(a.Root)
        if !cfg.Enabled {
                return 400, "برای ذخیرهٔ مقصد جدید، ابتدا WhatsApp را فعال کنید."
        }
        a.waGroupMu.Lock()
        cached := a.waGroupsReady && a.waGroupCfg == cfg && time.Since(a.waGroupsAt) < 30*time.Second
        groups := append([]wahaGroup(nil), a.waGroups...)
        a.waGroupMu.Unlock()
        if !cached {
                cli := newWahaClient(cfg)
                cli.lg = a.logg
                fresh, err := cli.Groups(cfg.Session)
                if err != nil {
                        return 502, "تأیید گروه مقصد از WAHA ناموفق بود: " + err.Error()
                }
                a.waRememberGroups(cfg, fresh)
                groups = fresh
        }
        for _, g := range groups {
                if g.ID == j.ChatID {
                        if name := strings.TrimSpace(g.DisplayName()); name != "" {
                                j.ChatName = name
                        }
                        return 0, ""
                }
        }
        return 400, "گروه انتخاب‌شده دیگر در فهرست گروه‌های واقعی حساب موجود نیست؛ فهرست را تازه کنید و گروه دیگری انتخاب کنید."
}

func (a *App) waValidateJobBody(j *waJob) string {
        switch j.Kind {
        case "daily":
        case "weekly":
                if !validWeekdays(j.Weekdays) {
                        return "برای زمان‌بندی هفتگی حداقل یک روز هفته لازم است."
                }
        case "monthly":
                if j.MonthDay < 1 || j.MonthDay > 28 {
                        return "روز ماه باید بین ۱ تا ۲۸ باشد."
                }
        default:
                return "نوع زمان‌بندی نامعتبر است (daily/weekly/monthly)."
        }
        if _, _, ok := parseHHMM(j.TimeHHMM); !ok {
                return "ساعت باید به شکل HH:MM باشد (مثلاً 08:30)."
        }
        if j.ChatID == "" {
                return "گروه مقصد از فهرست گروه‌های واقعی انتخاب شود."
        }
        if !validWAGroupID(j.ChatID) {
                return "شناسهٔ گروه مقصد معتبر نیست؛ گروه را از فهرست گروه‌های واقعی انتخاب کنید."
        }
        if j.PayloadMode == "attachment" && j.Attachment == "" {
                return "برای پیوست، فایل PDF/PNG/JPG بارگذاری کنید."
        }
        if j.PayloadMode == "" {
                j.PayloadMode = "text"
        }
        return ""
}

/* waJobInput — ورودی JSON کار از UI (weekdays آرایه است) */
type waJobInput struct {
        Title       string   `json:"title"`
        ChatID      string   `json:"chatId"`
        ChatName    string   `json:"chatName"`
        Kind        string   `json:"kind"`
        TimeHHMM    string   `json:"time"`
        Weekdays    []string `json:"weekdays"`
        MonthDay    int      `json:"monthDay"`
        PayloadMode string   `json:"payloadMode"`
        Attachment  string   `json:"attachment"`
        Caption     string   `json:"caption"`
        Header      string   `json:"header"`
        Enabled     *bool    `json:"enabled"`
        ChatIDSet   bool     `json:"-"` /* برای ردکردن chatId خالی صریح در PATCH */
}

func (in *waJobInput) UnmarshalJSON(data []byte) error {
        type plain waJobInput
        var p plain
        if err := json.Unmarshal(data, &p); err != nil {
                return err
        }
        *in = waJobInput(p)
        var keys map[string]json.RawMessage
        if err := json.Unmarshal(data, &keys); err != nil {
                return err
        }
        _, in.ChatIDSet = keys["chatId"]
        return nil
}

func (in *waJobInput) weekdaysStr() string {
        return strings.Join(in.Weekdays, ",")
}

func (in *waJobInput) toJob() waJob {
        en := true
        if in.Enabled != nil {
                en = *in.Enabled
        }
        return waJob{
                Title: in.Title, ChatID: in.ChatID, ChatName: in.ChatName,
                Kind: in.Kind, TimeHHMM: in.TimeHHMM, Weekdays: in.weekdaysStr(),
                MonthDay: in.MonthDay, PayloadMode: in.PayloadMode,
                Attachment: in.Attachment, Caption: in.Caption, Header: in.Header,
                Enabled: en,
        }
}

func (a *App) handleWAJobs(w http.ResponseWriter, r *http.Request) {
        switch r.Method {
        case http.MethodGet:
                a.requirePerm("whatsapp.view", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        jobs := a.Store.waJobs(false)
                        out := []waJobOut{}
                        for _, j := range jobs {
                                out = append(out, jobToOut(j))
                        }
                        files := []map[string]interface{}{}
                        if dir := filepath.Join(a.Root, waPayloadDir); dir != "" {
                                if entries, err := os.ReadDir(dir); err == nil {
                                        for _, e := range entries {
                                                if e.IsDir() {
                                                        continue
                                                }
                                                if fi, err := e.Info(); err == nil {
                                                        files = append(files, map[string]interface{}{
                                                                "name": e.Name(), "size": fi.Size(),
                                                        })
                                                }
                                        }
                                }
                        }
                        writeJSON(w, 200, map[string]interface{}{"jobs": out, "payloads": files})
                }).ServeHTTP(w, r)
        case http.MethodPost:
                a.requirePerm("whatsapp.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        body, _ := readBody(r, 16384)
                        var in waJobInput
                        if jsonDecode(body, &in) != nil {
                                writeErr(w, 400, "درخواست نامعتبر")
                                return
                        }
                        j := in.toJob()
                        if msg := a.waValidateJobBody(&j); msg != "" {
                                writeErr(w, 400, msg)
                                return
                        }
                        if status, msg := a.waValidateJobDestination(&j); status != 0 {
                                writeErr(w, status, msg)
                                return
                        }
                        j.ID = newID()
                        now := time.Now().UTC().Format(time.RFC3339)
                        j.CreatedAt, j.UpdatedAt = now, now
                        if _, err := a.Store.db.Exec(`INSERT INTO whatsapp_jobs
                                (id,title,chat_id,chat_name,kind,time_hhmm,weekdays,month_day,
                                 payload_mode,attachment,caption,header,enabled,created_at,updated_at)
                                VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
                                j.ID, j.Title, j.ChatID, j.ChatName, j.Kind, j.TimeHHMM, j.Weekdays, j.MonthDay,
                                j.PayloadMode, j.Attachment, j.Caption, j.Header, boolToInt(j.Enabled),
                                j.CreatedAt, j.UpdatedAt); err != nil {
                                writeErr(w, 500, "ثبت کار ناموفق: "+err.Error())
                                return
                        }
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "whatsapp.job.create", "whatsapp", j.ID, ip, "ok",
                                j.Title+" → "+j.ChatName)
                        writeJSON(w, 200, map[string]interface{}{"ok": true, "id": j.ID})
                }).ServeHTTP(w, r)
        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}

func (a *App) handleWAJobItem(w http.ResponseWriter, r *http.Request) {
        id := strings.TrimPrefix(r.URL.Path, "/api/admin/whatsapp/jobs/")
        if strings.HasSuffix(id, "/run") {
                if r.Method != http.MethodPost {
                        http.Error(w, "method", http.StatusMethodNotAllowed)
                        return
                }
                a.requirePerm("whatsapp.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        j, ok := a.Store.waJobByID(strings.TrimSuffix(id, "/run"))
                        if !ok {
                                writeErr(w, 404, "کار پیدا نشد")
                                return
                        }
                        /* ارسال فوری با کلید یکتای manual:<زمان> — Idempotency حفظ می‌شود */
                        occ := "manual:" + time.Now().UTC().Format("20060102T150405")
                        msgID, status, errMsg, sent := a.waRunJob(j, occ, "")
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "whatsapp.job.run", "whatsapp", j.ID, ip,
                                boolStr(sent), errMsg)
                        writeJSON(w, 200, map[string]interface{}{
                                "ok": sent, "status": status, "messageId": msgID,
                                "error": errMsg, "preview": a.whatsappListText(j.Header),
                        })
                }).ServeHTTP(w, r)
                return
        }
        switch r.Method {
        case http.MethodPatch:
                a.requirePerm("whatsapp.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        j, ok := a.Store.waJobByID(id)
                        if !ok {
                                writeErr(w, 404, "کار پیدا نشد")
                                return
                        }
                        body, _ := readBody(r, 16384)
                        var in waJobInput
                        if jsonDecode(body, &in) != nil {
                                writeErr(w, 400, "درخواست نامعتبر")
                                return
                        }
                        if in.Title != "" {
                                j.Title = in.Title
                        }
                        chatChanged := false
                        if in.ChatIDSet {
                                if in.ChatID == "" {
                                        writeErr(w, 400, "گروه مقصد از فهرست گروه‌های واقعی انتخاب شود.")
                                        return
                                }
                                chatChanged = in.ChatID != j.ChatID
                                j.ChatID = in.ChatID
                                j.ChatName = in.ChatName
                        }
                        if in.Kind != "" {
                                j.Kind = in.Kind
                        }
                        if in.TimeHHMM != "" {
                                j.TimeHHMM = in.TimeHHMM
                        }
                        if in.Weekdays != nil {
                                j.Weekdays = in.weekdaysStr()
                        }
                        if in.MonthDay > 0 {
                                j.MonthDay = in.MonthDay
                        }
                        if in.PayloadMode != "" {
                                j.PayloadMode = in.PayloadMode
                        }
                        if in.Attachment != "" || in.PayloadMode != "" {
                                j.Attachment = in.Attachment
                        }
                        if in.Caption != "" || in.PayloadMode != "" {
                                j.Caption = in.Caption
                        }
                        if in.Header != "" || in.PayloadMode != "" {
                                j.Header = in.Header
                        }
                        if in.Enabled != nil {
                                j.Enabled = *in.Enabled
                        }
                        if msg := a.waValidateJobBody(&j); msg != "" {
                                writeErr(w, 400, msg)
                                return
                        }
                        if chatChanged {
                                if status, msg := a.waValidateJobDestination(&j); status != 0 {
                                        writeErr(w, status, msg)
                                        return
                                }
                        }
                        _, _ = a.Store.db.Exec(`UPDATE whatsapp_jobs SET title=?,chat_id=?,chat_name=?,kind=?,
                                time_hhmm=?,weekdays=?,month_day=?,payload_mode=?,attachment=?,caption=?,header=?,
                                enabled=?,updated_at=? WHERE id=?`,
                                j.Title, j.ChatID, j.ChatName, j.Kind, j.TimeHHMM, j.Weekdays, j.MonthDay,
                                j.PayloadMode, j.Attachment, j.Caption, j.Header, boolToInt(j.Enabled),
                                time.Now().UTC().Format(time.RFC3339), j.ID)
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "whatsapp.job.update", "whatsapp", j.ID, ip, "ok", j.Title)
                        writeJSON(w, 200, map[string]interface{}{"ok": true})
                }).ServeHTTP(w, r)
        case http.MethodDelete:
                a.requirePerm("whatsapp.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        if _, ok := a.Store.waJobByID(id); !ok {
                                writeErr(w, 404, "کار پیدا نشد")
                                return
                        }
                        _, _ = a.Store.db.Exec("DELETE FROM whatsapp_jobs WHERE id=?", id)
                        _, _ = a.Store.db.Exec("DELETE FROM whatsapp_log WHERE job_id=?", id)
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "whatsapp.job.delete", "whatsapp", id, ip, "ok", "")
                        writeJSON(w, 200, map[string]interface{}{"ok": true})
                }).ServeHTTP(w, r)
        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}

/* weekdaysNorm — حذف شد: waJobInput.weekdaysStr جایگزین است */

/* ---------- پیوست‌ها ---------- */

func (a *App) handleWAPayload(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("whatsapp.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                if err := r.ParseMultipartForm(16 << 20); err != nil {
                        /* بدنهٔ خام + ?filename= هم پذیرفته می‌شود */
                        fn := strings.TrimSpace(r.URL.Query().Get("filename"))
                        if fn == "" {
                                writeErr(w, 400, "فایل پیوست لازم است.")
                                return
                        }
                        b, rerr := io.ReadAll(io.LimitReader(r.Body, 16<<20))
                        if rerr != nil {
                                writeErr(w, 400, "خواندن فایل ناموفق")
                                return
                        }
                        name, serr := waSavePayload(a.Root, fn, b)
                        if serr != nil {
                                writeErr(w, 400, serr.Error())
                                return
                        }
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "whatsapp.payload", "whatsapp", name, ip, "ok", "")
                        writeJSON(w, 200, map[string]interface{}{"ok": true, "name": name})
                        return
                }
                file, hdr, err := r.FormFile("file")
                if err != nil {
                        writeErr(w, 400, "فایل پیوست لازم است.")
                        return
                }
                defer file.Close()
                b, _ := io.ReadAll(io.LimitReader(file, 16<<20))
                name, serr := waSavePayload(a.Root, hdr.Filename, b)
                if serr != nil {
                        writeErr(w, 400, serr.Error())
                        return
                }
                ip, _ := clientMeta(r)
                a.Store.audit(u.ID, u.Username, "whatsapp.payload", "whatsapp", name, ip, "ok", "")
                writeJSON(w, 200, map[string]interface{}{"ok": true, "name": name})
        }).ServeHTTP(w, r)
}

/* ---------- گزارش ارسال ---------- */

func (a *App) handleWALog(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("whatsapp.view", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                rows, err := a.Store.db.Query(`SELECT key,job_id,occurrence,at,ok,status,message_id,error
                        FROM whatsapp_log ORDER BY at DESC LIMIT 100`)
                if err != nil {
                        writeErr(w, 500, "خطای دیتابیس")
                        return
                }
                defer rows.Close()
                list := []map[string]interface{}{}
                for rows.Next() {
                        var key, jobID, occ, at, st, msgID, errMsg string
                        var okv int
                        if rows.Scan(&key, &jobID, &occ, &at, &okv, &st, &msgID, &errMsg) == nil {
                                list = append(list, map[string]interface{}{
                                        "key": key, "jobId": jobID, "occurrence": occ, "at": at,
                                        "ok": okv == 1, "status": st, "messageId": msgID, "error": errMsg,
                                })
                        }
                }
                writeJSON(w, 200, map[string]interface{}{"log": list})
        }).ServeHTTP(w, r)
}

func boolStr(b bool) string {
        if b {
                return "ok"
        }
        return "failed"
}
