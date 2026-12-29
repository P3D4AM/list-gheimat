// setupwizard.go — Wizard راه‌اندازی اولیهٔ سرور (بخش ۲.۴ مأموریت GUI)
//
// هدف: در اولین اجرای حالت Server هیچ کاربری نباید به CMD یا ویرایش JSON
// نیاز داشته باشد. سه API این فایل فقط «پیش از ساخت اولین مدیر کل» معنا
// دارند و همهٔ عمل‌های حساس (گرفتن توکن، تغییر مسیر Data) فقط از خودِ
// رایانهٔ سرور (Loopback) پذیرفته می‌شوند:
//
//      GET  /api/setup/status     — وضعیت اولیه برای گام نخست Wizard
//      POST /api/setup/token      — تولید/تجدید توکن یک‌بارمصرف (فقط Loopback)
//      POST /api/setup/data-folder — تغییر مسیر Data پیش از ساخت مدیر کل (فقط Loopback)
//                                  — پاسخ restart=true: سرور با مسیر جدید دوباره بالا می‌آید.
//
// امنیت توکن (مأموریت ۴ حفظ می‌شود): توکن خام فقط در همین پاسخ (Loopback)
// نمایش می‌یابد؛ در DB فقط Hash می‌ماند؛ در لاگ عمومی و API عمومی ثبت نمی‌شود.
package main

import (
        "encoding/json"
        "fmt"
        "net"
        "net/http"
        "os"
        "path/filepath"
        "runtime"
        "time"
)

/* remoteLoopback — آیا این درخواست از خودِ رایانهٔ سرور آمده است؟
(بدون توجه به X-Forwarded-For — سرور پیش از راه‌اندازی هیچ پروکسی‌ای ندارد) */
func remoteLoopback(r *http.Request) bool {
        host, _, err := net.SplitHostPort(r.RemoteAddr)
        if err != nil {
                host = r.RemoteAddr
        }
        ip := net.ParseIP(host)
        return ip != nil && ip.IsLoopback()
}

/* GET /api/setup/status — بدون دادهٔ حساس؛ همیشه در دسترسِ حالت سرور */
func (a *App) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        if !a.ServerMode {
                writeErr(w, 404, "فقط در حالت سرور.")
                return
        }
        sa, _ := a.Store.countActiveSuperAdmins()
        _ = r.ParseForm()

        /* سلامت دیتابیس + قابلیت نوشتن — همان چیزی که گام سلامت Wizard می‌خواهد */
        dbOk, dbErr := a.dataHealthReport()

        /* (۳.۰) فضای دیسکِ مسیر Data + وضعیت سرویس ویندوز + نسخهٔ اسکیما —
           برای گام‌های «محل داده‌ها»، «راه‌اندازی» و «پایان» Wizard */
        disk := map[string]interface{}{"free": int64(-1), "total": int64(-1), "ok": false}
        if du, derr := diskUsage(a.Root); derr == nil {
                disk = map[string]interface{}{"free": du.Free, "total": du.Total, "ok": true}
        }

        out := map[string]interface{}{
                "setupPending":   sa == 0,
                "superAdmin":     sa > 0,
                "dataDir":       a.Root,
                "dbOk":          dbOk,
                "dbError":       dbErr,
                "disk":          disk,
                "schemaVersion": a.Store.SchemaVersion(),
                "service":       serviceStatusInfo(),
                "firewall":      firewallStatusForPort(a.Port),
                "runMode":       a.runMode(),
                "version":       EngineVersion,
                "appVersion":    AppVersion,
                "port":          a.Server.Port,
                "listen":        a.Server.Listen,
                "networkEnabled": a.Server.Enabled,
                "loopbackClient": remoteLoopback(r),
                "os":            runtime.GOOS,
        }
        writeJSON(w, 200, out)
}

/* firewallStatusForPort — وضعیت قاعدهٔ فایروال برای پورت (بدون خطای خام) */
func firewallStatusForPort(port int) map[string]interface{} {
        fw, fwErr := firewallRuleStatus(port)
        out := map[string]interface{}{}
        if fw != nil {
                out = fw
        }
        if fwErr != "" {
                out["note"] = fwErr
        }
        return out
}

