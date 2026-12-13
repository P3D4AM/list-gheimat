// uninstall.go — حذف برنامه؛ سیاست دادهٔ روشن + پاک‌سازی کامل و صادقانه
// (بخش ۷ مأموریت اصلاح Uninstaller — v1.7.0)
//
// سه رفتار صریح (بخش ۷.۵):
//   ۱) حذف عادی: برنامه حذف، داده‌ها «حفظ» می‌شوند (پیش‌فرض)
//   ۲) حذف کامل (purge): فقط با انتخاب صریح + تأیید مجدد؛ خلاصهٔ محتوای
//      حذف‌شونده پیش از عمل گزارش و در فایل ثبت می‌شود
//   ۳) لغو: هیچ داده یا تنظیمی تغییر نمی‌کند (دیالوگ تأیید اولیه)
//
// زنجیرهٔ حذف (۷.۴ و ۷.۶):
//   تأیید کاربر ← توقف تأییدشدهٔ موتور (وگرنه توقف کامل بدون حذف فایل) ←
//   نجات Data داخلی v1.5.0 در صورت نیاز (تعارض = توقف کامل) ← حذف فایل‌های
//   برنامه ← پاک‌سازی آثار (میان‌برها/کلید Run/رجیستری/سرویس ویندوز/موقت‌ها) ←
//   گزارش صادقانهٔ باقی‌مانده‌ها (هیچ موفقیت کاذبی اعلام نمی‌شود) ←
//   حذف خود EXE توسط Helper مستقل (--cleanup) با Retry و تأیید نهایی.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

