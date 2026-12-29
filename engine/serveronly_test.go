// serveronly_test.go — (۳.۰) تست‌های معماری Server-Only
//
// پوشش:
//   - سلامت همیشه mode=server و بدون فاش‌کردن مسیر Data
//   - حذف واقعی مسیرهای Local: /api/local/* و switch-local و heartbeat و prefs
//   - گیت‌های نقاط پایانی setup/network (Loopback + پیش از مدیرکل)
//   - اعتبارسنجی و اشغال پورت در POST /api/setup/network
//   - serverUIURL (--open-ui): پیش‌فرض Loopback، با شبکه روشن → IP خصوصی
//   - محدودساز نرخ عمومی: Loopback معاف؛ IP خارجی پس از burst مسدود
package main

import (
        "bytes"
        "encoding/json"
        "fmt"
        "net"
        "net/http"
        "net/http/httptest"
        "strings"
        "testing"
        "time"
)

/* سلامت سرور-فقط: mode=server و بدون dataDir */
func TestServerOnlyHealthMode(t *testing.T) {
        _, srv := newTestApp(t)
        resp, err := http.Get(srv.URL + "/api/health")
        if err != nil {
                t.Fatal(err)
        }
        var h map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&h)
        resp.Body.Close()
        if h["mode"] != "server" {
                t.Fatalf("mode: %v", h)
        }
        if _, has := h["dataDir"]; has {
                t.Fatal("health نباید مسیر Data را افشا کند")
        }
        if _, has := h["uiConnected"]; has {
                t.Fatal("uiConnected مفهوم حذف‌شدهٔ Local است و نباید برگردد")
        }
        if _, has := h["restarts"]; has {
                t.Fatal("restarts مربوط به ناظر حذف‌شده است")
        }
}

/* مسیرهای Local واقعاً حذف شده‌اند: 404/405 نه رفتار قدیمی */
func TestLocalRoutesRemoved(t *testing.T) {
        _, srv := newTestApp(t)
        for _, method := range []string{"GET", "POST"} {
                req, _ := http.NewRequest(method, srv.URL+"/api/local/server-mode", nil)
                req.Header.Set("Origin", srv.URL)
                resp, err := http.DefaultClient.Do(req)
                if err != nil {
                        t.Fatal(err)
                }
                resp.Body.Close()
                if resp.StatusCode != http.StatusNotFound {
                        t.Fatalf("/api/local/server-mode (%s) باید ۴۰۴ باشد: %d", method, resp.StatusCode)
                }
        }
        req, _ := http.NewRequest("POST", srv.URL+"/api/local/activate-server", nil)
        req.Header.Set("Origin", srv.URL)
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusNotFound {
                t.Fatalf("/api/local/activate-server باید ۴۰۴ باشد: %d", resp.StatusCode)
        }

        req2, _ := http.NewRequest("POST", srv.URL+"/api/admin/server/switch-local", nil)
        req2.Header.Set("Origin", srv.URL)
        resp2, _ := http.DefaultClient.Do(req2)
        resp2.Body.Close()
        if resp2.StatusCode != http.StatusNotFound {
                t.Fatalf("/api/admin/server/switch-local باید ۴۰۴ باشد: %d", resp2.StatusCode)
        }

        req3, _ := http.NewRequest("PUT", srv.URL+"/api/prefs", strings.NewReader(`{"autostart":true}`))
        req3.Header.Set("Origin", srv.URL)
        resp3, _ := http.DefaultClient.Do(req3)
        resp3.Body.Close()
        if resp3.StatusCode != http.StatusNotFound {
                t.Fatalf("/api/prefs باید ۴۰۴ باشد: %d", resp3.StatusCode)
        }
}

/* گیت setup/network: درخواست غیر-Loopback → 403 */
func TestSetupNetworkGate(t *testing.T) {
        a, _ := newTestApp(t)
        req, _ := http.NewRequest("GET", "http://x/", nil)
        req.RemoteAddr = "192.168.1.50:1234"
        w := &mockRW{}
        if a.setupNetGate(w, req, "test") {
                t.Fatal("درخواست غیر-Loopback نباید از گیت setup شبکه رد شود")
        }
        if w.code != 403 {
                t.Fatalf("کد پاسخ گیت: %d", w.code)
        }
}

/* گیت setup/network: پس از ساخت مدیر کل → 403 */
func TestSetupNetworkGateAfterSuperAdmin(t *testing.T) {
        a, _ := newTestApp(t)
        req, _ := http.NewRequest("GET", "http://x/", nil)
        req.RemoteAddr = "127.0.0.1:5555"
        w := &mockRW{}
        if a.setupNetGate(w, req, "test") {
                t.Fatal("پس از ساخت مدیرکل، گیت setup شبکه نباید عبور دهد")
        }
        if w.code != 403 {
                t.Fatalf("کد پاسخ گیت پس از مدیرکل: %d", w.code)
        }
}

/* setupSrv — اپ سروریِ «راه‌اندازی ناتمام» (بدون هیچ کاربری) برای گیت‌های فاز setup */
func setupSrv(t *testing.T) (*App, *httptest.Server) {
        s, root := newTestStore(t)
        if err := s.seedDefaultRolePerms(); err != nil {
                t.Fatal(err)
        }
        cfg := defaultServerConfig()
        app := &App{Store: s, Root: root, shutdown: make(chan struct{}),
                ServerMode: true, Server: cfg, loginLimiter: newLoginLimiter(), apiLimiter: newAPILimiter()}
        app.logg = testLogger
        srv := httptest.NewServer(app.buildHandler())
        t.Cleanup(srv.Close)
        var port int
        fmt.Sscanf(srv.Listener.Addr().String(), "127.0.0.1:%d", &port)
        app.Port = port
        cfg.Port = port
        return app, srv
}

