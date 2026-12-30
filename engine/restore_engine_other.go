//go:build !windows

package main

import (
	"fmt"
	"os"
)

func stopRestoreEngine(root, mode string) error {
	if mode == "service" {
		return fmt.Errorf("سرویس ویندوز روی این سیستم‌عامل پشتیبانی نمی‌شود")
	}
	stopStandaloneServerForHandoff(root)
	return nil
}

func startRestoreEngine(root, mode string) error {
	if mode == "service" {
		return fmt.Errorf("سرویس ویندوز روی این سیستم‌عامل پشتیبانی نمی‌شود")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := spawnDetachedProcess(exe, "--server", "--data", root); err != nil {
		return fmt.Errorf("اجرای مستقل موتور: %w", err)
	}
	return nil
}

func executablePath() (string, error) { return os.Executable() }
