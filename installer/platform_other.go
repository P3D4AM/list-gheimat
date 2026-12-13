//go:build !windows

// platform_other.go — استاب برای Build/تست منطق فایل در لینوکس
// (main.go قبل از هر عمل واقعی، سیستم‌عامل را چک می‌کند)
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func localAppData() (string, error) {
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return v, nil
	}
	return os.UserConfigDir()
}

func writeUninstallEntry(dir, version string) error {
	return fmt.Errorf("رجیستری فقط در ویندوز")
}

/* در لینوکس چیزی برای پاک‌سازی در رجیستری نیست — «غیرقابل‌اعمال» خطا نیست
   (مأموریت ۷.۶: گزارش ناقص فقط برای شکست واقعی) */
func deleteUninstallEntry() error { return nil }

func createShortcuts(dir string) error { return fmt.Errorf("میان‌بر فقط در ویندوز") }
func removeShortcuts(dir string)       {}
func spawnHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	return cmd.Start()
}
func spawnHiddenDetached(exe string, args ...string) error { return spawnHidden(exe, args...) }

/* در لینوکس PID خارجی معنا ندارد — فقط تست منطق فایل اجرا می‌شود */
func killPID(pid int) error { return fmt.Errorf("kill فقط در ویندوز (pid=%d)", pid) }

/* همان قاعدهٔ بالا: در لینوکس کلید Run وجود ندارد */
func deleteAutostartRun() error { return nil }

func launchApp() error { return fmt.Errorf("اجرا فقط در ویندوز") }

func execVerifyData(exe, dataDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "--verify-data", "--data", dataDir).CombinedOutput()
	if err != nil && ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("مهلت صحت‌سنجی تمام شد (۶۰ ثانیه)")
	}
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if len(detail) > 300 {
			detail = detail[:300] + "…"
		}
		return fmt.Errorf("کد خروج %v — %s", err, detail)
	}
	return nil
}

func notify(silent bool, title, text string, info bool) {
	if silent {
		return
	}
	fmt.Println("###", title)
	fmt.Println(text)
}

var _ = filepath.Join

/* ---------- (بخش ۷ مأموریت Uninstaller) — معادل‌های لینوکس/تست ---------- */

/* confirm — در محیط تست/لینوکس پنجره گرافیکی نیست؛ Silent مسیر اصلی است.
LG_TEST_CONFIRM=no در تست‌ها مسیر «لغو» را شبیه‌سازی می‌کند (بخش ۷.۵-۳). */
func confirm(silent bool, title, text string) bool {
	if silent {
		return true
	}
	if os.Getenv("LG_TEST_CONFIRM") == "no" {
		fmt.Println("### (لغو در تست)", title)
		return false
	}
	fmt.Println("###", title)
	fmt.Println(text)
	return true /* در حالت تعاملیِ بدون GUI، «ادامه» — لغو فقط در ویندوز تعاملی */
}

func removeShortcutsChecked() error { return nil /* میان‌بر فقط در ویندوز */ }

func removeServiceIfInstalled() error { return nil /* سرویس SCM فقط در ویندوز */ }
