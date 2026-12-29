// servermgmt.go — مدیریت چرخهٔ حیات و شبکهٔ سرور از رابط گرافیکی (بخش ۲.۱ تا ۲.۳ مأموریت GUI)
//
// این فایل APIهای «مدیریت ← سرور و اشتراک‌گذاری شبکه» را پیاده می‌کند:
//
//      POST /api/admin/server/restart   — Restart کنترل‌شده (network.manage)
//      POST /api/admin/server/stop     — توقف تمیز سرور (network.manage)
//      GET  /api/admin/network/interfaces — کارت‌های شبکه و IPهای محلی (server.status)
//      POST /api/admin/network/test     — تست اتصال + وضعیت فایروال (server.status)
//      GET/PUT /api/admin/server/autostart — اجرای خودکار با روشن‌شدن ویندوز (network.manage)
//      POST /api/admin/server/service   — نصب/حذف/شروع/توقف/بازیابی سرویس ویندوز (network.manage)
//      GET  /api/admin/server/service-op — نتیجهٔ عملیات نیازمند Elevation (network.manage)
//
// اصل: Backend مرجع نهایی است — UI هرگز نمی‌تواند کنترل‌های امنیتی را دور بزند؛
// همهٔ این مسیرها مجوز خود را از ماتریس RBAC می‌گیرند.
package main

import (
        "encoding/json"
        "fmt"
        "net"
        "net/http"
        "os"
        "path/filepath"
        "sort"
        "strings"
        "sync"
        "sync/atomic"
        "time"
)

/* ---------- نیت Restart (پیش از خروج تمیز در runServerCore بررسی می‌شود) ---------- */

var restartMu sync.Mutex
var restartNewRoot string
var restartWanted int32

/* requestRestartWithRoot — سرور پس از پاسخ، با مسیر دادهٔ جدید دوباره بالا می‌آید */
func (a *App) requestRestartWithRoot(newRoot string) {
        restartMu.Lock()
        restartNewRoot = newRoot
        restartMu.Unlock()
        atomic.StoreInt32(&restartWanted, 1)
        a.markShutdownRequested() /* خروج «درخواستی» است؛ نه خطا */
        time.AfterFunc(250*time.Millisecond, a.requestExit)
}

/* requestRestart — Restart ساده با همان مسیر/آرگومان‌ها */
func (a *App) requestRestart() {
        atomic.StoreInt32(&restartWanted, 1)
        a.markShutdownRequested()
        time.AfterFunc(250*time.Millisecond, a.requestExit)
}

/* jsonDecode — رمزگشایی JSON مشترک */
func jsonDecode(b []byte, v interface{}) error {
        if len(b) == 0 {
                return fmt.Errorf("بدنهٔ خالی")
        }
        return json.Unmarshal(b, v)
}

func restartPending() (bool, string) {
        if atomic.LoadInt32(&restartWanted) != 1 {
                return false, ""
        }
        restartMu.Lock()
        root := restartNewRoot
        restartMu.Unlock()
        return true, root
}

func clearRestart() {
        atomic.StoreInt32(&restartWanted, 0)
        restartMu.Lock()
        restartNewRoot = ""
        restartMu.Unlock()
}

/* serverSelfArgs — آرگومان‌های بازاجرای خود سرور (مسیر/پورت/حالت حفظ می‌شود) */
func (a *App) serverSelfArgs() []string {
        args := []string{}
        if a.ServerGUI {
                args = append(args, "--server-gui")
        } else {
                args = append(args, "--server")
        }
        if a.Root != "" {
                args = append(args, "--data", a.Root)
        }
        if a.Server != nil && a.Server.Port > 0 {
                args = append(args, "--server-port", fmt.Sprintf("%d", a.Server.Port))
        }
        /* فرزند تا آزادشدن قفل Data توسط والد صبر می‌کند (مسابقهٔ قفل) */
        args = append(args, "--wait-parent", fmt.Sprintf("%d", os.Getpid()))
        if a.noBrowserFlag {
                args = append(args, "--no-browser")
        }
        return args
}

/* reexecServerSelf — اجرای نمونهٔ جدید و خروج تمیز این نمونه
(در تست‌ها با تزریق جایگزین می‌شود تا فرایند واقعی تولید نشود) */
var reexecServerSelf = func(args []string) error {
        exe, err := os.Executable()
        if err != nil {
                return err
        }
        return spawnDetachedProcess(exe, args...)
}

