//go:build windows

package main

import (
	"fmt"
)

func stopRestoreEngine(root, mode string) error {
	if mode == "service" {
		if err := performServiceOp("stop", "", root); err != nil {
			return fmt.Errorf("Stop از طریق Service Control Manager: %w", err)
		}
		return nil
	}
	stopStandaloneServerForHandoff(root)
	return nil
}

func startRestoreEngine(root, mode string) error {
	if mode == "service" {
		if err := performServiceOp("start", "", root); err != nil {
			return fmt.Errorf("Start از طریق Service Control Manager: %w", err)
		}
		return nil
	}
	exe, err := executablePath()
	if err != nil {
		return err
	}
	if err := spawnDetachedProcess(exe, "--server", "--data", root); err != nil {
		return fmt.Errorf("اجرای مستقل موتور: %w", err)
	}
	return nil
}

func executablePath() (string, error) {
	return osExecutable()
}
