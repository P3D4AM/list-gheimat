// servermode.go — هستهٔ اجرای سرور (Server-Only، ۳.۰)
//
// مدل اجرا:
//
//      سرویس ویندوز (SCM) → شکل استقرار استاندارد؛ چرخهٔ عمر را SCM هدایت می‌کند
//      سرور کنسولی        → اجرای مستقیم EXE (بدون پرچم یا با --server)؛ مناسب عیب‌یابی
//
// اصل امنیتی: پیش‌فرض listen=127.0.0.1 — انتشار روی شبکه فقط با «انتخاب آگاهانهٔ
// مدیر» (networkEnabled=true از Wizard/پنل) انجام می‌شود؛ API مدیریتی/قفل روی Loopback می‌ماند.
package main

import (
        "context"
        "encoding/json"
        "fmt"
        "io"
        "net"
        "net/http"
        "os"
        "os/signal"
        "path/filepath"
        "strconv"
        "strings"
        "syscall"
        "time"
)

/* ---------- پیکربندی سرور (Data/settings/server.json) ---------- */

type ServerConfig struct {
        Enabled            bool     `json:"enabled"`      /* حالت شبکه: خاموش = فقط Loopback */
        Listen             string   `json:"listen"`       /* نشانی شنود؛ 0.0.0.0 فقط با انتخاب مدیر */
        Port               int      `json:"port"`         /* پورت پیش‌فرض 47700 */
        PublicHost         string   `json:"publicHost"`   /* نام DNS داخلی برای Host Validation (اختیاری) */
        AllowedHosts       []string `json:"allowedHosts"` /* میزبان‌های مجاز اضافه (اختیاری) */
        AllowedCIDRs       []string `json:"allowedCidrs"` /* (مأموریت ۹) محدودهٔ IP مجاز کلاینت‌ها؛ خالی = فقط IPهای خصوصی */
        TrustedProxies     []string `json:"trustedProxies"`
        TLSCertFile        string   `json:"tlsCertFile"`
        TLSKeyFile         string   `json:"tlsKeyFile"`
        SessionIdleMinutes int      `json:"sessionIdleMinutes"`
        SessionMaxHours    int      `json:"sessionMaxHours"`
        SetupTokenHash     string   `json:"-"` /* فقط در DB (system_settings) نگه داشته می‌شود */
}

/*
(مأموریت ۹) تحلیل CIDRهای مجاز — خطا در بارگذاری = لیست نادیده گرفته
می‌شود (پیش‌فرض امن: فقط IP خصوصی) تا تنظیم خراب، دیوار را کامل باز نکند.
*/
/* parseAllowedCIDRStrings — رشته‌های خام CIDR (برای عملیات فایروال) */
func (c *ServerConfig) parseAllowedCIDRStrings() []string { return c.AllowedCIDRs }

func (c *ServerConfig) parseAllowedCIDRs() []*net.IPNet {
        var out []*net.IPNet
        for _, s := range c.AllowedCIDRs {
                if _, n, err := net.ParseCIDR(strings.TrimSpace(s)); err == nil {
                        out = append(out, n)
                }
        }
        return out
}

func defaultServerConfig() *ServerConfig {
        return &ServerConfig{
                Enabled:            false,
                Listen:             "127.0.0.1",
                Port:               47700,
                SessionIdleMinutes: 240,
                SessionMaxHours:    168,
        }
}

func serverConfigPath(root string) string {
        return filepath.Join(root, "settings", "server.json")
}

func loadServerConfig(root string) (*ServerConfig, error) {
        cfg := defaultServerConfig()
        b, err := os.ReadFile(serverConfigPath(root))
        if err != nil {
                return cfg, nil /* نبود فایل = پیش‌فرض (شبکه خاموش) */
        }
        if json.Unmarshal(b, cfg) != nil {
                return defaultServerConfig(), nil /* خرابی = پیش‌فرض امن */
        }
        if cfg.Port < 1024 || cfg.Port > 65535 {
                cfg.Port = 47700
        }
        if cfg.Listen == "" {
                cfg.Listen = "127.0.0.1"
        }
        if cfg.SessionIdleMinutes < 5 {
                cfg.SessionIdleMinutes = 5
        }
        if cfg.SessionMaxHours < 1 {
                cfg.SessionMaxHours = 168
        }
        serverTrustedProxies = cfg.TrustedProxies
        return cfg, nil
}