/* ---------- POST /api/admin/server/restart ---------- */

func (a *App) handleAdminServerRestart(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("network.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                ip, _ := clientMeta(r)
                if isWindowsService() {
                        /* زیر SCM: فرایند مستقیماً fork نمی‌کند؛ راه‌اندازی مجدد از طریق
                           helper سرویس (Stop + Start توسط SCM) انجام می‌شود. */
                        if err := scheduleServiceRestart(a.Root); err != nil {
                                a.Store.audit(u.ID, u.Username, "server.restart", "server", "", ip, "failed", err.Error())
                                writeErr(w, 500, "زمان‌بندی ری‌استارت سرویس ناموفق:\n"+err.Error())
                                return
                        }
                        a.Store.audit(u.ID, u.Username, "server.restart", "server", "", ip, "ok", "service restart")
                        writeJSON(w, 200, map[string]interface{}{"ok": true, "via": "service"})
                        return
                }
                if err := reexecServerSelf(a.serverSelfArgs()); err != nil {
                        a.Store.audit(u.ID, u.Username, "server.restart", "server", "", ip, "failed", err.Error())
                        writeErr(w, 500, "اجرای نمونهٔ جدید سرور ناموفق:\n"+err.Error())
                        return
                }
                a.Store.audit(u.ID, u.Username, "server.restart", "server", "", ip, "ok", "re-exec")
                writeJSON(w, 200, map[string]interface{}{"ok": true, "via": "re-exec"})
                a.requestRestart()
        }).ServeHTTP(w, r)
}

/* ---------- POST /api/admin/server/stop ---------- */

func (a *App) handleAdminServerStop(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("network.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                ip, _ := clientMeta(r)
                if isWindowsService() {
                        /* سرویس: توقف از طریق SCM (پاسخ تمیز بدون کشتن درخواست جاری) */
                        if err := scheduleServiceStop(a.Root); err != nil {
                                a.Store.audit(u.ID, u.Username, "server.stop", "server", "", ip, "failed", err.Error())
                                writeErr(w, 500, "توقف سرویس ناموفق:\n"+err.Error())
                                return
                        }
                        a.Store.audit(u.ID, u.Username, "server.stop", "server", "", ip, "ok", "service stop")
                        writeJSON(w, 200, map[string]interface{}{"ok": true, "via": "service"})
                        return
                }
                a.Store.audit(u.ID, u.Username, "server.stop", "server", "", ip, "ok", "api shutdown")
                writeJSON(w, 200, map[string]interface{}{"ok": true, "via": "api"})
                /* خروج تمیز پس از نوشتن پاسخ */
                a.markShutdownRequested()
                time.AfterFunc(250*time.Millisecond, a.requestExit)
        }).ServeHTTP(w, r)
}

/* ---------- GET /api/admin/network/interfaces ---------- */

type ifaceInfo struct {
        Name     string `json:"name"`
        IP       string `json:"ip"`
        Private  bool   `json:"private"`
        Loopback bool   `json:"loopback"`
        Version  string `json:"version"`
}

/* localInterfaces — کارت‌های شبکهٔ واقعی این ماشین با IPهایشان */
func localInterfaces() []ifaceInfo {
        out := []ifaceInfo{}
        ifaces, err := net.Interfaces()
        if err != nil {
                return out
        }
        for _, ifc := range ifaces {
                if ifc.Flags&net.FlagUp == 0 {
                        continue
                }
                addrs, err := ifc.Addrs()
                if err != nil {
                        continue
                }
                for _, addr := range addrs {
                        var ip net.IP
                        switch v := addr.(type) {
                        case *net.IPNet:
                                ip = v.IP
                        case *net.IPAddr:
                                ip = v.IP
                        }
                        if ip == nil || ip.IsLinkLocalUnicast() {
                                continue
                        }
                        out = append(out, ifaceInfo{
                                Name: ifc.Name, IP: ip.String(),
                                Private: ip.IsPrivate() && !ip.IsLoopback(), Loopback: ip.IsLoopback(),
                                Version: map[bool]string{true: "6", false: "4"}[ip.To4() == nil],
                        })
                }
        }
        sort.Slice(out, func(i, j int) bool {
                if out[i].Loopback != out[j].Loopback {
                        return !out[i].Loopback
                }
                if out[i].Private != out[j].Private {
                        return out[i].Private
                }
                return out[i].Name < out[j].Name
        })
        return out
}

