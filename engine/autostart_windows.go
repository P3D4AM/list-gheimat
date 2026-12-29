//go:build windows

// autostart_windows.go — (۳.۰) پاک‌سازی سازگار کلیدهای Run کهنه
//
// در ۲.x «اجرای خودکار با ورود به ویندوز» از طریق کلید HKCU Run انجام
// می‌شد (حالت Server-GUI). در معماری Server-Only اجرای خودکار به‌صورت
// Windows Service (StartAutomatic) انجام می‌شود؛ کلید Run کهنه اگر بماند،
// در هر ورود به ویندوز یک سرور کنسولی اضافه بالا می‌آورد. این فایل فقط
// پاک‌سازی می‌کند؛ هیچ کلید جدیدی ثبت نمی‌کند.
package main

import (
        "os"
        "strings"

        "golang.org/x/sys/windows/registry"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

/* trimQuoted — «"C:\...\app.exe" --autostarted» → مسیر EXE */
func trimQuoted(v string) string {
        target := strings.Trim(strings.TrimSpace(v), `"`)
        if i := strings.IndexByte(target, '"'); i > 0 {
                target = target[:i]
        }
        return target
}

func statExists(p string) (bool, error) {
        _, err := os.Stat(p)
        return err == nil, nil
}

/*
autostartLegacyCleanup — در اولین اجرای ۳.۰:

۱) کلید «VISTORA» (خودکاراجرای ۲.x): همیشه حذف می‌شود — مکانیسم منسوخ است.
۲) کلید «ListGheimat» (v1.x): فقط اگر به فایل اجرایی حذف‌شده اشاره کند
   حذف می‌شود؛ اگر نصب قدیم هنوز سالم است، احترام گذاشته می‌شود.
*/
func autostartLegacyCleanup() {
        /* ۱) کلید ۲.x — بی‌قید و شرط (جایگزین: سرویس ویندوز) */
        if k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE); err == nil {
                _ = k.DeleteValue(AutostartName)
                k.Close()
        }
        /* ۲) کلید v1.x — فقط وقتی هدفش حذف شده است */
        k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
        if err != nil {
                return
        }
        v, _, err := k.GetStringValue(LegacyName)
        k.Close()
        if err != nil || len(v) == 0 {
                return
        }
        target := trimQuoted(v)
        if target == "" {
                return
        }
        if _, serr := statExists(target); serr == nil {
                return /* نصب قدیم هنوز هست — احترام می‌گذاریم */
        }
        if k2, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE); err == nil {
                _ = k2.DeleteValue(LegacyName)
                k2.Close()
        }
}
