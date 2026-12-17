// whatsapp_test.go — تست واحد/یکپارچهٔ WhatsApp (مأموریت 2.1.0 فاز ۴)
//
// با «WAHA فیک» (httptest) همهٔ قراردادها آزموده می‌شوند: وضعیت نشست،
// QR، گروه‌ها، ارسال متن/تصویر/فایل + زمان‌بند (Idempotency، جبران،
// missed، بازیابی پس از ری‌استارت). اتصال واقعی به WhatsApp در اینجا
// NOT TESTED است (به سرویس بیرونی و حساب واقعی نیاز دارد).
package main

import (
        "encoding/json"
        "fmt"
        "net/http"
        "net/http/httptest"
        "strings"
        "sync/atomic"
        "testing"
        "time"
)

/* ---------- WAHA فیک ---------- */

type fakeWaha struct {
        srv        *httptest.Server
        session    string
        sendCalls  int64
        lastBody   map[string]interface{}
        statusCode int64 /* کد پاسخ ارسال */
}

func newFakeWaha(t *testing.T) *fakeWaha {
        t.Helper()
        f := &fakeWaha{session: "vistora"}
        mux := http.NewServeMux()
        mux.HandleFunc("/api/sessions", func(w http.ResponseWriter, r *http.Request) {
                w.Header().Set("Content-Type", "application/json")
                fmt.Fprintf(w, `[{"name":"%s","status":"WORKING"}]`, f.session)
        })
        mux.HandleFunc("/api/screenshot/", func(w http.ResponseWriter, r *http.Request) {
                w.Header().Set("Content-Type", "image/png")
                _, _ = w.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 1, 2, 3})
        })
        mux.HandleFunc("/api/groups", func(w http.ResponseWriter, r *http.Request) {
                if r.URL.Query().Get("session") != f.session {
                        w.WriteHeader(400)
                        return
                }
                w.Header().Set("Content-Type", "application/json")
                fmt.Fprint(w, `[{"id":"1203@g.us","name":"گروه مشتریان"},{"id":"9876@g.us","name":"مدیران"}]`)
        })
        send := func(w http.ResponseWriter, r *http.Request) {
                atomic.AddInt64(&f.sendCalls, 1)
                var body map[string]interface{}
                _ = json.NewDecoder(r.Body).Decode(&body)
                f.lastBody = body
                w.Header().Set("Content-Type", "application/json")
                code := atomic.LoadInt64(&f.statusCode)
                if code == 0 {
                        code = 200
                }
                w.WriteHeader(int(code))
                fmt.Fprint(w, `{"id":"true_9@WAHA-TEST"}`)
        }
        mux.HandleFunc("/api/sendText", send)
        mux.HandleFunc("/api/sendImage", send)
        mux.HandleFunc("/api/sendFile", send)
        f.srv = httptest.NewServer(mux)
        t.Cleanup(f.srv.Close)
        return f
}

func (f *fakeWaha) client(t *testing.T) *wahaClient {
        return newWahaClient(WhatsAppConfig{Enabled: true, BaseURL: f.srv.URL, Session: "vistora"})
}

/* ---------- کلاینت ---------- */

func TestWahaClientContract(t *testing.T) {
        f := newFakeWaha(t)
        c := f.client(t)

        if st, err := c.SessionStatus("vistora"); err != nil || st != "WORKING" {
                t.Fatalf("SessionStatus: %v %q", err, st)
        }
        if _, err := c.SessionStatus("missing"); err == nil {
                t.Fatal("نشست ناموجود باید خطا بدهد")
        }
        qr, err := c.QR("vistora")
        if err != nil || len(qr) < 8 || qr[0] != 0x89 {
                t.Fatalf("QR: err=%v len=%d", err, len(qr))
        }
        groups, err := c.Groups("vistora")
        if err != nil || len(groups) != 2 || groups[0].ID != "1203@g.us" {
                t.Fatalf("Groups: %v %+v", err, groups)
        }
        if id, err := c.SendText("vistora", "1203@g.us", "سلام"); err != nil || id != "true_9@WAHA-TEST" {
                t.Fatalf("SendText: %v %q", err, id)
        }
        if f.lastBody["chatId"] != "1203@g.us" || f.lastBody["session"] != "vistora" {
                t.Fatalf("بدنهٔ ارسال نادرست: %+v", f.lastBody)
        }
        /* ارسال فایل با data URL */
        if _, err := c.SendFile("vistora", "1203@g.us", "data:application/pdf;base64,AAA", "list.pdf", "قیمت‌ها"); err != nil {
                t.Fatalf("SendFile: %v", err)
        }
        if f.lastBody["filename"] != "list.pdf" {
                t.Fatalf("filename پاس نشد: %+v", f.lastBody)
        }
}

