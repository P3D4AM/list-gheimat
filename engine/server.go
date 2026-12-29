// server.go — مالتی‌پلکسر HTTP + میان‌افزار امنیتی موتور محلی
//
// لایه‌های دفاعی:
//  1. فقط Loopback (127.0.0.1) — در main.go تضمین می‌شود
//  2. بررسی Host → جلوگیری از DNS-rebinding (دامنهٔ بیرونی به 127.0.0.1 حل نشود)
//  3. بررسی Origin برای همهٔ تغییردهنده‌ها (PUT/POST/DELETE) → جلوگیری از CSRF از صفحات محلی دیگر
//  4. هدرهای امنیتی (nosniff، ضدقاب‌گذاری، CSP سندباکس برای فایل‌ها)
//  5. بازیابی از panic (سرویس هرگز کرش نکند)
package main

import (
        "context"
        "fmt"
        "net"
        "net/http"
        "net/url"
        "os"
        "path/filepath"
        "strconv"
        "strings"
        "sync/atomic"
        "time"
)

func (a *App) buildHandler() http.Handler {
        if a.ServerMode {
                return a.buildServerHandler()
        }
        mux := http.NewServeMux()

        mux.HandleFunc("/", a.handleUI)
        mux.HandleFunc("/api/health", a.handleHealth)
        mux.HandleFunc("/api/state", a.handleState)
        mux.HandleFunc("/api/heartbeat", a.handleHeartbeat)
        mux.HandleFunc("/api/shutdown", a.handleShutdown)
        mux.HandleFunc("/api/prefs", a.handlePrefs)
        mux.HandleFunc("/api/migration/status", a.handleMigrationStatus)
        mux.HandleFunc("/api/migrate", a.handleMigrate)
        mux.HandleFunc("/api/export/json", a.handleExportJSON)
        mux.HandleFunc("/api/backup", a.handleBackup)
        mux.HandleFunc("/api/backups/", a.handleBackupsList) // GET /api/backups و GET /api/backups/<name>
        mux.HandleFunc("/api/restore", a.handleRestore)
        mux.HandleFunc("/api/files/orphans", a.handleOrphans)
        mux.HandleFunc("/api/files/prune", a.handlePrune)
        mux.HandleFunc("/files/", a.handleServeFile)
        /* فاز ۳ VISTORA (§۷/§۸): فعال‌سازی حالت سرور از داخل UI — فقط Loopback */
        mux.HandleFunc("/api/local/server-mode", a.handleLocalServerModeStatus)
        mux.HandleFunc("/api/local/activate-server", a.handleLocalActivateServer)
        /* (2.1.1 فاز ۳) مرکز راهنما — حالت Local: مالک دستگاه همه را می‌بیند */
        mux.HandleFunc("/api/help/catalog", a.handleHelpCatalogLocal)
        /* (مأموریت 2.1.3 §۲) لایهٔ اشتراکی تنظیمات تم + ترجیحات UI (§۳) —
           همان منطق هر دو حالت؛ در حالت محلی کاربر نمادین local است */
        mux.HandleFunc("/api/theme-settings", a.handleThemeSettingsIndex)
        mux.HandleFunc("/api/theme-settings/", a.handleThemeSettingsItem)
        mux.HandleFunc("/api/ui-prefs", a.handleUiPrefs)

        return a.secure(mux)
}

/* ---------- حالت Server: مسیرهای عمومی + میان‌افزار احراز هویت/مجوز ---------- */

