// ListGheimat Setup — نصاب ویندوزی بدون نیاز به ابزار بیرونی (بخش ۳ v1.5.0)
//
// چرا نصاب اختصاصی Go به‌جای Inno Setup / WiX؟
//   - خودبسنده: همان زنجیرهٔ Build موجود (Go خالص، بدون CGO) — نه Wine، نه
//     NET.، نه اجرای iscc روی ویندوز؛ ساخت نصاب در همان اسکریپت Build لینوکسی.
//   - per-user: نصب در %LOCALAPPDATA%\ListGheimat (بدون دسترسی مدیر) — همان
//     محلی که همیشه قابل‌نوشتن است؛ Program Files بی‌خیال.
//   - نسخهٔ نصب‌شده = همان موتور پرتابل (Data کنار EXE) → همهٔ رفتارها
//     (پشتیبان/بازیابی/پورت پایدار/ترِی) یکسان؛ ارتقا = جایگزینی فایل‌ها و
//     دست‌نخوردن Data.
//
// حالت‌ها:
//   نصب/ارتقا (پیش‌فرض، دوبار کلیک)  → توقف تمیز موتور ← استخراج ← میان‌برها ← رجیستری
//   /uninstall                       → حذف برنامه؛ «Data به‌طور پیش‌فرض حفظ می‌شود»
//   /uninstall --purge-data --yes    → حذف کامل داده‌ها (گزینهٔ جدا + تأیید صریح)
//   /version                         → نمایش نسخه
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// با -ldflags "-X main.AppVersion=1.5.0" در Build تزریق می‌شود
var AppVersion = "1.5.0"

const (
	AppTitle      = "لیست قیمت‌ساز (List Gheimat)"
	RegUninstall  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ListGheimat`
	InstallSubDir = "ListGheimat"
)

func main() {
	var (
		uninstall = flag.Bool("uninstall", false, "حذف برنامه از سیستم")
		purgeData = flag.Bool("purge-data", false, "همراه حذف: پاک‌کردن کامل پوشهٔ Data (خطرناک)")
		yes       = flag.Bool("yes", false, "تأیید صریح برای عمل‌های مخرب")
		silent    = flag.Bool("silent", false, "بدون پیام‌های گرافیکی (اتوماسیون)")
		showVer   = flag.Bool("version", false, "نمایش نسخه")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("ListGheimat Setup %s (%s)\n", AppVersion, runtime.GOOS)
		return
	}

	if runtime.GOOS != "windows" {
		// ساخت/تست منطق فایل در لینوکس ممکن است؛ اما عمل‌های واقعی نصب مخصوص ویندوز است.
		fmt.Fprintln(os.Stderr, "این نصاب فقط روی ویندوز ۱۰/۱۱ (۶۴بیتی) اجرا می‌شود.")
		os.Exit(2)
	}

	logInit()

	if *uninstall {
		code := runUninstall(*purgeData, *yes, *silent)
		logClose()
		os.Exit(code)
	}
	code := runInstall(*silent)
	logClose()
	os.Exit(code)
}

/* ---------- محل نصب و پوشهٔ Data ---------- */

func installDir() (string, error) {
	base, err := localAppData()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, InstallSubDir), nil
}

func dataDir() (string, error) {
	d, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "Data"), nil
}