func saveServerConfig(root string, cfg *ServerConfig) error {
        b, err := json.MarshalIndent(cfg, "", "  ")
        if err != nil {
                return err
        }
        if err := os.MkdirAll(filepath.Join(root, "settings"), 0o755); err != nil {
                return err
        }
        return os.WriteFile(serverConfigPath(root), append(b, '\n'), 0o600)
}

func (c *ServerConfig) TLSEnabled() bool {
        return c.Enabled && c.TLSCertFile != "" && c.TLSKeyFile != ""
}

func (c *ServerConfig) sessionMaxHours() int {
        if c.SessionMaxHours > 0 {
                return c.SessionMaxHours
        }
        return 168
}

/* bindAddr: نشانی واقعی شنود — حالت غیرفعال همیشه Loopback */
func (c *ServerConfig) bindAddr() string {
        listen := c.Listen
        if !c.Enabled {
                listen = "127.0.0.1"
        }
        return net.JoinHostPort(listen, strconv.Itoa(c.Port))
}

/*
findFreePort — اولین پورت قابل‌شنود از start به بعد. برای حالتی که پورت
تنظیم‌شده اشغال یا در محدودهٔ رزروشدهٔ ویندوز است. فقط شنود را می‌آزماید
و بلافاصله می‌بندد؛ رقابت کوتاه تا Listen واقعی پذیرفته می‌شود.
*/
func findFreePort(host string, start, tries int) (int, error) {
        if tries < 1 {
                tries = 1
        }
        for i := 0; i < tries; i++ {
                p := start + i
                if p < 1024 || p > 65535 {
                        continue
                }
                ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
                if err == nil {
                        _ = ln.Close()
                        return p, nil
                }
        }
        return 0, fmt.Errorf("هیچ پورت آزاد در بازهٔ %d–%d پیدا نشد", start, start+tries-1)
}

/* persistServerPort — ثبت پورت جایگزین در settings/server.json تا اجرای
   بعدی، سرویس و UI همه روی همین پورت باشند. */
func persistServerPort(root string, port int) error {
        cfg, err := loadServerConfig(root)
        if err != nil {
                return err
        }
        if cfg.Port == port {
                return nil
        }
        cfg.Port = port
        return saveServerConfig(root, cfg)
}

/*
clientAllowed — (مأموریت ۹) دیوار واقعیِ شبکهٔ محلی، بر مبنای IP کلاینت (نه Host Header):

  - شبکه خاموش → همه‌چیز از Loopback است (شنود فقط 127.0.0.1)
  - شبکه روشن + AllowedCIDRs خالی → فقط Loopback + محدوده‌های خصوصی
    (RFC1918 برای IPv4 و ULA fc00::/7 برای IPv6)
  - شبکه روشن + AllowedCIDRs تنظیم → فقط Loopback + همان CIDRها
  - IP عمومی/اینترنت هرگز پذیرفته نمی‌شود؛ «داخلی بودن» فقط از IP می‌آید.
*/
func (a *App) clientAllowed(r *http.Request) bool {
        if !a.ServerMode || a.Server == nil {
                return true
        }
        cfg := a.Server
        if !cfg.Enabled || cfg.Listen == "127.0.0.1" || cfg.Listen == "localhost" {
                return true /* شنود فقط Loopback است */
        }
        ipStr, _ := clientMeta(r)
        ip := net.ParseIP(ipStr)
        if ip == nil {
                return false
        }
        if ip.IsLoopback() {
                return true
        }
        if nets := cfg.parseAllowedCIDRs(); len(nets) > 0 {
                for _, n := range nets {
                        if n.Contains(ip) {
                                return true
                        }
                }
                return false
        }
        /* پیش‌فرض امن: فقط محدوده‌های خصوصی (RFC1918 + IPv6 ULA) */
        return ip.IsPrivate()
}

/* ---------- اجرای حالت سرور ---------- */

/*
requestExit — بستن امن a.shutdown فقط یک‌بار (مأموریت ۸.۱).

        سه منبع خاموشی (سیگنال، خطای Listener، API shutdown) همه از این گذرگاه
        می‌گذرند؛ «close دوبارهٔ channel» که تا اینجا می‌توانست پانیک بدهد غیرممکن
        می‌شود. exitOnce در App تعریف شده است.
*/
func (a *App) requestExit() {
        a.exitOnce.Do(func() { close(a.shutdown) })
}