func (a *App) handleNetworkInterfaces(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("server.status", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                writeJSON(w, 200, map[string]interface{}{"interfaces": localInterfaces()})
        }).ServeHTTP(w, r)
}

/* ---------- POST /api/admin/network/test ---------- */

type netTestResult struct {
        IP      string `json:"ip"`
        OK      bool   `json:"ok"`
        Error   string `json:"error,omitempty"`
}

func (a *App) handleNetworkTest(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("server.status", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                ip, _ := clientMeta(r)
                a.Store.audit(u.ID, u.Username, "server.nettest", "server", "", ip, "ok", "")

                /* ۱) خودآزمایی: اتصال TCP به IP:پورت روی هر کارت شبکهٔ خصوصی */
                tests := []netTestResult{}
                for _, ifc := range localInterfaces() {
                        if !ifc.Private {
                                continue /* Loopback از خود مرورگر تست می‌شود؛ IP عمومی تعمداً تست نمی‌شود */
                        }
                        addr := net.JoinHostPort(ifc.IP, fmt.Sprintf("%d", a.Port))
                        conn, err := net.DialTimeout("tcp", addr, 1500*time.Millisecond)
                        res := netTestResult{IP: ifc.IP, OK: err == nil}
                        if err != nil {
                                res.Error = err.Error()
                        } else {
                                conn.Close()
                        }
                        tests = append(tests, res)
                }

                /* ۲) فایروال ویندوز — قاعدهٔ برنامه‌محور ما موجود است؟ (بدون نیاز به Elevation) */
                fw, fwErr := firewallRuleStatus(a.Port)

                /* ۳) CIDRهای مجاز به زبان قابل فهم */
                cidrs := []map[string]interface{}{}
                if a.Server != nil {
                        for _, c := range a.Server.AllowedCIDRs {
                                if m := describeCIDR(c); m != nil {
                                        cidrs = append(cidrs, m)
                                }
                        }
                }

                writeJSON(w, 200, map[string]interface{}{
                        "selfTests": tests,
                        "firewall":  fw,
                        "firewallError": fwErr,
                        "cidrs":     cidrs,
                        "listen":    a.Server.Listen,
                        "port":      a.Port,
                        "enabled":   a.Server.Enabled,
                        "note": "خودآزمایی از خود رایانهٔ سرور انجام می‌شود؛ برای اطمینان نهایی، " +
                                "آدرس را از یک رایانهٔ دیگر در همان شبکه باز کنید.",
                })
        }).ServeHTTP(w, r)
}

/* describeCIDR — «۱۹۲.۱۶۸.۱.۰/۲۴» → بازهٔ قابل فهم + شمار آدرس‌ها */
func describeCIDR(s string) map[string]interface{} {
        _, ipnet, err := net.ParseCIDR(strings.TrimSpace(s))
        if err != nil {
                return nil
        }
        base := ipnet.IP
        ones, bits := ipnet.Mask.Size()
        if ones == bits {
                return map[string]interface{}{"cidr": s, "from": base.String(), "to": base.String(), "hosts": 1}
        }
        last := make(net.IP, len(base))
        copy(last, base)
        for i := range last {
                last[i] = base[i] | ^ipnet.Mask[i]
        }
        hosts := uint64(1)
        if bits-ones >= 64 {
                hosts = 0
        } else {
                hosts = (uint64(1) << uint(bits-ones)) - 2
        }
        return map[string]interface{}{
                "cidr": s, "from": base.String(), "to": last.String(), "hosts": hosts,
        }
}

/* ---------- Autostart ---------- */

