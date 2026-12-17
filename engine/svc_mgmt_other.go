//go:build !windows

// svc_mgmt_other.go — در لینوکس/مک: سرویس SCM و رجیستری ویندوز وجود ندارد.
//
// اصل صداقت: به‌جای شبیه‌سازی موفقیت، پاسخ روشن «پشتیبانی نمی‌شود» داده
// می‌شود؛ راهنمای systemd در مستندات SERVER-DEPLOYMENT.md است.
package main

import (
        "encoding/json"
        "fmt"
        "os"
        "os/exec"
        "syscall"
        "time"
)

func serviceStatusInfo() map[string]interface{} {
        return map[string]interface{}{
                "supported": false,
                "installed":  false,
                "note":       "سرویس SCM مخصوص ویندوز است؛ در لینوکس از systemd استفاده کنید (docs/SERVER-DEPLOYMENT.md).",
        }
}

/* (2.1.0) ماشین حالت Elevated — در لینوکس عملیات از همان ابتدا صادقانه
   «ناموفق» می‌شود؛ POST همان خطای روشن قدیمی را می‌دهد (بدون requestId) */
func (a *App) beginServiceOp(action, startType, root string) (string, error) {
        return "", fmt.Errorf("مدیریت سرویس ویندوز فقط در خود ویندوز ممکن است (در لینوکس: systemd).")
}

func (a *App) beginFirewallOp(op string, root string, port int, cidrs []string) (string, error) {
        return "", fmt.Errorf("تنظیم فایروال ویندوز فقط در خود ویندوز ممکن است (netsh).")
}

func scheduleServiceRestart(root string) error {
        return fmt.Errorf("سرویس ویندوز در این سیستم‌عامل وجود ندارد.")
}

func scheduleServiceStop(root string) error {
        return fmt.Errorf("سرویس ویندوز در این سیستم‌عامل وجود ندارد.")
}

func firewallRuleStatus(port int) (map[string]interface{}, string) {
        return map[string]interface{}{"supported": false, "found": false},
                "بررسی فایروال ویندوز فقط در خود ویندوز ممکن است (netsh)."
}

func setServerAutostart(enable bool, root string) error {
        if !enable {
                return nil /* چیزی برای خاموش‌کردن نیست */
        }
        return fmt.Errorf("اجرای خودکار با ورود به ویندوز (کلید Run) فقط در ویندوز پشتیبانی می‌شود؛ در لینوکس از systemd استفاده کنید.")
}

func autostartStatus(root string) (bool, string, bool) {
        return false, "", false
}

/* spawnDetachedProcess — setsid: نمونهٔ جدید مستقل از والد بالا می‌آید */
func spawnDetachedProcess(exe string, args ...string) error {
        cmd := exec.Command(exe, args...)
        cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
        return cmd.Start()
}

var _ = os.Getenv

/* پرچم‌های Elevated (--service-op / --firewall-op) در لینوکس: پاسخ صادقانه */
func performServiceOp(action, startType, root string) error {
        return fmt.Errorf("مدیریت سرویس ویندوز فقط در خود ویندوز ممکن است.")
}

func performFirewallOp(op string, port int, cidrs []string) error {
        return fmt.Errorf("تنظیم فایروال ویندوز فقط در خود ویندوز ممکن است.")
}

func writeServiceOpResult(root, action string, opErr error) {
        /* در لینوکس عملیات همیشه خطا است؛ نتیجه فقط برای سازگاری نوشته می‌شود */
        res := map[string]interface{}{"action": action, "ok": opErr == nil,
                "at": timeNowRFC3339()}
        if opErr != nil {
                res["error"] = opErr.Error()
        }
        b, _ := json.Marshal(res)
        _ = os.MkdirAll(root+"/settings", 0o755)
        _ = os.WriteFile(root+"/settings/service-op.json", b, 0o600)
}

func timeNowRFC3339() string { return time.Now().Format(time.RFC3339) }
