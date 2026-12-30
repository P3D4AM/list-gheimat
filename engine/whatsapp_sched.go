// whatsapp_sched.go — زمان‌بند ارسال WhatsApp + Idempotency + بازیابی (فاز ۴)
//
// اصول:
//  - تیک هر ۳۰ ثانیه؛ محاسبهٔ «رخداد» (occurrence) هر کار: روزانه=تاریخ،
//    هفتگی=سال-هفته، ماهانه=سال-ماه.
//  - Idempotency (W6): کلید «job:occurrence» در جدول whatsapp_log؛ پیش از
//    ارسال ردیف PENDING ثبت می‌شود (claim)، پس از ارسال نتیجه به‌روزرسانی
//    می‌شود → کرش بین ارسال و ثبت = ردیف claim مانده که رک ارسال تکراری
//    نیست (سرویس پیام‌رسان خودش id پیام را نگه می‌دارد؛ در ارسال بعدی
//    رخداد جدید کلید جدید دارد).
//  - بازیابی (W5): اجرای عقب‌افتادهٔ «امروز و تا GraceMinutes» جبران
//    می‌شود؛ قدیمی‌تر صادقانه missed ثبت می‌شود (بدون ارسال دیرهنگام).
package main

import (
        "database/sql"
        "fmt"
        "log"
        "strconv"
        "strings"
        "time"
)

/* ---------- مدل کار زمان‌بندی‌شده ---------- */

type waJob struct {
        ID           string
        Title        string
        ChatID       string /* گروه واقعی (XXX@g.us) یا شمارهٔ شخصی */
        ChatName     string
        Kind         string /* daily | weekly | monthly */
        TimeHHMM     string /* "08:30" */
        Weekdays     string /* "" یا اعداد 0..6 جدا با کاما (Go: یکشنبه=0) */
        MonthDay     int    /* 1..28 */
        PayloadMode  string /* text | attachment */
        Attachment   string /* نام فایل در Data/whatsapp/payloads */
        Caption      string
        Header       string
        Enabled      bool
        CreatedAt    string
        UpdatedAt    string
        LastRunAt    string
        LastStatus   string
        LastMsgID    string
}

const waTickInterval = 30 * time.Second

/* parseHHMM — "08:30" → ساعت/دقیقه */
func parseHHMM(s string) (int, int, bool) {
        parts := strings.Split(strings.TrimSpace(s), ":")
        if len(parts) != 2 {
                return 0, 0, false
        }
        h, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
        m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
        if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
                return 0, 0, false
        }
        return h, m, true
}

func validWeekdays(s string) bool {
        if strings.TrimSpace(s) == "" {
                return false
        }
        for _, p := range strings.Split(s, ",") {
                v, err := strconv.Atoi(strings.TrimSpace(p))
                if err != nil || v < 0 || v > 6 {
                        return false
                }
        }
        return true
}

func jobWeekdays(j waJob) map[int]bool {
        out := map[int]bool{}
        for _, p := range strings.Split(j.Weekdays, ",") {
                if v, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
                        out[v] = true
                }
        }
        return out
}

/* occurrence — کلید یکتای رخداد بر اساس نوع زمان‌بندی */
func waOccurrence(j waJob, now time.Time) string {
        switch j.Kind {
        case "daily":
                return now.Format("2006-01-02")
        case "weekly":
                y, w := now.ISOWeek()
                return fmt.Sprintf("%d-W%02d", y, w)
        case "monthly":
                return now.Format("2006-01")
        }
        return ""
}

/* slotTime — لحظهٔ مقرر امروز برای این کار (اگر امروز روزِ کار باشد) */
func waSlotToday(j waJob, now time.Time) (time.Time, bool) {
        hh, mm, ok := parseHHMM(j.TimeHHMM)
        if !ok {
                return time.Time{}, false
        }
        switch j.Kind {
        case "daily":
                /* هر روز */
        case "weekly":
                if !jobWeekdays(j)[int(now.Weekday())] {
                        return time.Time{}, false
                }
        case "monthly":
                if now.Day() != j.MonthDay {
                        return time.Time{}, false
                }
        default:
                return time.Time{}, false
        }
        slot := time.Date(now.Year(), now.Month(), now.Day(), hh, mm, 0, 0, now.Location())
        return slot, true
}