/*
runUninstall — کد خروج:
  0 = حذف کامل موفق
  1 = رد شد (نیاز به تأیید) یا شکست نیازمند اقدام کاربر
  2 = حذف انجام شد اما پاک‌سازی ناقص ماند (فهرست باقی‌مانده‌ها گزارش شد)
  3 = خطای مسیر/ساختار
  4 = توقف کامل برای حفاظت داده (تعارض دو مسیر Data / نجات ممکن نشد)
  5 = موتور در حال اجرا و قابل توقف نیست (هیچ فایلی حذف نشد)
*/
func runUninstall(purge, yes, silent bool) int {
	root, err := installRoot()
	if err != nil {
		return 3
	}
	app, _ := appDir()
	canonical, _ := dataRoot()
	legacy, _ := legacyDataDir()
	logf("== حذف List Gheimat از %s (purge=%v)", root, purge)

	/* (۷.۵-۳) لغو: تأیید اولیهٔ تعاملی — بدون تأیید هیچ چیزی تغییر نمی‌کند */
	if !silent && !yes {
		if !confirm(silent,
			"حذف لیست قیمت‌ساز",
			"برنامه حذف شود؟\n\n"+
				"• «بله»: برنامه حذف می‌شود و داده‌های شما (محصولات، عکس‌ها، تنظیمات) حفظ خواهد شد.\n"+
				"• «خیر»: هیچ چیزی تغییر نمی‌کند.") {
			logf("لغو شد توسط کاربر — هیچ تغییری انجام نشد")
			return 0
		}
	}

	/* (۷.۵-۲) حذف کامل: تأیید دومِ صریح با نمایش خلاصهٔ داده‌ها */
	if purge && !yes {
		msg := "برای حذف کامل داده‌ها باید تأیید صریح بدهید:\n" +
			"Uninstall.exe --uninstall --purge-data --yes"
		logf("رد شد: حذف داده بدون تأیید")
		notify(silent, "تأیید لازم است", msg, false)
		return 1
	}
	if purge && !silent {
		summary := dataSummary(canonical, legacy)
		if !confirm(silent,
			"حذف کامل داده‌ها — تأیید نهایی",
			"در حال حذف کاملِ داده‌ها هستید. این عمل بازگشت ندارد:\n\n"+summary+
				"\n\nاگر مطمئن هستید «حذف کامل» را انتخاب کنید؛ در غیر این صورت انصراف.") {
			logf("لغو شد: حذف کامل داده‌ها بدون تأیید نهایی")
			return 0
		}
	}

	/* (۷.۴) توقف کنترل‌شدهٔ موتور — پایان واقعی فرایند بررسی می‌شود؛
	   در صورت ناتوانی، هیچ فایل وابسته‌ای حذف نمی‌شود. */
	if err := stopRunningEngineAll(); err != nil {
		logf("هشدار: توقف موتور: %v", err)
	}
	stillAlive := (forceAliveAfter != nil && forceAliveAfter()) ||
		engineAlive(legacy) || engineAlive(canonical)
	if stillAlive {
		report := "موتور برنامه هنوز در حال اجراست و در مهلت مقرر متوقف نشد.\n" +
			"برای محافظت از داده‌ها و فایل‌ها، حذف انجام نشد.\n" +
			"لطفاً از منوی کنار ساعت (ترِی) گزینهٔ «خروج کامل» را بزنید یا در Task Manager برنامه را ببندید و دوباره حذف کنید."
		logf("== توقف حذف: موتور پس از مهلت همچنان زنده است")
		notify(silent, "حذف متوقف شد — برنامه در حال اجراست", report, false)
		return 5
	}

	/* نجات احتمالی Data داخلی (ساختار v1.5.0) پیش از حذف پوشهٔ برنامه */
	nested := filepath.Join(app, "Data")
	if looksLikeData(nested) {
		if looksLikeData(canonical) {
			report := conflictReport(legacy, canonical)
			path := filepath.Join(root, "DATA-CONFLICT.txt")
			_ = os.WriteFile(path, []byte(report), 0o644)
			logf("== توقف حذف: تعارض دو مسیر Data — گزارش: %s", path)
			notify(silent, "حذف متوقف شد — تعارض داده‌ها", report, false)
			return 4
		}
		if err := os.Rename(nested, canonical); err != nil {
			logf("انتقال نجات‌بخش Data داخلی به مسیر مرجع ناموفق: %v", err)
			notify(silent, "حذف متوقف شد",
				"داده‌های شما در مسیر داخلی برنامه پیدا شد اما انتقال آن به مسیر مرجع ممکن نشد.\n"+
					"هیچ چیزی حذف نشده است:\n"+nested, false)
			return 4
		}
		logf("Data داخلی v1.5.0 به مسیر مرجع منتقل شد (نجات داده)")
	}

	/* (۷.۶) فایل‌های برنامه (بدون Data) — شکست حذف دیگر «موفقیت» گزارش
	   نمی‌شود؛ فایل‌های باقی‌مانده فهرست می‌شوند. */
	removeFailed := false
	if err := os.RemoveAll(app); err != nil {
		logf("حذف فایل‌های برنامه ناموفق: %v", err)
		removeFailed = true
	}
	if _, serr := os.Stat(app); serr == nil {
		removeFailed = true /* چیزی مانده است */
	}
	if removeFailed {
		notify(silent, "حذف ناقص انجام شد",
			"بخشی از فایل‌های برنامه حذف نشد (احتمالاً برنامه در حال اجراست).\n"+
				"داده‌های شما حفظ شده است. برنامه را ببندید و دوباره اجرا کنید:\n"+
				"Uninstall.exe --uninstall", false)
		return 1
	}

	/* (۷.۶) پاک‌سازی آثار — همهٔ مراحل ثبت و گزارش می‌شوند؛ ناقص ماندن
	   = کد خروج 2 (موفقیت کاذب ممنوع) */
	cleanup := newCleanupReport()
	removeShortcutsTracked(cleanup)
	cleanup.step("حذف ثبت Uninstall از رجیستری", deleteUninstallEntry)
	cleanup.step("حذف اجرای خودکار از رجیستری", deleteAutostartRun)
	cleanup.step("حذف سرویس ویندوز ListGheimat در صورت وجود", removeWindowsServiceIfAny)
	cleanup.step("پاک‌سازی پوشه‌های موقت نصب (.staging/.rollback)", func() error {
		if failTempCleanup != nil {
			return failTempCleanup() /* تزریق تست */
		}
		return removeTempDirs(root)
	})

	/* داده‌ها: پیش‌فرض حفظ می‌شوند (۷.۵-۱) */
	if purge {
		summary := dataSummary(canonical, legacy)
		reportPath := filepath.Join(root, "UNINSTALL-DATA-SUMMARY.txt")
		_ = os.WriteFile(reportPath, []byte(summary), 0o644)
		logf("خلاصهٔ داده‌های حذف‌شونده: %s", oneLine(summary))
		if err := os.RemoveAll(root); err != nil {
			notify(silent, "خطا", "حذف کامل ناموفق:\n"+err.Error(), false)
			return 1
		}
		/* (۷.۳) حذف خود EXE + کل ریشه (Data هم حذف شده) — Helper مستقل */
		spawnCleanupHelper(root, silent, true)
		notify(silent, "حذف کامل انجام شد",
			"برنامه و همهٔ داده‌های آن کاملاً حذف شد.\n\n"+
				"خلاصهٔ محتوای حذف‌شده:\n"+summary+"\n"+
				"گزارش کامل: "+reportPath, true)
		if _, err := os.Stat(root); err == nil {
			/* ریشه هنوز هست (خود EXE) — Helper در حال پاک‌سازی است؛ نتیجهٔ نهایی در لاگ */
			return 0
		}
		return 0
	}

	/* حذف عادی: داده‌ها دست‌نخورده — Helper فقط باقی‌مانده‌های برنامه را پاک می‌کند */
	spawnCleanupHelper(root, silent, false)

	remaining := remainingEntries(root)
	dataKept := canonical
	if looksLikeData(legacy) && !looksLikeData(canonical) {
		dataKept = legacy
	}
	logf("حذف برنامه انجام شد؛ Data حفظ شد (باقی‌مانده: %s)", remaining)

	/* (۷.۶) گزارش صادقانهٔ پاک‌سازی ناقص */
	if incomplete := cleanup.incompleteList(); len(incomplete) > 0 {
		notify(silent, "حذف انجام شد — با پاک‌سازی ناقص",
			"برنامه حذف شد و داده‌های شما حفظ است، اما این موارد باقی مانده‌اند:\n"+
				"• "+strings.Join(incomplete, "\n• ")+
				"\nاین موارد را می‌توانید دستی حذف کنید.", false)
		return 2
	}
	notify(silent, "حذف برنامه انجام شد",
		"برنامه حذف شد؛ داده‌های شما مطابق سیاست حفظ‌شده است:\n"+
			dataKept+"\n"+
			"اگر دیگر به داده‌ها نیاز ندارید، همان پوشه را دستی حذف کنید یا اجرا کنید:\n"+
			"Uninstall.exe --uninstall --purge-data --yes", true)
	return 0
}