/* مدت انتظار برای پایان درخواست‌های در حال اجرا هنگام خاموشی (مأموریت ۸.۱) */
const serverShutdownGrace = 15 * time.Second

func runServer(app *App, root string, portFlag int) int {
        /* (مأموریت ۸) اگر زیر Windows Service Control Manager اجرا شده‌ایم،
           چرخهٔ عمر را SCM هدایت می‌کند (Start/Stop/Shutdown). */
        if isWindowsService() {
                return runAsWindowsService(app, root, portFlag)
        }
        return runServerCore(app, root, portFlag, nil)
}

/*
runServerCore — هستهٔ اجرای سرور (هم حالت عادی، هم زیر سرویس ویندوز).

extraStop: در حالت سرویس، کانال «درخواست Stop از SCM» است؛ در حالت عادی nil.

(مأموریت GUI ۲.۳) حالت Server-GUI: پس از آماده‌شدن Listener، ترِی ویندوز
فعال می‌شود (باز کردن داشبورد / خروج از سرور) و مرورگر خودکار روی
آدرس سرور باز می‌شود (مگر با --autostarted/--no-browser)؛ در اولین اجرا
(راه‌اندازی ناتمام) همان صفحهٔ Wizard بالا می‌آید.

اصلاحات مأموریت ۳.۵ و ۸.۱:
  - قفل انحصاری Data (acquireDataGuard) — دومین سرور روی همان Data، حتی با
    پورت متفاوت، رد می‌شود. قفل با مرگ فرایند خودکار آزاد می‌شود (بازیابی
    پس از Crash بدون نیاز به پاک‌سازی دستی).
  - خطای Serve → خروج واقعی فرایند (نه انتظار بی‌پایان روی سیگنال).
  - سیگنال، API Shutdown و خطای Listener هر سه → خاموشی تمیز یکسان.
  - دیتابیس فقط پس از پایان درخواست‌های در حال اجرا بسته می‌شود.
  - فایل قفل فقط توسط فرایند مالکش حذف می‌شود.
  - Session Janitor با بسته‌شدن a.shutdown متوقف می‌شود.
*/
func runServerCore(app *App, root string, portFlag int, extraStop <-chan struct{}) int {
        return runServerCoreReady(app, root, portFlag, extraStop, nil)
}

