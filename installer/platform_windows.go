//go:build windows

// platform_windows.go — رجیستری، میان‌بر، پیام گرافیکی (بدون CGO)
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* ---------- مسیرها ---------- */

func localAppData() (string, error) {
	v := os.Getenv("LOCALAPPDATA")
	if v == "" {
		return "", fmt.Errorf("LOCALAPPDATA تعیین نشده")
	}
	return v, nil
}

func desktopDir() (string, error) {
	return shellFolderPath("Desktop")
}

func startMenuDir() (string, error) {
	return shellFolderPath("Programs")
}

/* shell folders از خود PowerShell — مطمئ‌ترین راه بدون API اضافه */
func shellFolderPath(fallback string) (string, error) {
	script := fmt.Sprintf("[Environment]::GetFolderPath([Environment+SpecialFolder]::%s)", fallback)
	out, err := runPowerShell(script)
	if err != nil || strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("پوشهٔ %s: %v", fallback, err)
	}
	return strings.TrimSpace(out), nil
}

/* ---------- رجیستری (HKCU — بدون مدیر) ---------- */

func writeUninstallEntry(dir, version string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, RegUninstall, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	exe := filepath.Join(dir, "ListGheimat", "ListGheimat.exe")
	un := filepath.Join(dir, "Uninstall.exe")
	values := []struct {
		name    string
		value   string
		value32 uint32
		kind    uint32
	}{
		{"DisplayName", AppTitle, 0, registry.SZ},
		{"DisplayVersion", version, 0, registry.SZ},
		{"Publisher", "List Gheimat (github.com/P3D4AM/list-gheimat)", 0, registry.SZ},
		{"DisplayIcon", exe, 0, registry.SZ},
		{"InstallLocation", dir, 0, registry.SZ},
		/* (بخش ۷.۱) قرارداد یکسان با flag استاندارد Go: --uninstall —
		   UninstallString و QuietUninstallString هر دو اصلاح شدند؛ برنامه
		   هم‌زمان شکل قدیمی /uninstall را می‌پذیرد (رجیستری‌های موجود). */
		{"UninstallString", `"` + un + `" --uninstall`, 0, registry.SZ},
		{"QuietUninstallString", `"` + un + `" --uninstall --silent`, 0, registry.SZ},
		{"NoModify", "", 1, registry.DWORD},
		{"NoRepair", "", 1, registry.DWORD},
		{"URLInfoAbout", "https://github.com/P3D4AM/list-gheimat", 0, registry.SZ},
	}
	for _, v := range values {
		var err error
		switch v.kind {
		case registry.DWORD:
			err = k.SetDWordValue(v.name, v.value32)
		default:
			err = k.SetStringValue(v.name, v.value)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

/* deleteUninstallEntry — کلید نبود = پاک‌سازی از قبل انجام شده (خطا نیست؛
گزارش ناقصِ پاک‌سازی نباید به‌خاطر چیزی که هست، صادر شود). */
func deleteUninstallEntry() error {
	if err := registry.DeleteKey(registry.CURRENT_USER, RegUninstall); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}

/* ---------- میان‌برها با PowerShell/WScript.Shell (بدون COM در Go) ---------- */

func psEscape(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

/*
createShortcuts — میان‌بر با آرگومان --data صریح مسیر مرجع (بخش ۲.۲):

	هیچ راه اجرایی نباید مسیر Data را «حدس» بزند.
*/
func createShortcuts(dir string) error {
	exe, err := exePath()
	if err != nil {
		return err
	}
	data, err := dataRoot()
	if err != nil {
		return err
	}
	desk, err1 := desktopDir()
	start, err2 := startMenuDir()
	if err1 != nil || err2 != nil {
		return fmt.Errorf("مسیر میان‌بر: %v / %v", err1, err2)
	}
	links := []string{
		filepath.Join(desk, "لیست قیمت‌ساز.lnk"),
		filepath.Join(start, "List Gheimat", "لیست قیمت‌ساز.lnk"),
	}
	parts := make([]string, 0, len(links))
	for _, lnk := range links {
		parts = append(parts, fmt.Sprintf(
			`$s=$w.CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.Arguments='--data "%s"';$s.IconLocation='%s,0';$s.Save()`,
			psEscape(lnk), psEscape(exe), psEscape(dir), psEscape(data), psEscape(exe)))
	}
	script := `$w=New-Object -ComObject WScript.Shell;` + strings.Join(parts, ";")
	_, err = runPowerShell(script)
	return err
}

func removeShortcuts(dir string) {
	desk, err1 := desktopDir()
	start, err2 := startMenuDir()
	if err1 == nil {
		_ = os.Remove(filepath.Join(desk, "لیست قیمت‌ساز.lnk"))
	}
	if err2 == nil {
		_ = os.RemoveAll(filepath.Join(start, "List Gheimat"))
	}
}

func runPowerShell(script string) (string, error) {
	f, err := os.CreateTemp("", "lg-setup-*.ps1")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(script); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", f.Name())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	return string(out), err
}

/* ---------- اجرای مخفی/جدا ---------- */

func spawnHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func spawnHiddenDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

/* پایان اجباری PID مشخص (فقط از فایل قفل همان نصب — نه تصویر نام) */
func killPID(pid int) error {
	return exec.Command("taskkill", "/PID", fmt.Sprintf("%d", pid), "/T", "/F").Run()
}

/* حذف کلید Run (اجرای خودکار) — پاک‌سازی کامل رجیستری در Uninstall */
func deleteAutostartRun() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	defer k.Close()
	if err := k.DeleteValue("ListGheimat"); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}

/* اجرای برنامه پس از نصب — با مسیر Data صریح (بخش ۲.۲) */
func launchApp() error {
	exe, err := exePath()
	if err != nil {
		return err
	}
	data, err := dataRoot()
	if err != nil {
		return err
	}
	return spawnHiddenDetached(exe, "--data", data)
}

/* اجرای EXE جدید با --verify-data (صحت‌سنجی مهاجرت/ارتقا) */
func execVerifyData(exe, dataDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--verify-data", "--data", dataDir)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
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

/* ---------- پیام گرافیکی ---------- */

func notify(silent bool, title, text string, info bool) {
	if silent {
		return
	}
	var kind uint32 = 0x00000040 /* MB_ICONINFORMATION */
	if !info {
		kind = 0x00000010 /* MB_ICONERROR */
	}
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(title)
	windows.MessageBox(0, t, c, kind)
}

var _ = unsafe.Pointer(nil)

/* ---------- (بخش ۷ مأموریت Uninstaller) ---------- */

/* confirm — پرس‌وجوی بله/خیر تعاملی (پنجرهٔ گرافیکی ویندوز).
LG_TEST_CONFIRM=no در تست‌های خودکار مسیر «لغو» را شبیه‌سازی می‌کند —
بدون آن، پنجرهٔ مودال روی Runner بی‌صفحه تا ابد می‌ماند. */
func confirm(silent bool, title, text string) bool {
	if silent {
		return true /* حالت Silent: مسیر اتوماسیون — تأیید از پرچم --yes می‌آید */
	}
	if v := os.Getenv("LG_TEST_CONFIRM"); v == "no" {
		return false
	} else if v == "yes" {
		return true
	}
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(title)
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)),
		0x00000004 /* MB_YESNO */ |0x00000040 /* MB_ICONINFORMATION */ |0x00010000 /* MB_SETFOREGROUND */)
	return r == 6 /* IDYES */
}

var procMessageBoxW = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")

/* removeShortcutsChecked — حذف میان‌برها با گزارش خطا (به‌جای بی‌صدا) */
func removeShortcutsChecked() error {
	desk, err1 := desktopDir()
	start, err2 := startMenuDir()
	if err1 != nil || err2 != nil {
		return fmt.Errorf("مسیر میان‌بر: %v / %v", err1, err2)
	}
	var first error = nil
	for _, p := range []string{
		filepath.Join(desk, "لیست قیمت‌ساز.lnk"),
		filepath.Join(start, "List Gheimat"),
	} {
		if err := os.RemoveAll(p); err != nil && !os.IsNotExist(err) && first == nil {
			first = err
		}
	}
	return first
}

/* removeServiceIfInstalled — سرویس SCM در صورت نصب: حذف (نیازمند Administrator؛
شکست صادقانه گزارش می‌شود تا نصب ناقص جا نماند) */
func removeServiceIfInstalled() error {
	out, err := exec.Command("sc", "query", "ListGheimat").Output()
	if err != nil || len(out) == 0 {
		return nil /* نصب نیست — چیزی برای حذف نیست */
	}
	if err := exec.Command("sc", "stop", "ListGheimat").Run(); err != nil {
		/* در حال اجرا نبود یا توقف ناموفق — حذف همچنان تلاش می‌شود */
		_ = err
	}
	time.Sleep(1200 * time.Millisecond)
	if err := exec.Command("sc", "delete", "ListGheimat").Run(); err != nil {
		return fmt.Errorf("سرویس نصب است اما حذفش ناموفق بود (پنجرهٔ Administrator؟): %v", err)
	}
	return nil
}