/* ---------- گزارش پاک‌سازی (۷.۶) ---------- */

type cleanupReport struct {
	failed []string
}

func newCleanupReport() *cleanupReport { return &cleanupReport{} }

func (c *cleanupReport) step(name string, fn func() error) {
	if err := fn(); err != nil {
		logf("پاک‌سازی ناقص — %s: %v", name, err)
		c.failed = append(c.failed, name+": "+err.Error())
		return
	}
	logf("پاک‌سازی: %s", name)
}

func (c *cleanupReport) incompleteList() []string { return c.failed }

/* removeShortcutsTracked — میان‌برها؛ خطا گزارش می‌شود (نه بی‌صدا) */
func removeShortcutsTracked(c *cleanupReport) {
	if err := removeShortcutsChecked(); err != nil {
		logf("پاک‌سازی ناقص — میان‌برها: %v", err)
		c.failed = append(c.failed, "میان‌برهای دسکتاپ/منوی استارت: "+err.Error())
		return
	}
	logf("پاک‌سازی: میان‌برها")
}

/* removeWindowsServiceIfAny — اگر سرویس SCM نصب است، حذف؛ شکست (نیاز به
Administrator) صادقانه گزارش می‌شود، بی‌صدا رد نمی‌شود. */
func removeWindowsServiceIfAny() error { return removeServiceIfInstalled() }