/* ---------- لایهٔ داده ---------- */

func waScanJob(row interface{ Scan(...interface{}) error }) (waJob, error) {
        var j waJob
        var enabled int
        var attachment, caption, header, lastRun, lastStatus, lastMsg sql.NullString
        err := row.Scan(&j.ID, &j.Title, &j.ChatID, &j.ChatName, &j.Kind, &j.TimeHHMM,
                &j.Weekdays, &j.MonthDay, &j.PayloadMode, &attachment, &caption, &header,
                &enabled, &j.CreatedAt, &j.UpdatedAt, &lastRun, &lastStatus, &lastMsg)
        if err != nil {
                return j, err
        }
        j.Attachment = attachment.String
        j.Caption = caption.String
        j.Header = header.String
        j.LastRunAt = lastRun.String
        j.LastStatus = lastStatus.String
        j.LastMsgID = lastMsg.String
        j.Enabled = enabled == 1
        return j, nil
}

const waJobCols = `id,title,chat_id,chat_name,kind,time_hhmm,weekdays,month_day,
        payload_mode,attachment,caption,header,enabled,created_at,updated_at,last_run_at,last_status,last_message_id`

func (s *Store) waJobs(onlyEnabled bool) []waJob {
        q := "SELECT " + waJobCols + " FROM whatsapp_jobs"
        if onlyEnabled {
                q += " WHERE enabled=1"
        }
        q += " ORDER BY created_at"
        rows, err := s.db.Query(q)
        if err != nil {
                return nil
        }
        defer rows.Close()
        var out []waJob
        for rows.Next() {
                if j, err := waScanJob(rows); err == nil {
                        out = append(out, j)
                }
        }
        return out
}

func (s *Store) waJobByID(id string) (waJob, bool) {
        row := s.db.QueryRow("SELECT "+waJobCols+" FROM whatsapp_jobs WHERE id=?", id)
        j, err := waScanJob(row)
        return j, err == nil
}

/* waClaimLog — ثبت اتمیک claim رخداد؛ false یعنی همین حالا کسی/قبلاً گرفته */
func (s *Store) waClaimLog(jobID, occurrence string) bool {
        res, err := s.db.Exec(`INSERT INTO whatsapp_log(key,job_id,occurrence,at,ok,status,message_id,error)
                VALUES(?,?,?,?,0,'sending','','') ON CONFLICT(key) DO NOTHING`,
                jobID+":"+occurrence, jobID, occurrence, time.Now().UTC().Format(time.RFC3339))
        if err != nil {
                return false
        }
        n, _ := res.RowsAffected()
        return n == 1
}

/* waFinishLog — نتیجهٔ نهایی رخداد */
func (s *Store) waFinishLog(jobID, occurrence, status, msgID, errMsg string, ok bool) {
        v := 0
        if ok {
                v = 1
        }
        _, _ = s.db.Exec(`UPDATE whatsapp_log SET at=?, ok=?, status=?, message_id=?, error=?
                WHERE key=?`,
                time.Now().UTC().Format(time.RFC3339), v, status, msgID, errMsg,
                jobID+":"+occurrence)
        _, _ = s.db.Exec(`UPDATE whatsapp_jobs SET last_run_at=?, last_status=?, last_message_id=?
                WHERE id=?`,
                time.Now().UTC().Format(time.RFC3339), status, msgID, jobID)
}

/* waHasLog — آیا رخداد قبلاً نهایی شده؟ (sending ناتمام را «در جریان» می‌دانیم) */
func (s *Store) waLogStatus(jobID, occurrence string) (string, bool) {
        var st string
        err := s.db.QueryRow("SELECT status FROM whatsapp_log WHERE key=?",
                jobID+":"+occurrence).Scan(&st)
        if err != nil {
                return "", false
        }
        return st, true
}

/* ---------- اجرای یک کار ---------- */

