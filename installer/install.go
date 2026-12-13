// install.go — نصب/ارتقای ایمن per-user (بخش ۲ مأموریت اصلاح Installer)
//
// تفاوت با v1.5.0 (ریشهٔ نقص):
//
//	❌ قدیم: RemoveAll(appDir) کورکورانه پیش از استخراج → چون Data واقعی v1.5.0
//	   داخل appDir بود، ارتقا دادهٔ کاربر را پاک می‌کرد؛ و توقف موتور/تشخیص ارتقا
//	   روی مسیر اشتباه (والد) انجام می‌شد → عملاً هرگز موتور متوقف نمی‌شد.
//	✅ جدید: تحلیل Data (چهار حالت) ← توقف موتور روی هر دو مسیر ← استخراج Stage
//	   ← مهاجرت تأییدشدهٔ مسیر ← تعویض فایل‌های اجرایی با نسخهٔ بازگشت (Rollback)
//	   ← نشانهٔ مسیر مرجع ← صحت‌سنجی پس از تعویض ← میان‌برها/رجیستری با --data صریح.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func runInstall(silent bool) int {
	root, err := installRoot()
	if err != nil {
		logf("خطای مسیر نصب: %v", err)
		notify(silent, "خطای نصب", "مسیر پوشهٔ کاربر قابل تعیین نیست:\n"+err.Error(), false)
		return 3
	}
	canonical, _ := dataRoot()
	legacy, _ := legacyDataDir()

	/* ۱) تحلیل وضعیت Data — هیچ تصمیمی پیش از فهم وضعیت واقعی */
	layout, err := analyzeDataLayout()
	if err != nil {
		logf("خطای تحلیل وضعیت Data: %v", err)
		notify(silent, "خطای نصب", err.Error(), false)
		return 3
	}
	if layout == layoutConflict {
		report := conflictReport(legacy, canonical)
		reportPath := filepath.Join(root, "DATA-CONFLICT.txt")
		_ = os.MkdirAll(root, 0o755)
		_ = os.WriteFile(reportPath, []byte(report), 0o644)
		logf("== توقف نصب: تعارض دو مسیر Data (%s | %s) — گزارش: %s", legacy, canonical, reportPath)
		notify(silent, "نصب متوقف شد — تعارض داده‌ها", report, false)
		return 4
	}
	mode := "نصب"
	switch layout {
	case layoutUpgrade, layoutMigrate:
		mode = "ارتقا"
	}
	logf("== %s List Gheimat %s به %s (layout=%d)", mode, AppVersion, root, layout)

	/* ۲) توقف تمیز موتورِ همین نصب — روی هر دو مسیر ممکن (قفل v1.5.0 داخل legacy است) */
	if err := stopRunningEngineAll(); err != nil {
		logf("هشدار: توقف موتور: %v", err)
	}

	/* ۳) استخراج در مسیر موقت (Stage) — فایل‌های نصب‌شده تا تأیید کامل دست‌نخورده‌اند */
	staging := filepath.Join(root, ".staging-"+timestamp())
	if err := os.MkdirAll(staging, 0o755); err != nil {
		logf("ساخت پوشهٔ موقت ناموفق: %v", err)
		notify(silent, "خطای نصب", "ساخت پوشهٔ موقت نصب ناموفق است:\n"+err.Error(), false)
		return 3
	}
	defer os.RemoveAll(staging)
	n, err := extractPortable(staging)
	if err != nil {
		logf("استخراج بسته ناموفق: %v", err)
		notify(silent, "خطای نصب", "بازکردن بستهٔ برنامه ناموفق است:\n"+err.Error(), false)
		return 3
	}
	stagedExe := filepath.Join(staging, "ListGheimat", "ListGheimat.exe")
	if _, err := os.Stat(stagedExe); err != nil {
		logf("بستهٔ ناقص: EXE پیدا نشد (%d فایل استخراج شد)", n)
		notify(silent, "خطای نصب", "بستهٔ برنامه کامل نیست (فایل اجرایی ندارد).", false)
		return 3
	}
	logf("استخراج در مسیر موقت: %d فایل", n)

	/* ۴) مهاجرت مسیر Data نسخهٔ v1.5.0 (اگر لازم) — با پشتیبان + Hash + صحت دیتابیس */
	if layout == layoutMigrate {
		rep, err := migrateLegacyData(stagedExe)
		if err != nil {
			logf("مهاجرت Data ناموفق: %v", err)
			notify(silent, "خطای مهاجرت داده‌ها",
				"انتقال داده‌ها به مسیر جدید ناموفق بود و نصب متوقف شد.\n"+
					"هیچ داده‌ای حذف نشده است — پوشهٔ دادهٔ فعلی دست‌نخورده باقی مانده است.\n"+
					"جزئیات:\n"+err.Error(), false)
			return 5
		}
		logf("مهاجرت Data انجام شد: %s ← %s (%d فایل؛ پشتیبان: %s)",
			rep.From, rep.To, rep.FileCount, rep.Backup)
	}

	/* ۵) دفاع آخر پیش از تعویض: داخل پوشهٔ برنامه نباید دادهٔ واقعی باشد */
	app, _ := appDir()
	nested := filepath.Join(app, "Data")
	if looksLikeData(nested) {
		/* نباید رخ دهد (مهاجرت بالا پوشش داده) — اما دادهٔ کاربر در برابر هر باگ محفوظ است */
		report := fmt.Sprintf("دادهٔ واقعی در مسیر داخلی برنامه پیدا شد و تعویض فایل‌ها متوقف شد:\n%s\n"+
			"لطفاً این پوشه را دستی به مسیر والد منتقل کنید:\n%s", nested, canonical)
		logf("== توقف: دادهٔ داخل پوشهٔ برنامه پس از مهاجرت هنوز موجود است: %s", nested)
		notify(silent, "نصب متوقف شد", report, false)
		return 6
	}
	if !dirEmptyOrMissing(nested) {
		/* محتوای بی‌داده (زبالهٔ زمان اجرا) — حذف نمی‌شود؛ کنار گذاشته می‌شود */
		aside := filepath.Join(root, "Data-unidentified-"+timestamp())
		if err := os.Rename(nested, aside); err != nil {
			logf("کنارگذاشتن محتوای بی‌دادهٔ داخل پوشهٔ برنامه ناموفق: %v", err)
		} else {
			logf("محتوای بی‌داده داخل پوشهٔ برنامه به %s منتقل شد (بدون حذف)", aside)
		}
	}

	/* ۶) نسخهٔ بازگشت (Rollback) فایل‌های فعلی برنامه — برای شکستِ صحت‌سنجی پس از تعویض */
	rollbackDir := filepath.Join(root, ".rollback-"+timestamp())
	defer os.RemoveAll(rollbackDir)
	hadOld := false
	if _, err := os.Stat(app); err == nil {
		hadOld = true
		if err := copyTreeFull(app, rollbackDir); err != nil {
			logf("ساخت نسخهٔ بازگشت ناموفق (ادامه با ریسک): %v", err)
			hadOld = false
		}
	}

	/* ۷) تعویض فایل‌های اجرایی — فقط پوشهٔ برنامه؛ Data مرجع کاملاً بیرون آن است */
	if err := os.RemoveAll(app); err != nil {
		logf("حذف فایل‌های قبلی برنامه ناموفق: %v", err)
		notify(silent, "خطای نصب", "حذف فایل‌های قبلی برنامه ناموفق است (برنامه در حال اجراست؟):\n"+err.Error(), false)
		return 3
	}
	if err := os.Rename(filepath.Join(staging, "ListGheimat"), app); err != nil {
		logf("جایگزینی فایل‌های برنامه ناموفق: %v", err)
		if hadOld {
			if rberr := copyTreeFull(rollbackDir, app); rberr != nil {
				logf("بازگردانی نسخهٔ قبلی هم ناموفق: %v", rberr)
			}
		}
		notify(silent, "خطای نصب", "جایگزینی فایل‌های برنامه ناموفق است:\n"+err.Error(), false)
		return 3
	}

	/* ۸) نشانهٔ مسیر مرجع Data — قرارداد مشترک با موتور */
	if err := writeInstallMarker(); err != nil {
		logf("هشدار: نوشتن install.marker ناموفق: %v", err)
	}

	/* ۹) صحت‌سنجی پس از تعویض: EXE جدید روی Data واقعی اجرا و تأیید می‌شود */
	installedExe, _ := exePath()
	if layout == layoutUpgrade || layout == layoutMigrate {
		if err := runEngineVerifyData(installedExe, canonical); err != nil {
			logf("صحت‌سنجی پس از تعویض ناموفق — بازگشت فایل‌های قبلی: %v", err)
			if hadOld {
				if rberr := os.RemoveAll(app); rberr == nil {
					if cberr := copyTreeFull(rollbackDir, app); cberr != nil {
						logf("بازگردانی ناموفق: %v", cberr)
					}
				}
				notify(silent, "ارتقا ناموفق و بازگردانی شد",
					"نسخهٔ جدید پس از نصب در تست سلامت شکست خورد و فایل‌های نسخهٔ قبلی بازگردانده شد.\n"+
						"داده‌های شما سالم است.\nجزئیات:\n"+err.Error(), false)
			} else {
				notify(silent, "خطای نصب", "تست سلامت نسخهٔ نصب‌شده ناموفق است:\n"+err.Error(), false)
			}
			return 5
		}
	}

	/* ۱۰) Uninstall.exe = خودِ نصاب (برای «افزودن/حذف برنامه‌ها») */
	if self, err := os.Executable(); err == nil {
		dst := filepath.Join(root, "Uninstall.exe")
		if err := copyFile(self, dst, 0o755); err != nil {
			logf("کپی Uninstall.exe ناموفق: %v", err)
		} else {
			logf("Uninstall.exe نوشته شد")
		}
	}

	/* ۱۱) رجیستری (HKCU — بدون دسترسی مدیر) */
	if err := writeUninstallEntry(root, AppVersion); err != nil {
		logf("هشدار: ثبت رجیستری ناموفق: %v", err)
	}

	/* ۱۲) میان‌برها — با آرگومان --data صریح مسیر مرجع */
	if err := createShortcuts(root); err != nil {
		logf("هشدار: ساخت میان‌برها ناموفق: %v", err)
	}

	logf("%s کامل شد — %s", mode, root)
	if layout == layoutMigrate {
		notify(silent, "ارتقا و انتقال داده‌ها کامل شد",
			"برنامه به نسخهٔ "+AppVersion+" ارتقا یافت و داده‌های نسخهٔ قبلی به مسیر جدید منتقل شد.\n"+
				"محل جدید داده‌ها: "+canonical+"\n"+
				"از داده‌های قدیمی نسخهٔ پشتیبان تهیه شد و نسخهٔ قدیمی نیز نگه داشته شده است.", true)
	} else if layout == layoutUpgrade {
		notify(silent, "ارتقای کامل شد",
			"برنامه به نسخهٔ "+AppVersion+" ارتقا یافت.\n"+
				"داده‌های شما (محصولات، عکس‌ها، تنظیمات) کاملاً دست‌نخورده باقی مانده است.", true)
	} else {
		notify(silent, "نصب کامل شد",
			"لیست قیمت‌ساز نسخهٔ "+AppVersion+" نصب شد.\n"+
				"محل نصب: "+root+"\n"+
				"محل داده‌ها: "+canonical+"\n"+
				"میان‌بر دسکتاپ ساخته شد — همین حالا اجرا می‌شود.", true)
	}

	/* ۱۳) اجرای برنامه بعد از نصب (مگر silent) — با مسیر Data صریح */
	if !silent {
		if err := launchApp(); err != nil {
			logf("هشدار: اجرای خودکار برنامه ناموفق: %v", err)
		}
	}
	return 0
}

/* توقف تمیز موتور نصب‌شده — روی هر دو مسیر ممکنِ Data (بخش ۲.۲) */
func stopRunningEngineAll() error {
	legacy, err1 := legacyDataDir()
	canonical, err2 := dataRoot()
	if err1 != nil || err2 != nil {
		return fmt.Errorf("تعیین مسیرهای Data ناموفق")
	}
	var lastErr error
	for _, p := range []string{legacy, canonical} {
		if err := requestEngineStop(p); err != nil {
			lastErr = err /* موتور روی این مسیر در حال اجرا نیست — عادی است */
			continue
		}
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if !engineAlive(p) {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
		if engineAlive(p) {
			/* آخرین راه: پایان اجباری همان PID از فایل قفل (نه تصویر نام — نسخه‌های دیگر آسیب نمی‌بینند) */
			if err := killEngineFromLock(p); err != nil {
				lastErr = err
			} else {
				logf("موتور در مهلت مقرر خاموش نشد — پایان اجباری PID از قفل (%s)", p)
			}
		}
	}
	return lastErr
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
