//go:build windows

// dialog_windows.go — پیام خطای قابل‌مشاهده در بیلد windowsgui
//
// بیلد رسمی با -H=windowsgui ساخته می‌شود؛ کنسولی برای چاپ stderr وجود ندارد.
// وقتی --open-ui نمی‌تواند سرور را بالا بیاورد، کاربر باید دلیل را ببیند،
// وگرنه «نصب شده ولی اجرا نمی‌شود» تجربه می‌شود. MessageBoxW از user32.
package main

import (
        "unsafe"

        "golang.org/x/sys/windows"
)

var (
        user32DLL          = windows.NewLazySystemDLL("user32.dll")
        procMessageBoxWPtr = user32DLL.NewProc("MessageBoxW")
)

/* showStartupMessage — پنجرهٔ خطای راه‌اندازی (MB_OK + MB_ICONERROR) */
func showStartupMessage(title, text string) {
        t, err := windows.UTF16PtrFromString(title)
        if err != nil {
                return
        }
        b, err := windows.UTF16PtrFromString(text)
        if err != nil {
                return
        }
        const (
                mbOK        = 0x00000000
                mbIconError = 0x00000010
        )
        _, _, _ = procMessageBoxWPtr.Call(0,
                uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)),
                mbOK|mbIconError)
}