/*
runServerCoreReady — مانند runServerCore، با این تفاوت که پس از آماده‌شدن
Listener (و نوشتن فایل قفل) روی ready سیگنال می‌دهد. برای --open-ui لازم
است: سرور باید در همان فرایند بالا بیاید و مرورگر فقط بعد از آماده‌شدن
باز شود؛ فرایند --open-ui سپس تا خاموشی سرور زنده می‌ماند.
*/
func runServerCoreReady(app *App, root string, portFlag int, extraStop <-chan struct{}, ready chan<- struct{}) int {
	activeRestore, err := findActiveRestoreJournal(root)
	if err != nil {
		writeStartupError(root, "Journal بازیابی نیمه‌تمام قابل خواندن نیست:\n"+err.Error())
		return 3
	}
	if activeRestore != nil && activeRestore.State != restoreStateStartingService && activeRestore.State != restoreStateWaitingHealth {
		writeStartupError(root, "عملیات بازیابی نیمه‌تمام شناسایی شد. موتور تا پایان بازیابی ایمن روی این Data شروع نشد.\nJournal: "+restoreJournalPath(root, activeRestore.ID))
		return 3
	}

        cfg, err := loadServerConfig(root)
        if err != nil {
                fatalStartup(err)
        }
        app.ServerMode = true
        app.Server = cfg
        app.loginLimiter = newLoginLimiter()
        app.apiLimiter = newAPILimiter()
        if portFlag > 0 {
                cfg.Port = portFlag
        }

        /* (مأموریت ۳.۵) قفل انحصاری Data — پیش از هر بازکردن دیتابیس.
           (مأموریت GUI) فرزندِ بازاجرای سرور تا آزادشدن قفل والد صبر می‌کند
           (بازیافت PID ممکن بود انتظارِ روی PID والد را گمراه کند). */
        var guard *os.File
        if restartChildMode {
                guard, err = acquireDataGuardWait(root, 30*time.Second)
        } else {
                guard, err = acquireDataGuard(root)
        }
        if err != nil {
                writeStartupError(root, "یک سرور/موتور دیگر روی همین پوشهٔ Data فعال است.\n"+
                        "اجرای هم‌زمان دو نمونه روی یک Data مجاز نیست؛ اگر فکر می‌کنید خطاست،\n"+
                        "پس از بسته‌شدن کامل نمونهٔ قبلی دوباره تلاش کنید.")
                fmt.Fprintln(os.Stderr, "قفل Data گرفته نشد:", err)
                return 3
        }
        defer releaseDataGuard(guard)

        store, err := openStore(root, app.logg)
        if err != nil {
                writeStartupError(root, "پایگاه دادهٔ سرور باز نمی‌شود:\n"+err.Error())
                return 2
        }
        app.Store = store

        if err := store.seedDefaultRolePerms(); err != nil {
                app.Logf("خطای مجوزهای پیش‌فرض نقش‌ها: %v", err)
        }

        ln, err := net.Listen("tcp", cfg.bindAddr())
        if err != nil {
                store.Close()
                /* (۳.۱.۱) به‌جای خروج فوری، کد قابل‌تمایز برگردان تا --open-ui
                   بتواند پورت دیگری بیازماید یا پیام دقیق به کاربر بدهد. */
                writeStartupError(root, fmt.Sprintf("شنود روی %s ناموفق:\n%v\n\n"+
                        "ممکن است این پورت در استفادهٔ برنامهٔ دیگری یا در محدودهٔ رزروشدهٔ ویندوز باشد.\n"+
                        "پورت دیگری انتخاب کنید (نصاب یا «مدیریت ← سرور و شبکه»).", cfg.bindAddr(), err))
                app.Logf("شنود روی %s ناموفق: %v", cfg.bindAddr(), err)
                return 4
        }
        app.Port = cfg.Port
        /* (مأموریت GUI ۲.۱) تصویر لحظهٔ اتصال Listener — مرجع restartNeeded */
        app.boundEnabled, app.boundListen, app.boundPort = cfg.Enabled, cfg.Listen, cfg.Port
        app.boundTLSCert, app.boundTLSKey = cfg.TLSCertFile, cfg.TLSKeyFile
        app.token = newToken()
        lock := LockInfo{
                Port: app.Port, PID: os.Getpid(),
                Started: time.Now().Format(time.RFC3339), Token: app.token,
        }
        if err := writeLock(root, lock); err != nil {
                store.Close()
                return 3
        }
        /* (۳.۱.۱) سیگنال آماده‌بودن برای --open-ui — فقط پس از Listener و قفل */
        if ready != nil {
                close(ready)
        }

        /* (مأموریت ۸.۲) سقف‌های HTTP — درخواست‌های طولانی و بدنه‌های بی‌پایان
           نباید منابع سرور را قفل کنند. ReadTimeout بزرگ‌تر است چون آپلود
           عکس در PUT state زمان می‌برد؛ بدنه در هندلرها با LimitReader سقف دارد. */
        srv := &http.Server{
                Handler:           app.buildHandler(),
                ReadTimeout:       10 * time.Minute,
                ReadHeaderTimeout: 20 * time.Second,
                WriteTimeout:      15 * time.Minute,
                IdleTimeout:       2 * time.Minute,
                MaxHeaderBytes:    32 * 1024,
        }
        mode := "Loopback"
        if cfg.Enabled && cfg.Listen != "127.0.0.1" && cfg.Listen != "localhost" {
                mode = "Network"
        }
        app.Logf("== VISTORA Server %s | data=%s | listen=%s (%s) | tls=%v",
                EngineVersion, root, cfg.bindAddr(), mode, cfg.TLSEnabled())
        fmt.Printf("READY {\"port\":%d,\"mode\":\"server\",\"tls\":%v}\n", app.Port, cfg.TLSEnabled())

        /* پاک‌سازی دوره‌ای نشست‌های منقضی + بازبینی Idle (بخش ۴.۴) */
        go app.sessionJanitor()

        /* (مأموریت 2.1.0 فاز ۴) زمان‌بند ارسال WhatsApp — با خاموشی تمیز متوقف می‌شود */
        app.startWhatsAppScheduler(app.logg)

        serveErr := make(chan error, 1)
        go func() {
                var err error
                if cfg.TLSEnabled() {
                        err = srv.ServeTLS(ln, cfg.TLSCertFile, cfg.TLSKeyFile)
                } else {
                        err = srv.Serve(ln)
                }
                if err != nil && err != http.ErrServerClosed {
                        serveErr <- err
                }
                /* ErrServerClosed = خاموشی عادی خودمان؛ بدون خطا */
                close(serveErr)
        }()

        /* مسیرهای خاموشی: سیگنال، API shutdown (a.shutdown)، Stop سرویس (extraStop)،
           یا خطای واقعی Listener. فقط یک‌بار و از یک گذرگاه. */
        sigCh := make(chan os.Signal, 1)
        signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
        defer signal.Stop(sigCh)

        exitCode := 0
        select {
        case <-sigCh:
                app.Logf("سیگنال خروج دریافت شد — خاموشی تمیز سرور")
        case <-app.shutdown:
                if app.shutdownRequested() {
                        app.Logf("خاموشی درخواست‌شده (API/توکن) — خاموشی تمیز سرور")
                } else {
                        app.Logf("خطای داخلی سرور — خروج")
                        exitCode = 1
                }
        case <-extraStop:
                app.Logf("درخواست Stop سرویس ویندوز — خاموشی تمیز سرور")
        case err := <-serveErr:
                if err != nil {
                        app.Logf("خطای سرور: %v", err)
                        exitCode = 1
                }
        }

        /* خاموشی Graceful: درخواست‌های در حال اجرا فرصت تمام‌شدن دارند؛
           دیتابیس پیش از پایان آن‌ها بسته نمی‌شود (مأموریت ۸.۱). */
        ctx, cancel := context.WithTimeout(context.Background(), serverShutdownGrace)
        defer cancel()
        if err := srv.Shutdown(ctx); err != nil {
                app.Logf("هشدار: مهلت خاموشی تمام شد؛ درخواست‌های باقی‌مانده قطع شدند (%v)", err)
        }
        if err := store.Close(); err != nil {
                app.Logf("هشدار: بستن دیتابیس: %v", err)
        }
        /* فایل قفل فقط مال خود این نمونه است */
        if err := os.Remove(filepath.Join(root, LockName)); err != nil && !os.IsNotExist(err) {
                app.Logf("هشدار: حذف فایل قفل: %v", err)
        }
        /* منتظر گوروتین Serve بمان تا listener واقعاً آزاد شود */
        <-serveErr

        /* (مأموریت GUI ۲.۳) درخواست Restart از UI: نمونهٔ جدید با همان
           تنظیمات (یا مسیر Data تازه از Wizard) بالا آمده است؛ کد خروج 0 */
        if wanted, newRoot := restartPending(); wanted {
                clearRestart()
                app.Logf("راه‌اندازی مجدد سرور (درخواست UI)%s", map[bool]string{true: " — مسیر داده: " + newRoot, false: ""}[newRoot != ""])
        }
        app.Logf("سرور بسته شد (کد %d).", exitCode)
        return exitCode
}