/* POST /api/setup/token — تولید توکن یک‌بارمصرف داخل فرآیند گرافیکی (بخش ۲.۴)

فقط Loopback + فقط تا وقتی مدیر کلی نیست؛ درخواست‌های دیگر 403 می‌گیرند.
توکن قبلیِ مصرف‌نشده باطل و جای خود را به توکن تازه می‌دهد (اتمیک). */
func (a *App) handleSetupToken(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        ip, _ := clientMeta(r)
        if !remoteLoopback(r) {
                a.Store.audit("", "", "setup.token", "server", "", ip, "denied", "درخواست توکن از راه دور")
                writeErr(w, 403, "دریافت توکن راه‌اندازی فقط از خودِ رایانهٔ سرور ممکن است.")
                return
        }
        if n, _ := a.Store.countActiveSuperAdmins(); n > 0 {
                a.Store.audit("", "", "setup.token", "server", "", ip, "denied", "مدیر کل از قبل موجود است")
                writeErr(w, 403, "راه‌اندازی اولیه تمام شده است.")
                return
        }
        raw, hash := newSessionToken()
        /* جایگزینی اتمیک توکن قبلی (اگر بود) — UPDATE شرطی */
        if _, err := a.Store.db.Exec(
                `INSERT INTO system_settings(key,value) VALUES('setup_token_hash',?)
                 ON CONFLICT(key) DO UPDATE SET value=excluded.value`, hash); err != nil {
                writeErr(w, 500, "ثبت توکن ناموفق")
                return
        }
        a.Store.audit("", "", "setup.token", "server", "", ip, "ok", "توکن راه‌اندازی برای Wizard تولید شد (مقدار خام ثبت نمی‌شود)")
        a.Logf("Wizard: توکن راه‌اندازی تازه تولید شد (فقط همین یک‌بار نمایش داده می‌شود)")
        /* توکن خام فقط در همین پاسخ — نه در لاگ، نه در فایل */
        writeJSON(w, 200, map[string]interface{}{"ok": true, "token": raw})
}