func (a *App) handleAdminAutostart(w http.ResponseWriter, r *http.Request) {
        switch r.Method {
        case http.MethodGet:
                a.requirePerm("server.status", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        enabled, mode, supported := autostartStatus(a.Root)
                        writeJSON(w, 200, map[string]interface{}{
                                "enabled": enabled, "mode": mode, "supported": supported,
                        })
                }).ServeHTTP(w, r)
        case http.MethodPut:
                a.requirePerm("network.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                        body, _ := readBody(r, 4096)
                        var p struct {
                                Enabled *bool  `json:"enabled"`
                                Mode    string `json:"mode"`
                        }
                        if jsonUnmarshalStrict(body, &p) != nil {
                                writeErr(w, 400, "درخواست نامعتبر")
                                return
                        }
                        if p.Enabled == nil {
                                writeErr(w, 400, "مقدار enabled لازم است.")
                                return
                        }
                        ip, _ := clientMeta(r)
                        if err := setServerAutostart(*p.Enabled, a.Root); err != nil {
                                a.Store.audit(u.ID, u.Username, "server.autostart", "server", "", ip, "failed", err.Error())
                                writeErr(w, 500, "تغییر اجرای خودکار ناموفق:\n"+err.Error())
                                return
                        }
                        a.Store.audit(u.ID, u.Username, "server.autostart", "server", "", ip, "ok",
                                fmt.Sprintf("enabled=%v", *p.Enabled))
                        enabled, mode, _ := autostartStatus(a.Root)
                        writeJSON(w, 200, map[string]interface{}{"ok": true, "enabled": enabled, "mode": mode})
                }).ServeHTTP(w, r)
        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}

/* jsonUnmarshalStrict — alias برای خوانایی */
func jsonUnmarshalStrict(b []byte, v interface{}) error {
        return jsonDecode(b, v)
}

/* ---------- سرویس ویندوز (نصب/حذف/...) از UI ---------- */

/*
POST /api/admin/server/service  {action: install|remove|start|stop|repair}

(2.1.0) عملیات در ماشین حالت اجرا می‌شود: pending → uac-requested → running
→ success|failed|cancelled|timeout. پاسخ فوراً برمی‌گردد با requestId؛
UI با GET /api/admin/server/service-op?id=<requestId> پیشرفت را دنبال می‌کند.
«موفق» یعنی عملیات انجام و «راستی‌آزمایی مستقل» (وضعیت واقعی SCM) شده است.
*/
func (a *App) handleAdminServiceOp(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("network.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                body, _ := readBody(r, 4096)
                var p struct {
                        Action    string `json:"action"`
                        StartType string `json:"startType"` /* فقط برای action=set-startup */
                }
                if jsonDecode(body, &p) != nil || p.Action == "" {
                        writeErr(w, 400, "نام عملیات (action) لازم است.")
                        return
                }
                ip, _ := clientMeta(r)
                reqID, err := a.beginServiceOp(p.Action, p.StartType, a.Root)
                if err != nil {
                        a.Store.audit(u.ID, u.Username, "server.service", "server", "", ip, "failed",
                                p.Action+": "+err.Error())
                        writeErr(w, 500, err.Error())
                        return
                }
                a.Store.audit(u.ID, u.Username, "server.service", "server", "", ip, "ok",
                        p.Action+func() string {
                                if p.StartType != "" {
                                        return "/" + p.StartType
                                }
                                return ""
                        }()+" ("+reqID+")")
                writeJSON(w, 200, map[string]interface{}{
                        "ok": true, "action": p.Action, "accepted": true,
                        "requestId": reqID, "state": string(elevPending),
                })
        }).ServeHTTP(w, r)
}

/* GET /api/admin/server/service-op?id=<requestId> — وضعیت ماشین حالت عملیات
   (سازگاری: بدون id آخرین عملیات؛ فیلدهای قدیمی action/ok هم باقی‌اند) */
func (a *App) handleAdminServiceOpResult(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("network.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                store, _ := a.elevOpsEnsure()
                var rec *elevOpRecord
                var found bool
                if id := strings.TrimSpace(r.URL.Query().Get("id")); id != "" {
                        rec, found = store.Get(id)
                } else {
                        rec, found = store.Latest()
                }
                if !found {
                        writeJSON(w, 200, map[string]interface{}{"available": false})
                        return
                }
                out := map[string]interface{}{
                        "available": true,
                        "id":        rec.ID,
                        "kind":      rec.Kind,
                        "action":    rec.Kind + "-" + rec.Action,
                        "op":        rec.Action,
                        "state":     string(rec.State),
                        "ok":        rec.State == elevSuccess,
                        "createdAt": rec.CreatedAt,
                        "updatedAt": rec.UpdatedAt,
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
                if rec.Result != nil {
                        out["helperOk"] = rec.Result.OK
                }
                writeJSON(w, 200, out)
        }).ServeHTTP(w, r)
}