func (a *App) buildServerHandler() http.Handler {
        /* عمومی (بدون ورود) — فقط این‌ها: */
        mux := http.NewServeMux()
        mux.HandleFunc("/", a.handleUI)               /* خود UI (روی سرور هم کار می‌کند) */
        mux.HandleFunc("/login", a.handleLoginPage)   /* صفحهٔ ورود */
        mux.HandleFunc("/setup", a.handleSetupPage)   /* راه‌اندازی اولیه (توکن‌دار) */
        mux.HandleFunc("/api/health", a.handleHealth) /* بدون دادهٔ حساس */
        mux.HandleFunc("/api/auth/login", a.handleAuthLogin)
        mux.HandleFunc("/api/auth/logout", a.handleAuthLogout)
        mux.HandleFunc("/api/auth/me", a.handleAuthMe)
        mux.HandleFunc("/api/auth/password", a.handleAuthPassword)
        mux.HandleFunc("/api/auth/sessions", a.handleAuthSessions)
        mux.HandleFunc("/api/auth/logout-all", a.handleAuthLogoutAll)
        mux.HandleFunc("/api/setup", a.handleSetupCreate)

        /* محافظت‌شده — همهٔ داده‌ها و مدیریت (بخش ۸.۱) */
        authed := http.NewServeMux()
        authed.HandleFunc("/api/state", a.handleState)
        authed.HandleFunc("/api/prefs", a.handlePrefs)
        authed.HandleFunc("/api/migration/status", a.permGate("products.view", a.handleMigrationStatus))
        authed.HandleFunc("/api/migrate", a.permGate("products.import", a.handleMigrate))
        authed.HandleFunc("/api/export/json", a.permGate("products.export", a.handleExportJSON))
        authed.HandleFunc("/api/backup", a.permGate("backup.create", a.handleBackup))
        authed.HandleFunc("/api/backups/", a.permGate("backup.view", a.handleBackupsList))
        authed.HandleFunc("/api/restore", a.permGate("backup.restore", a.handleRestore))
        authed.HandleFunc("/api/files/orphans", a.permGate("products.view", a.handleOrphans))
        authed.HandleFunc("/api/files/prune", a.permGate("products.images", a.handlePrune))
        authed.HandleFunc("/api/shutdown", a.handleShutdown)
        authed.HandleFunc("/api/heartbeat", a.handleHeartbeat)
        authed.HandleFunc("/files/", a.handleServeFile)
        /* (2.1.4 §۱.۵) مسیرهای حالت Local روی سرور هم پاسخ «تفکیک‌شده» می‌دهند:
           UI کهنه/دو پنجره/درخواست تکراری به‌جای 404 خام، 409/وضعیت صادقانه می‌گیرد.
           Middleware احراز هویت دست‌نخورده (بی‌نشست 401). */
        authed.HandleFunc("/api/local/activate-server", a.handleLocalActivateServerOnServer)
        authed.HandleFunc("/api/local/server-mode", a.handleLocalServerModeOnServer)
        /* پنل مدیریت (بخش ۶) — تغییردهنده‌ها زیر Maintenance Lock (مأموریت ۷.۵) */
        authed.HandleFunc("/api/admin/users", a.adminMutationGate(a.handleAdminUsers))
        authed.HandleFunc("/api/admin/users/", a.adminMutationGate(a.handleAdminUserItem))
        authed.HandleFunc("/api/admin/roles", a.adminMutationGate(a.handleAdminRoles))
        authed.HandleFunc("/api/admin/roles/", a.adminMutationGate(a.handleAdminRoleItem))
        authed.HandleFunc("/api/admin/sessions", a.adminMutationGate(a.handleAdminSessions))
        authed.HandleFunc("/api/admin/sessions/", a.adminMutationGate(a.handleAdminSessionItem))
        authed.HandleFunc("/api/admin/audit", a.handleAdminAudit)
        authed.HandleFunc("/api/admin/server", a.adminMutationGate(a.handleAdminServer))
        authed.HandleFunc("/api/admin/permissions", a.handleAdminPermissions)
        /* (2.1.1 فاز ۳) مرکز راهنما — فهرست/محتوای مجاز بر اساس مجوز مؤثر؛
           موضوع غیرمجاز نه در فهرست می‌آید و نه با شناسه مستقیم. */
        authed.HandleFunc("/api/help/catalog", a.handleHelpCatalogServer)
        /* (مأموریت 2.1.3 §۲/§۳) لایهٔ اشتراکی تنظیمات تم + ترجیحات UI —
           مجوزها در خود handler اعمال می‌شود (pricelists.view / pricelists.format)؛
           هویت فقط از نشست (§۴). */
        authed.HandleFunc("/api/theme-settings", a.handleThemeSettingsIndex)
        authed.HandleFunc("/api/theme-settings/", a.handleThemeSettingsItem)
        authed.HandleFunc("/api/ui-prefs", a.handleUiPrefs)
        /* (مأموریت GUI ۲.۱–۲.۳) مدیریت چرخهٔ حیات و شبکه از UI */
        authed.HandleFunc("/api/admin/server/restart", a.adminMutationGate(a.handleAdminServerRestart))
        authed.HandleFunc("/api/admin/server/stop", a.adminMutationGate(a.handleAdminServerStop))
        authed.HandleFunc("/api/admin/server/switch-local", a.adminMutationGate(a.handleAdminSwitchLocal))
        authed.HandleFunc("/api/admin/server/autostart", a.adminMutationGate(a.handleAdminAutostart))
        authed.HandleFunc("/api/admin/server/service", a.adminMutationGate(a.handleAdminServiceOp))
        authed.HandleFunc("/api/admin/server/service-op", a.handleAdminServiceOpResult)
        authed.HandleFunc("/api/admin/network/interfaces", a.handleNetworkInterfaces)
        authed.HandleFunc("/api/admin/network/test", a.handleNetworkTest)
        authed.HandleFunc("/api/admin/network/firewall", a.adminMutationGate(a.handleAdminFirewallOp))
        /* (مأموریت 2.1.0 فاز ۴) مدیریت WhatsApp */
        authed.HandleFunc("/api/admin/whatsapp/status", a.handleWAStatus)
        authed.HandleFunc("/api/admin/whatsapp/start-session", a.adminMutationGate(a.handleWAStartSession))
        authed.HandleFunc("/api/admin/whatsapp/qr", a.handleWAQR)
        authed.HandleFunc("/api/admin/whatsapp/groups", a.handleWAGroups)
        authed.HandleFunc("/api/admin/whatsapp/config", a.adminMutationGate(a.handleWAConfig))
        authed.HandleFunc("/api/admin/whatsapp/jobs", a.adminMutationGate(a.handleWAJobs))
        authed.HandleFunc("/api/admin/whatsapp/jobs/", a.adminMutationGate(a.handleWAJobItem))
        authed.HandleFunc("/api/admin/whatsapp/payload", a.adminMutationGate(a.handleWAPayload))
        authed.HandleFunc("/api/admin/whatsapp/log", a.handleWALog)
        /* (مأموریت GUI ۲.۴) Wizard راه‌اندازی اولیه */
        mux.HandleFunc("/api/setup/status", a.handleSetupStatus)
        mux.HandleFunc("/api/setup/token", a.handleSetupToken)
        mux.HandleFunc("/api/setup/data-folder", a.handleSetupDataFolder)

        mux.Handle("/api/", a.authz(authed))
        mux.Handle("/files/", a.authz(authed))

        return a.secure(mux)
}

