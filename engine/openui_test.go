package main

// openui_test.go — (۳.۰.۱) تست‌های راه‌اندازی مطمئن --open-ui
//
// ریشه‌های باگ «نصب شد ولی اجرا نمی‌شود»:
//   ۱) میان‌بر بلافاصله پس از Start سرویس مرورگر را باز می‌کرد و مرورگر
//      صفحهٔ «اتصال برقرار نشد» می‌داد (بدون انتظار برای Listener).
//   ۲) ImagePath سرویس به Helper موقت نصاب ({tmp}) اشاره می‌کرد که پس از
//      پایان نصب حذف می‌شود؛ سرویس پس از ریبوت بالا نمی‌آمد.
//   ۳) وقتی سرویس نصب نبود (UAC لغو شده) هیچ پیامی به کاربر نشان داده
//      نمی‌شد و فقط مرورگرِ خطا باز می‌شد.

import (
        "fmt"
        "net"
        "net/http"
        "net/http/httptest"
        "os"
        "path/filepath"
        "strings"
        "testing"
        "time"
)

func TestServiceBinaryForRoot(t *testing.T) {
        base := t.TempDir()
        appDir := filepath.Join(base, "VISTORA")
        if err := os.MkdirAll(appDir, 0o755); err != nil {
                t.Fatal(err)
        }
        exePath := filepath.Join(appDir, "VISTORA.exe")
        if err := os.WriteFile(exePath, []byte("MZ"), 0o755); err != nil {
                t.Fatal(err)
        }
        root := filepath.Join(base, "Data")

        got := serviceBinaryForRoot(root)
        if got != exePath {
                t.Fatalf("serviceBinaryForRoot = %q, want %q", got, exePath)
        }

        /* چیدمان رسمی نیست → خالی (فراخواننده به os.Executable برمی‌گردد).
           ریشهٔ Data بیرون از هر {app} با EXE. */
        empty := filepath.Join(t.TempDir(), "Data")
        if got := serviceBinaryForRoot(empty); got != "" {
                t.Fatalf("expected empty for non-installer layout, got %q", got)
        }
        /* ریشهٔ تهی/نسبی → خالی */
        if got := serviceBinaryForRoot(""); got != "" {
                t.Fatalf("expected empty for empty root, got %q", got)
        }
}

func TestServerHealthy(t *testing.T) {
        ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                if r.URL.Path == "/api/health" {
                        w.WriteHeader(http.StatusOK)
                        return
                }
                w.WriteHeader(http.StatusNotFound)
        }))
        defer ok.Close()

        if !serverHealthy(ok.URL + "/") {
                t.Fatal("healthy server must report true")
        }
        if !waitServerHealthy(ok.URL, 2*time.Second) {
                t.Fatal("waitServerHealthy must succeed on a healthy server")
        }

        bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                w.WriteHeader(http.StatusInternalServerError)
        }))
        defer bad.Close()
        if serverHealthy(bad.URL) {
                t.Fatal("500 must not be healthy")
        }

        /* پورت بسته → سریع false */
        if serverHealthy("http://127.0.0.1:1/") {
                t.Fatal("closed port must not be healthy")
        }
}

func TestOpenUIFailureMessage(t *testing.T) {
        root := t.TempDir()
        msg := openUIFailureMessage(root)
        for _, want := range []string{"VISTORA", "Run as administrator", "Windows Service"} {
                if !strings.Contains(msg, want) {
                        t.Fatalf("message missing %q:\n%s", want, msg)
                }
        }
        /* خطای تازهٔ راه‌اندازی باید در پیام بیاید */
        errFile := filepath.Join(root, "STARTUP-ERROR.txt")
        if err := os.WriteFile(errFile, []byte("VISTORA Engine 3.0.1\n\nbind: address already in use\n"), 0o644); err != nil {
                t.Fatal(err)
        }
        if msg := openUIFailureMessage(root); !strings.Contains(msg, "address already in use") {
                t.Fatalf("message must include startup error detail:\n%s", msg)
        }
}

