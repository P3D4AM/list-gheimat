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
//
// (2.1.4 §۱.۵) همین مسیرها روی mux حالت Server هم ثبت شده‌اند تا UI کهنه یا
// درخواست تکراری، پاسخ «کنترل‌شده و تفکیک‌شده» بگیرد: فعال‌سازی → 409؛
// server-mode → وضعیت صادقانه. Middleware احراز هویت دست‌نخورده است.
package main

import (
	"encoding/json"
	"fmt"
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

/* takeLocalRestartIntent — خواندن و مصرف نیت (ناظر، پس از خروج تمیز موتور)
 *
 * (2.1.4 §۱.۴) تازگی نیت: نیتی که بیش از localRestartIntentTTL (۵ دقیقه) از آن
 * گذشته باشد رد می‌شود — نیتِ مانده از یک فعال‌سازی ناتمام (مثلاً قطع برق موتور
 * در میانه) نباید ساعات بعد با اولین «خروج تمیز» ترِی، غافلگیرانه سرور اجرا کند. */
func takeLocalRestartIntent(root string) (string, bool) {
	b, err := os.ReadFile(localRestartPath(root))
	if err != nil {
		return "", false
	}
	_ = os.Remove(localRestartPath(root))
	var m struct {
		Mode string `json:"mode"`
		At   string `json:"at"`
	}
	if json.Unmarshal(b, &m) != nil || m.Mode == "" {
		return "", false
	}
	if m.At != "" {
		if at, err := time.Parse(time.RFC3339, m.At); err == nil {
			if time.Since(at) > localRestartIntentTTL {
				return "", false
			}
		}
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

(2.1.4 §۱.۴) درخواست تکراری در همان عمر فرایند → 409؛ فقط یک چرخهٔ تغییر حالت.
(2.1.4 §۱.۳) پاسخ شامل نشانی سرور آینده است تا پنجرهٔ محلیِ در حال بسته‌شدن،
لینک روشنی برای کاربر داشته باشد.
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
	/* (2.1.4) ضد درخواست تکراری: فقط یک بار در هر عمر فرایند */
	if !a.markModeSwitchRequested() {
		writeErr(w, http.StatusConflict, "عملیات تغییر حالت از قبل در جریان است؛ چند لحظه صبر کنید.")
		return
	}
	if err := writeLocalRestartIntent(a.Root, "server-gui"); err != nil {
		a.clearModeSwitchRequested()
		writeErr(w, http.StatusInternalServerError, "نوشتن درخواست تغییر حالت ناموفق بود:\n"+err.Error())
		return
	}
	/* نشانی سرور آینده — از پیکربندی همان Data (پیش‌فرض 47700) */
	serverURL := ""
	if cfg, err := loadServerConfig(a.Root); err == nil && cfg.Port > 0 {
		serverURL = fmt.Sprintf("http://127.0.0.1:%d/", cfg.Port)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"mode":      "server-gui",
		"serverUrl": serverURL,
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

/* ---------- (2.1.4 §۱.۵) همان مسیرها روی موتورِ سرور — پاسخ تفکیک‌شده ---------- */

/*
handleLocalActivateServerOnServer — POST /api/local/activate-server در حالت Server.

UI کهنه/دو پنجره/درخواست تکراری نباید 404 خام بگیرد؛ برنامه هم‌اکنون سرور است —
این عملیات با وضعیت جاری «تعارض» دارد → 409 با پیام روشن (پشت Middleware احراز
هویت: بی‌نشست 401، با نشست 409). هیچ عملی انجام نمی‌شود.
*/
func (a *App) handleLocalActivateServerOnServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	u := userFrom(r)
	if u == nil { /* دفاع در عمق — authz باید جلوی این را گرفته باشد */
		writeErr(w, http.StatusUnauthorized, "ورود لازم است")
		return
	}
	ip, _ := clientMeta(r)
	a.Store.audit(u.ID, u.Username, "local.activate-server", "server", "", ip, "denied",
		"برنامه هم‌اکنون در حالت سرور است")
	writeErr(w, http.StatusConflict,
		"برنامه هم‌اکنون در حالت سرور چندکاربره اجرا می‌شود؛ فعال‌سازی دوباره لازم نیست.\n"+
			"برای بازگشت به حالت تک‌کاربره از «مدیریت ← سرور و شبکه ← بازگشت به حالت تک‌کاربره» استفاده کنید.")
}

/* handleLocalServerModeOnServer — GET /api/local/server-mode در حالت Server:
وضعیت صادقانه به‌جای 404 خام (پرس‌وجوی سالم برای ابزارها/تست‌ها). */
func (a *App) handleLocalServerModeOnServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"supported": true,
		"mode":      "server",
		"multiuser": true,
		"note": "برنامه در حالت سرور چندکاربره اجرا می‌شود؛ " +
			"مدیریت سرور از پنل «مدیریت ← سرور و شبکه» انجام می‌شود.",
	})
}