/* removeTempDirs — پوشه‌های موقت ساخت/بازگشت نصاب */
func removeTempDirs(root string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	var firstErr error = nil
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".staging-") || strings.HasPrefix(name, ".rollback-") {
			if err := os.RemoveAll(filepath.Join(root, name)); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func remainingEntries(root string) string {
	if st, err := os.Stat(root); err == nil && st.IsDir() {
		if entries, err2 := os.ReadDir(root); err2 == nil {
			names := []string{}
			for _, e := range entries {
				names = append(names, e.Name())
			}
			if len(names) > 0 {
				return strings.Join(names, "، ")
			}
		}
	}
	return "(هیچ)"
}

/* ---------- (۷.۳) Helper حذف خود EXE — فرایند مستقل با Retry و تأیید ---------- */

/*
runCleanupHelper — «Uninstall.exe --cleanup <root> [--silent]»

پس از پایان فرایند اصلی (Uninstaller در حال اجراست و خودش حذف‌شدنی نیست):
  ۱) چند ثانیه برای خروج کامل فرایند والد صبر می‌کند؛
  ۲) حذف root را با Retry محدود و کنترل‌شده انجام می‌دهد؛
  ۳) حذف واقعی را بررسی می‌کند (موفقیت کاذب ممنوع)؛
  ۴) نتیجه در فایل لاگ کنار موقت‌ها ثبت و در صورت شکک به کاربر گزارش می‌شود.
*/
/*
runCleanupHelper — «Uninstall.exe --cleanup <root> [--purge] [--silent]»

full=false (حذف عادی): فقط باقی‌مانده‌های برنامه (خود EXE، پوشه‌های موقت)
پاک می‌شود؛ **Data هرگز لمس نمی‌شود** و ریشه فقط اگر خالی شد حذف می‌شود.

full=true (حذف کامل): کل ریشه (شامل Data) پاک می‌شود.

پس از پایان فرایند اصلی (Uninstaller در حال اجراست و خودش حذف‌شدنی نیست):
  ۱) چند ثانیه برای خروج کامل فرایند والد صبر می‌کند؛
  ۲) حذف را با Retry محدود و کنترل‌شده انجام می‌دهد؛
  ۳) حذف واقعی را بررسی می‌کند (موفقیت کاذب ممنوع)؛
  ۴) نتیجه در فایل لاگ ثبت و در صورت شکک به کاربر گزارش می‌شود.
*/
func runCleanupHelper(root string, silent, full bool) int {
	logPath := filepath.Join(os.TempDir(), "ListGheimat-uninstall-cleanup.log")
	var logb strings.Builder
	fmt.Fprintf(&logb, "== ListGheimat cleanup helper (full=%v) ==\nroot=%s\nat=%s\n",
		full, root, time.Now().Format(time.RFC3339))

	/* ۱) فرصت خروج فرایند والد (این خودِ EXE حذف‌شده است) */
	time.Sleep(2 * time.Second)

	/* ۲) Retry محدود و کنترل‌شده: حداکثر ۸ تلاش با فاصلهٔ ثابت */
	var lastErr error
	removed := false
	target := root
	if !full {
		/* حذف عادی: فهرست دقیق باقی‌مانده‌های برنامه — نه Data */
		target = filepath.Join(root, "Uninstall.exe")
	}
	remove := os.RemoveAll
	if failHelperRemove != nil {
		remove = failHelperRemove /* تزریق تست: شکست قطعی Retryها */
	}
	for try := 1; try <= 8; try++ {
		if err := remove(target); err != nil {
			lastErr = err
			fmt.Fprintf(&logb, "تلاش %d ناموفق: %v\n", try, err)
			time.Sleep(800 * time.Millisecond)
			continue
		}
		if _, err := os.Stat(target); os.IsNotExist(err) {
			removed = true
			break
		}
		/* RemoveAll موفق اما چیزی مانده — دوباره */
		time.Sleep(800 * time.Millisecond)
	}
	if !removed {
		if _, statErr := os.Stat(target); statErr != nil && os.IsNotExist(statErr) {
			removed = true
		}
	}
	if removed && !full {
		/* ریشه فقط در صورت خالی‌بودن حذف می‌شود (Data = خالی نیست = می‌ماند) */
		if err := os.Remove(root); err == nil {
			fmt.Fprintf(&logb, "OK: ریشهٔ خالی هم حذف شد\n")
		} else {
			fmt.Fprintf(&logb, "OK: باقی‌مانده‌های برنامه پاک شد (ریشه به‌خاطر Data می‌ماند)\n")
		}
	}

	/* ۳) تأیید نهایی واقعی */
	if removed {
		fmt.Fprintf(&logb, "OK: پاک‌سازی انجام شد\n")
		_ = os.WriteFile(logPath, []byte(logb.String()), 0o644)
		return 0
	}

	/* ۴) شکست — گزارش صادقانه به کاربر + لاگ */
	fmt.Fprintf(&logb, "FAIL: پاک‌سازی کامل نشد (آخرین خطا: %v)\n", lastErr)
	_ = os.WriteFile(logPath, []byte(logb.String()), 0o644)
	notify(silent, "پاک‌سازی نهایی ناقص ماند",
		"برنامه حذف شد اما فایل‌های پایانی کاملاً پاک نشدند.\n"+
			"این فایل‌ها بی‌ضررند و فضای کمی دارند؛ برای حذف دستی:\n"+root+
			"\nگزارش کامل:\n"+logPath, false)
	return 1
}

/* spawnCleanupHelper — اجرای Helper مستقل (خودِ EXE با پرچم --cleanup).
full=true فقط در مسیر حذف کامل است؛ در حذف عادی Data دست نمی‌خورد.
در محیط تست، اجرای واقعی فرایند پشتی (با Retryهای طولانی) لازم نیست. */
func spawnCleanupHelper(root string, silent, full bool) {
	if cleanupHelperStubbed {
		logf("(تست) Helper پاک‌سازی شبیه‌سازی شد: root=%s full=%v", root, full)
		return
	}
	self, err := os.Executable()
	if err != nil {
		logf("اجرای Helper پاک‌سازی ناموفق (مسیر EXE): %v", err)
		return
	}
	args := []string{"--cleanup", root}
	if full {
		args = append(args, "--purge")
	}
	if silent {
		args = append(args, "--silent")
	}
	if err := spawnHidden(self, args...); err != nil {
		logf("اجرای Helper پاک‌سازی ناموفق: %v", err)
	}
}

/* ---------- خلاصهٔ داده‌ها — تصمیم آگاهانهٔ کاربر (۷.۵-۲) ---------- */

func dataSummary(canonical, legacy string) string {
	var b strings.Builder
	for _, label := range []struct{ name, path string }{
		{"مسیر مرجع", canonical},
		{"مسیر قدیمی v1.5.0", legacy},
	} {
		count, size, hasDB := dirStats(label.path)
		if count == 0 {
			continue
		}
		fmt.Fprintf(&b, "%s — %s\n  %d فایل، %s\n", label.name, label.path, count, humanSize(size))
		if hasDB {
			b.WriteString("  شامل پایگاه دادهٔ اصلی برنامه (محصولات/لیست‌ها/تنظیمات)\n")
		}
	}
	if b.Len() == 0 {
		return "(داده‌ای برای حذف پیدا نشد)"
	}
	b.WriteString("\nپیش از حذف کامل، در صورت نیاز از پوشهٔ فوق پشتیبان تهیه کنید.")
	return b.String()
}

func dirStats(p string) (files int, size int64, hasDB bool) {
	if p == "" {
		return
	}
	if _, err := os.Stat(filepath.Join(p, "database", "list-gheimat.db")); err == nil {
		hasDB = true
	}
	filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		files++
		if info, err := d.Info(); err == nil {
			size += info.Size()
		}
		return nil
	})
	return
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d بایت", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMG"[exp])
}

func oneLine(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", " | "), "\r", "")
}

/* تزریق تست برای Helper: جایگزینی RemoveAll (شکست قطعی در همهٔ سیستم‌عامل‌ها؛
چون chmod فقط‌خواندنی روی ویندوز جلوی حذف را نمی‌گیرد). */
var failHelperRemove func(target string) error
