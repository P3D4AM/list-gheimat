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

/*
dataRootArg: آرگومان --data که با ریشهٔ فعلی این نمونه ثبت می‌شود؛

	در حالت بدون نشانهٔ نصب (پرتابل) مقدار خالی → Data کنار EXE (پیش‌فرض موتور).
*/
func setAutostart(enable bool, dataRootArg string) error {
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
		/* مسیر داخل گیومه تا مسیرهای حاوی فاصله شکسته نشوند؛
		   --data صریح تا اجرای خودکار همیشه از مسیر مرجع همان نصب بالا بیاید */
		val := `"` + exe + `" --autostarted`
		if dataRootArg != "" {
			val += ` --data "` + dataRootArg + `"`
		}
		return k.SetStringValue(AutostartName, val)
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


/*
setAutostartArgs — مانند setAutostart اما با آرگومان‌های دلخواه حالت
(بازاجرای سرور GUI: --server-gui --data <root> --autostarted).
مأموریت GUI (بخش ۲.۳): کاربر از UI، اجرای خودکارِ سرور با ورود به ویندوز را
روشن/خاموش می‌کند — بدون رجیستری دستی.
*/
func setAutostartArgs(enable bool, modeArgs string, dataRootArg string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enable {
		return k.DeleteValue(AutostartName)
	}
	val := `"` + exe + `" --autostarted ` + modeArgs
	if dataRootArg != "" {
		val += ` --data "` + dataRootArg + `"`
	}
	return k.SetStringValue(AutostartName, val)
}

/* autostartValue — مقدار فعلی کلید Run (برای تشخیص حالت) */
func autostartValue() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(AutostartName)
	if err != nil {
		return ""
	}
	return v
}
