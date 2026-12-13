//go:build windows

// svc_mgmt_windows.go — مدیریت واقعی سرویس ویندوز و فایروال از UI (بخش ۲.۳ و ۲.۲)
//
// همهٔ نصب/حذف/شروع/توقف با کتابخانهٔ رسمی Service Control Manager انجام
// می‌شود (golang.org/x/sys/windows/svc/mgr) — نه «sc create» در BAT.
// موتور خودش پروتکل SCM را پیاده کرده (svc_windows.go)، پس سرویسِ ثبت‌شده
// یک سرویس واقعی است: Start/Stop/Shutdown + Recovery پس از خرابی.
//
// عملیات‌های تغییردهنده Elevation می‌خواهند: فقط «همان عملیات» با UAC
// اجرا می‌شود (کل برنامه هرگز بی‌دلیل Admin نیست).
package main

import (
        "encoding/json"
        "fmt"
        "os"
        "os/exec"
        "path/filepath"
        "strings"
        "syscall"
        "time"
        "unsafe"

        "golang.org/x/sys/windows"
        "golang.org/x/sys/windows/svc"
        "golang.org/x/sys/windows/svc/mgr"
)

const (
        createNewProcessGroup = 0x00000200
        detachedProcess       = 0x00000008
)

/* فرایند بازاجرای سرور: مستقل از والد (DETACHED + گروه پروسهٔ جدید) */
var windowsSysProcDetached = &syscall.SysProcAttr{
        CreationFlags: createNewProcessGroup | detachedProcess,
        HideWindow:    true,
}

const fwRuleName = "VISTORA Server"

/* سرویس قدیمی v1.x — در نصب سرویس VISTORA حذف می‌شود تا دو سرویس
 * هم‌زمان روی یک Data نداشته باشیم (مأموریت VISTORA: سازگاری نصب قدیم). */
const legacySvcName = LegacyName

/* ---------- وضعیت سرویس (بدون نیاز به Elevation) ---------- */

/*
serviceStatusInfo — وضعیت لحظه‌ای سرویس VISTORA برای نمایش در UI.
خواندن وضعیت با دسترسی حداقلی (SC_MANAGER_CONNECT + SERVICE_QUERY_*) انجام
می‌شود؛ کاربر عادی هم می‌تواند وضعیت را ببیند.
*/
func serviceStatusInfo() map[string]interface{} {
        out := map[string]interface{}{"supported": true, "installed": false}
        // اتصال فقط‌خواندنی
        h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
        if err != nil {
                out["error"] = "اتصال به Service Control Manager ناموفق: " + err.Error()
                return out
        }
        defer windows.CloseServiceHandle(h)
        nameP, err := windows.UTF16PtrFromString(svcName)
        if err != nil {
                out["error"] = err.Error()
                return out
        }
        sh, err := windows.OpenService(h, nameP, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
        if err != nil {
                return out /* نصب نیست — عادی است */
        }
        defer windows.CloseServiceHandle(sh)
        var st windows.SERVICE_STATUS
        if err := windows.QueryServiceStatus(sh, &st); err != nil {
                out["error"] = err.Error()
                return out
        }
        out["installed"] = true
        switch st.CurrentState {
        case windows.SERVICE_RUNNING:
                out["running"] = true
                out["state"] = "running"
        case windows.SERVICE_STOPPED:
                out["running"] = false
                out["state"] = "stopped"
        case windows.SERVICE_START_PENDING:
                out["running"] = true
                out["state"] = "start-pending"
        case windows.SERVICE_STOP_PENDING:
                out["running"] = false
                out["state"] = "stop-pending"
        default:
                out["running"] = false
                out["state"] = fmt.Sprintf("state-%d", st.CurrentState)
        }
        /* نوع شروع (خودکار با روشن‌شدن ویندوز؟) — بافر QUERY_SERVICE_CONFIG */
        var needed uint32
        buf := make([]byte, 1024)
        if err := windows.QueryServiceConfig(sh, (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0])), uint32(len(buf)), &needed); err == nil {
                cfg := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
                out["startType"] = map[uint32]string{
                        windows.SERVICE_AUTO_START:   "auto",
                        windows.SERVICE_DEMAND_START: "manual",
                        windows.SERVICE_DISABLED:     "disabled",
                }[cfg.StartType]
        }
        return out
}

