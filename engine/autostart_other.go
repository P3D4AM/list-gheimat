//go:build !windows

// autostart_other.go — اجرای خودکار فقط در ویندوز تعریف شده (بخش ۴)
package main

func autostartSupported() bool { return false }

func setAutostart(enable bool, dataRootArg string) error {
        return errAutostartUnsupported
}

func getAutostart() (bool, error) { return false, errAutostartUnsupported }

type autostartErr string

func (e autostartErr) Error() string { return string(e) }

const errAutostartUnsupported = autostartErr("اجرای خودکار فقط در ویندوز پشتیبانی می‌شود")

func setAutostartArgs(enable bool, modeArgs string, dataRootArg string) error {
        return errAutostartUnsupported
}

func autostartValue() string { return "" }

/* ویندوزی — پاک‌سازی کلید Run قدیمی روی سایر سیستم‌عامل‌ها معنا ندارد */
func autostartLegacyCleanup() {}
