// setupnet.go — (۳.۰ Wizard گام ۳/۴) نقاط پایانی شبکه و فایروال در فاز راه‌اندازی اولیه
//
// الگوی گیت یکسان با setupwizard.go (توکن/پوشهٔ داده):
//   ۱) فقط Loopback — تا وقتی شبکه پیکربندی نشده، سرور فقط از خودش در دسترس است؛
//   ۲) فقط پیش از ساخت اولین مدیر کل (بعد از آن، مسیرهای ادمین authed مرجع‌اند)؛
//   ۳) همهٔ رویدادها Audit می‌شوند؛ توکن خام هرگز لاگ نمی‌شود.
//
// مسیرها (روی mux عمومی اما گیت‌دار):
//   GET  /api/setup/network/interfaces — کارت‌های شبکه + IPها + پیکربندی فعلی
//   POST /api/setup/network            — ذخیرهٔ enabled/listen/port/allowedCidrs
//                                        (+ بررسی اشغال پورت) و Restart تأخیری
//   POST /api/setup/network/firewall   — ساخت/حذف قاعدهٔ فایروال پورت (Elevop/UAC)
package main

import (
        "fmt"
        "net"
        "net/http"
        "strings"
)

/* گیت مشترک: Loopback + پیش از مدیرکل + Audit */
func (a *App) setupNetGate(w http.ResponseWriter, r *http.Request, action string) bool {
        ip, _ := clientMeta(r)
        if !remoteLoopback(r) {
                a.Store.audit("", "", "setup.network", "server", "", ip, "denied",
                        "درخواست "+action+" از راه دور در فاز راه‌اندازی")
                writeErr(w, 403, "تنظیمات شبکه در فاز راه‌اندازی فقط از خودِ رایانهٔ سرور ممکن است.")
                return false
        }
        if n, _ := a.Store.countActiveSuperAdmins(); n > 0 {
                a.Store.audit("", "", "setup.network", "server", "", ip, "denied",
                        "راه‌اندازی اولیه تمام شده است: "+action)
                writeErr(w, 403, "راه‌اندازی اولیه تمام شده است؛ تنظیمات شبکه از پنل مدیریت انجام می‌شود.")
                return false
        }
        return true
}

/* ---------- GET /api/setup/network/interfaces ---------- */

func (a *App) handleSetupNetworkInterfaces(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        if !a.setupNetGate(w, r, "interfaces") {
                return
        }
        cfg := a.Server
        if cfg == nil {
                writeErr(w, 500, "پیکربندی سرور آماده نیست.")
                return
        }
        writeJSON(w, 200, map[string]interface{}{
                "interfaces": localInterfaces(),
                "enabled":    cfg.Enabled,
                "listen":     cfg.Listen,
                "port":       cfg.Port,
                "allowedCidrs": cfg.parseAllowedCIDRStrings(),
                "loopbackClient": remoteLoopback(r),
        })
}

/* ---------- POST /api/setup/network ---------- */