/*
adminMutationGate — (مأموریت ۷.۵) درخواست‌های تغییردهندهٔ پنل مدیریت نیز
زیر Maintenance Lock خواندنی‌اند؛ در حالت بازیابی پشتیبان، 503 روشن
می‌گیرند تا هیچ درخواست هم‌زمانی دیتابیس/فایل‌ها را تغییر ندهد.
*/
func (a *App) adminMutationGate(h http.HandlerFunc) http.HandlerFunc {
        return func(w http.ResponseWriter, r *http.Request) {
                if r.Method != http.MethodGet && r.Method != http.MethodHead {
                        rel, ok := a.tryMaintenanceRLock(w)
                        if !ok {
                                return
                        }
                        defer rel()
                }
                h(w, r)
        }
}

/* permGate: پوشش هندلرهای بدون کاربر با الزام مجوز (بخش ۸.۴) */
func (a *App) permGate(perm string, h http.HandlerFunc) http.HandlerFunc {
        return a.requirePerm(perm, func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                h(w, r)
        })
}

/* میان‌افزار احراز هویت: 401 بدون نشست معتبر؛ تزریق کاربر در کانتکست */
type ctxKey string

const userCtxKey ctxKey = "lg-user"

func (a *App) authz(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                u, err := a.sessionUser(r)
                if err != nil {
                        writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                        return
                }
                /* تغییر رمز اجباری → فقط تغییر رمز/خروج آزاد است (بخش ۶.۲) */
                if u.MustChangePass && r.URL.Path != "/api/auth/password" {
                        writeErr(w, http.StatusForbidden, "ابتدا رمز عبور خود را تغییر دهید.")
                        return
                }
                next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userCtxKey, u)))
        })
}

func userFrom(r *http.Request) *SessionUser {
        u, _ := r.Context().Value(userCtxKey).(*SessionUser)
        return u
}

