// install.go — نصب/ارتقای per-user (بخش ۳ v1.5.0)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func runInstall(silent bool) int {
	dir, err := installDir()
	if err != nil {
		logf("خطای مسیر نصب: %v", err)
		notify(silent, "خطای نصب", "مسیر پوشهٔ کاربر قابل تعیین نیست:\n"+err.Error(), false)
		return 3
	}
	dataPath, _ := dataDir()
	dataExisted := false
	if st, err := os.Stat(dataPath); err == nil && st.IsDir() {
		dataExisted = true
	}
	mode := "نصب"
	if dataExisted {
		mode = "ارتقا"
	}
	logf("== %s List Gheimat %s به %s (data exists=%v)", mode, AppVersion, dir, dataExisted)

	/* ۱) موتورِ در حال اجرا را تمیز بایست (فقط برای ارتقا لازم است؛ همیشه امن) */
	if err := stopRunningEngine(dir); err != nil {
		logf("هشدار: توقف موتور: %v", err)
	}

	/* ۲) پوشهٔ نصب + استخراج بستهٔ Portable */
	if err := os.MkdirAll(dir, 0o755); err != nil {
		logf("ساخت پوشهٔ نصب ناموفق: %v", err)
		notify(silent, "خطای نصب", "ساخت پوشهٔ نصب ناموفق است:\n"+err.Error(), false)
		return 3
	}
	/* فایل‌های قبلی برنامه (بدون Data) — ارتقا: جایگزینی تمیز */
	appDir := filepath.Join(dir, "ListGheimat")
	if err := os.RemoveAll(appDir); err != nil {
		logf("پاک‌کردن فایل‌های برنامهٔ قبلی ناموفق: %v", err)
	}
	n, err := extractPortable(dir)
	if err != nil {
		logf("استخراج بسته ناموفق: %v", err)
		notify(silent, "خطای نصب", "بازکردن بستهٔ برنامه ناموفق است:\n"+err.Error(), false)
		return 3
	}
	logf("استخراج: %d فایل", n)

	/* ۳) Uninstall.exe = خودِ نصاب (برای «افزودن/حذف برنامه‌ها») */
	self, err := os.Executable()
	if err == nil {
		dst := filepath.Join(dir, "Uninstall.exe")
		if err := copyFile(self, dst, 0o755); err != nil {
			logf("کپی Uninstall.exe ناموفق: %v", err)
		} else {
			logf("Uninstall.exe نوشته شد")
		}
	}

	/* ۴) رجیستری (HKCU — بدون دسترسی مدیر) */
	if err := writeUninstallEntry(dir, AppVersion); err != nil {
		logf("هشدار: ثبت رجیستری ناموفق: %v", err)
	}

	/* ۵) میان‌برها (دسکتاپ + استارت‌منو) */
	if err := createShortcuts(dir); err != nil {
		logf("هشدار: ساخت میان‌برها ناموفق: %v", err)
	}

	logf("%s کامل شد — %s", mode, dir)
	if dataExisted {
		notify(silent, "ارتقای کامل شد",
			"برنامه به نسخهٔ "+AppVersion+" ارتقا یافت.\n"+
				"داده‌های شما (محصولات، عکس‌ها، تنظیمات) کاملاً دست‌نخورده باقی مانده است.", true)
	} else {
		notify(silent, "نصب کامل شد",
			"لیست قیمت‌ساز نسخهٔ "+AppVersion+" نصب شد.\n"+
				"محل نصب: "+dir+"\n"+
				"همهٔ داده‌ها در پوشهٔ Data همین مسیر ذخیره می‌شود.\n"+
				"میان‌بر دسکتاپ ساخته شد — همین حالا اجرا می‌شود.", true)
	}

	/* ۶) اجرای برنامه بعد از نصب (مگر silent) */
	if !silent {
		if err := launchApp(dir); err != nil {
			logf("هشدار: اجرای خودکار برنامه ناموفق: %v", err)
		}
	}
	return 0
}

/* توقف تمیز موتور نصب‌شده (همان پروتکل --exit: قفل + توکن + /api/shutdown) */
func stopRunningEngine(dir string) error {
	dataPath := filepath.Join(dir, "Data")
	if err := requestEngineStop(dataPath); err != nil {
		return err
	}
	/* چند لحظه صبر تا پروسه‌ها جمع شوند و فایل‌ها آزاد شوند */
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if !engineAlive(dataPath) {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("موتور در مهلت مقرر خاموش نشد")
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = out.ReadFrom(in)
	out.Close()
	return err
}