/* ---------- زمان‌بند: Idempotency / جبران / missed / ری‌استارت ---------- */

func waTestApp(t *testing.T, fakeURL string) *App {
        t.Helper()
        store, root := newTestStore(t)
        a := &App{Store: store, Root: root, shutdown: make(chan struct{})}
        a.logg = testLogger
        cfg := WhatsAppConfig{Enabled: true, BaseURL: fakeURL, Session: "vistora", GraceMinutes: 60}
        if err := saveWhatsAppConfig(root, cfg); err != nil {
                t.Fatal(err)
        }
        return a
}

func waInsertJob(t *testing.T, a *App, kind, hhmm, weekdays string, monthDay int) string {
        t.Helper()
        id := newID()
        _, err := a.Store.db.Exec(`INSERT INTO whatsapp_jobs
                (id,title,chat_id,chat_name,kind,time_hhmm,weekdays,month_day,
                 payload_mode,attachment,caption,header,enabled,created_at,updated_at)
                VALUES(?,?,?,?,?,?,?,?,?,?,?,?,1,?,?)`,
                id, "کار تست", "1203@g.us", "گروه مشتریان", kind, hhmm, weekdays, monthDay,
                "text", "", "", "سربرگ تست", nowRFC3339(), nowRFC3339())
        if err != nil {
                t.Fatal(err)
        }
        return id
}

/* چهارشنبه ۱۶ دسامبر ۲۰۲۶، ساعت ۰۸:۰۰ مقرر */
var waNow = time.Date(2026, 12, 16, 8, 0, 0, 0, time.Local)

func TestWhatsAppSchedulerIdempotency(t *testing.T) {
        f := newFakeWaha(t)
        a := waTestApp(t, f.srv.URL)
        waInsertJob(t, a, "daily", "08:00", "", 1)

        /* دقیقاً سر ساعت → یک ارسال */
        a.waTick(waNow)
        if n := atomic.LoadInt64(&f.sendCalls); n != 1 {
                t.Fatalf("باید دقیقاً یک بار ارسال شود؛ %d", n)
        }
        /* تیک‌های بعدی همان روز → هیچ تکراری (Idempotency) */
        a.waTick(waNow.Add(1 * time.Minute))
        a.waTick(waNow.Add(10 * time.Minute))
        if n := atomic.LoadInt64(&f.sendCalls); n != 1 {
                t.Fatalf("ارسال تکراری! کل=%d", n)
        }
        var st string
        var cnt int
        a.Store.db.QueryRow("SELECT COUNT(*) FROM whatsapp_log WHERE status='sent'").Scan(&cnt)
        a.Store.db.QueryRow("SELECT status FROM whatsapp_log LIMIT 1").Scan(&st)
        if cnt != 1 || st != "sent" {
                t.Fatalf("گزارش ارسال: count=%d status=%s", cnt, st)
        }
}

func TestWhatsAppSchedulerCatchUpWithinGrace(t *testing.T) {
        f := newFakeWaha(t)
        a := waTestApp(t, f.srv.URL)
        waInsertJob(t, a, "daily", "08:00", "", 1)

        /* موتور ۱۰ دقیقه دیر بالا آمده — هنوز در فرصت جبران (۶۰ دقیقه) → ارسال می‌شود */
        a.waTick(waNow.Add(10 * time.Minute))
        if n := atomic.LoadInt64(&f.sendCalls); n != 1 {
                t.Fatalf("اجرای عقب‌افتاده در فرصت باید ارسال شود؛ %d", n)
        }
}