/* startServerTray — حذف‌شده در ۳.۰ (معماری Server-Only؛ سرویس/کنسول جایگزین ترِی است) */

func (a *App) sessionJanitor() {
        tick := time.NewTicker(10 * time.Minute)
        defer tick.Stop()
        for {
                select {
                case <-a.shutdown:
                        return
                case <-tick.C:
                        /* نشست‌های منقضی/باطل → حذف فیزیکی (نگه‌داشتن گزارش فعالیت جدا است) */
                        _, _ = a.Store.db.Exec("DELETE FROM sessions WHERE revoked_at IS NOT NULL OR expires_at < ?",
                                time.Now().UTC().Format(time.RFC3339))
                        /* Idle Timeout: نشست بی‌کار > sessionIdleMinutes */
                        idleLimit := time.Now().UTC().Add(-time.Duration(a.Server.SessionIdleMinutes) * time.Minute).
                                Format(time.RFC3339)
                        _, _ = a.Store.db.Exec("UPDATE sessions SET revoked_at=? WHERE revoked_at IS NULL AND last_seen_at < ?",
                                time.Now().UTC().Format(time.RFC3339), idleLimit)
                }
        }
}

/* ---------- راه‌اندازی اولیه: مدیر کل با توکن یک‌بارمصرف (بخش ۴.۲) ---------- */

