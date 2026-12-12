//go:build windows

// console_windows.go — اتصال به کنسول والد (فقط وقتی از cmd/PowerShell اجرا شود)
// تا خروجی متنی (--version، --restore، خطاها) قابل دیدن باشد.
// در اجرای دوبارکلیک (بدون کنسول والد) بی‌اثر و بی‌صدا است؛ بیلد رسمی با
// -H windowsgui ساخته می‌شود تا هیچ پنجرهٔ کنسول اضافه‌ای باز نشود.
//
// AttachConsole در golang.org/x/sys پیچیده نشده؛ مستقیم از kernel32 صدا زده می‌شود.
// الگوی استاندارد و پرکاربرد Go برای ابزارهای دو-حالته (GUI + CLI) ویندوز.
package main

import (
	"os"

	"golang.org/x/sys/windows"
)

var (
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole = kernel32.NewProc("AttachConsole")
)

const attachParentProcess = 4 /* ATTACH_PARENT_PROCESS */

func attachParentConsole() {
	ret, _, _ := procAttachConsole.Call(uintptr(attachParentProcess))
	if ret == 0 {
		return /* دوبارکلیک: کنسول والدی نیست — حالت طبیعی و بی‌صدا */
	}
	conout, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	os.Stdout = conout
	os.Stderr = conout
}