func TestWhatsAppSchedulerMissedBeyondGrace(t *testing.T) {
        f := newFakeWaha(t)
        a := waTestApp(t, f.srv.URL)
        waInsertJob(t, a, "daily", "06:00", "", 1)

        /* موتار ساعت ۲۰ بالا آمده — ۱۴ ساعت دیر؛ فرصت گذشته → بدون ارسال، ثبت missed */
        a.waTick(time.Date(2026, 12, 16, 20, 0, 0, 0, time.Local))
        if n := atomic.LoadInt64(&f.sendCalls); n != 0 {
                t.Fatalf("دیرهنگامِ فرصت‌گذشته نباید ارسال شود؛ %d", n)
        }
        var st string
        a.Store.db.QueryRow("SELECT status FROM whatsapp_log LIMIT 1").Scan(&st)
        if st != "missed" {
                t.Fatalf("باید missed ثبت شود؛ %q", st)
        }
        /* فردا دوباره سالم */
        next := time.Date(2026, 12, 17, 6, 0, 30, 0, time.Local)
        a.waTick(next)
        if n := atomic.LoadInt64(&f.sendCalls); n != 1 {
                t.Fatalf("فردا باید ارسال شود؛ %d", n)
        }
}

func TestWhatsAppSchedulerRestartRecovery(t *testing.T) {
        f := newFakeWaha(t)
        a := waTestApp(t, f.srv.URL)
        jobID := waInsertJob(t, a, "daily", "08:00", "", 1)
        a.waTick(waNow)
        if n := atomic.LoadInt64(&f.sendCalls); n != 1 {
                t.Fatalf("ارسال اول: %d", n)
        }

        /* ری‌استارت: دیتابیس همان است، نمونهٔ جدید موتور؛ همان روز دوباره تیک → تکراری نیست */
        root := a.Root
        _ = a.Store.Close()
        store2, err := openStore(root, testLogger)
        if err != nil {
                t.Fatal(err)
        }
        t.Cleanup(func() { store2.Close() })
        a2 := &App{Store: store2, Root: root, shutdown: make(chan struct{})}
        a2.logg = testLogger
        a2.waTick(waNow.Add(5 * time.Minute))
        if n := atomic.LoadInt64(&f.sendCalls); n != 1 {
                t.Fatalf("پس از ری‌استارت نباید تکراری باشد؛ %d", n)
        }
        _ = jobID
}

func TestWhatsAppSchedulerWeeklyMonthly(t *testing.T) {
        f := newFakeWaha(t)
        a := waTestApp(t, f.srv.URL)
        /* ۲۰۲۶-۱۲-۱۶ چهارشنبه است (Weekday=3) */
        waInsertJob(t, a, "weekly", "08:00", "3", 1)   /* چهارشنبه‌ها */
        waInsertJob(t, a, "weekly", "08:00", "6", 1)   /* شنبه‌ها — امروز نیست */
        waInsertJob(t, a, "monthly", "08:00", "", 16) /* روز ۱۶ ماه */
        waInsertJob(t, a, "monthly", "08:00", "", 17)  /* فردا — امروز نیست */

        a.waTick(waNow)
        if n := atomic.LoadInt64(&f.sendCalls); n != 2 {
                t.Fatalf("فقط weekly(چهارشنبه) + monthly(۱۶) باید ارسال شوند؛ %d", n)
        }
        /* فردا (پنجشنبه، روز ۱۷): فقط monthly(۱۷) */
        a.waTick(time.Date(2026, 12, 17, 8, 0, 30, 0, time.Local))
        if n := atomic.LoadInt64(&f.sendCalls); n != 3 {
                t.Fatalf("فردا فقط monthly(۱۷)؛ کل=%d", n)
        }
}

func TestWhatsAppStateText(t *testing.T) {
        f := newFakeWaha(t)
        a := waTestApp(t, f.srv.URL)
        cat := "c1"
        if _, err := a.Store.db.Exec(`INSERT INTO categories(id,name,sort_order) VALUES(?,?,0)`,
                cat, "لیزر"); err != nil {
                t.Fatal(err)
        }
        price := 1500000.0
        if _, err := a.Store.db.Exec(`INSERT INTO products(id,category_id,name,price,unit,available)
                VALUES(?,?,?,?,?,1)`, "p1", cat, "دیود لیزر 808", price, "دستگاه"); err != nil {
                t.Fatal(err)
        }
        txt := a.whatsappListText("سربرگ تست")
        for _, want := range []string{"سربرگ تست", "لیزر", "دیود لیزر 808", "1,500,000", "تومان"} {
                if !strings.Contains(txt, want) {
                        t.Fatalf("متن پیام باید «%s» را داشته باشد؛ متن:\n%s", want, txt)
                }
        }
}