/*
CLI: --setup-server → اگر هنوز SuperAdmin وجود ندارد، توکن تولید و چاپ می‌شود.

        توکن خام فقط یک‌بار در کنسول/فایل نمایش می‌یابد؛ در DB فقط Hash آن می‌ماند.
*/
func cliSetupServer(root string, lg interface{ Printf(string, ...interface{}) }) int {
        store, err := openStore(root, nil)
        if err != nil {
                fmt.Fprintln(os.Stderr, "بازکردن دیتابیس ناموفق:", err)
                return 1
        }
        defer store.Close()
        n, err := store.countActiveSuperAdmins()
        if err != nil {
                fmt.Fprintln(os.Stderr, "خطای دیتابیس:", err)
                return 1
        }
        if n > 0 {
                fmt.Println("مدیر کل از قبل وجود دارد؛ ایجاد مجدد ممکن نیست.")
                return 1
        }
        raw, hash := newSessionToken()
        if err := store.SetSystemSetting("setup_token_hash", hash); err != nil {
                fmt.Fprintln(os.Stderr, "ثبت توکن ناموفق:", err)
                return 1
        }
        /* فایل با دسترسی مالک — راه تحویل دوم برای مدیر سرور */
        tokenFile := filepath.Join(root, "settings", "setup-token.txt")
        _ = os.WriteFile(tokenFile, []byte("توکن راه‌اندازی (یک‌بارمصرف):\n"+raw+
                "\nپس از ساخت مدیر کل این فایل و توکن باطل می‌شوند.\n"), 0o600)
        fmt.Println("════════ راه‌اندازی سرور VISTORA ════════")
        fmt.Println()
        fmt.Println("۱) سرور را اجرا کنید:  VISTORA --server")
        fmt.Println("۲) در همان سرور/کلاینت آدرس زیر را باز کنید و توکن را وارد کنید:")
        fmt.Println()
        fmt.Println("    http://<آدرس-سرور>:" + strconv.Itoa(47700) + "/setup")
        fmt.Println()
        fmt.Println("توکن راه‌اندازی (فقط همین یک‌بار نمایش داده می‌شود):")
        fmt.Println()
        fmt.Println("    " + raw)
        fmt.Println()
        fmt.Println("این توکن فقط برای ساخت «اولین مدیر کل» است و پس از استفاده باطل می‌شود.")
        fmt.Println("(نسخه‌ای از آن در settings/setup-token.txt هم هست — بعد از راه‌اندازی حذف/باطل می‌شود.)")
        return 0
}

func (a *App) setupPending() bool {
        v, ok, _ := a.Store.GetSystemSetting("setup_token_hash")
        return ok && v != ""
}

/* صفحهٔ Setup (محدود و یک‌بارمصرف) — فقط با توکن معتبر و فقط تا وقتی مدیر کلی نیست */
func (a *App) handleSetupPage(w http.ResponseWriter, r *http.Request) {
        n, _ := a.Store.countActiveSuperAdmins()
        if n > 0 {
                http.Redirect(w, r, "/", http.StatusFound)
                return
        }
        if !a.setupPending() {
                /* بدون توکن راه‌اندازی → نصب سرور ناقص است */
                w.Header().Set("Content-Type", "text/html; charset=utf-8")
                w.WriteHeader(http.StatusServiceUnavailable)
                _, _ = w.Write([]byte(setupMissingHTML))
                return
        }
        w.Header().Set("Content-Type", "text/html; charset=utf-8")
        _, _ = w.Write([]byte(setupHTML))
}

