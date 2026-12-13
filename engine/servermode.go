// servermode.go — حالت اجرای Server / Network (بخش ۳ مأموریت)
//
// سه حالت عملیاتی:
//
//      Portable   → Data کنار EXE، بدون شبکه، بدون ورود (رفتار همیشگی)
//      Installer  → همان موتور با --data صریح + install.marker
//      Server     → اجرای Headless بدون ترِی/مرورگر؛ شنود روی آدرس قابل تنظیم؛
//                   ورود اجباری همهٔ کاربران؛ SQLite فقط روی دیسک محلی سرور.
//
// اصل امنیتی: پیش‌فرض listen=127.0.0.1 — انتشار روی شبکه فقط با «انتخاب آگاهانهٔ
// مدیر کل» (networkEnabled=true) انجام می‌شود؛ API مدیریتی/قفل روی Loopback می‌ماند.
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
        TrustedProxies     []string `json:"trustedProxies"`
        TLSCertFile        string   `json:"tlsCertFile"`
        TLSKeyFile         string   `json:"tlsKeyFile"`
        SessionIdleMinutes int      `json:"sessionIdleMinutes"`
        SessionMaxHours    int      `json:"sessionMaxHours"`
        SetupTokenHash     string   `json:"-"` /* فقط در DB (system_settings) نگه داشته می‌شود */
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

/* ---------- اجرای حالت سرور ---------- */

func runServer(app *App, root string, portFlag int) int {
        cfg, err := loadServerConfig(root)
        if err != nil {
                fatalStartup(err)
        }
        app.ServerMode = true
        app.Server = cfg
        app.loginLimiter = newLoginLimiter()
        if portFlag > 0 {
                cfg.Port = portFlag
        }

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
                fatalStartup(fmt.Errorf("شنود روی %s ناموفق: %w", cfg.bindAddr(), err))
                return 3
        }
        app.Port = cfg.Port
        app.token = newToken()
        lock := LockInfo{
                Port: app.Port, PID: os.Getpid(),
                Started: time.Now().Format(time.RFC3339), Token: app.token,
        }
        if err := writeLock(root, lock); err != nil {
                store.Close()
                return 3
        }

        srv := &http.Server{Handler: app.buildHandler(), ReadHeaderTimeout: 20 * time.Second}
        mode := "Loopback"
        if cfg.Enabled && cfg.Listen != "127.0.0.1" && cfg.Listen != "localhost" {
                mode = "Network"
        }
        app.Logf("== ListGheimat Server %s | data=%s | listen=%s (%s) | tls=%v",
                EngineVersion, root, cfg.bindAddr(), mode, cfg.TLSEnabled())
        fmt.Printf("READY {\"port\":%d,\"mode\":\"server\",\"tls\":%v}\n", app.Port, cfg.TLSEnabled())

        /* پاک‌سازی دوره‌ای نشست‌های منقضی + بازبینی Idle (بخش ۴.۴) */
        go app.sessionJanitor()

        go func() {
                var err error
                if cfg.TLSEnabled() {
                        err = srv.ServeTLS(ln, cfg.TLSCertFile, cfg.TLSKeyFile)
                } else {
                        err = srv.Serve(ln)
                }
                if err != nil && err != http.ErrServerClosed {
                        app.Logf("خطای سرور: %v", err)
                        close(app.shutdown)
                }
        }()

        sigCh := make(chan os.Signal, 1)
        signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
        <-sigCh
        app.Logf("سرور در حال خاموشی تمیز…")
        ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
        defer cancel()
        _ = srv.Shutdown(ctx)
        store.Close()
        _ = os.Remove(filepath.Join(root, LockName))
        return 0
}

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
        fmt.Println("════════ راه‌اندازی سرور List Gheimat ════════")
        fmt.Println()
        fmt.Println("۱) سرور را اجرا کنید:  ListGheimat --server")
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