/* ---------- POST /api/admin/server/switch-local (فاز ۳ VISTORA §۷) ----------

بازگشت به حالت تک‌کاربره از داخل UI سرور: نمونهٔ جدید با حالت عادی (ناظر+موتور)
اجرا و مرورگر خودکار باز می‌شود؛ سپس سرور تمیز خاموش می‌شود. داده‌ها همان Data
مشترک‌اند — هیچ کپی/دیتابیس دومی ساخته نمی‌شود.
*/
/* ---------- (2.1.4 §۱.۴) گارد عملیات تغییر حالت — فقط یک چرخه در هر عمر فرایند ---------- */

/* markModeSwitchRequested — true یعنی «اولین درخواست»؛ false یعنی از قبل در جریان است. */
func (a *App) markModeSwitchRequested() bool {
        return atomic.CompareAndSwapInt32(&a.modeSwitchRequested, 0, 1)
}

func (a *App) clearModeSwitchRequested() {
        atomic.StoreInt32(&a.modeSwitchRequested, 0)
}

func (a *App) handleAdminSwitchLocal(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("network.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                if isWindowsService() {
                        writeErr(w, 400, "این عملیات در حالت سرویس ویندوز معنا ندارد.\n"+
                                "ابتدا سرویس را متوقف کنید و برنامه را مستقیم اجرا کنید.")
                        return
                }
                /* (2.1.4 §۱.۴) ضد درخواست تکراری: دومین POST → 409 (بدون spawn دوم) */
                if !a.markModeSwitchRequested() {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "server.switch-local", "server", "", ip, "denied",
                                "عملیات تغییر حالت از قبل در جریان است")
                        writeErr(w, http.StatusConflict, "عملیات تغییر حالت از قبل در جریان است؛ چند لحظه صبر کنید.")
                        return
                }
                ip, _ := clientMeta(r)
                /* نمونهٔ جدید: همان EXE با حالت عادی (ناظر Local)؛ ناظرِ جدید ابتدا مرگ کامل
                   والد را صبر می‌کند (2.1.4 — رفع باگ reuse سرورِ در حال خروج) و بعد موتور
                   Local را روی پورت پایدار اجرا می‌کند. */
                args := []string{"--data", a.Root, "--wait-parent", fmt.Sprintf("%d", os.Getpid())}
                if err := reexecServerSelf(args); err != nil {
                        a.clearModeSwitchRequested()
                        a.Store.audit(u.ID, u.Username, "server.switch-local", "server", "", ip, "failed", err.Error())
                        writeErr(w, 500, "اجرای نمونهٔ جدید تک‌کاربره ناموفق:\n"+err.Error())
                        return
                }
                a.Store.audit(u.ID, u.Username, "server.switch-local", "server", "", ip, "ok", "")
                writeJSON(w, 200, map[string]interface{}{"ok": true, "via": "re-exec"})
                a.markShutdownRequested()
                time.AfterFunc(250*time.Millisecond, a.requestExit)
        }).ServeHTTP(w, r)
}

/* ---------- POST /api/admin/network/firewall (فاز ۳ VISTORA §۸ + 2.1.0) ----------

افزودن/حذف قاعدهٔ فایروال ویندوز — همان ماشین حالت Elevated:
شناسهٔ درخواست یکتا، پورت/CIDR صریح از سرورِ زنده (نه دیسک)،
راستی‌آزمایی واقعی قاعده پس از عملیات، timeout صادقانه.
*/
func (a *App) handleAdminFirewallOp(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        a.requirePerm("network.manage", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
                body, _ := readBody(r, 4096)
                var p struct {
                        Action string `json:"action"`
                }
                if jsonDecode(body, &p) != nil || (p.Action != "add" && p.Action != "remove") {
                        writeErr(w, 400, "عملیات فایروال باید add یا remove باشد.")
                        return
                }
                var cidrs []string
                if a.Server != nil {
                        cidrs = a.Server.parseAllowedCIDRStrings()
                }
                ip, _ := clientMeta(r)
                reqID, err := a.beginFirewallOp(p.Action, a.Root, a.Port, cidrs)
                if err != nil {
                        a.Store.audit(u.ID, u.Username, "server.firewall", "server", "", ip, "failed",
                                p.Action+": "+err.Error())
                        writeErr(w, 500, err.Error())
                        return
                }
                a.Store.audit(u.ID, u.Username, "server.firewall", "server", "", ip, "ok", p.Action+" ("+reqID+")")
                writeJSON(w, 200, map[string]interface{}{
                        "ok": true, "action": p.Action, "accepted": true,
                        "requestId": reqID, "state": string(elevPending),
                })
        }).ServeHTTP(w, r)
}