/* requirePerm: الزام مجوز در Backend (بخش ۸.۴) — 403 بدون اجرای عمل */
func (a *App) requirePerm(perm string, next func(w http.ResponseWriter, r *http.Request, u *SessionUser)) http.HandlerFunc {
        return func(w http.ResponseWriter, r *http.Request) {
                u := userFrom(r)
                if u == nil {
                        writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                        return
                }
                if !u.Can(perm) {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "perm.denied", "api", r.URL.Path, ip, "denied", "مجوز: "+perm)
                        writeErr(w, http.StatusForbidden, "شما مجوز انجام این عمل را ندارید.")
                        return
                }
                next(w, r, u)
        }
}

/* ---------- میان‌افزار امنیتی ---------- */

func (a *App) allowedHost(host string) bool {
        host = strings.ToLower(host)
        h, port, err := splitHostPort(host)
        if err != nil {
                return false
        }
        if a.ServerMode {
                /* حالت سرور: میزبان‌های مجاز = Loopback + IPهای همین ماشین (فقط اگر شبکه روشن است)
                   + نام عمومی/میزبان‌های پیکربندی‌شده. جلوگیری از DNS-rebinding (بخش ۸.۲) */
                if h == "localhost" || h == "127.0.0.1" || h == "::1" {
                        return true
                }
                if a.Server.PublicHost != "" && h == strings.ToLower(a.Server.PublicHost) {
                        return true
                }
                for _, allow := range a.Server.AllowedHosts {
                        if h == strings.ToLower(allow) {
                                return true
                        }
                }
                if a.Server.Enabled {
                        return a.isLocalIP(h)
                }
                return false /* شبکه خاموش → فقط Loopback */
        }
        ok := h == "127.0.0.1" || h == "localhost" || h == "[::1]"
        if a.Port > 0 && port == strconv.Itoa(a.Port) && ok {
                return true
        }
        // پورت در URL نباشد (پورت پیش‌فرض ۸۰) — فقط در حالت تست با پورت صریح رخ می‌دهد
        return ok && port == ""
}

/* آیا h یکی از IPهای همین ماشین است؟ (شنود روی 0.0.0.0 → هر Interface) */
func (a *App) isLocalIP(h string) bool {
        if h == "" {
                return false
        }
        ifaces, err := net.Interfaces()
        if err != nil {
                return false
        }
        for _, iface := range ifaces {
                addrs, err := iface.Addrs()
                if err != nil {
                        continue
                }
                for _, addr := range addrs {
                        var ipStr string
                        switch v := addr.(type) {
                        case *net.IPNet:
                                ipStr = v.IP.String()
                        case *net.IPAddr:
                                ipStr = v.IP.String()
                        }
                        if ipStr == h {
                                return true
                        }
                }
        }
        return false
}

func splitHostPort(hostport string) (string, string, error) {
        i := strings.LastIndex(hostport, ":")
        if i < 0 {
                return strings.Trim(hostport, "[]"), "", nil
        }
        return strings.Trim(hostport[:i], "[]"), hostport[i+1:], nil
}

func (a *App) secure(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                defer func() {
                        if rec := recover(); rec != nil {
                                a.Logf("panic در %s %s: %v", r.Method, r.URL.Path, rec)
                                http.Error(w, `{"error":"internal"}`, http.StatusInternalServerError)
                        }
                }()

                /* ۱) Host مجاز؟ (ضد DNS-rebinding) */
                if !a.allowedHost(r.Host) {
                        http.Error(w, "forbidden host", http.StatusForbidden)
                        return
                }

                /* (مأموریت ۹) دیوار IP واقعی: «داخلی بودن» از IP کلاینت می‌آید،
                   نه صرفاً از Host Header. شبکهٔ خاموش = شنود فقط Loopback. */
                if !a.clientAllowed(r) {
                        http.Error(w, "forbidden: local network only", http.StatusForbidden)
                        return
                }

                /* ۲) Origin برای تغییردهنده‌ها اجباری و هم‌مبدأ */
                if r.Method != http.MethodGet && r.Method != http.MethodHead {
                        origin := r.Header.Get("Origin")
                        if origin != "" && !a.sameOrigin(origin) {
                                http.Error(w, "forbidden origin", http.StatusForbidden)
                                return
                        }
                        // درخواست بدون Origin از فرایندهای محلی معتبر است (مثلاً curl)؛
                        // مرورگرها همیشه Origin می‌فرستند؛ مرورگرِ مخرب دیگر مبدأ → رد.
                        // اما درخواست‌های غیرهم‌مبدأِ بدون Origin قابل‌انجام نیستند چون
                        // CORS همان-Origin است و Sec-Fetch-Site/Site دیگر چک می‌شود:
                        if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
                                http.Error(w, "cross-site blocked", http.StatusForbidden)
                                return
                        }
                }

                /* ۳) هدرهای امنیتی روی همهٔ پاسخ‌ها */
                h := w.Header()
                h.Set("X-Content-Type-Options", "nosniff")
                h.Set("X-Frame-Options", "DENY")
                h.Set("Referrer-Policy", "no-referrer")
                h.Set("Cache-Control", "no-store")

                a.Logf("%s %s", r.Method, r.URL.Path)
                next.ServeHTTP(w, r)
        })
}