/*
(۳.۱.۱) --open-ui باید سرور را در همین فرایند بالا بیاورد: سیگنال ready

        فقط پس از آماده‌شدن Listener می‌آید و GET /api/health جواب می‌دهد.
*/
func TestRunServerCoreReadySignalsAfterListen(t *testing.T) {
        root := t.TempDir()
        if err := ensureDataDirs(root); err != nil {
                t.Fatal(err)
        }
        port := freeLoopbackPort(t)
        cfg := defaultServerConfig()
        cfg.Port = port
        if err := saveServerConfig(root, cfg); err != nil {
                t.Fatal(err)
        }
        app := &App{Root: root, shutdown: make(chan struct{}), startedAt: time.Now()}
        app.logg = testLogger
        ready := make(chan struct{})
        exit := make(chan int, 1)
        go func() { exit <- runServerCoreReady(app, root, 0, nil, ready) }()

        select {
        case <-ready:
        case <-time.After(15 * time.Second):
                t.Fatal("ready signal not received")
        }
        resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
        if err != nil {
                t.Fatalf("health after ready: %v", err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                t.Fatalf("health status = %d", resp.StatusCode)
        }
        app.markShutdownRequested()
        app.requestExit()
        select {
        case code := <-exit:
                if code != 0 {
                        t.Fatalf("clean shutdown code = %d", code)
                }
        case <-time.After(15 * time.Second):
                t.Fatal("server did not exit after shutdown request")
        }
}

/*
(۳.۱.۱) پورت اشغال‌شده نباید باعث os.Exit/قطع فرایند شود؛ کد ۴ برمی‌گردد

        تا --open-ui بتواند پورت دیگری بیازماید.
*/
func TestRunServerCoreBindFailureReturnsCode(t *testing.T) {
        ln, err := net.Listen("tcp", "127.0.0.1:0")
        if err != nil {
                t.Fatal(err)
        }
        defer ln.Close()
        port := ln.Addr().(*net.TCPAddr).Port

        root := t.TempDir()
        if err := ensureDataDirs(root); err != nil {
                t.Fatal(err)
        }
        cfg := defaultServerConfig()
        cfg.Port = port
        if err := saveServerConfig(root, cfg); err != nil {
                t.Fatal(err)
        }
        app := &App{Root: root, shutdown: make(chan struct{}), startedAt: time.Now()}
        app.logg = testLogger
        if code := runServerCoreReady(app, root, 0, nil, nil); code != 4 {
                t.Fatalf("bind failure code = %d, want 4", code)
        }
        b, err := os.ReadFile(filepath.Join(root, "STARTUP-ERROR.txt"))
        if err != nil {
                t.Fatal(err)
        }
        if !strings.Contains(string(b), "شنود") {
                t.Fatalf("startup error not written:\n%s", b)
        }
}

/* (۳.۱.۱) findFreePort باید پورت اشغال‌شده را رد کند و بعدی را برگرداند. */
func TestFindFreePortSkipsBusyPort(t *testing.T) {
        ln, err := net.Listen("tcp", "127.0.0.1:0")
        if err != nil {
                t.Fatal(err)
        }
        defer ln.Close()
        busy := ln.Addr().(*net.TCPAddr).Port
        got, err := findFreePort("127.0.0.1", busy, 5)
        if err != nil {
                t.Fatal(err)
        }
        if got <= busy || got >= busy+5 {
                t.Fatalf("findFreePort = %d, busy = %d", got, busy)
        }
}

/* (۳.۱.۱) پورت جایگزین باید در settings/server.json ثبت شود. */
func TestPersistServerPort(t *testing.T) {
        root := t.TempDir()
        if err := ensureDataDirs(root); err != nil {
                t.Fatal(err)
        }
        if err := saveServerConfig(root, defaultServerConfig()); err != nil {
                t.Fatal(err)
        }
        if err := persistServerPort(root, 47701); err != nil {
                t.Fatal(err)
        }
        cfg, err := loadServerConfig(root)
        if err != nil {
                t.Fatal(err)
        }
        if cfg.Port != 47701 {
                t.Fatalf("persisted port = %d", cfg.Port)
        }
}

func freeLoopbackPort(t *testing.T) int {
        t.Helper()
        ln, err := net.Listen("tcp", "127.0.0.1:0")
        if err != nil {
                t.Fatal(err)
        }
        port := ln.Addr().(*net.TCPAddr).Port
        _ = ln.Close()
        return port
}