func hiddenSysProcAttr() *syscall.SysProcAttr {
        return &syscall.SysProcAttr{HideWindow: true}
}

/* ---------- عملیات‌های Elevated (از طریق فرایند کمکی) ---------- */

/*
requestServiceOp — درخواست عملیات سرویس از UI.

اگر فرایند جاری Elevated است، مستقیماً انجام می‌شود؛ در غیر این صورت
«همان عملیات» با ShellExecute runas (UAC) اجرا می‌شود و نتیجه در
<Data>/settings/service-op.json نوشته می‌شود تا UI بخواند.
*/
func requestServiceOp(action, root string) error {
        switch action {
        case "install", "remove", "start", "stop", "restart", "repair":
        default:
                return fmt.Errorf("عملیات نامعتبر: %s", action)
        }
        if isElevated() {
                return performServiceOp(action, root)
        }
        if err := runElevatedHelper("--service-op", action, "--data", root); err != nil {
                return fmt.Errorf("اجرای عملیات با دسترسی Administrator ناموفق (UAC رد شد؟):\n%v", err)
        }
        return nil
}

/* isElevated — آیا فرایند جاری Administrator است؟ */
func isElevated() bool {
        var token windows.Token
        if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
                return false
        }
        defer token.Close()
        return token.IsElevated()
}

/* runElevatedHelper — اجرای خودِ EXE با UAC برای فقط همین عملیات */
func runElevatedHelper(args ...string) error {
        exe, err := os.Executable()
        if err != nil {
                return err
        }
        verb, _ := windows.UTF16PtrFromString("runas")
        file, _ := windows.UTF16PtrFromString(exe)
        params := strings.Join(quoteArgs(args), " ")
        parm, _ := windows.UTF16PtrFromString(params)
        return windows.ShellExecute(0, verb, file, parm, nil, windows.SW_HIDE)
}

func quoteArgs(args []string) []string {
        out := make([]string, len(args))
        for i, a := range args {
                if strings.ContainsAny(a, " \t") {
                        out[i] = `"` + a + `"`
                } else {
                        out[i] = a
                }
        }
        return out
}

/* performServiceOp — عملیات واقعی روی SCM (نیازمند Elevation) */
func performServiceOp(action, root string) error {
        m, err := mgr.Connect()
        if err != nil {
                return fmt.Errorf("اتصال به Service Control Manager (نیازمند Administrator): %v", err)
        }
        defer m.Disconnect()

        switch action {
        case "install":
                return serviceInstall(m, root)
        case "remove":
                return serviceRemove(m)
        case "start":
                return serviceStart(m)
        case "stop":
                return serviceStop(m)
        case "restart":
                if err := serviceStop(m); err != nil {
                        return err
                }
                return serviceStart(m)
        case "repair":
                _ = serviceRemove(m) /* اگر نبود، بی‌صدا رد می‌شود */
                return serviceInstall(m, root)
        }
        return fmt.Errorf("عملیات ناشناخته: %s", action)
}