/*
handleSetupNetworkApply — ذخیرهٔ تنظیمات شبکهٔ سرور در فاز Wizard.

بدنه: {"enabled": bool, "listen": "0.0.0.0"|"127.0.0.1"|IP محلی,
       "port": 1024..65535, "allowedCidrs": ["..."] (اختیاری)}

پس از ذخیرهٔ موفق، سرور Restart تأخیری می‌شود (الگوی data-folder) تا
شنود با نشانی جدید انجام شود؛ UI باید چرخهٔ بازگشت را مدیریت کند:
انتظار توقف → poll سلامت روی آدرس جدید → ادامهٔ Wizard.
*/
func (a *App) handleSetupNetworkApply(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        if !a.setupNetGate(w, r, "apply") {
                return
        }
        cfg := a.Server
        if cfg == nil {
                writeErr(w, 500, "پیکربندی سرور آماده نیست.")
                return
        }
        body, _ := readBody(r, 4096)
        var p struct {
                Enabled       *bool    `json:"enabled"`
                Listen        string   `json:"listen"`
                Port          int      `json:"port"`
                AllowedCidrs  []string `json:"allowedCidrs"`
        }
        if jsonUnmarshalStrict(body, &p) != nil {
                writeErr(w, 400, "درخواست نامعتبر")
                return
        }
        if p.Enabled == nil {
                writeErr(w, 400, "مقدار enabled لازم است.")
                return
        }

        /* اعتبارسنجی Listen — همان قواعد PATCH ادمین (adminapi.go) */
        listen := strings.TrimSpace(p.Listen)
        if listen == "" {
                listen = "127.0.0.1"
        }
        if listen != "127.0.0.1" && listen != "localhost" && listen != "0.0.0.0" && !a.isLocalIP(listen) {
                writeErr(w, 400, "نشانی شنود باید 127.0.0.1، localhost، 0.0.0.0 یا یکی از IPهای همین رایانه باشد.")
                return
        }
        if *p.Enabled && (listen == "127.0.0.1" || listen == "localhost") {
                writeErr(w, 400, "برای دسترسی سایر رایانه‌ها، Listen باید 0.0.0.0 یا IP شبکهٔ این رایانه باشد.")
                return
        }

        /* اعتبارسنجی پورت + بررسی اشغال */
        port := p.Port
        if port == 0 {
                port = cfg.Port
        }
        if port < 1024 || port > 65535 {
                writeErr(w, 400, "پورت باید بین 1024 و 65535 باشد.")
                return
        }
        if port != a.Port {
                if ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port)); err != nil {
                        writeErr(w, 409, fmt.Sprintf("پورت %d روی این رایانه اشغال است؛ پورت دیگری انتخاب کنید.", port))
                        return
                } else {
                        _ = ln.Close()
                }
        }

        /* CIDRها — همان اعتبارسنجی PATCH ادمین */
        for _, c := range p.AllowedCidrs {
                if _, _, err := net.ParseCIDR(strings.TrimSpace(c)); err != nil {
                        writeErr(w, 400, "محدودهٔ IP نامعتبر: "+c)
                        return
                }
        }

        /* ذخیره */
        cfg.Enabled = *p.Enabled
        cfg.Listen = listen
        cfg.Port = port
        if p.AllowedCidrs != nil {
                cfg.AllowedCIDRs = p.AllowedCidrs
        }
        if err := saveServerConfig(a.Root, cfg); err != nil {
                writeErr(w, 500, "ذخیرهٔ تنظیمات سرور ناموفق:\n"+err.Error())
                return
        }

        ip, _ := clientMeta(r)
        a.Store.audit("", "", "setup.network", "server", "", ip, "ok",
                fmt.Sprintf("enabled=%v listen=%s port=%d", cfg.Enabled, cfg.Listen, cfg.Port))

        /* نشانی‌های پس از اعمال (پیش‌نمایش صادقانه) */
        urls := []map[string]interface{}{}
        for _, ifc := range localInterfaces() {
                if ifc.Private {
                        urls = append(urls, map[string]interface{}{
                                "ip": ifc.IP, "name": ifc.Name,
                                "url": fmt.Sprintf("http://%s:%d/", ifc.IP, cfg.Port),
                        })
                }
        }
        if len(urls) == 0 {
                urls = append(urls, map[string]interface{}{
                        "ip": "127.0.0.1", "name": "loopback",
                        "url": fmt.Sprintf("http://127.0.0.1:%d/", cfg.Port),
                })
        }

        writeJSON(w, 200, map[string]interface{}{
                "ok":            true,
                "restartNeeded": true,
                "enabled":       cfg.Enabled,
                "listen":        cfg.Listen,
                "port":          cfg.Port,
                "clientUrls":    urls,
                "transportWarning": transportWarningText(cfg),
        })

        /* Restart واقعی — پس از ارسال کامل پاسخ؛ نمونهٔ جدید با پورت تازه (۳.۰) */
        a.triggerRestartDetached("")
}

