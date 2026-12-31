// whatsapp_test.go — تست واحد/یکپارچهٔ WhatsApp (مأموریت 2.1.0 فاز ۴)
//
// با «WAHA فیک» (httptest) همهٔ قراردادها آزموده می‌شوند: وضعیت نشست،
// QR، گروه‌ها، ارسال متن/تصویر/فایل + زمان‌بند (Idempotency، جبران،
// missed، بازیابی پس از ری‌استارت). اتصال واقعی به WhatsApp در اینجا
// NOT TESTED است (به سرویس بیرونی و حساب واقعی نیاز دارد).
//
// فیک دقیقاً همان مسیرهای رسمی WAHA را پیاده می‌کند:
//   GET  /api/sessions                (وضعیت)
//   GET  /api/{session}/auth/qr      (تصویر QR)
//   GET  /api/screenshot/{session}    (مسیر کلاسیک QR)
//   GET  /api/{session}/groups        (گروه‌های واقعی)
//   POST /api/sendText|sendImage|sendFile
package main

import (
        "encoding/json"
        "fmt"
        "net"
        "net/http"
        "net/http/httptest"
        "strings"
        "sync/atomic"
        "testing"
        "time"
)

/* ---------- WAHA فیک (قرارداد رسمی) ---------- */

type fakeWaha struct {
        srv        *httptest.Server
        session    string /* نشست شناخته‌شده؛ غیر از آن → 404 مثل WAHA واقعی */
        apiKey     string /* اگر غیرخالی باشد، X-Api-Key اجباری است */
        sendCalls  int64
        lastBody   map[string]interface{}
        statusCode int64 /* کد پاسخ ارسال */

        groupsPath    string /* آخرین مسیر دریافت گروه‌ها */
        groupsSession string /* نشستی که از مسیر خوانده شد */
        groupsKey     string /* کلید دریافتی در هدر دریافت گروه‌ها */
        groupsHits    int64
        qrTried       []string /* مسیرهای QR به‌ترتیب امتحان‌شده */
}

func newFakeWaha(t *testing.T) *fakeWaha {
        t.Helper()
        f := &fakeWaha{session: "vistora"}
        png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 1, 2, 3}
        mux := http.NewServeMux()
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
        /* مسیریابی دستی — دقیقاً مثل WAHA واقعی: هر مسیر ناشناخته → 404 */
        mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
                if f.apiKey != "" && r.Header.Get("X-Api-Key") != f.apiKey {
                        w.WriteHeader(http.StatusUnauthorized)
                        _, _ = w.Write([]byte(`{"statusCode":401,"message":"Unauthorized: invalid api key"}`))
                        return
                }
                p := strings.TrimPrefix(r.URL.Path, "/api/")
                parts := strings.Split(p, "/")
                switch {
                case p == "sessions" && r.Method == http.MethodGet: /* فهرست نشست‌ها */
                        w.Header().Set("Content-Type", "application/json")
                        fmt.Fprintf(w, `[{"name":"%s","status":"WORKING"}]`, f.session)
                case p == "sessions" && r.Method == http.MethodPost: /* ساخت نشست */
                        var b map[string]interface{}
                        _ = json.NewDecoder(r.Body).Decode(&b)
                        if s, _ := b["name"].(string); s == "" {
                                w.WriteHeader(400)
                                return
                        }
                        w.WriteHeader(201)
                        fmt.Fprintf(w, `{"name":"%s","status":"STARTING"}`, b["name"])
                case len(parts) == 2 && parts[1] == "groups" && r.Method == http.MethodGet:
                        /* مسیر رسمی گروه‌ها: /api/{session}/groups */
                        atomic.AddInt64(&f.groupsHits, 1)
                        f.groupsPath = r.URL.Path
                        f.groupsSession = parts[0]
                        f.groupsKey = r.Header.Get("X-Api-Key")
                        if parts[0] != f.session {
                                w.WriteHeader(http.StatusNotFound)
                                _, _ = w.Write([]byte(`{"statusCode":404,"error":"Not Found","message":"session not found"}`))
                                return
                        }
                        w.Header().Set("Content-Type", "application/json")
                        /* نشست team2 فقط گروه‌های خودش را می‌دهد — برای آزمون رد
                           مقصدِ متعلق به نشست دیگر در TestWhatsAppAdminAPIEndToEnd */
                        if f.session == "team2" {
                                fmt.Fprint(w, `[{"id":"7777@g.us","name":"گروه تیم دو"}]`)
                                return
                        }
                        fmt.Fprint(w, `[{"id":"1203@g.us","name":"گروه مشتریان"},{"id":"9876@g.us","name":"مدیران"}]`)
                case len(parts) == 3 && parts[1] == "auth" && parts[2] == "qr": /* QR رسمی */
                        f.qrTried = append(f.qrTried, r.URL.Path)
                        w.Header().Set("Content-Type", "image/png")
                        _, _ = w.Write(png)
                case len(parts) == 2 && parts[0] == "screenshot": /* QR کلاسیک */
                        f.qrTried = append(f.qrTried, r.URL.Path)
                        w.Header().Set("Content-Type", "image/png")
                        _, _ = w.Write(png)
                case p == "sendText" && r.Method == http.MethodPost:
                        send(w, r)
                case p == "sendImage" && r.Method == http.MethodPost:
                        send(w, r)
                case p == "sendFile" && r.Method == http.MethodPost:
                        send(w, r)
                default: /* مثل WAHA واقعی: مسیر ناشناخته → 404 */
                        w.WriteHeader(http.StatusNotFound)
                        _, _ = w.Write([]byte(`{"statusCode":404,"error":"Not Found","message":"Cannot ` + r.Method + ` " + r.URL.Path}`))
                }
        })
        f.srv = httptest.NewServer(mux)
        t.Cleanup(f.srv.Close)
        return f
}

