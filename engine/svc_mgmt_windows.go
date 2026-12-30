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
        "strconv"
        "strings"
        "syscall"
        "time"
        "unsafe"

        "golang.org/x/sys/windows"
        "golang.org/x/sys/windows/registry"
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
        /* (2.1.0 فاز ۲/S3) وضعیت از SERVICE_STATUS_PROCESS — اما از طریق
           mgr.Service.Query (همان QueryServiceStatusEx با بافر امن). */
        svcHandle := &mgr.Service{Name: svcName, Handle: sh}
        st, err := svcHandle.Query()
        if err != nil {
                out["error"] = err.Error()
                return out
        }
        out["installed"] = true
        switch st.State {
        case svc.Running:
                out["running"] = true
                out["state"] = "running"
        case svc.Stopped:
                out["running"] = false
                out["state"] = "stopped"
                /* اگر سرویس با خطا متوقف شده، کد خروج برای تشخیص نمایش داده می‌شود */
                if st.Win32ExitCode != 0 && st.Win32ExitCode != 0xFFFFFFFF {
                        out["exitCode"] = int(st.Win32ExitCode)
                }
        case svc.StartPending:
                out["running"] = true
                out["state"] = "start-pending"
        case svc.StopPending:
                out["running"] = false
                out["state"] = "stop-pending"
        case svc.PausePending, svc.Paused, svc.ContinuePending:
                out["running"] = false
                out["state"] = "paused"
        default:
                out["running"] = false
                out["state"] = fmt.Sprintf("state-%d", st.State)
        }
        if st.ProcessId != 0 {
                out["pid"] = int(st.ProcessId)
        }
        /* نوع شروع (خودکار با روشن‌شدن ویندوز؟) — از رجیستری، بدون
           QueryServiceConfig (که در ویندوزهای واقعی access violation می‌داد). */
        if k, kerr := registry.OpenKey(registry.LOCAL_MACHINE,
                `SYSTEM\CurrentControlSet\Services\`+svcName, registry.QUERY_VALUE); kerr == nil {
                defer k.Close()
                if v, _, verr := k.GetIntegerValue("Start"); verr == nil {
                        out["startType"] = map[uint64]string{
                                2: "auto", 3: "manual", 4: "disabled",
                        }[v]
                }
        }
        return out
}

func hiddenSysProcAttr() *syscall.SysProcAttr {
        return &syscall.SysProcAttr{HideWindow: true}
}

/* ---------- عملیات‌های Elevated با ماشین حالت (مأموریت 2.1.0 فاز ۱) ----------

چرخه: pending → uac-requested → running → success/failed/cancelled/timeout
هر عملیات شناسهٔ یکتا دارد؛ نتیجهٔ helper در settings/elevops/<id>.result.json
نوشته می‌شود و والد پس از پایان فرایند، مستقلاً راستی‌آزمایی می‌کند.
سه مسیر اجرا:
  A) موتور Elevated اما «سرویس نیست» (اجرای دستی Admin): انجام مستقیم
  B) موتور Elevated «در بستر سرویس» (SYSTEM): helper بدون UAC (exec) — چون
     توقف سرویس نباید خودِ جریانِ در حال گزارش را بکشد؛ از Session 0 هم
     UAC قابل نمایش نیست (نقص F8 خط پایه)
  C) کاربر عادی: ShellExecuteEx runas → پنجرهٔ واقعی UAC → انتظار تا پایان
*/

const elevOpDeadline = 150 * time.Second

/* isElevated — آیا فرایند جاری Administrator است؟ */
func isElevated() bool {
        var token windows.Token
        if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
                return false
        }
        defer token.Close()
        return token.IsElevated()
}

/* ---------- ShellExecuteExW (بدون wrapper رسمی در x/sys) ---------- */

const seeMaskNoCloseProcess = 0x00000040

type shellExecuteInfoW struct {
        cbSize       uint32
        fMask        uint32
        hwnd         windows.Handle
        lpVerb       *uint16
        lpFile       *uint16
        lpParameters *uint16
        lpDirectory  *uint16
        nShow        int32
        hInstApp     windows.Handle
        lpIDList     uintptr
        lpClass      *uint16
        hkeyClass    windows.Handle
        dwHotKey     uint32
        hIcon        windows.Handle
        hProcess     windows.Handle
}

var shellExecuteExProc = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

/* shellExecuteRunas — اجرای EXE با فعل runas (پنجرهٔ واقعی UAC)؛
   برگرداندن هندل پروسه برای انتظار تا پایان (SEE_MASK_NOCLOSEPROCESS).
   این فراخوانی تا پاسخ کاربر به پنجرهٔ UAC بازمی‌گردد — هرگز در handler
   HTTP مستقیم صدا زده نمی‌شود؛ همیشه داخل goroutine است. */
func shellExecuteRunas(exe string, args ...string) (windows.Handle, error) {
        verb, _ := windows.UTF16PtrFromString("runas")
        file, _ := windows.UTF16PtrFromString(exe)
        parm, _ := windows.UTF16PtrFromString(strings.Join(quoteArgs(args), " "))
        sei := &shellExecuteInfoW{
                fMask:        seeMaskNoCloseProcess,
                lpVerb:       verb,
                lpFile:       file,
                lpParameters: parm,
                nShow:        windows.SW_SHOWNORMAL,
        }
        sei.cbSize = uint32(unsafe.Sizeof(*sei))
        ret, _, callErr := shellExecuteExProc.Call(uintptr(unsafe.Pointer(sei)))
        if ret == 0 {
                return 0, callErr
        }
        return sei.hProcess, nil
}

/* isUACRefused — رد/لغو پنجرهٔ UAC (خطای 1223) یا SE_ERR_ACCESSDENIED (5) */
func isUACRefused(err error) bool {
        if err == nil {
                return false
        }
        if sysErr, ok := err.(syscall.Errno); ok {
                return sysErr == windows.ERROR_CANCELLED || sysErr == 5
        }
        return false
}

/* waitForElevHandle — انتظار تا پایان پروسهٔ Elevated با مهلت */
func waitForElevHandle(h windows.Handle, timeout time.Duration) (exitCode uint32, timedOut bool) {
        ms := uint32(timeout.Milliseconds())
        ev, _ := windows.WaitForSingleObject(h, ms)
        defer windows.CloseHandle(h)
        if ev == uint32(windows.WAIT_TIMEOUT) {
                return 0, true
        }
        var code uint32
        _ = windows.GetExitCodeProcess(h, &code)
        return code, false
}

/* ---------- نقطهٔ ورود عملیات سرویس از UI ---------- */

func (a *App) beginServiceOp(action, startType, root string) (string, error) {
        switch action {
        case "install", "remove", "start", "stop", "restart", "repair", "set-startup":
        default:
                return "", fmt.Errorf("عملیات نامعتبر: %s", action)
        }
        if action == "set-startup" {
                if !validStartType(startType) {
                        return "", fmt.Errorf("نوع شروع نامعتبر: %s (باید auto/manual/disabled باشد)", startType)
                }
                if st := serviceStatusInfo(); st["installed"] != true {
                        return "", fmt.Errorf("سرویس نصب نیست؛ ابتدا آن را نصب کنید")
                }
        }
        store, wd := a.elevOpsEnsure()
        rec := store.Create("service", action, elevOpDeadline)
        wd.Arm(rec.ID, elevOpDeadline)
        go a.runElevServiceOp(store, wd, rec.ID, action, startType, root)
        return rec.ID, nil
}

func (a *App) runElevServiceOp(store *elevOpsStore, wd *ElevWatchdog, id, action, startType, root string) {
        defer wd.Disarm(id)
        exe, exeErr := os.Executable()

        /* مسیر A: Elevated و نه سرویس — انجام مستقیم در همین فرایند.
           استثنا: install/start/restart باید نمونهٔ کاربریِ در حال اجرا را جمع
           کند؛ اگر همین فرایند آن نمونه باشد، توقف مستقیم خودش را می‌کشد. برای
           این سه فعل یک helper جدا (همان EXE، هم‌ارثِ Elevation) اجرا می‌شود. */
        if isElevated() && !isWindowsService() && action != "install" && action != "start" && action != "restart" {
                store.Transition(id, elevRunning, "", "")
                opErr := performServiceOp(action, startType, root)
                a.finalizeElevServiceOp(store, id, action, startType, opErr)
                return
        }

        /* مسیر B: در بستر سرویس (SYSTEM) — helper بدون UAC؛ توقف سرویس
           جریانِ در حال گزارش را نمی‌کشد و از Session 0 هم UAC نداریم */
        if isElevated() {
                store.Transition(id, elevRunning, "", "")
                if exeErr != nil {
                        store.Transition(id, elevFailed, exeErr.Error(), "")
                        return
                }
                cmd := exec.Command(exe, serviceHelperArgs(action, startType, root, id)...)
                cmd.SysProcAttr = hiddenSysProcAttr()
                if err := cmd.Start(); err != nil {
                        store.Transition(id, elevFailed, err.Error(), "")
                        return
                }
                waitErr := cmd.Wait()
                code := uint32(1)
                if waitErr == nil {
                        code = 0
                }
                a.finishElevHelperOp(store, id, code, false, func() error {
                        return verifyServiceAction(action, startType)
                })
                return
        }

        /* مسیر C: کاربر عادی — UAC واقعی */
        store.Transition(id, elevUACRequested, "", "")
        if exeErr != nil {
                store.Transition(id, elevFailed, exeErr.Error(), "")
                return
        }
        proc, err := shellExecuteRunas(exe, serviceHelperArgs(action, startType, root, id)...)
        if err != nil {
                if isUACRefused(err) {
                        store.Transition(id, elevCancelled, "پنجرهٔ تأیید مدیر ویندوز رد شد", "")
                } else {
                        store.Transition(id, elevFailed, "اجرای عملیات با دسترسی Administrator ناموفق:\n"+err.Error(), "")
                }
                return
        }
        store.Transition(id, elevRunning, "", "")
        code, timedOut := waitForElevHandle(proc, elevOpDeadline)
        a.finishElevHelperOp(store, id, code, timedOut, func() error {
                return verifyServiceAction(action, startType)
        })
}

/* serviceHelperArgs — آرگومان‌های helper سرویس؛ start-type فقط برای set-startup */
func serviceHelperArgs(action, startType, root, id string) []string {
        args := []string{"--service-op", action, "--data", root, "--op-id", id}
        if action == "set-startup" && startType != "" {
                args = append(args, "--start-type", startType)
        }
        return args
}

/* finalizeElevServiceOp — پایان مسیر مستقیم (والد خودش Elevated است) */
func (a *App) finalizeElevServiceOp(store *elevOpsStore, id, action, startType string, opErr error) {
        now := time.Now().UTC().Format(time.RFC3339)
        if opErr != nil {
                store.AttachResult(id, &elevOpResult{ID: id, OK: false, Error: opErr.Error(), At: now})
                store.Transition(id, elevFailed, opErr.Error(), "")
                return
        }
        if err := verifyServiceAction(action, startType); err != nil {
                store.Transition(id, elevFailed, "راستی‌آزمایی پس از عملیات: "+err.Error(), "")
                return
        }
        detail := serviceVerifyDetail(action)
        store.AttachVerify(id, serviceStatusInfo(), detail)
        store.Transition(id, elevSuccess, "", detail)
}

/* ---------- راستی‌آزمایی عملیات (رفع F6/S4) ---------- */

/* verifyServiceAction — پس از عملیات سرویس، وضعیت «واقعی» SCM دوباره
   خوانده می‌شود؛ «موفق» یعنی گذار مورد انتظار روی داده است */
func verifyServiceAction(action, startType string) error {
        /* گذارهای start/stop ممکن است چند صد میلی‌ثانیه طول بکشند */
        deadline := time.Now().Add(5 * time.Second)
        for {
                st := serviceStatusInfo()
                installed, _ := st["installed"].(bool)
                state, _ := st["state"].(string)
                curStart, _ := st["startType"].(string)
                switch action {
                case "install", "repair":
                        if installed && state == "running" {
                                return nil
                        }
                case "remove":
                        if !installed {
                                return nil
                        }
                case "start", "restart", "start-setup":
                        if installed && state == "running" {
                                return nil
                        }
                case "stop", "stop-setup":
                        if installed && state == "stopped" {
                                return nil
                        }
                case "set-startup":
                        if installed && curStart == startType {
                                return nil
                        }
                }
                if time.Now().After(deadline) {
                        return fmt.Errorf("وضعیت SCM پس از عملیات %s مطابق انتظار نیست (installed=%v state=%v startType=%v)",
                                action, installed, state, curStart)
                }
                time.Sleep(250 * time.Millisecond)
        }
}

/* serviceVerifyDetail — جملهٔ قابل فهم برای UI */
func serviceVerifyDetail(action string) string {
        st := serviceStatusInfo()
        state, _ := st["state"].(string)
        startType, _ := st["startType"].(string)
        return fmt.Sprintf("سرویس VISTORA: %s (شروع: %s)", state, startType)
}

/* verifyFirewallAction — پس از add/remove قاعده با netsh دوباره بررسی
   می‌شود؛ خروجی netsh محلی‌سازی‌شده است ولی «کد خروج» و «مقدار پس از
   دونقطه» مستقل از زبان‌اند */
func verifyFirewallAction(op string, port int) error {
        found := firewallRuleMatchesPort(port)
        if op == "add" && !found {
                return fmt.Errorf("قاعدهٔ «%s» برای پورت %d پس از افزودن یافت نشد", fwRuleName, port)
        }
        if op == "remove" && found {
                return fmt.Errorf("قاعدهٔ «%s» برای پورت %d هنوز موجود است", fwRuleName, port)
        }
        return nil
}

/* finalizeElevFirewallOp — پایان مسیر مستقیم فایروال */
func (a *App) finalizeElevFirewallOp(store *elevOpsStore, id, op string, port int, opErr error) {
        now := time.Now().UTC().Format(time.RFC3339)
        if opErr != nil {
                store.AttachResult(id, &elevOpResult{ID: id, OK: false, Error: opErr.Error(), At: now})
                store.Transition(id, elevFailed, opErr.Error(), "")
                return
        }
        if err := verifyFirewallAction(op, port); err != nil {
                store.Transition(id, elevFailed, "راستی‌آزمایی پس از عملیات: "+err.Error(), "")
                return
        }
        detail := fmt.Sprintf("قاعدهٔ فایروال «%s» برای پورت %d %s و راستی‌آزمایی شد",
                fwRuleName, port, map[bool]string{true: "ایجاد", false: "حذف"}[op == "add"])
        fw, _ := firewallRuleStatus(port)
        store.AttachVerify(id, fw, detail)
        store.Transition(id, elevSuccess, "", detail)
}

/* firewallRuleMatchesPort — آیا قاعدهٔ ما برای «همین پورت» موجود است؟
   دو شرط مستقل از زبان ویندوز: کد خروج netsh = 0 (قاعدهٔ هم‌نام هست)
   + خطی که مقدارش دقیقاً شمارهٔ پورت است. */
func firewallRuleMatchesPort(port int) bool {
        outB, err := exec.Command("netsh", "advfirewall", "firewall", "show", "rule",
                "name="+fwRuleName).Output()
        if err != nil || len(outB) == 0 {
                return false /* exit 1 = قاعدهٔ هم‌نام نیست */
        }
        want := strconv.Itoa(port)
        for _, ln := range strings.Split(string(outB), "\n") {
                if i := strings.LastIndex(ln, ":"); i >= 0 {
                        ln = ln[i+1:]
                }
                if strings.TrimSpace(ln) == want {
                        return true
                }
        }
        return false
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

/* handoffToService — پیش از شروع سرویس ویندوز، نمونهٔ کاربریِ در حال اجرا
   روی همین Data را جمع می‌کند تا سرویس دوباره از قفل/پورت رد نشود. اگر خودِ
   سرویس در حال اجراست، کاری نمی‌کند. */
func handoffToService(root string) {
        if isWindowsService() {
                return
        }
        st := serviceStatusInfo()
        installed, _ := st["installed"].(bool)
        if !installed {
                return
        }
        if running, _ := st["running"].(bool); running {
                return
        }
        stopStandaloneServerForHandoff(root)
}

/* performServiceOp — عملیات واقعی روی SCM (نیازمند Elevation) */
func performServiceOp(action, startType, root string) error {
        m, err := mgr.Connect()
        if err != nil {
                return fmt.Errorf("اتصال به Service Control Manager (نیازمند Administrator): %v", err)
        }
        defer m.Disconnect()

        switch action {
        case "install":
                if err := serviceInstall(m, root); err != nil {
                        return err
                }
                /* نصب بدون اجرا، تجربهٔ «نصب شد ولی متوقف است» می‌سازد؛
                   نمونهٔ کاربریِ در حال اجرا را جمع و سرویس را شروع می‌کنیم. */
                handoffToService(root)
                return serviceStart(m)
        case "remove":
                return serviceRemove(m)
        case "start":
                handoffToService(root)
                return serviceStart(m)
        case "stop":
                return serviceStop(m)
        case "restart":
                handoffToService(root)
                if err := serviceStop(m); err != nil {
                        return err
                }
                return serviceStart(m)
        case "repair":
                _ = serviceRemove(m) /* اگر نبود، بی‌صدا رد می‌شود */
                return serviceInstall(m, root)
        case "set-startup":
                /* (2.1.0 فاز ۲/S2) نوع شروع سرویس — مستقل از اجرا/توقف آن */
                return serviceSetStartup(m, startType)
        case "stop-setup", "start-setup":
                /* (2.1.2 PHASE 1) فعل‌های Helper نصاب — فقط برای همین نصب
                   (اعتبارسنجی مالکیت ImagePath داخل خود عملیات) */
                return serviceSetupOp(m, action, root)
        }
        return fmt.Errorf("عملیات ناشناخته: %s", action)
}

/* ---------- (2.1.2 PHASE 1) فعل‌های Helper نصاب — stop-setup / start-setup ----------

نصاب Inno با PrivilegesRequired=lowest اجرا می‌شود؛ «sc.exe stop/start»
برای کاربر استاندارد با Access Denied شکست می‌خورد (DACL پیش‌فرض سرویس
فقط به Administrators اجازهٔ SERVICE_STOP/SERVICE_START می‌دهد). راه‌حل
با کمترین تغییر معماری: نصاب همان EXE محصول (پیلود نسخهٔ جدید، در {tmp})
با فعل runas اجرا می‌کند و نتیجه را از پروتکل elevops
(settings/elevops/<id>.result.json) می‌خواند. این EXE پس از امضای محصول،
Helper امضاشده است و پنجرهٔ UAC ناشر معتبر را نشان می‌دهد.

دو اصل قرارداد:
  • «فقط مدیریت سرویس» — فعل از فهرست سفید (svcSetupHelperActions)؛
    خروجی، فقط وضعیت سرویس همین نصب را تغییر می‌دهد.
  • «اعتبارسنجی هدف» — پیش از هر کار، ImagePath سرویس باید متعلق به
    همین ریشهٔ نصب/دیتا باشد (binPathOwnedByRoot). */

func serviceSetupOp(m *mgr.Mgr, action, root string) error {
        if !isSvcSetupHelperAction(action) {
                return fmt.Errorf("فعل Helper نصاب مجاز نیست: %s", action)
        }
        s, err := m.OpenService(svcName)
        if err != nil {
                return fmt.Errorf("سرویس VISTORA نصب نیست")
        }
        defer s.Close()
        appRoot := filepath.Dir(strings.TrimRight(root, `\`))
        if err := binPathOwnedByRoot(serviceBinPath(s), appRoot, root); err != nil {
                return err
        }
        switch action {
        case "stop-setup":
                if q, err := s.Query(); err == nil && q.State == svc.Stopped {
                        return nil /* از قبل متوقف است — موفق */
                }
                if _, err := s.Control(svc.Stop); err != nil {
                        return fmt.Errorf("ارسال دستور توقف به SCM: %v", err)
                }
                /* مهلت بلندتر از توقف از UI: نصاب مسیر بحرانی است و سرویس
                   بزرگ ممکن است روی دیتابیس سنگین، چند ده ثانیه در
                   STOP_PENDING بماند (هم‌ارز SvcStopPolls نصاب: ۴۳×۰٫۷s) */
                deadline := time.Now().Add(35 * time.Second)
                for time.Now().Before(deadline) {
                        if q, err := s.Query(); err == nil && q.State == svc.Stopped {
                                return nil
                        }
                        time.Sleep(500 * time.Millisecond)
                }
                return fmt.Errorf("سرویس در مهلت ۳۵ ثانیه متوقف نشد")
        case "start-setup":
                if q, err := s.Query(); err == nil && q.State == svc.Running {
                        return nil
                }
                if err := s.Start(); err != nil {
                        return fmt.Errorf("شروع سرویس: %v", err)
                }
                /* انتظار واقعی برای RUNNING — START_PENDING مسابقه می‌سازد
                   (درس 2.1.1: انتظار واقعی پس از sc start) */
                deadline := time.Now().Add(20 * time.Second)
                for time.Now().Before(deadline) {
                        if q, err := s.Query(); err == nil && q.State == svc.Running {
                                return nil
                        }
                        time.Sleep(500 * time.Millisecond)
                }
                return fmt.Errorf("سرویس در مهلت ۲۰ ثانیه RUNNING نشد")
        }
        return fmt.Errorf("فعل ناشناخته: %s", action)
}

/* serviceBinPath — ImagePath سرویس بدون تغییر وضعیت آن */
func serviceBinPath(s *mgr.Service) string {
        cfg, err := s.Config()
        if err != nil {
                return ""
        }
        return cfg.BinaryPathName
}

/* serviceSetStartup — تغییر StartType بدون دست‌زدن به بقیهٔ پیکربندی:
   پیکربندی فعلی خوانده می‌شود، فقط StartType عوض می‌شود و همان کپی
   بازنویسی می‌شود (توصیهٔ مایکروسافت برای ChangeServiceConfig). */
func serviceSetStartup(m *mgr.Mgr, startType string) error {
        if !validStartType(startType) {
                return fmt.Errorf("نوع شروع نامعتبر: %s", startType)
        }
        s, err := m.OpenService(svcName)
        if err != nil {
                return fmt.Errorf("سرویس نصب نیست")
        }
        defer s.Close()
        cfg, err := s.Config()
        if err != nil {
                return fmt.Errorf("خواندن پیکربندی سرویس: %v", err)
        }
        switch startType {
        case "auto":
                cfg.StartType = mgr.StartAutomatic
        case "manual":
                cfg.StartType = mgr.StartManual
        case "disabled":
                cfg.StartType = mgr.StartDisabled
        }
        if err := s.UpdateConfig(cfg); err != nil {
                return fmt.Errorf("تغییر نوع شروع سرویس: %v", err)
        }
        return nil
}

func serviceInstall(m *mgr.Mgr, root string) error {
        exe, err := os.Executable()
        if err != nil {
                return err
        }
        /* (۳.۱) اولویت ImagePath: مسیر صریح نصاب (--service-exe: نصب Program
           Files که Data در ProgramData است) ← چیدمان رسمی از ریشهٔ Data ←
           Helper (آخرین راه: فراخوانی دستی). هرگز به Helper موقت نصاب نچسبد. */
        if serviceExeOverride != "" {
                exe = serviceExeOverride
        } else if installed := serviceBinaryForRoot(root); installed != "" {
                exe = installed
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

/* waitUntilStoppable — در پنجرهٔ START_PENDING سرویس دستور Stop را نمی‌پذیرد
   (NOT_STOPPABLE). چند لحظه صبر می‌کنیم تا وضعیت به RUNNING برسد؛ این پنجره
   پس از Start طبیعی است و نباید حذف/توقف را با خطا رد کند. */
func waitUntilStoppable(s *mgr.Service) {
        deadline := time.Now().Add(6 * time.Second)
        for time.Now().Before(deadline) {
                if st, err := s.Query(); err == nil && st.State != svc.StartPending {
                        return
                }
                time.Sleep(200 * time.Millisecond)
        }
}

func serviceRemove(m *mgr.Mgr) error {
        s, err := m.OpenService(svcName)
        if err != nil {
                return nil /* نصب نبود — حذفِ هیچ، موفق است */
        }
        defer s.Close()
        waitUntilStoppable(s)
        if st, err := s.Query(); err == nil && st.State != svc.Stopped {
                if _, err := s.Control(svc.Stop); err != nil {
                        /* (۳.۰.۱) خطای توقف را نباید بلعید: بدون آن، هلپر ۲۵ ثانیه
                           بیکار منتظر می‌ماند و کاربر علت را نمی‌داند. */
                        return fmt.Errorf("ارسال دستور توقف به سرویس: %w", err)
                }
                /* (۳.۰.۱) مهلت توقف باید از مهلت Graceful هسته (۱۵s) بلندتر باشد؛
                   در ۳.۰.۰ فقط ۱۰ ثانیه صبر می‌کردیم و سرویسِ در حال توقف را
                   «برای حذف» علامت می‌زدیم — سرویس تا پایان توقف در SCM می‌ماند
                   و حذف نصب/تست آن را «یتیم» می‌دید. اکنون تا ۲۵ ثانیه صبر
                   می‌کنیم و اگر متوقف نشد، سرویسِ در حال اجرا را حذف نمی‌کنیم. */
                deadline := time.Now().Add(25 * time.Second)
                stopped := false
                for time.Now().Before(deadline) {
                        if q, err := s.Query(); err == nil && q.State == svc.Stopped {
                                stopped = true
                                break
                        }
                        time.Sleep(300 * time.Millisecond)
                }
                if !stopped {
                        return fmt.Errorf("سرویس در مهلت ۲۵ ثانیه متوقف نشد — برای حذف، ابتدا آن را از services.msc متوقف کنید")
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
        /* idempotent: RUNNING یا START_PENDING خطای «already running» نمی‌سازد؛
           Worker پس از Restore طولانی و Recovery هم‌زمان SCM را پوشش می‌دهد. */
        if st, qerr := s.Query(); qerr == nil && (st.State == svc.Running || st.State == svc.StartPending) {
                return nil
        }
        return s.Start()
}

func serviceStop(m *mgr.Mgr) error {
        s, err := m.OpenService(svcName)
        if err != nil {
                return fmt.Errorf("سرویس نصب نیست")
        }
        defer s.Close()
        waitUntilStoppable(s)
        /* idempotent: اگر از قبل STOPPED است، موفق است */
        if st, qerr := s.Query(); qerr == nil && st.State == svc.Stopped {
                return nil
        }
        if _, err := s.Control(svc.Stop); err != nil {
                return err
        }
        deadline := time.Now().Add(25 * time.Second)
        for time.Now().Before(deadline) {
                if q, err := s.Query(); err == nil && q.State == svc.Stopped {
                        return nil
                }
                time.Sleep(300 * time.Millisecond)
        }
        return fmt.Errorf("سرویس در مهلت ۲۵ ثانیه متوقف نشد")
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

/* ---------- نقطهٔ ورود عملیات فایروال از UI ---------- */

func (a *App) beginFirewallOp(op string, root string, port int, cidrs []string) (string, error) {
        if op != "add" && op != "remove" {
                return "", fmt.Errorf("عملیات فایروال باید add یا remove باشد.")
        }
        if port <= 0 || port > 65535 {
                return "", fmt.Errorf("پورت نامعتبر: %d", port)
        }
        store, wd := a.elevOpsEnsure()
        rec := store.Create("firewall", op, elevOpDeadline)
        wd.Arm(rec.ID, elevOpDeadline)
        go a.runElevFirewallOp(store, wd, rec.ID, op, root, port, cidrs)
        return rec.ID, nil
}

func (a *App) runElevFirewallOp(store *elevOpsStore, wd *ElevWatchdog, id, op, root string, port int, cidrs []string) {
        defer wd.Disarm(id)
        exe, exeErr := os.Executable()

        /* مسیر A: Elevated و نه سرویس — مستقیم */
        if isElevated() && !isWindowsService() {
                store.Transition(id, elevRunning, "", "")
                opErr := performFirewallOp(op, port, cidrs)
                a.finalizeElevFirewallOp(store, id, op, port, opErr)
                return
        }

        /* مسیر B: در بستر سرویس (SYSTEM) — helper بدون UAC */
        if isElevated() {
                store.Transition(id, elevRunning, "", "")
                if exeErr != nil {
                        store.Transition(id, elevFailed, exeErr.Error(), "")
                        return
                }
                cmd := exec.Command(exe, fwHelperArgs(op, root, id, port, cidrs)...)
                cmd.SysProcAttr = hiddenSysProcAttr()
                if err := cmd.Start(); err != nil {
                        store.Transition(id, elevFailed, err.Error(), "")
                        return
                }
                waitErr := cmd.Wait()
                code := uint32(1)
                if waitErr == nil {
                        code = 0
                }
                a.finishElevHelperOp(store, id, code, false, func() error {
                        return verifyFirewallAction(op, port)
                })
                return
        }

        /* مسیر C: کاربر عادی — UAC واقعی (پارامترها صریح از سرور زنده؛ رفع F5) */
        store.Transition(id, elevUACRequested, "", "")
        if exeErr != nil {
                store.Transition(id, elevFailed, exeErr.Error(), "")
                return
        }
        proc, err := shellExecuteRunas(exe, fwHelperArgs(op, root, id, port, cidrs)...)
        if err != nil {
                if isUACRefused(err) {
                        store.Transition(id, elevCancelled, "پنجرهٔ تأیید مدیر ویندوز رد شد", "")
                } else {
                        store.Transition(id, elevFailed, "اجرای عملیات با دسترسی Administrator ناموفق:\n"+err.Error(), "")
                }
                return
        }
        store.Transition(id, elevRunning, "", "")
        code, timedOut := waitForElevHandle(proc, elevOpDeadline)
        a.finishElevHelperOp(store, id, code, timedOut, func() error {
                return verifyFirewallAction(op, port)
        })
}

/* fwHelperArgs — آرگومان‌های helper فایروال؛ پورت و CIDRها صریح پاس می‌شوند
   تا قاعده همیشه با پورت «زندهٔ» سرور ساخته شود، نه پیکربندی دیسک (رفع F5) */
func fwHelperArgs(op, root, id string, port int, cidrs []string) []string {
        args := []string{"--firewall-op", op, "--data", root, "--op-id", id,
                "--fw-port", fmt.Sprintf("%d", port)}
        if len(cidrs) > 0 {
                args = append(args, "--fw-cidrs", strings.Join(cidrs, ","))
        }
        return args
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
                out, err := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
                        "name="+fwRuleName, "dir=in", "action=allow", "protocol=TCP", "enable=yes",
                        fmt.Sprintf("localport=%d", port), fmt.Sprintf("remoteip=%s", scope)).CombinedOutput()
                if err != nil {
                        return fmt.Errorf("netsh add ناموفق: %v\n%s", err, strings.TrimSpace(string(out)))
                }
                return nil
        case "remove":
                out, err := exec.Command("netsh", "advfirewall", "firewall", "delete", "rule",
                        "name="+fwRuleName).CombinedOutput()
                if err != nil {
                        return fmt.Errorf("netsh delete ناموفق: %v\n%s", err, strings.TrimSpace(string(out)))
                }
                return nil
        }
        return fmt.Errorf("عملیات فایروال نامعتبر: %s", op)
}

func privateRanges() []string {
        return []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"}
}

/* spawnDetachedProcess — اجرای فرایند مستقل از والد (بازاجرای سرور) */
func spawnDetachedProcess(exe string, args ...string) error {
        cmd := exec.Command(exe, args...)
        cmd.SysProcAttr = windowsSysProcDetached
        return cmd.Start()
}