func serviceInstall(m *mgr.Mgr, root string) error {
        exe, err := os.Executable()
        if err != nil {
                return err
        }
        /* سرویس موجود را تازه کنیم (repair بدون ازدواج) */
        if s, err := m.OpenService(svcName); err == nil {
                _ = s.Delete()
                s.Close()
                time.Sleep(500 * time.Millisecond)
        }
        /* سازگاری نصب قدیم: سرویس v1.x («ListGheimat») اگر مانده باشد حذف می‌شود؛
           شکست حذف مانع نصب نمی‌شود (ممکن است در حذف نصب قدیم از قبل پاک شده باشد) */
        if ls, err := m.OpenService(legacySvcName); err == nil {
                if st, qerr := ls.Query(); qerr == nil && st.State != svc.Stopped {
                        _, _ = ls.Control(svc.Stop)
                        time.Sleep(500 * time.Millisecond)
                }
                _ = ls.Delete()
                ls.Close()
                time.Sleep(500 * time.Millisecond)
        }
        s, err := m.CreateService(svcName, exe, mgr.Config{
                StartType:   mgr.StartAutomatic,
                DisplayName: "VISTORA Server",
                Description: "VISTORA — سرور شبکهٔ محلی لیست قیمت و کاتالوگ (Real Windows Service with SCM protocol)",
        }, "--server", "--data", root)
        if err != nil {
                return fmt.Errorf("ثبت سرویس ناموفق: %v", err)
        }
        defer s.Close()
        /* بازیابی خودکار پس از خرابی: ۳ بار Restart با فاصلهٔ ۶۰ ثانیه */
        ra := []mgr.RecoveryAction{
                {Type: mgr.ServiceRestart, Delay: 60 * time.Second},
                {Type: mgr.ServiceRestart, Delay: 60 * time.Second},
                {Type: mgr.ServiceRestart, Delay: 60 * time.Second},
        }
        if err := s.SetRecoveryActions(ra, 86400); err != nil {
                /* Recovery اختیاری است؛ سرویس نصب شده اما سیاست بازیابی نه */
                _ = s.SetRecoveryActions(nil, 0)
        }
        return nil
}

func serviceRemove(m *mgr.Mgr) error {
        s, err := m.OpenService(svcName)
        if err != nil {
                return nil /* نصب نبود — حذفِ هیچ، موفق است */
        }
        defer s.Close()
        if st, err := s.Query(); err == nil && st.State != svc.Stopped {
                if _, err := s.Control(svc.Stop); err != nil {
                        /* حتی اگر نتوانست بایستد، حذف با توقف بعداً توسط SCM انجام می‌شود */
                        _ = err
                }
                deadline := time.Now().Add(10 * time.Second)
                for time.Now().Before(deadline) {
                        if q, err := s.Query(); err == nil && q.State == svc.Stopped {
                                break
                        }
                        time.Sleep(300 * time.Millisecond)
                }
        }
        return s.Delete()
}

func serviceStart(m *mgr.Mgr) error {
        s, err := m.OpenService(svcName)
        if err != nil {
                return fmt.Errorf("سرویس نصب نیست")
        }
        defer s.Close()
        return s.Start()
}

func serviceStop(m *mgr.Mgr) error {
        s, err := m.OpenService(svcName)
        if err != nil {
                return fmt.Errorf("سرویس نصب نیست")
        }
        defer s.Close()
        if _, err := s.Control(svc.Stop); err != nil {
                return err
        }
        deadline := time.Now().Add(15 * time.Second)
        for time.Now().Before(deadline) {
                if q, err := s.Query(); err == nil && q.State == svc.Stopped {
                        return nil
                }
                time.Sleep(300 * time.Millisecond)
        }
        return fmt.Errorf("سرویس در مهلت ۱۵ ثانیه متوقف نشد")
}

/* scheduleServiceRestart / scheduleServiceStop — از داخل خود سرویس (زمینهٔ Elevated: SYSTEM) */
func scheduleServiceRestart(root string) error {
        exe, err := os.Executable()
        if err != nil {
                return err
        }
        cmd := exec.Command(exe, "--service-op", "restart", "--data", root)
        if err := startHidden(cmd); err != nil {
                return err
        }
        return nil
}

func scheduleServiceStop(root string) error {
        exe, err := os.Executable()
        if err != nil {
                return err
        }
        cmd := exec.Command(exe, "--service-op", "stop", "--data", root)
        if err := startHidden(cmd); err != nil {
                return err
        }
        return nil
}

func startHidden(cmd *exec.Cmd) error {
        cmd.SysProcAttr = hiddenSysProcAttr()
        return cmd.Start()
}