func (f *fakeWaha) client(t *testing.T) *wahaClient {
        t.Helper()
        return newWahaClient(WhatsAppConfig{Enabled: true, BaseURL: f.srv.URL, Session: "vistora"})
}

/* ---------- کلاینت ---------- */

func TestWahaClientContract(t *testing.T) {
        f := newFakeWaha(t)
        f.apiKey = "secret123" /* فیک مثل WAHA واقعی کلید را الزامی می‌کند */
        c := newWahaClient(WhatsAppConfig{Enabled: true, BaseURL: f.srv.URL,
                Session: "vistora", APIKey: "secret123"})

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
        /* اولین مسیر QR رسمی باید /api/{session}/auth/qr باشد */
        if len(f.qrTried) == 0 || f.qrTried[0] != "/api/vistora/auth/qr" {
                t.Fatalf("مسیر QR رسمی امتحان نشد: %v", f.qrTried)
        }
        groups, err := c.Groups("vistora")
        if err != nil || len(groups) != 2 || groups[0].ID != "1203@g.us" {
                t.Fatalf("Groups: %v %+v", err, groups)
        }
        /* گروه‌ها باید از مسیر رسمی /api/{session}/groups با کلید X-Api-Key بیایند */
        if f.groupsPath != "/api/vistora/groups" || f.groupsSession != "vistora" {
                t.Fatalf("مسیر گروه‌ها نادرست: path=%s session=%s", f.groupsPath, f.groupsSession)
        }
        if f.groupsKey != "secret123" {
                t.Fatalf("هدر X-Api-Key ارسال نشد: %q", f.groupsKey)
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
        /* شروع نشست: 200/201/409 همه موفق‌اند */
        if err := c.StartSession("vistora"); err != nil {
                t.Fatalf("StartSession: %v", err)
        }
}

/* تست پذیرش: نام نشست اشتباه → خطای دقیق 404 (نه «WORKING نبودن») */
func TestWahaGroupsWrongSessionIs404(t *testing.T) {
        f := newFakeWaha(t)
        c := f.client(t)
        _, err := c.Groups("wrong-session")
        if err == nil {
                t.Fatal("نشست اشتباه باید خطا بدهد")
        }
        msg := err.Error()
        if !strings.Contains(msg, "404") || !strings.Contains(msg, "پیدا نشد") {
                t.Fatalf("خطا باید کد 404 و علت دقیق را بگوید: %q", msg)
        }
        if !strings.Contains(msg, "/api/wrong-session/groups") {
                t.Fatalf("خطا باید endpoint فراخوانی‌شده را ذکر کند: %q", msg)
        }
        if strings.Contains(msg, "WORKING") {
                t.Fatalf("404 نباید به‌اشتباه «WORKING نبودن نشست» گزارش شود: %q", msg)
        }
        /* پاسخ متن خطای WAHA هم باید بیاید */
        if !strings.Contains(msg, "session not found") {
                t.Fatalf("متن خطای برگشتی WAHA باید در پیام باشد: %q", msg)
        }
}

/* تست پذیرش: کلید API اشتباه → خطای دقیق 401 */
func TestWahaWrongAPIKeyIs401(t *testing.T) {
        f := newFakeWaha(t)
        f.apiKey = "correct-key"
        c := newWahaClient(WhatsAppConfig{Enabled: true, BaseURL: f.srv.URL,
                Session: "vistora", APIKey: "wrong-key"})

        _, err := c.Groups("vistora")
        if err == nil || !strings.Contains(err.Error(), "کلید API") {
                t.Fatalf("خطای 401 باید «کلید API نامعتبر» را بگوید: %v", err)
        }
        _, err = c.SessionStatus("vistora")
        if err == nil {
                t.Fatal("وضعیت هم باید خطا بدهد")
        }
        /* پیام قدیمی گمراه‌کننده «ساخته نشده» نباید باشد */
        if strings.Contains(err.Error(), "ساخته نشده") {
                t.Fatalf("401 نباید به‌اشتباه «ساخته نشدن نشست» گزارش شود: %v", err)
        }
        if !strings.Contains(err.Error(), "کلید API") {
                t.Fatalf("خطای وضعیت باید کلید API را علت بگوید: %v", err)
        }
}

/* تست پذیرش: Base URL نامعتبر → خطای اتصال روشن */
func TestWahaUnreachableBaseURL(t *testing.T) {
        /* پورت بستهٔ قطعی: یک شنوندهٔ آزاد می‌گیریم و می‌بندیم */
        l, err := net.Listen("tcp", "127.0.0.1:0")
        if err != nil {
                t.Skip("port not available")
        }
        port := l.Addr().(*net.TCPAddr).Port
        _ = l.Close()

        c := newWahaClient(WhatsAppConfig{Enabled: true,
                BaseURL: fmt.Sprintf("http://127.0.0.1:%d", port), Session: "vistora"})
        _, err = c.Groups("vistora")
        if err == nil || !strings.Contains(err.Error(), "در دسترس نیست") {
                t.Fatalf("خطای اتصال باید «WAHA در دسترس نیست» بگوید: %v", err)
        }
}

/* تست پذیرش: Base URL با /api یا اسلش انتهایی → بدون تکرار مسیر */
func TestWahaBaseURLNormalization(t *testing.T) {
        f := newFakeWaha(t)
        for _, base := range []string{
                f.srv.URL,
                f.srv.URL + "/",
                f.srv.URL + "/api",
                f.srv.URL + "/api/",
        } {
                c := newWahaClient(WhatsAppConfig{Enabled: true, BaseURL: base, Session: "vistora"})
                if _, err := c.Groups("vistora"); err != nil {
                        t.Fatalf("base %q → گروه‌ها باید موفق باشد (بدون /api/api): %v", base, err)
                }
                if f.groupsPath != "/api/vistora/groups" {
                        t.Fatalf("base %q → مسیر نادرست: %s", base, f.groupsPath)
                }
        }
}

/* تست پذیرش: تغییر نام نشست → همهٔ درخواست‌ها از نام جدید */
func TestWahaSessionNameIsDynamic(t *testing.T) {
        f := newFakeWaha(t)
        f.session = "team2"
        a := waTestApp(t, f.srv.URL)

        /* تغییر نام نشست در تنظیمات ذخیره می‌شود */
        cfg, _ := loadWhatsAppConfig(a.Root)
        cfg.Session = "team2"
        if err := saveWhatsAppConfig(a.Root, cfg); err != nil {
                t.Fatal(err)
        }
        /* زمان‌بند باید با نام جدید ارسال کند (تنظیمات هر بار تازه خوانده می‌شود) */
        waInsertJob(t, a, "daily", "08:00", "", 1)
        a.waTick(waNow)
        if n := atomic.LoadInt64(&f.sendCalls); n != 1 {
                t.Fatalf("ارسال باید با نشست جدید انجام شود؛ %d", n)
        }
        if f.lastBody["session"] != "team2" {
                t.Fatalf("ارسال باید session=team2 باشد: %+v", f.lastBody)
        }
        /* دریافت گروه‌ها هم با نام جدید از مسیر جدید می‌رود */
        c := newWahaClient(cfg)
        if _, err := c.Groups("team2"); err != nil {
                t.Fatalf("گروه‌ها با نشست جدید: %v", err)
        }
        if f.groupsPath != "/api/team2/groups" {
                t.Fatalf("گروه‌ها باید از /api/team2/groups بیایند: %s", f.groupsPath)
        }
}

/* موتورهایی از WAHA که نام گروه را در subject می‌فرستند */
func TestWahaGroupSubjectFallback(t *testing.T) {
        mux := http.NewServeMux()
        mux.HandleFunc("/api/{session}/groups", func(w http.ResponseWriter, r *http.Request) {
                w.Header().Set("Content-Type", "application/json")
                fmt.Fprint(w, `[{"id":"1@g.us","subject":"فروشگاه مرکزی"}]`)
        })
        srv := httptest.NewServer(mux)
        t.Cleanup(srv.Close)
        c := newWahaClient(WhatsAppConfig{Enabled: true, BaseURL: srv.URL, Session: "vistora"})
        gs, err := c.Groups("vistora")
        if err != nil || len(gs) != 1 {
                t.Fatalf("Groups: %v %+v", err, gs)
        }
        if gs[0].DisplayName() != "فروشگاه مرکزی" {
                t.Fatalf("نام گروه باید از subject خوانده شود: %+v", gs[0])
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

/* ---------- E2E: کل جریان از مسیرهای واقعی API (احراز هویت + RBAC + هندلرها) ---------- */

/* تست پذیرش کامل: ورود مدیر کل → ذخیرهٔ تنظیمات → وضعیت → گروه‌ها →
   ساخت کار → ارسال فوری → تغییر نام نشست → خطای دقیق نشست نامعتبر */
func TestWhatsAppAdminAPIEndToEnd(t *testing.T) {
	f := newFakeWaha(t)
	a, srv := newServerApp(t)
	mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
	c := newJarClient()
	loginAs(t, srv, c, "root", "root-password-12345")

	put := func(body string) *http.Response {
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/admin/whatsapp/config", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	get := func(path string) (int, map[string]interface{}) {
		r, err := c.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var m map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&m)
		return r.StatusCode, m
	}

	/* ۱) ذخیرهٔ تنظیمات: Base URL + نشست vistora */
	r := put(`{"enabled":true,"baseUrl":"` + f.srv.URL + `","apiKey":"","session":"vistora","graceMinutes":60}`)
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("ذخیرهٔ تنظیمات: %d", r.StatusCode)
	}

	/* ۲) وضعیت: متصل و WORKING (مثل گزارش کاربر) */
	code, st := get("/api/admin/whatsapp/status")
	if code != 200 || st["connected"] != true || st["ready"] != true || st["sessionStatus"] != "WORKING" {
		t.Fatalf("وضعیت: code=%d st=%v", code, st)
	}

	/* ۳) گروه‌ها: باید از مسیر رسمی /api/vistora/groups بیایند (با 200) */
	code, g := get("/api/admin/whatsapp/groups")
	if code != 200 {
		t.Fatalf("گروه‌ها باید 200 باشند؛ %d", code)
	}
	groups, _ := g["groups"].([]interface{})
	if len(groups) != 2 {
		t.Fatalf("باید ۲ گروه بیاید؛ %d", len(groups))
	}
	if f.groupsPath != "/api/vistora/groups" {
		t.Fatalf("گروه‌ها از مسیر نادرست خواسته شد: %s", f.groupsPath)
	}

	postJob := func(body string) (int, map[string]interface{}) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/admin/whatsapp/jobs", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var m map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&m)
		return r.StatusCode, m
	}
	/* ساختار JID گروه: @ تنها کافی نیست؛ مقاصد شخصی/ساختگی رد می‌شوند. */
	for _, bad := range []string{"", "not-a-group", "123@s.whatsapp.net", "@g.us", "12 34@g.us"} {
		status, _ := postJob(`{"title":"invalid","chatId":"` + bad + `","chatName":"fake","kind":"daily","time":"08:00","payloadMode":"text"}`)
		if status != http.StatusBadRequest {
			t.Fatalf("chatId نامعتبر %q باید 400 باشد؛ %d", bad, status)
		}
	}
	status, _ := postJob(`{"title":"unknown","chatId":"999999@g.us","chatName":"fake","kind":"daily","time":"08:00","payloadMode":"text"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("گروه ساختگی باید با کش گروه‌های واقعی رد شود؛ %d", status)
	}

	/* ۴) ساخت کار زمان‌بندی با گروه واقعی (مثل فرم UI) */
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/admin/whatsapp/jobs", strings.NewReader(
		`{"title":"لیست صبح","chatId":"1203@g.us","chatName":"گروه مشتریان","kind":"daily","time":"08:00",`+
			`"weekdays":[],"monthDay":1,"payloadMode":"text","attachment":"","caption":"","header":"سربرگ","enabled":true}`))
	req.Header.Set("Content-Type", "application/json")
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var jr map[string]interface{}
	_ = json.NewDecoder(r.Body).Decode(&jr)
	r.Body.Close()
	if r.StatusCode != 200 || jr["ok"] != true {
		t.Fatalf("ساخت کار: %d %v", r.StatusCode, jr)
	}
	jobID, _ := jr["id"].(string)
	if jobID == "" {
		t.Fatal("شناسهٔ کار خالی")
	}

	/* ۵) فهرست کارها: همان کار ذخیره‌شده */
	code, jl := get("/api/admin/whatsapp/jobs")
	if code != 200 {
		t.Fatalf("فهرست کارها: %d", code)
	}
	jobs, _ := jl["jobs"].([]interface{})
	if len(jobs) != 1 {
		t.Fatalf("باید ۱ کار باشد؛ %d", len(jobs))
	}

	/* ویرایش مقصد: هر دو مقدار ویرایش می‌شوند و chatId خالی صریح رد می‌شود. */
	patch := func(body string) (int, map[string]interface{}) {
		req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/admin/whatsapp/jobs/"+jobID, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var m map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&m)
		return r.StatusCode, m
	}
	if code, _ := patch(`{"title":"empty destination","chatId":"","chatName":""}`); code != http.StatusBadRequest {
		t.Fatalf("PATCH با chatId خالی باید 400 باشد؛ %d", code)
	}
	if code, _ := patch(`{"chatId":"9876@g.us","chatName":"old name"}`); code != http.StatusOK {
		t.Fatalf("ویرایش گروه معتبر باید 200 باشد؛ %d", code)
	}
	code, jl = get("/api/admin/whatsapp/jobs")
	jobs, _ = jl["jobs"].([]interface{})
	first := jobs[0].(map[string]interface{})
	if code != 200 || first["chatId"] != "9876@g.us" || first["chatName"] != "مدیران" {
		t.Fatalf("گروه ویرایش‌شده ذخیره نشد: %v", first)
	}

	/* ۶) ارسال فوری: موفق + شناسهٔ پیام WAHA */
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/admin/whatsapp/jobs/"+jobID+"/run", nil)
	r, err = c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var rr map[string]interface{}
	_ = json.NewDecoder(r.Body).Decode(&rr)
	r.Body.Close()
	if r.StatusCode != 200 || rr["ok"] != true || rr["messageId"] != "true_9@WAHA-TEST" || f.lastBody["chatId"] != "9876@g.us" {
		t.Fatalf("ارسال فوری با مقصد ویرایش‌شده: %d %v body=%v", r.StatusCode, rr, f.lastBody)
	}
	if n := atomic.LoadInt64(&f.sendCalls); n != 1 {
		t.Fatalf("باید یک ارسال ثبت شود؛ %d", n)
	}

	/* ۷) تغییر نام نشست در تنظیمات → همهٔ درخواست‌ها از نام جدید */
	f.session = "team2"
	r = put(`{"enabled":true,"baseUrl":"` + f.srv.URL + `","apiKey":"","session":"team2","graceMinutes":60}`)
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("تغییر نشست: %d", r.StatusCode)
	}
	code, st = get("/api/admin/whatsapp/status")
	if code != 200 || st["ready"] != true {
		t.Fatalf("وضعیت با نشست جدید: %d %v", code, st)
	}
	code, _ = get("/api/admin/whatsapp/groups")
	if code != 200 || f.groupsPath != "/api/team2/groups" {
		t.Fatalf("گروه‌ها باید با نشست جدید بیایند: code=%d path=%s", code, f.groupsPath)
	}
	/* ۷.۵) مقصد متعلق به نشست دیگر رد می‌شود؛ گروه همین نشست پذیرفته می‌شود
	   و نام نمایشی از خود WAHA گرفته می‌شود (تفکیک شناسهٔ گروه از نام نمایشی). */
	code, _ = postJob(`{"title":"از نشست دیگر","chatId":"1203@g.us","chatName":"گروه مشتریان","kind":"daily","time":"08:00","payloadMode":"text"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("مقصد متعلق به نشست دیگر باید ۴۰۰ باشد؛ %d", code)
	}
	code, jr2 := postJob(`{"title":"گروه تیم دو","chatId":"7777@g.us","chatName":"نام نادرست","kind":"daily","time":"08:00","payloadMode":"text"}`)
	if code != 200 || jr2["ok"] != true {
		t.Fatalf("گروه همین نشست باید پذیرفته شود: %d %v", code, jr2)
	}
	_, jl2 := get("/api/admin/whatsapp/jobs")
	found := false
	for _, raw := range jl2["jobs"].([]interface{}) {
		m, _ := raw.(map[string]interface{})
		if m["chatId"] == "7777@g.us" {
			found = true
			if m["chatName"] != "گروه تیم دو" {
				t.Fatalf("نام نمایشی باید از خود WAHA گرفته شود: %v", m["chatName"])
			}
		}
	}
	if !found {
		t.Fatal("کار با گروه همین نشست ثبت نشد")
	}

	/* ۸) نشست نامعتبر → خطای دقیق 404 (نه «WORKING نبودن») */
	r = put(`{"enabled":true,"baseUrl":"` + f.srv.URL + `","apiKey":"","session":"no-such","graceMinutes":60}`)
	r.Body.Close()
	code, g = get("/api/admin/whatsapp/groups")
	if code != http.StatusBadGateway {
		t.Fatalf("خطای بالادستی باید 502 باشد؛ %d", code)
	}
	if em, _ := g["error"].(string); !strings.Contains(em, "404") || !strings.Contains(em, "پیدا نشد") {
		t.Fatalf("پیام خطا باید 404 دقیق باشد: %v", g["error"])
	}
	/* مقصد جدید در حالت نبود WAHA: خطای صریح 502، نه پذیرش ساختگی */
	if code, _ := postJob(`{"title":"offline","chatId":"1203@g.us","kind":"daily","time":"08:00","payloadMode":"text"}`); code != http.StatusBadGateway {
		t.Fatalf("عدم دسترسی WAHA باید 502 باشد؛ %d", code)
	}
	/* ویرایش فیلدهای غیرمقصدی نباید به WAHA وابسته شود */
	if code, _ := patch(`{"title":"title without WAHA"}`); code != http.StatusOK {
		t.Fatalf("ویرایش بدون تغییر مقصد نباید به WAHA وابسته باشد؛ %d", code)
	}
}
