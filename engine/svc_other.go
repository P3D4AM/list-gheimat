//go:build !windows

// svc_other.go — در سیستم‌عامل‌های غیر از ویندوز سرویس SCM معنا ندارد (مأموریت ۸)
package main

func isWindowsService() bool { return false }

func runAsWindowsService(app *App, root string, portFlag int) int {
	return runServerCore(app, root, portFlag, nil)
}
