// uninstall.go — حذف برنامه؛ «حفظ پیش‌فرض Data» + حذف کامل به‌عنوان گزینهٔ جدا (بخش ۳)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func runUninstall(purge, yes, silent bool) int {
	dir, err := installDir()
	if err != nil {
		return 3
	}
	logf("== حذف List Gheimat از %s (purge=%v)", dir, purge)

	if purge && !yes {
		msg := "برای حذف کامل داده‌ها باید تأیید صریح بدهید:\n" +
			"Uninstall.exe /uninstall --purge-data --yes"
		logf("رد شد: حذف داده بدون تأیید")
		notify(silent, "تأیید لازم است", msg, false)
		return 1
	}

	if err := stopRunningEngine(dir); err != nil {
		logf("هشدار: توقف موتور: %v", err)
	}

	/* ۱) فایل‌های برنامه (بدون Data) */
	appDir := filepath.Join(dir, "ListGheimat")
	if err := os.RemoveAll(appDir); err != nil {
		logf("حذف فایل‌های برنامه ناموفق: %v", err)
	}

	/* ۲) میان‌برها + رجیستری */
	removeShortcuts(dir)
	if err := deleteUninstallEntry(); err != nil {
		logf("هشدار: حذف رجیستری: %v", err)
	}

	/* ۳) داده‌ها: پیش‌فرض حفظ می‌شوند */
	if purge {
		if err := os.RemoveAll(dir); err != nil {
			logf("حذف کامل ناموفق: %v", err)
			notify(silent, "خطا", "حذف کامل ناموفق:\n"+err.Error(), false)
			return 1
		}
		/* Uninstall.exe خودش هنوز در dir است — بعد از خروج پاک شود */
		deleteSelfLater(dir)
		logf("حذف کامل (شامل Data) انجام شد")
		notify(silent, "حذف کامل شد",
			"برنامه و همهٔ داده‌های آن (محصولات، عکس‌ها، پشتیبان‌ها) کاملاً حذف شد.", true)
		return 0
	}

	/* Uninstall.exe در حال اجراست و همین حالا حذف‌شدنی نیست → بعد از خروج */
	deleteSelfLater(dir)

	remaining := ""
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		if entries, err2 := os.ReadDir(dir); err2 == nil {
			names := []string{}
			for _, e := range entries {
				names = append(names, e.Name())
			}
			if len(names) > 0 {
				remaining = strings.Join(names, "، ")
			}
		}
	}
	logf("حذف برنامه انجام شد؛ Data حفظ شد (باقی‌مانده: %s)", remaining)
	notify(silent, "حذف برنامه انجام شد",
		"برنامه حذف شد؛ اما داده‌های شما (پوشهٔ Data) مطابق سیاست حفظ‌شده است:\n"+
			dir+"\n"+
			"اگر دیگر به داده‌ها نیاز ندارید، همان پوشه را دستی حذف کنید یا اجرا کنید:\n"+
			"Uninstall.exe /uninstall --purge-data --yes", true)
	return 0
}

/* حذف خود بعد از خروج: اسکریپت کوچک در %TEMP% که ۲ ثانیه صبر می‌کند */
func deleteSelfLater(dir string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	bat := filepath.Join(os.TempDir(), "listgheimat-uninstall-cleanup.cmd")
	content := "@echo off\r\n" +
		"timeout /t 2 /nobreak >nul\r\n" +
		"del /q \"" + self + "\" >nul 2>&1\r\n" +
		"rmdir \"" + dir + "\" >nul 2>&1\r\n" +
		"del /q \"%~f0\" >nul 2>&1\r\n"
	if err := os.WriteFile(bat, []byte(content), 0o644); err != nil {
		logf("نوشتن اسکریپت پاک‌سازی ناموفق: %v", err)
		return
	}
	if err := spawnHidden("cmd.exe", "/c", bat); err != nil {
		logf("اجرای اسکریپت پاک‌سازی ناموفق: %v", err)
	}
}

func launchApp(dir string) error {
	return spawnHiddenDetached(filepath.Join(dir, "ListGheimat", "ListGheimat.exe"))
}

var _ = fmt.Sprintf