func (a *App) sameOrigin(origin string) bool {
        origin = strings.ToLower(origin)
        if a.ServerMode {
                /* مبدأ مجاز = میزبان‌های مجاز حالت سرور با پورت درست (بخش ۸.۲) */
                u, err := url.Parse(origin)
                if err != nil || u.Host == "" {
                        return false
                }
                if !a.allowedHost(u.Host) {
                        return false
                }
                p := u.Port()
                if p == "" {
                        if u.Scheme == "https" {
                                p = "443"
                        } else {
                                p = "80"
                        }
                }
                return p == strconv.Itoa(a.Port)
        }
        for _, host := range []string{"127.0.0.1", "localhost", "[::1]", "::1"} {
                if origin == fmt.Sprintf("http://%s", host) || origin == fmt.Sprintf("http://%s:%d", strings.Trim(host, "[]"), a.Port) {
                        return true
                }
        }
        return false
}

/* ---------- هندلرها ---------- */

func (a *App) handleUI(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path != "/" {
                http.NotFound(w, r)
                return
        }
        w.Header().Set("Content-Type", "text/html; charset=utf-8")
        w.Header().Set("Cache-Control", "no-cache")
        _, _ = w.Write(uiHTML())
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        base := map[string]interface{}{
                "ok":            true,
                "engineVersion": EngineVersion,
                "appVersion":    AppVersion,
                "apiVersion":    APIVersion,
                "schemaVersion": a.Store.SchemaVersion(),
                "port":          a.Port,
                "startedAt":     a.startedAt.Format(time.RFC3339),
                "uptimeSec":     int(time.Since(a.startedAt).Seconds()),
                "restarts":      a.restarts,
        }
        if a.ServerMode {
                /* سرور: وضعیت عمومی بدون دادهٔ حساس؛ شمارش‌ها فقط برای کاربر واردشده */
                base["mode"] = "server"
                base["loginRequired"] = true
                base["networkEnabled"] = a.Server.Enabled && a.Server.Listen != "127.0.0.1"
                base["tls"] = a.Server.TLSEnabled()
                sa, _ := a.Store.countActiveSuperAdmins()
                base["setupPending"] = sa == 0
                if u, err := a.sessionUser(r); err == nil {
                        c, _ := a.Store.Counts()
                        base["counts"] = c
                        base["user"] = u.Username
                        /* (مأموریت ۳.۴) Revision برای تشخیص تغییرات دیگران —
                           نه فقط تعداد رکوردها (تغییر قیمت/توضیحات هم دیده شود) */
                        base["revision"] = a.stateRevision()
                        /* (مأموریت 2.1.3 §۶) نسخهٔ کلی لایهٔ اشتراکی تنظیمات تم —
                           تغییر آن در نبض = همگام‌سازی خودکار کلاینت‌های دیگر */
                        base["themeSettingsVersion"] = a.Store.themeSettingsVersion()
                }
        } else {
                c, _ := a.Store.Counts()
                base["counts"] = c
                base["mode"] = "engine"
                base["dataDir"] = a.Root
                base["uiConnected"] = a.uiConnected()
                /* (مأموریت 2.1.3 §۶) همان نسخهٔ کلی در حالت محلی — دو تب مرورگرِ
                   همان کاربر هم تغییرات لایه را خودکار می‌گیرند */
                base["themeSettingsVersion"] = a.Store.themeSettingsVersion()
        }
        writeJSON(w, http.StatusOK, base)
}

var heartbeatCount int64

func (a *App) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.beat()
        atomic.AddInt64(&heartbeatCount, 1)
        w.WriteHeader(http.StatusNoContent)
}

