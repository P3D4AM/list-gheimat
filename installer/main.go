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
// حالت‌ها (بخش ۷ مأموریت Uninstaller — قرارداد یکسان در رجیستری و برنامه):
//
//      نصب/ارتقا (پیش‌فرض، دوبار کلیک)   → توقف تمیز موتور ← استخراج ← میان‌برها ← رجیستری
//      --uninstall                       → حذف برنامه؛ «Data به‌طور پیش‌فرض حفظ می‌شود»
//      --uninstall --silent              → همان حذف، بدون پیام‌های گرافیکی (اتوماسیون)
//      --uninstall --purge-data --yes    → حذف کامل داده‌ها (گزینهٔ جدا + تأیید صریح)
//      --cleanup <root> [--silent]       → درونی: Helper مستقل حذف خود EXE پس از خروج
//      --version                         → نمایش نسخه
//
// (بخش ۷.۱) سازگاری: آرگومان‌های قدیمی با «/» (مثل /uninstall که v1.5/v1.6
// در رجیستری ثبت می‌کرد) پیش از flag.Parse به «--uninstall» تبدیل می‌شوند تا
// رجیستری‌های موجود در سیستم‌های کاربران همیشه کار کنند.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
)

// با -ldflags "-X main.AppVersion=1.7.0" در Build تزریق می‌شود
var AppVersion = "1.7.0"

const (
	AppTitle      = "لیست قیمت‌ساز (List Gheimat)"
	RegUninstall  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ListGheimat`
	InstallSubDir = "ListGheimat"
)

/* normalizeArgs — (۷.۱) رجیستری‌های v1.5/v1.6 با «/uninstall» صدا می‌زدند؛
flag استاندارد Go فقط «-» و «--» می‌فهمد. هر آرگومان شناخته‌شدهٔ «/x»
به «--x» تبدیل می‌شود؛ بقیه دست‌نخورده می‌مانند. */
func normalizeArgs(argv []string) []string {
	known := map[string]bool{
		"/uninstall": true, "/silent": true, "/purge-data": true,
		"/yes": true, "/version": true,
	}
	out := make([]string, len(argv))
	for i, a := range argv {
		if known[strings.ToLower(a)] {
			out[i] = "-" + strings.TrimPrefix(a, "/") /* /uninstall → -uninstall */
		} else {
			out[i] = a
		}
	}
	return out
}

func main() {
	os.Args = normalizeArgs(os.Args)

	var (
		uninstall = flag.Bool("uninstall", false, "حذف برنامه از سیستم")
		purgeData = flag.Bool("purge-data", false, "همراه حذف: پاک‌کردن کامل پوشهٔ Data (خطرناک)")
		yes       = flag.Bool("yes", false, "تأیید صریح برای عمل‌های مخرب")
		silent    = flag.Bool("silent", false, "بدون پیام‌های گرافیکی (اتوماسیون)")
		showVer   = flag.Bool("version", false, "نمایش نسخه")
		cleanup   = flag.String("cleanup", "", "درونی: Helper پاک‌سازی نهایی پس از حذف (مسیر ریشهٔ نصب)")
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

	/* (۷.۳) Helper مستقل: پس از پایان Uninstaller، خودِ EXE و پوشهٔ ریشه را
	   با Retry و تأیید واقعی پاک می‌کند — موفقیت کاذب گزارش نمی‌شود. */
	if *cleanup != "" {
		code := runCleanupHelper(*cleanup, *silent, *purgeData)
		logClose()
		os.Exit(code)
	}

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
/* مسیرها فقط از paths.go (مرجع مرکزی) گرفته می‌شوند:
   installRoot / appDir / dataRoot / legacyDataDir / exePath / installMarkerPath */
