// localserver.go — فعال‌سازی حالت سرور از داخل UI در حالت Local (فاز ۳ VISTORA §۷)
//
// مسئله: در حالت Local، موتور فرزندِ ناظر است و ناظر آن را در Job Object
// ویندوز (KILL_ON_JOB_CLOSE) نگه می‌دارد — هر فرایندی که موتور خودش spawn
// کند عضو همان Job می‌شود و با خروج ناظر کشته می‌شود. راه‌حل: «نیت فایل» —
// موتور قصد تغییر حالت را در settings/local-restart.json می‌نویسد و با کد
// «خروج درخواستی» (86) تمیز خارج می‌شود؛ ناظر پس از مرگ موتور، نیت را
// می‌خواند و خودش (خارج از Job) نمونهٔ جدید را اجرا می‌کند.
//
//      POST /api/local/activate-server   ← فقط Loopback (دفاع دوم؛ موتور
//                                          اصلاً فقط روی 127.0.0.1 گوش می‌دهد)
package main

import (
        "encoding/json"
        "net"
        "net/http"
        "os"
        "path/filepath"
        "time"
)

const localRestartFile = "local-restart.json"

func localRestartPath(root string) string {
        return filepath.Join(root, "settings", localRestartFile)
}

/* writeLocalRestartIntent — نوشتن اتمیک قصد تغییر حالت (برای ناظر) */
func writeLocalRestartIntent(root, mode string) error {
        dir := filepath.Join(root, "settings")
        if err := os.MkdirAll(dir, 0o755); err != nil {
                return err
        }
        b, err := json.Marshal(map[string]string{
                "mode": mode, "at": time.Now().Format(time.RFC3339),
        })
        if err != nil {
                return err
        }
        tmp := localRestartPath(root) + ".tmp"
        if err := os.WriteFile(tmp, b, 0o600); err != nil {
                return err
        }
        return os.Rename(tmp, localRestartPath(root))
}

/* takeLocalRestartIntent — خواندن و مصرف نیت (ناظر، پس از خروج تمیز موتور) */
func takeLocalRestartIntent(root string) (string, bool) {
        b, err := os.ReadFile(localRestartPath(root))
        if err != nil {
                return "", false
        }
        _ = os.Remove(localRestartPath(root))
        var m struct {
                Mode string `json:"mode"`
        }
        if json.Unmarshal(b, &m) != nil || m.Mode == "" {
                return "", false
        }
        return m.Mode, true
}

/* isLoopbackRequest — دفاع دوم: درخواست فقط از خود رایانه */
func isLoopbackRequest(r *http.Request) bool {
        host, _, err := net.SplitHostPort(r.RemoteAddr)
        if err != nil {
                return false
        }
        ip := net.ParseIP(host)
        return ip != nil && ip.IsLoopback()
}

/*
handleLocalActivateServer — POST /api/local/activate-server

جریان: نوشتن نیت ← پاسخ ← خروج تمیز موتور (کد 86) ← ناظر نمونهٔ جدید را
با --server-gui اجرا می‌کند ← مرورگر خودکار صفحهٔ سرور (Wizard/ورود) را باز
می‌کند. داده‌ها همان Data مشترک‌اند — هیچ کپی/دیتابیس دومی ساخته نمی‌شود.
*/
func (a *App) handleLocalActivateServer(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        if !isLoopbackRequest(r) {
                writeErr(w, http.StatusForbidden, "این عملیات فقط از خودِ همین رایانه مجاز است.")
                return
        }
        if err := writeLocalRestartIntent(a.Root, "server-gui"); err != nil {
                writeErr(w, http.StatusInternalServerError, "نوشتن درخواست تغییر حالت ناموفق بود:\n"+err.Error())
                return
        }
        writeJSON(w, http.StatusOK, map[string]interface{}{
                "ok":   true,
                "mode": "server-gui",
                "note": "برنامه با حالت سرور چندکاربره دوباره اجرا می‌شود؛ " +
                        "مرورگر خودکار صفحهٔ راه‌اندازی/ورود را باز می‌کند. داده‌ها همان‌اند و دست‌نخورده می‌مانند.",
        })
        a.Logf("== فعال‌سازی حالت سرور از UI — خروج تمیز برای اجرای مجدد توسط ناظر")
        a.markShutdownRequested()
        time.AfterFunc(400*time.Millisecond, a.requestExit)
}

/* localServerStatus — وضعیت مختصر برای کارت UI حالت Local (GET /api/local/server-mode) */
func (a *App) handleLocalServerModeStatus(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        writeJSON(w, http.StatusOK, map[string]interface{}{
                "supported": true,
                "mode":      "local",
                "multiuser": true,
                "note": "همین یک برنامه می‌تواند به‌صورت سرور چندکاربرهٔ شبکهٔ محلی اجرا شود؛ " +
                        "همهٔ کاربران با حساب و مجوز خودشان از مرورگر وارد می‌شوند.",
        })
}
