// upgrade_state.go — (مأموریت 2.1.2 PHASE 2) قرارداد فایل حالت ارتقا
//
// نصاب Inno در طول ارتقا، ژورنال حالت را کنار EXE برنامه می‌نویسد:
//
//	<dir(EXE)>\upgrade-state.txt   (مثل {app}\VISTORA\upgrade-state.txt)
//
// با خطوط «key=value». ماشین حالت:
//
//	PRECHECK → SERVICE_STOPPED → BACKUP_CREATED → FILES_STAGED →
//	FILES_REPLACED → MIGRATION_COMPLETED → VALIDATION_PASSED →
//	SERVICE_RESTORED → COMMITTED (حذف فایل) / ABORTED / ROLLED_BACK (حذف فایل)
//
// قرارداد دوطرفه:
//   - موتور هنگام راه‌اندازی عادی، اگر ارتقا در یکی از حالت‌های «فعال»
//     باشد شروع نمی‌شود (جلوگیری از موتور هم‌زمان با نصاب — قفل ارتقا).
//     یک‌بار‌اجراها (--exit، --version، --verify-data، --service-op، …)
//     پیش از این دروازه پردازش می‌شوند؛ پس نصاب می‌تواند همین EXE را برای
//     صحت‌سنجی/Helper فراخوانی کند.
//   - نبود فایل = ارتقایی در جریان نیست (COMMITTED نهایی همان حذف فایل است).
//   - SERVICE_RESTORED غیرفعال نیست: در آن نقطه فایل‌ها تازه و صحت‌سنجی‌شده‌اند
//     و خودِ نصاب در حال راه‌اندازی مجدد سرویس است.
//
// این فایل مستقل از سیستم‌عامل است (تست واحد روی لینوکس).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const upgradeStateFileName = "upgrade-state.txt"

/* activeUpgradeStates — حالت‌هایی که در آن‌ها موتور عادی نباید شروع شود */
var activeUpgradeStates = map[string]bool{
	"PRECHECK":            true,
	"SERVICE_STOPPED":     true,
	"BACKUP_CREATED":      true,
	"FILES_STAGED":        true,
	"FILES_REPLACED":      true,
	"MIGRATION_COMPLETED": true,
	"VALIDATION_PASSED":   true,
}

/* parseUpgradeStateFile — خواندن state= از فایل حالت؛ '' یعنی فایل نیست/خوانده نشد */
func parseUpgradeStateFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "state=") {
			return strings.TrimSpace(strings.TrimPrefix(line, "state="))
		}
	}
	return ""
}

/*
upgradeInProgress — آیا کنار این EXE ارتقای فعالی در جریان است؟

	خروجی دوم = وضعیت ثبت‌شده (برای پیام خطا).
*/
func upgradeInProgress(exeDir string) (bool, string) {
	st := parseUpgradeStateFile(filepath.Join(exeDir, upgradeStateFileName))
	if st == "" {
		return false, ""
	}
	return activeUpgradeStates[st], st
}

/* upgradeBlockingMessage — پیام قابل‌فهم برای کاربر/لاگ */
func upgradeBlockingMessage(st string) string {
	return "ارتقای VISTORA نیمه‌کاره است (وضعیت: " + st + "). " +
		"نصب را دوباره اجرا کنید تا تکمیل یا بازیابی شود؛ سپس برنامه را باز کنید."
}

/*
gateUpgradeInProgress — (2.1.2 PHASE 2) دروازهٔ شروع عادی موتور/سرور:

	اگر ژورنال ارتقا کنار EXE در حالت فعال باشد، شروع رد و خروج 75
	(EX_TEMPFAIL). یک‌بار‌اجراها (نصاب/Helper/تعمیر) این دروازه را نمی‌بینند.
*/
func gateUpgradeInProgress(app *App) {
	exe, err := os.Executable()
	if err != nil {
		return /* تشخیص نشد — به‌جای مسدودکردن دائمی، ادامه بده */
	}
	if blocked, st := upgradeInProgress(filepath.Dir(exe)); blocked {
		if app != nil && app.logg != nil {
			app.Logf("دروازهٔ ارتقا فعال است (state=%s) — شروع موتور رد شد", st)
		}
		fmt.Fprintln(os.Stderr, upgradeBlockingMessage(st))
		os.Exit(75)
	}
}