/* ---------- پاسخ JSON ---------- */

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
        w.Header().Set("Content-Type", "application/json; charset=utf-8")
        w.WriteHeader(code)
        b, _ := jsonMarshal(v)
        _, _ = w.Write(b)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
        writeJSON(w, code, map[string]interface{}{"error": msg})
}

/* ---------- سرو فایل‌ها با محدودیت نوع ---------- */

/*
پیشوند «/files/» در URL مجازی است و مستقیماً به ریشهٔ Data نگاشت می‌شود:
/files/images/products/x.jpg  →  <Data>/images/products/x.jpg
*/
func (a *App) handleServeFile(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet && r.Method != http.MethodHead {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        rel := strings.TrimPrefix(r.URL.Path, "/files/")
        rel = strings.Trim(rel, "/")
        if rel == "" {
                http.NotFound(w, r)
                return
        }
        /* (مأموریت ۲.۳) در حالت سرور، دسترسی فایل به مجوزِ بخش مربوط گره خورده:
           بدون مجوز مشاهده، دانستن URL مستقیم به چیزی نمی‌رسد. */
        if a.ServerMode {
                u := userFrom(r)
                perm := filePermForPath(rel)
                if u == nil || perm == "" || !u.Can(perm) {
                        if u != nil {
                                ip, _ := clientMeta(r)
                                a.Store.audit(u.ID, u.Username, "perm.denied", "file", rel, ip, "denied", "مجوز: "+perm)
                        }
                        http.Error(w, "forbidden", http.StatusForbidden)
                        return
                }
        }
        full, ok := safeJoin(a.Root, rel)
        if !ok {
                http.Error(w, "forbidden", http.StatusForbidden)
                return
        }
        /* (مأموریت ۲.۳) Symlink Escape — فایل باید یک فایل معمولیِ داخل Data باشد،
           نه پیوند نمادین به بیرون. */
        if lerr := checkNoSymlink(a.Root, full); lerr != nil {
                http.Error(w, "forbidden", http.StatusForbidden)
                return
        }
        st, err := os.Stat(full)
        if err != nil || st.IsDir() {
                http.NotFound(w, r)
                return
        }
        /* فقط مکان‌های مجاز سرو می‌شوند (اسکیمای فایل‌های Data) */
        if !filesServeAllowed(rel) {
                http.Error(w, "forbidden", http.StatusForbidden)
                return
        }
        // SVG می‌تواند اسکریپت داشته باشد؛ CSP سندباکس + nosniff اجرای آن را بی‌اثر می‌کند.
        w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
        w.Header().Set("Content-Disposition", "inline")
        w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
        if ctype := mimeByExt(filepath.Ext(full)); ctype != "" {
                w.Header().Set("Content-Type", ctype)
        }
        http.ServeFile(w, r, full)
}

/*
filesServeAllowed: مسیر نسبی باید با یکی از پیشوندهای مجاز Data شروع شود،
کاراکترهای امن داشته باشد و پسوندش در فهرست مجاز باشد
(engine خودش فقط این‌ها را می‌سازد — پس هر چیز دیگر یعنی دستکاری).
*/
var serveExts = map[string]bool{
        ".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".svg": true,
        ".txt": true, ".md": true, ".pdf": true, ".json": true,
}

func filesServeAllowed(rel string) bool {
        for _, p := range []string{"images/products/", "images/categories/", "images/company/", "images/custom/", "documents/descriptions/", "documents/attachments/"} {
                if strings.HasPrefix(rel, p) && relPathSafe(rel) && serveExts[strings.ToLower(filepath.Ext(rel))] {
                        return true
                }
        }
        return false
}

/*
filePermForPath — مجوز مشاهدهٔ لازم برای هر بخش از درخت فایل‌ها (مأموریت ۲.۳):

        کاربر بدون مجوز مشاهدهٔ بخش مربوط، حتی با دانستن URL مستقیم نباید
        بتواند فایل آن بخش را بگیرد. نگاشت:
          images/products/     → products.view
          images/categories/   → categories.view
          images/company/      → company.view
          images/custom/       → pricelists.view (پس‌زمینه‌های قالب/قالب‌بندی)
          documents/*          → products.view (توضیحات/پیوست محصولات)
*/
func filePermForPath(rel string) string {
        switch {
        case strings.HasPrefix(rel, "images/products/"):
                return "products.view"
        case strings.HasPrefix(rel, "images/categories/"):
                return "categories.view"
        case strings.HasPrefix(rel, "images/company/"):
                return "company.view"
        case strings.HasPrefix(rel, "images/custom/"):
                return "pricelists.view"
        case strings.HasPrefix(rel, "documents/descriptions/"), strings.HasPrefix(rel, "documents/attachments/"):
                return "products.view"
        }
        return ""
}

/* relPathSafe: کاراکترهای مسیر فایل‌های موتور — بدون «..»، بدون «\\»، بدون «:» و غیره */
func relPathSafe(rel string) bool {
        if rel == "" || len(rel) > 300 {
                return false
        }
        for _, seg := range strings.Split(rel, "/") {
                if seg == "" || seg == "." || seg == ".." {
                        return false
                }
                for _, c := range seg {
                        if !(c == '-' || c == '_' || c == '.' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z')) {
                                return false
                        }
                }
                if strings.HasPrefix(seg, ".") {
                        return false
                }
        }
        return true
}

/*
safeJoin: اتصال مسیر با اثبات‌پذیری اینکه نتیجه داخل محدودهٔ مجاز می‌ماند (ضد Path Traversal).

  - اجزای مطلق (شروع با «/» یا مسیر ویندوزی C:\) هرگز مجاز نیستند؛
  - نتیجه باید داخل base (به‌علاوهٔ اجزای ثابت پیش از جزء آخر) بماند؛
    بنابراین «..» نمی‌تواند از محدودهٔ مجاز بیرون بزند.
*/
func safeJoin(base string, parts ...string) (string, bool) {
        /* (کشف CI ویندوز) مسیرهای ریشه‌دار پیش از تبدیل جداکننده رد می‌شوند —
           روی ویندوز «/abs» بعد از FromSlash به «\abs» تبدیل می‌شود و از
           غربال «\\» تک‌گانه می‌گذشت (عمق دفاعی). */
        for _, p := range parts {
                if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) || filepath.IsAbs(p) {
                        return "", false
                }
        }
        joined := base
        for _, p := range parts {
                p = filepath.FromSlash(p)
                if p != "" && os.IsPathSeparator(p[0]) {
                        return "", false
                }
                joined = filepath.Join(joined, p)
        }
        allowedRoot := base
        if len(parts) > 0 {
                allowedRoot = filepath.Join(append([]string{base}, parts[:len(parts)-1]...)...)
        }
        absAllowed, err1 := filepath.Abs(allowedRoot)
        abs, err2 := filepath.Abs(joined)
        if err1 != nil || err2 != nil {
                return "", false
        }
        if abs != absAllowed && !strings.HasPrefix(abs, absAllowed+string(filepath.Separator)) {
                return "", false
        }
        return abs, true
}

