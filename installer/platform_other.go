//go:build !windows

// platform_other.go — استاب برای Build/تست منطق فایل در لینوکس
// (main.go قبل از هر عمل واقعی، سیستم‌عامل را چک می‌کند)
package main

import (
	"fmt"
	"os"
	"os/exec"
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
func deleteUninstallEntry() error { return fmt.Errorf("رجیستری فقط در ویندوز") }

func createShortcuts(dir string) error  { return fmt.Errorf("میان‌بر فقط در ویندوز") }
func removeShortcuts(dir string)       {}
func spawnHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	return cmd.Start()
}
func spawnHiddenDetached(exe string) error { return spawnHidden(exe) }

func notify(silent bool, title, text string, info bool) {
	if silent {
		return
	}
	fmt.Println("###", title)
	fmt.Println(text)
}
