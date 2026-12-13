//go:build windows

// platform_windows.go — رجیستری، میان‌بر، پیام گرافیکی (بدون CGO)
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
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
		name  string
		value string
		value32 uint32
		kind  uint32
	}{
		{"DisplayName", AppTitle, 0, registry.SZ},
		{"DisplayVersion", version, 0, registry.SZ},
		{"Publisher", "List Gheimat (github.com/P3D4AM/list-gheimat)", 0, registry.SZ},
		{"DisplayIcon", exe, 0, registry.SZ},
		{"InstallLocation", dir, 0, registry.SZ},
		{"UninstallString", `"` + un + `" /uninstall`, 0, registry.SZ},
		{"QuietUninstallString", `"` + un + `" /uninstall /silent`, 0, registry.SZ},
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

func deleteUninstallEntry() error {
	return registry.DeleteKey(registry.CURRENT_USER, RegUninstall)
}

/* ---------- میان‌برها با PowerShell/WScript.Shell (بدون COM در Go) ---------- */

func psEscape(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func createShortcuts(dir string) error {
	exe := filepath.Join(dir, "ListGheimat", "ListGheimat.exe")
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
			`$s=$w.CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s,0';$s.Save()`,
			psEscape(lnk), psEscape(exe), psEscape(dir), psEscape(exe)))
	}
	script := `$w=New-Object -ComObject WScript.Shell;` + strings.Join(parts, ";")
	_, err := runPowerShell(script)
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

func spawnHiddenDetached(exe string) error {
	cmd := exec.Command(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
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