/* POST /api/setup/data-folder — انتخاب پوشهٔ Data در Wizard (گام ۲ و ۳)

تنها پیش از ساخت مدیر کل و فقط از Loopback. اعتبارسنجی کامل مسیر؛ در صورت
تغییر، سرور با مسیر جدید Restart می‌شود و Wizard بعد از بازگشت ادامه می‌یابد. */
func (a *App) handleSetupDataFolder(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        ip, _ := clientMeta(r)
        if !remoteLoopback(r) {
                a.Store.audit("", "", "setup.datafolder", "server", "", ip, "denied", "درخواست از راه دور")
                writeErr(w, 403, "تغییر مسیر داده‌ها فقط از خودِ رایانهٔ سرور ممکن است.")
                return
        }
        if n, _ := a.Store.countActiveSuperAdmins(); n > 0 {
                writeErr(w, 403, "پس از راه‌اندازی اولیه، تغییر مسیر داده‌ها از Wizard ممکن نیست.")
                return
        }
        body, _ := readBody(r, 4096)
        var p struct {
                Path string `json:"path"`
        }
        if json.Unmarshal(body, &p) != nil {
                writeErr(w, 400, "درخواست نامعتبر")
                return
        }
        target := trimSpaces(p.Path)
        if target == "" {
                writeErr(w, 400, "مسیر پوشهٔ داده‌ها لازم است.")
                return
        }
        abs, err := filepath.Abs(target)
        if err != nil {
                writeErr(w, 400, "مسیر نامعتبر است.")
                return
        }
        /* اگر همان مسیر فعلی است — چیزی برای تغییر نیست */
        if sameFilePath(abs, a.Root) {
                writable, werr := dirWritable(abs)
                dbOk, dbErr := a.dataHealthReport()
                writeJSON(w, 200, map[string]interface{}{
                        "ok": true, "restart": false, "dataDir": abs,
                        "writable": writable && werr == nil, "dbOk": dbOk, "dbError": dbErr,
                })
                return
        }
        /* پوشهٔ هدف نباید داخل پوشهٔ فعلی (زیرمجموعهٔ Data) باشد */
        if rel, err := filepath.Rel(a.Root, abs); err == nil && len(rel) >= 2 && rel[:2] != ".." {
                writeErr(w, 400, "پوشهٔ داده‌های جدید نباید داخل پوشهٔ فعلی داده‌ها باشد.")
                return
        }
        /* اعتبارسنجی: ساخت پوشه‌ها + نوشتن تست + اگر دیتابیس موجود است، سلامتش */
        if err := os.MkdirAll(filepath.Join(abs, "database"), 0o755); err != nil {
                writeErr(w, 400, "ساخت پوشه در مسیر انتخابی ممکن نیست:\n"+err.Error())
                return
        }
        writable, werr := dirWritable(abs)
        if !writable || werr != nil {
                writeErr(w, 400, "مسیر انتخابی قابل نوشتن نیست (دسترسی فایل/پوشه را بررسی کنید).")
                return
        }
        if dbPath := filepath.Join(abs, "database", "list-gheimat.db"); fileExists(dbPath) {
                if err := quickDBHealth(dbPath); err != nil {
                        writeErr(w, 400, "در این مسیر دیتابیس موجود اما ناسالم است؛ برای محافظت از داده‌ها این مسیر پذیرفته نشد:\n"+err.Error())
                        return
                }
        }
        a.Store.audit("", "", "setup.datafolder", "server", "", ip, "ok", abs)
        a.Logf("Wizard: تغییر مسیر Data به %s — سرور با مسیر جدید راه‌اندازی مجدد می‌شود", abs)
        /* درخواست Restart با مسیر جدید؛ پاسخ پیش از Restart نوشته می‌شود */
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "restart": true, "dataDir": abs,
                "writable": true, "dbOk": true, "dbError": "",
        })
        a.triggerRestartDetached(abs)
}

/* ---------- ابزار ---------- */

func sameFilePath(a, b string) bool {
        if runtime.GOOS == "windows" {
                return equalFold(a, b)
        }
        return a == b
}

func equalFold(a, b string) bool {
        if len(a) != len(b) {
                return false
        }
        for i := 0; i < len(a); i++ {
                ca, cb := a[i], b[i]
                if 'A' <= ca && ca <= 'Z' {
                        ca += 32
                }
                if 'A' <= cb && cb <= 'Z' {
                        cb += 32
                }
                if ca != cb {
                        return false
                }
        }
        return true
}

func fileExists(p string) bool {
        st, err := os.Stat(p)
        return err == nil && !st.IsDir()
}

/* dirWritable — تست واقعی نوشتن در مسیر */
func dirWritable(dir string) (bool, error) {
        probe := filepath.Join(dir, ".lg-write-test")
        f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
        if err != nil {
                return false, err
        }
        f.Close()
        os.Remove(probe)
        return true, nil
}

/* dataHealthReport — سلامت دیتابیس فعلی (پرتاب fast integrity) */
func (a *App) dataHealthReport() (bool, string) {
        if a.Store == nil || a.Store.db == nil {
                return false, "اتصال دیتابیس برقرار نیست."
        }
        var ok string
        if err := a.Store.db.QueryRow("PRAGMA quick_check(1)").Scan(&ok); err != nil {
                return false, err.Error()
        }
        if ok != "ok" {
                return false, "نتیجهٔ بررسی سلامت: " + ok
        }
        return true, ""
}

/* quickDBHealth — بررسی فایل دیتابیس دیگر بدون بازکردن کامل Store */
func quickDBHealth(dbPath string) error {
        st, err := os.Stat(dbPath)
        if err != nil {
                return err
        }
        if st.Size() < 100 {
                return fmt.Errorf("فایل دیتابیس به‌طرز مشکوکی کوچک است (%d بایت)", st.Size())
        }
        return nil
}

func nowStamp() string { return time.Now().Format("2006-01-02 15:04:05") }