/* اعتبارسنجی POST /api/setup/network: پورت نامعتبر → 400؛ Listen نامعتبر → 400 */
func TestSetupNetworkApplyValidation(t *testing.T) {
        _, srv := setupSrv(t)
        /* ۱) پورت زیر ۱۰۲۴ */
        body, _ := json.Marshal(map[string]interface{}{"enabled": false, "listen": "127.0.0.1", "port": 80})
        req, _ := http.NewRequest("POST", srv.URL+"/api/setup/network", bytes.NewReader(body))
        req.Header.Set("Origin", srv.URL)
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != 400 {
                t.Fatalf("پورت ۸۰ باید ۴۰۰ بدهد: %d", resp.StatusCode)
        }

        /* ۲) Listen نامعتبر */
        body2, _ := json.Marshal(map[string]interface{}{"enabled": true, "listen": "8.8.8.8", "port": 47700})
        req2, _ := http.NewRequest("POST", srv.URL+"/api/setup/network", bytes.NewReader(body2))
        req2.Header.Set("Origin", srv.URL)
        resp2, _ := http.DefaultClient.Do(req2)
        resp2.Body.Close()
        if resp2.StatusCode != 400 {
                t.Fatalf("Listen بیرونی باید ۴۰۰ بدهد: %d", resp2.StatusCode)
        }

        /* ۳) enabled=true با Listen=127.0.0.1 → تناقض → 400 */
        body3, _ := json.Marshal(map[string]interface{}{"enabled": true, "listen": "127.0.0.1", "port": 47701})
        req3, _ := http.NewRequest("POST", srv.URL+"/api/setup/network", bytes.NewReader(body3))
        req3.Header.Set("Origin", srv.URL)
        resp3, _ := http.DefaultClient.Do(req3)
        resp3.Body.Close()
        if resp3.StatusCode != 400 {
                t.Fatalf("enabled=true با Loopback باید ۴۰۰ بدهد: %d", resp3.StatusCode)
        }
}

/* اشغال پورت واقعی: پورتِ بسته توسط listener موقت → 409 */
func TestSetupNetworkPortOccupied(t *testing.T) {
        _, srv := setupSrv(t)
        /* روی ویندوز، bind روی 0.0.0.0 با شنود 127.0.0.1 هم‌زمان ممکن است؛
           برای هم‌ارزی بین‌پلتفرمی، listener تست هم روی 0.0.0.0 می‌بندد. */
        ln, err := net.Listen("tcp", "0.0.0.0:0")
        if err != nil {
                t.Skip("نتوانستیم پورت آزاد بگیریم برای تست اشغال")
        }
        defer ln.Close()
        port := ln.Addr().(*net.TCPAddr).Port
        body, _ := json.Marshal(map[string]interface{}{"enabled": false, "listen": "127.0.0.1", "port": port})
        req, _ := http.NewRequest("POST", srv.URL+"/api/setup/network", bytes.NewReader(body))
        req.Header.Set("Origin", srv.URL)
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusConflict {
                t.Fatalf("پورت اشغال باید ۴۰۹ بدهد: %d", resp.StatusCode)
        }
}

/* serverUIURL: شبکه خاموش → Loopback؛ روشن → اولین IP خصوصی (اگر هست) */
func TestServerUIURL(t *testing.T) {
        store, root := newTestStore(t)
        _ = store
        cfg := defaultServerConfig()
        _ = saveServerConfig(root, cfg)
        u, err := serverUIURL(root)
        if err != nil {
                t.Fatal(err)
        }
        if !strings.HasPrefix(u, "http://127.0.0.1:") {
                t.Fatalf("شبکه خاموش باید Loopback باشد: %s", u)
        }
        cfg.Enabled = true
        cfg.Listen = "0.0.0.0"
        cfg.Port = 47777
        if err := saveServerConfig(root, cfg); err != nil {
                t.Fatal(err)
        }
        u2, err := serverUIURL(root)
        if err != nil {
                t.Fatal(err)
        }
        if !strings.HasSuffix(u2, ":47777/") {
                t.Fatalf("پورت در URL نیامده: %s", u2)
        }
}

/* محدودساز نرخ: Loopback معاف نیست چون allow مستقیم صدا می‌خوریم */
func TestAPIRateLimiter(t *testing.T) {
        l := newAPILimiter()
        now := time.Now()
        /* burst 60 آزاد است */
        for i := 0; i < apiRateBurst; i++ {
                if !l.allow("10.1.2.3", now) {
                        t.Fatalf("اجازهٔ %d-م نباید رد شود", i+1)
                }
        }
        if l.allow("10.1.2.3", now) {
                t.Fatal("پس از burst باید مسدود شود")
        }
        /* IP دیگر مستقل است */
        if !l.allow("10.1.2.4", now) {
                t.Fatal("IP مستقل نباید مسدود باشد")
        }
        /* با گذر زمان دوباره پر می‌شود */
        later := now.Add(30 * time.Second)
        if !l.allow("10.1.2.3", later) {
                t.Fatal("پس از ۳۰ ثانیه باید دوباره مجاز شود")
        }
}

/* ---------- ابزارهای تست ---------- */

type mockRW struct {
        code int
        buf  bytes.Buffer
        h    http.Header
}

func (m *mockRW) Header() http.Header {
        if m.h == nil {
                m.h = http.Header{}
        }
        return m.h
}
func (m *mockRW) Write(b []byte) (int, error) { return m.buf.Write(b) }
func (m *mockRW) WriteHeader(code int)        { m.code = code }