func mimeByExt(ext string) string {
        switch strings.ToLower(ext) {
        case ".jpg", ".jpeg":
                return "image/jpeg"
        case ".png":
                return "image/png"
        case ".webp":
                return "image/webp"
        case ".gif":
                return "image/gif"
        case ".svg":
                return "image/svg+xml"
        case ".pdf":
                return "application/pdf"
        case ".txt", ".md":
                return "text/plain; charset=utf-8"
        case ".json":
                return "application/json"
        default:
                return "application/octet-stream"
        }
}

/*
checkNoSymlink (مأموریت ۲.۳ و ۷.۴) — Symlink Escape:

        تمام اجزای مسیر از base تا full باید دایرکتوری‌های معمولی باشند و خود
        فایل باید فایل معمولی باشد؛ هر پیوند نمادین = رد. این بررسی علاوه بر
        safeJoin است (safeJoin مسیر منطقی را کنترل می‌کند، پیوندهای فیزیکی دیسک را نه).
*/
func checkNoSymlink(base, full string) error {
        rel, err := filepath.Rel(base, full)
        if err != nil || strings.HasPrefix(rel, "..") {
                return fmt.Errorf("مسیر خارج از Data")
        }
        cur := base
        for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
                if seg == "" || seg == "." {
                        continue
                }
                cur = filepath.Join(cur, seg)
                if li, lerr := os.Lstat(cur); lerr == nil && li.Mode()&os.ModeSymlink != 0 {
                        return fmt.Errorf("پیوند نمادین مجاز نیست: %s", seg)
                }
        }
        return nil
}
