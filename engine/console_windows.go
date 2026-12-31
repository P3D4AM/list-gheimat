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
	procGetFileType   = kernel32.NewProc("GetFileType")
)

const attachParentProcess = 4 /* ATTACH_PARENT_PROCESS */

/* stdHandleValid — آیا هندل به‌ارث‌بردهٔ stdout واقعی است؟
   (cmd /C "exe ..." > file هندل فایل را به فرزند می‌دهد؛ FILE_TYPE_UNKNOWN=0
   یعنی هندل NULL است — دوبارکلیک/سرویس. در ویندوز مقدار ۰ فقط برای
   هندل نامعتبر برگردانده می‌شود.) */
func stdHandleValid(f *os.File) bool {
	if f == nil {
		return false
	}
	t, _, _ := procGetFileType.Call(f.Fd())
	return t != 0
}

/*
attachParentConsole — فقط وقتی stdout/stderr به‌ارث‌برده وجود ندارد
(اجرای دوبارکلیکی GUI) و والد کنسول دارد، به CONOUT$ وصل می‌شود.

ریشهٔ ۳.۲.۱: نسخهٔ قبلی همیشه os.Stdout را بازنویسی می‌کرد؛ در نتیجه وقتی
نصاب خروجی را با «cmd /C … > file» جمع می‌کرد، متن به کنسولِ مخفیِ cmd
می‌رفت و فایل همیشه خالی می‌ماند — دلیل «stdout/stderr در لاگ ظاهر
نمی‌شود». با این شرط، تغییرمسیر (فایل/pipe/کنسول) حفظ و فقط حالتِ
بدون-هندل به CONOUT$ وصل می‌شود.
*/
func attachParentConsole() {
	if stdHandleValid(os.Stdout) || stdHandleValid(os.Stderr) {
		return /* تغییرمسیر/pipe به‌ارث‌برده — دست نزن */
	}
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
