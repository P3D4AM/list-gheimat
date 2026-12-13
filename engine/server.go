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
        "fmt"
        "net/http"
        "os"
        "path/filepath"
        "strconv"
        "strings"
        "sync/atomic"
        "time"
)

func (a *App) buildHandler() http.Handler {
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

        return a.secure(mux)
}

/* ---------- میان‌افزار امنیتی ---------- */

func (a *App) allowedHost(host string) bool {
        host = strings.ToLower(host)
        h, port, err := splitHostPort(host)
        if err != nil {
                return false
        }
        ok := h == "127.0.0.1" || h == "localhost" || h == "[::1]"
        if a.Port > 0 && port == strconv.Itoa(a.Port) && ok {
                return true
        }
        // پورت در URL نباشد (پورت پیش‌فرض ۸۰) — فقط در حالت تست با پورت صریح رخ می‌دهد
        return ok && port == ""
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
        c, _ := a.Store.Counts()
        writeJSON(w, http.StatusOK, map[string]interface{}{
                "ok":            true,
                "engineVersion": EngineVersion,
                "appVersion":    AppVersion,
                "apiVersion":    APIVersion,
                "schemaVersion": a.Store.SchemaVersion(),
                "dataDir":       a.Root,
                "port":          a.Port,
                "startedAt":     a.startedAt.Format(time.RFC3339),
                "counts":        c,
                "mode":          "engine",
                /* v1.5.0 (بخش ۲ و ۴): وضعیت زندهٔ چرخهٔ حیات برای UI */
                "uiConnected":   a.uiConnected(),
                "uptimeSec":     int(time.Since(a.startedAt).Seconds()),
                "restarts":      a.restarts,
        })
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
        full, ok := safeJoin(a.Root, rel)
        if !ok {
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
        for _, p := range parts {
                p = filepath.FromSlash(p)
                if filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\\`) {
                        return "", false
                }
        }
        joined := base
        for _, p := range parts {
                joined = filepath.Join(joined, filepath.FromSlash(p))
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
