//go:build windows

// autostart_windows.go — «اجرای خودکار با ورود به ویندوز» (بخش ۴)
//
// کلید HKCU Run: بدون نیاز به دسترسی مدیر؛ مقدار = مسیر EXE + --autostarted
// تا برنامه در پس‌زمینه (ترِی) بالا بیاید و مرورگر خودکار باز نشود.
package main

import (
        "os"

        "golang.org/x/sys/windows/registry"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

/* true = پشتیبانی می‌شود (همیشه در ویندوز) */
func autostartSupported() bool { return true }

func setAutostart(enable bool) error {
        exe, err := os.Executable()
        if err != nil {
                return err
        }
        k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
        if err != nil {
                return err
        }
        defer k.Close()
        if enable {
                /* مسیر داخل گیومه تا مسیرهای حاوی فاصله شکسته نشوند */
                return k.SetStringValue(AutostartName, `"`+exe+`" --autostarted`)
        }
        return k.DeleteValue(AutostartName)
}

/* فعال است فقط اگر کلید موجود باشد و به همین نصب اشاره کند */
func getAutostart() (bool, error) {
        exe, err := os.Executable()
        if err != nil {
                return false, err
        }
        k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
        if err != nil {
                if err == registry.ErrNotExist {
                        return false, nil
                }
                return false, err
        }
        defer k.Close()
        v, _, err := k.GetStringValue(AutostartName)
        if err != nil {
                if err == registry.ErrNotExist {
                        return false, nil
                }
                return false, err
        }
        if len(v) == 0 {
                return false, nil
        }
        if !containsFold(v, exe) {
                /* کلید به نصب دیگری اشاره می‌کند — بگذار UI صادقانه «خاموش» نشان دهد */
                return false, nil
        }
        return true, nil
}

func containsFold(haystack, needle string) bool {
        h, n := len(haystack), len(needle)
        if n == 0 || h < n {
                return false
        }
        for i := 0; i+n <= h; i++ {
                if equalFold(haystack[i:i+n], needle) {
                        return true
                }
        }
        return false
}

func equalFold(a, b string) bool {
        if len(a) != len(b) {
                return false
        }
        for i := 0; i < len(a); i++ {
                ca, cb := a[i], b[i]
                if 'A' <= ca && ca <= 'Z' {
                        ca += 'a' - 'A'
                }
                if 'A' <= cb && cb <= 'Z' {
                        cb += 'a' - 'A'
                }
                if ca != cb {
                        return false
                }
        }
        return true
}