/* ---------- گسترش وضعیت سرور (بخش ۲.۱) ---------- */

func (a *App) serverStatusExtras() map[string]interface{} {
        extras := map[string]interface{}{}
        /* نشست‌های فعال */
        if n, err := a.Store.activeSessionCount(); err == nil {
                extras["activeSessions"] = n
        } else {
                extras["activeSessions"] = 0
        }
        /* IPهای محلی + آدرس‌های کلاینت */
        ifaces := localInterfaces()
        extras["localIPs"] = ifaces
        urls := []map[string]interface{}{}
        if a.Server.Enabled {
                for _, ifc := range ifaces {
                        if ifc.Private {
                                urls = append(urls, map[string]interface{}{
                                        "ip": ifc.IP, "name": ifc.Name,
                                        "url": fmt.Sprintf("http://%s:%d/", ifc.IP, a.Port),
                                })
                        }
                }
        }
        extras["clientUrls"] = urls
        /* نیاز به Restart؟ — پیکربندی ذخیره‌شده روی دیسک با «چیزی که Listener
           در زمان راه‌اندازی با آن بسته شد» مقایسه می‌شود (نه پیکربندی زنده؛
           PATCH پیکربندی زنده را هم‌زمان عوض می‌کند اما Listener قدیمی می‌ماند). */
        restartNeeded := false
        if _, statErr := os.Stat(serverConfigPath(a.Root)); statErr == nil {
                if disk, err := loadServerConfig(a.Root); err == nil {
                        restartNeeded = disk.Enabled != a.boundEnabled ||
                                disk.Listen != a.boundListen || disk.Port != a.boundPort ||
                                disk.TLSCertFile != a.boundTLSCert || disk.TLSKeyFile != a.boundTLSKey
                }
        }
        extras["restartNeeded"] = restartNeeded
        /* آخرین خطای راه‌اندازی (اگر فایل STARTUP-ERROR موجود باشد) */
        extras["lastStartupError"] = readStartupErrorFile(a.Root)
        /* سرویس ویندوز + اجرای خودکار + فایروال */
        svc := serviceStatusInfo()
        extras["service"] = svc
        en, mode, supported := autostartStatus(a.Root)
        extras["autostart"] = map[string]interface{}{"enabled": en, "mode": mode, "supported": supported}
        fw, fwErr := firewallRuleStatus(a.Port)
        extras["firewall"] = fw
        if fwErr != "" {
                extras["firewallError"] = fwErr
        }
        /* حالت اجرا + هشدار HTTP (بدون درخواست TLS — بخش ۲.۲) */
        if a.Server.TLSEnabled() {
                extras["transportWarning"] = ""
        } else {
                extras["transportWarning"] = "ارتباط با HTTP رمزنگاری نمی‌شود؛ فقط برای شبکهٔ محلی قابل استفاده است " +
                        "و روی اینترنت عمومی پشتیبانی نمی‌شود."
        }
        extras["mode"] = a.runMode()
        return extras
}

func (a *App) runMode() string {
        switch {
        case isWindowsService():
                return "service"
        case a.ServerGUI:
                return "server-gui"
        default:
                return "server"
        }
}

/* readStartupErrorFile — فایل راهنمای خطای راه‌اندازی (اگر مانده باشد) */
func readStartupErrorFile(root string) string {
        b, err := os.ReadFile(filepath.Join(root, "STARTUP-ERROR.txt"))
        if err != nil {
                return ""
        }
        return string(b)
}