func (a *App) handleSetupCreate(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        ip, _ := clientMeta(r)
        if n, _ := a.Store.countActiveSuperAdmins(); n > 0 {
                a.Store.audit("", "", "setup.attempt", "server", "", ip, "rejected", "مدیر کل از قبل موجود است")
                writeErr(w, http.StatusForbidden, "مدیر کل از قبل ایجاد شده است.")
                return
        }
        body, _ := readBody(r, 8192)
        var p struct {
                Token       string `json:"token"`
                Username    string `json:"username"`
                DisplayName string `json:"displayName"`
                Password    string `json:"password"`
        }
        if json.Unmarshal(body, &p) != nil {
                writeErr(w, 400, "درخواست نامعتبر")
                return
        }
        if len(p.Password) < pwMinLen {
                writeErr(w, 400, fmt.Sprintf("رمز عبور باید حداقل %d کاراکتر باشد.", pwMinLen))
                return
        }
        username := sanitizeUsername(p.Username)
        if username == "" {
                writeErr(w, 400, "نام کاربری معتبر لازم است (حروف/رقم/نقطه/خط تیره).")
                return
        }
        hash, err := hashPasswordArgon2id(p.Password)
        if err != nil {
                writeErr(w, 500, "خطا در پردازش رمز")
                return
        }
        now := time.Now().UTC().Format(time.RFC3339)
        uid := newID()
        /* (مأموریت ۴) کل فرایند در «یک تراکنش»:
           ۱) مصرف توکن = UPDATE شرطی روی مقدار فعلی (اتمیک؛ دو درخواست هم‌زمان
                      با یک توکن → فقط یکی RowsAffected=1 می‌گیرد، دیگری 403 می‌شود)
                   ۲) نبود مدیر کل = INSERT شرطی (اتمیک؛ دو درخواست هم‌زمان با نام‌های
                      متفاوت → فقط یکی موفق می‌شود)
                   ۳) شکست هر مرحله → Rollback کامل؛ توکن مصرف‌نشده می‌ماند.
                   مصرف توکن فقط با Commit موفق قطعی است. */
        tx, err := a.Store.db.Begin()
        if err != nil {
                writeErr(w, 500, "خطای دیتابیس")
                return
        }
        defer func() { _ = tx.Rollback() }()
        /* توکن یک‌بارمصرف — مقایسهٔ Hash با مصرف اتمیک در همان تراکنش */
        want, ok, _ := a.Store.GetSystemSetting("setup_token_hash")
        if !ok || want == "" {
                a.Store.audit("", "", "setup.attempt", "server", "", ip, "failed", "توکن راه‌اندازی موجود نیست")
                writeErr(w, http.StatusForbidden, "توکن راه‌اندازی نامعتبر است.")
                return
        }
        if tokenHashOf(strings.TrimSpace(p.Token)) != want {
                a.Store.audit("", username, "setup.attempt", "server", "", ip, "failed", "توکن نامعتبر")
                time.Sleep(1500 * time.Millisecond)
                writeErr(w, http.StatusForbidden, "توکن راه‌اندازی نامعتبر است.")
                return
        }
        res, err := tx.Exec(`UPDATE system_settings SET value='' WHERE key='setup_token_hash' AND value=?`, want)
        if err != nil {
                writeErr(w, 500, "خطای دیتابیس")
                return
        }
        if n, _ := res.RowsAffected(); n != 1 {
                /* توکن همین حالا در درخواست هم‌زمان دیگری مصرف شد */
                a.Store.audit("", username, "setup.attempt", "server", "", ip, "failed", "توکن هم‌زمان مصرف شد")
                writeErr(w, http.StatusForbidden, "توکن راه‌اندازی نامعتبر است.")
                return
        }
        /* (2.1.0 فاز ۳) اگر نقش «مدیر کل» قبلاً حذف شده باشد (حذف ماندگار)،
           همین‌جا و داخل همان تراکنش بازسازی می‌شود تا ساخت اولین مدیر کل
           همیشه ممکن بماند؛ tombstone هم پاک می‌شود تا seed دوباره فعال شود. */
        if _, err := tx.Exec(`INSERT INTO roles(id,name,is_system,description,created_at)
                VALUES(?,?,1,?,?)
                ON CONFLICT(id) DO NOTHING`,
                roleSuperAdmin, "مدیر کل", "همهٔ اختیارات سیستم؛ فقط با اختیار مدیر کل قابل اعطا",
                now); err != nil {
                a.Store.audit("", username, "setup.superadmin", "user", "", ip, "failed", "ensure role: "+err.Error())
                writeErr(w, 500, "بازسازی نقش مدیر کل ناموفق")
                return
        }
        if _, err := tx.Exec(`DELETE FROM system_settings WHERE key=?`, "role_deleted:"+roleSuperAdmin); err != nil {
                a.Store.audit("", username, "setup.superadmin", "user", "", ip, "failed", "tombstone: "+err.Error())
                writeErr(w, 500, "خطای دیتابیس")
                return
        }
        /* فقط وقتی هیچ مدیر کل فعالی نیست؛ شرط داخل خود INSERT → ضد Race */
        ins, err := tx.Exec(`INSERT INTO users(id,username,display_name,password_hash,role_id,
                is_active,must_change_password,created_at,updated_at,created_by)
                SELECT ?,?,?,?,? ,1,0,?,?,'setup'
                WHERE NOT EXISTS (SELECT 1 FROM users WHERE role_id=? AND is_active=1)`,
                uid, username, p.DisplayName, hash, roleSuperAdmin, now, now, roleSuperAdmin)
        if err != nil {
                a.Store.audit("", username, "setup.superadmin", "user", "", ip, "failed", err.Error())
                writeErr(w, 400, "ایجاد حساب ناموفق (نام کاربری تکراری؟)")
                return
        }
        if n, _ := ins.RowsAffected(); n != 1 {
                a.Store.audit("", username, "setup.superadmin", "user", "", ip, "failed",
                        "مدیر کل دیگری هم‌زمان ایجاد شد")
                writeErr(w, http.StatusConflict, "مدیر کل از قبل ایجاد شده است.")
                return
        }
        if err := tx.Commit(); err != nil {
                a.Store.audit("", username, "setup.superadmin", "user", "", ip, "failed", "commit: "+err.Error())
                writeErr(w, 500, "ثبت نهایی ناموفق؛ دوباره تلاش کنید")
                return
        }
        /* فایل کمکی توکن بعد از Commit حذف می‌شود؛ خطای حذف توکنِ مصرف‌شده را
           «معتبر دوباره» نمی‌کند (مصرف در DB قطعی شده است) — فقط ثبت لاگ. */
        if rerr := os.Remove(filepath.Join(a.Root, "settings", "setup-token.txt")); rerr != nil && !os.IsNotExist(rerr) {
                a.Logf("هشدار: حذف فایل کمکی توکن ناموفق (توکن در DB باطل شده است): %v", rerr)
        }
        a.Store.audit(uid, username, "setup.superadmin", "user", uid, ip, "ok", "اولین مدیر کل ایجاد شد")
        a.Logf("اولین مدیر کل ساخته شد: %s", username)
        writeJSON(w, 200, map[string]interface{}{"ok": true, "username": username})
}