/* writeServiceOpResult — نتیجهٔ عملیات Elevated برای UI */
func writeServiceOpResult(root, action string, opErr error) {
        dir := filepath.Join(root, "settings")
        _ = os.MkdirAll(dir, 0o755)
        res := map[string]interface{}{
                "action": action, "at": time.Now().Format(time.RFC3339),
        }
        if opErr != nil {
                res["ok"] = false
                res["error"] = opErr.Error()
        } else {
                res["ok"] = true
        }
        b, _ := json.MarshalIndent(res, "", "  ")
        _ = os.WriteFile(filepath.Join(dir, "service-op.json"), b, 0o600)
}

/* ---------- فایروال (netsh — بدون Elevation برای پرس‌وجو) ---------- */

/* firewallRuleStatus — آیا قاعدهٔ VISTORA Server برای این پورت موجود است؟ */
func firewallRuleStatus(port int) (map[string]interface{}, string) {
        res := map[string]interface{}{"found": false, "ruleName": fwRuleName, "port": port}
        /* Exit code 1 = قاعده پیدا نشد (عادی است؛ خطای واقعی نیست) */
        outB, err := exec.Command("netsh", "advfirewall", "firewall", "show", "rule",
                "name="+fwRuleName).Output()
        if err != nil || len(outB) == 0 {
                return res, ""
        }
        text := string(outB)
        res["found"] = true
        res["enabled"] = strings.Contains(text, "Enabled:") && strings.Contains(text, "Yes")
        if strings.Contains(text, "Allow") {
                res["action"] = "allow"
        } else {
                res["action"] = "block"
        }
        return res, ""
}

/* requestFirewallOp — افزودن/حذف قاعدهٔ فایروال (Elevated) */
func requestFirewallOp(op string, root string, port int, cidrs []string) error {
        if isElevated() {
                return performFirewallOp(op, port, cidrs)
        }
        args := []string{"--firewall-op", op, "--data", root}
        if err := runElevatedHelper(args...); err != nil {
                return fmt.Errorf("اجرای عملیات فایروال با دسترسی Administrator ناموفق (UAC رد شد؟):\n%v", err)
        }
        return nil
}

func performFirewallOp(op string, port int, cidrs []string) error {
        switch op {
        case "add":
                /* دامنهٔ قاعده: فقط شبکهٔ محلی — IPهای خصوصی یا CIDRهای تنظیم‌شده */
                scope := strings.Join(privateRanges(), ",")
                if len(cidrs) > 0 {
                        scope = strings.Join(cidrs, ",")
                }
                _ = exec.Command("netsh", "advfirewall", "firewall", "delete", "rule",
                        "name="+fwRuleName).Run()
                return exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
                        "name="+fwRuleName, "dir=in", "action=allow", "protocol=TCP",
                        fmt.Sprintf("localport=%d", port), fmt.Sprintf("remoteip=%s", scope)).Run()
        case "remove":
                return exec.Command("netsh", "advfirewall", "firewall", "delete", "rule",
                        "name="+fwRuleName).Run()
        }
        return fmt.Errorf("عملیات فایروال نامعتبر: %s", op)
}

func privateRanges() []string {
        return []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"}
}

/* ---------- Autostart سرور (کلید Run) ---------- */

/*
setServerAutostart — اجرای خودکار «حالت سرور» با ورود به ویندوز.
(سرویس ویندوز خودش با Boot بالا می‌آید؛ این مسیر برای حالت Server-GUI است.)
*/
func setServerAutostart(enable bool, root string) error {
        return setAutostartArgs(enable, `--server-gui`, root)
}

func autostartStatus(root string) (bool, string, bool) {
        on, err := getAutostart()
        if err != nil || !on {
                return false, "", true
        }
        /* حالت از مقدار کلید خوانده می‌شود (server-gui یا موتور عادی) */
        v := autostartValue()
        mode := "run-key"
        if strings.Contains(v, "--server-gui") || strings.Contains(v, "--server") {
                mode = "run-key-server"
        }
        return true, mode, true
}

/* spawnDetachedProcess — اجرای فرایند مستقل از والد (بازاجرای سرور) */
func spawnDetachedProcess(exe string, args ...string) error {
        cmd := exec.Command(exe, args...)
        cmd.SysProcAttr = windowsSysProcDetached
        return cmd.Start()
}