/* transportWarningText — هشدار HTTP (مأموریت امنیت ۳.۰) */
func transportWarningText(cfg *ServerConfig) string {
        if cfg.TLSEnabled() {
                return ""
        }
        return "ارتباط با HTTP رمزنگاری نمی‌شود؛ فقط برای شبکهٔ محلی قابل استفاده است " +
                "و روی اینترنت عمومی بدون لایهٔ حفاظتی نباید منتشر شود."
}

/* ---------- GET /api/setup/network/firewall?id=<reqID> ----------

پیگیری نتیجهٔ عملیات فایروال در فاز Wizard — مشابه handleAdminServiceOpResult
اما بدون نیاز به نشست (چون مدیر کل هنوز ساخته نشده است). فقط Loopback و فقط
پیش از مدیرکل؛ پس از آن مسیر authed مرجع است. */
func (a *App) handleSetupNetworkFirewallResult(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        if !a.setupNetGate(w, r, "firewall-result") {
                return
        }
        id := strings.TrimSpace(r.URL.Query().Get("id"))
        store, _ := a.elevOpsEnsure()
        if store == nil || id == "" {
                writeJSON(w, 200, map[string]interface{}{"available": false})
                return
        }
        rec, found := store.Get(id)
        if !found {
                writeJSON(w, 200, map[string]interface{}{"available": false})
                return
        }
        out := map[string]interface{}{
                "available":  true,
                "id":         rec.ID,
                "kind":       rec.Kind,
                "state":      string(rec.State),
                "ok":         rec.State == elevSuccess,
                "createdAt":  rec.CreatedAt,
                "updatedAt":  rec.UpdatedAt,
                "deadlineSec": rec.Deadline,
        }
        if rec.Error != "" {
                out["error"] = rec.Error
        }
        if rec.Detail != "" {
                out["detail"] = rec.Detail
        }
        if rec.Verify != nil {
                out["verify"] = rec.Verify
        }
        writeJSON(w, 200, out)
}

/*
handleSetupNetworkFirewall — ساخت/حذف قاعدهٔ فایروال پورتِ پیکربندی‌شده.

از ماشین حالت Elevated استفاده می‌کند (مانند پنل ادمین): پاسخ فوری با
requestId؛ UAC روی خود سرور ظاهر می‌شود و UI با GET /api/admin/server/service-op
نتیجهٔ واقعی را می‌خواند (پس از ساخت مدیرکل هم همان مسیر معتبر است).
*/
func (a *App) handleSetupNetworkFirewall(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        if !a.setupNetGate(w, r, "firewall") {
                return
        }
        body, _ := readBody(r, 4096)
        var p struct {
                Action string `json:"action"`
        }
        if jsonUnmarshalStrict(body, &p) != nil || (p.Action != "add" && p.Action != "remove") {
                writeErr(w, 400, "عملیات فایروال باید add یا remove باشد.")
                return
        }
        cfg := a.Server
        if cfg == nil {
                writeErr(w, 500, "پیکربندی سرور آماده نیست.")
                return
        }
        ip, _ := clientMeta(r)
        reqID, err := a.beginFirewallOp(p.Action, a.Root, cfg.Port, cfg.parseAllowedCIDRStrings())
        if err != nil {
                a.Store.audit("", "", "setup.network", "server", "", ip, "failed",
                        "firewall "+p.Action+": "+err.Error())
                writeErr(w, 500, err.Error())
                return
        }
        a.Store.audit("", "", "setup.network", "server", "", ip, "ok", "firewall "+p.Action+" ("+reqID+")")
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "action": p.Action, "accepted": true,
                "requestId": reqID, "state": string(elevPending),
                "poll": "/api/setup/network/firewall/result?id=" + reqID,
                "note": "نتیجهٔ عملیات پس از تأیید UAC از مسیر poll قابل پیگیری است.",
        })
}