/* ---------- ابزارهای مشترک ---------- */

func sanitizeUsername(s string) string {
        s = trimSpaces(s)
        out := []rune{}
        for _, r := range s {
                switch {
                case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_',
                        r >= 'ا' && r <= 'ی':
                        out = append(out, r)
                }
        }
        if len(out) == 0 || len(out) > 40 {
                return ""
        }
        return string(out)
}

func trimSpaces(s string) string {
        for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
                s = s[1:]
        }
        for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
                s = s[:len(s)-1]
        }
        return s
}

func readBody(r *http.Request, limit int64) ([]byte, error) {
        return io.ReadAll(io.LimitReader(r.Body, limit))
}

func (s *Store) touchSession(sid string) error {
        _, err := s.db.Exec("UPDATE sessions SET last_seen_at=? WHERE id=?",
                time.Now().UTC().Format(time.RFC3339), sid)
        return err
}

func (l *loginLimiter) failsOf(key string) int {
        l.mu.Lock()
        defer l.mu.Unlock()
        if at, ok := l.byIP[key]; ok {
                return at.Fails
        }
        return 0
}

func (s *Store) GetSystemSetting(key string) (string, bool, error) {
        var v string
        err := s.db.QueryRow("SELECT value FROM system_settings WHERE key=?", key).Scan(&v)
        if err != nil {
                if err.Error() == "sql: no rows" {
                        return "", false, nil
                }
                return "", false, err
        }
        return v, true, nil
}

func (s *Store) SetSystemSetting(key, value string) error {
        _, err := s.db.Exec("INSERT INTO system_settings(key,value) VALUES(?,?) "+
                "ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
        return err
}