/* waRunJob — ارسال واقعی یک رخداد؛ متن همیشه از دادهٔ زنده ساخته می‌شود */
func (a *App) waRunJob(j waJob, occurrence, statusOverride string) (msgID, status, errMsg string, ok bool) {
        cfg, err := loadWhatsAppConfig(a.Root)
        if err != nil || !cfg.Enabled {
                return "", "skipped", "WhatsApp در تنظیمات فعال نیست", false
        }
        cli := newWahaClient(cfg)
        cli.lg = a.logg
        if statusOverride == "missed" {
                return "", "missed", "زمان مقرر گذشته بود (فرصت جبران تمام)", false
        }
        if j.PayloadMode == "attachment" && j.Attachment != "" {
                dataURL, kind, filename, err := waLoadPayload(a.Root, j.Attachment)
                if err != nil {
                        return "", "failed", err.Error(), false
                }
                caption := j.Caption
                if caption == "" {
                        caption = a.whatsappListText("")
                }
                if kind == "image" {
                        msgID, err = cli.SendImage(cfg.Session, j.ChatID, dataURL, caption)
                } else {
                        msgID, err = cli.SendFile(cfg.Session, j.ChatID, dataURL, filename, caption)
                }
        } else {
                msgID, err = cli.SendText(cfg.Session, j.ChatID, a.whatsappListText(j.Header))
        }
        if err != nil {
                return "", "failed", err.Error(), false
        }
        return msgID, "sent", "", true
}

/* waTick — یک گام زمان‌بند؛ جدا برای تست‌پذیری */
func (a *App) waTick(now time.Time) {
        cfg, err := loadWhatsAppConfig(a.Root)
        if err != nil || !cfg.Enabled {
                return
        }
        grace := time.Duration(cfg.GraceMinutes) * time.Minute
        if grace <= 0 {
                grace = 2 * time.Hour
        }
        for _, j := range a.Store.waJobs(true) {
                occ := waOccurrence(j, now)
                slot, today := waSlotToday(j, now)
                if occ == "" || !today {
                        continue
                }
                if st, done := a.Store.waLogStatus(j.ID, occ); done && st != "sending" {
                        continue /* امروز انجام شده (sent/failed/missed/skipped) */
                }
                if now.Before(slot) {
                        continue /* هنوز وقتش نرسیده */
                }
                late := now.Sub(slot)
                statusOverride := ""
                if late > grace {
                        statusOverride = "missed" /* دیرهنگام: بدون ارسال، صادقانه ثبت */
                }
                /* claim اتمیک؛ فقط یک نمونهٔ موتور/تیک این رخداد را می‌گیرد */
                if !a.Store.waClaimLog(j.ID, occ) {
                        continue
                }
                msgID, status, errMsg, ok := a.waRunJob(j, occ, statusOverride)
                a.Store.waFinishLog(j.ID, occ, status, msgID, errMsg, ok)
        }
}

/* ---------- حلقهٔ زمان‌بند ---------- */

/* waSchedOnce — تضمین شروع یک‌بارهٔ زمان‌بند در طول عمر App */
func (a *App) waSchedOnce() bool {
        a.waSchedMu.Lock()
        defer a.waSchedMu.Unlock()
        if a.waSchedStarted {
                return true
        }
        a.waSchedStarted = true
        return false
}

func (a *App) startWhatsAppScheduler(lg *log.Logger) {
        if a.waSchedOnce() {
                return
        }
        go func() {
                t := time.NewTicker(waTickInterval)
                defer t.Stop()
                for {
                        select {
                        case <-a.shutdown:
                                return
                        case now := <-t.C:
                                func() {
                                        defer func() {
                                                if r := recover(); r != nil {
                                                        if lg != nil {
                                                                lg.Printf("whatsapp: پانیک در تیک زمان‌بند: %v", r)
                                                        }
                                                }
                                        }()
                                        a.waTick(now)
                                }()
                        }
                }
        }()
        if lg != nil {
                lg.Printf("whatsapp: زمان‌بند ارسال فعال شد (تیک %s)", waTickInterval)
        }
}
