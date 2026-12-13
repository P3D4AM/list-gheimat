// uninstall.go — حذف برنامه؛ «حفظ پیش‌فرض Data» + حذف کامل به‌عنوان گزینهٔ جدا (بخش ۲.۵)
//
// تفاوت با v1.5.0: Data واقعی نسخهٔ v1.5.0 داخل پوشهٔ برنامه بود و حذف عادی
// (RemoveAll(appDir)) آن را هم پاک می‌کرد؛ حالا پیش از حذف پوشهٔ برنامه:
//   - اگر Data داخلی واقعی باشد و مسیر مرجع خالی: نجات و انتقال به مسیر مرجع؛
//   - اگر هر دو واقعی باشند: توقف کامل و گزارش (هیچ حذفی انجام نمی‌شود).
package main

import (
        "fmt"
        "io/fs"
        "os"
        "path/filepath"
        "strings"
)

func runUninstall(purge, yes, silent bool) int {
        root, err := installRoot()
        if err != nil {
                return 3
        }
        app, _ := appDir()
        canonical, _ := dataRoot()
        legacy, _ := legacyDataDir()
        logf("== حذف List Gheimat از %s (purge=%v)", root, purge)

        if purge && !yes {
                msg := "برای حذف کامل داده‌ها باید تأیید صریح بدهید:\n" +
                        "Uninstall.exe /uninstall --purge-data --yes"
                logf("رد شد: حذف داده بدون تأیید")
                notify(silent, "تأیید لازم است", msg, false)
                return 1
        }

        if err := stopRunningEngineAll(); err != nil {
                logf("هشدار: توقف موتور: %v", err)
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

        /* ۱) فایل‌های برنامه (بدون Data) — (مأموریت ۱۰.۷) شکست حذف دیگر
           «موفقیت» گزارش نمی‌شود؛ فایل‌های باقی‌مانده فهرست می‌شوند. */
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
                                "Uninstall.exe /uninstall", false)
                return 1
        }

        /* ۲) میان‌برها + رجیستری + اجرای خودکار */
        removeShortcuts(root)
        if err := deleteUninstallEntry(); err != nil {
                logf("هشدار: حذف رجیستری: %v", err)
        }
        if err := deleteAutostartRun(); err != nil {
                logf("هشدار: حذف اجرای خودکار از رجیستری: %v", err)
        }

        /* ۳) داده‌ها: پیش‌فرض حفظ می‌شوند */
        if purge {
                summary := dataSummary(canonical, legacy)
                reportPath := filepath.Join(root, "UNINSTALL-DATA-SUMMARY.txt")
                _ = os.WriteFile(reportPath, []byte(summary), 0o644)
                logf("خلاصهٔ داده‌های حذف‌شونده: %s", oneLine(summary))
                notify(silent, "حذف کامل انجام شد",
                        "برنامه و همهٔ داده‌های آن کاملاً حذف شد.\n\n"+
                                "خلاصهٔ محتوای حذف‌شده:\n"+summary+"\n"+
                                "گزارش کامل: "+reportPath, true)
                if err := os.RemoveAll(root); err != nil {
                        notify(silent, "خطا", "حذف کامل ناموفق:\n"+err.Error(), false)
                        return 1
                }
                deleteSelfLater(root)
                return 0
        }

        /* Uninstall.exe در حال اجراست و همین حالا حذف‌شدنی نیست → بعد از خروج */
        deleteSelfLater(root)

        remaining := ""
        if st, err := os.Stat(root); err == nil && st.IsDir() {
                if entries, err2 := os.ReadDir(root); err2 == nil {
                        names := []string{}
                        for _, e := range entries {
                                names = append(names, e.Name())
                        }
                        if len(names) > 0 {
                                remaining = strings.Join(names, "، ")
                        }
                }
        }
        dataKept := canonical
        if looksLikeData(legacy) && !looksLikeData(canonical) {
                dataKept = legacy
        }
        logf("حذف برنامه انجام شد؛ Data حفظ شد (باقی‌مانده: %s)", remaining)
        notify(silent, "حذف برنامه انجام شد",
                "برنامه حذف شد؛ اما داده‌های شما مطابق سیاست حفظ‌شده است:\n"+
                        dataKept+"\n"+
                        "اگر دیگر به داده‌ها نیاز ندارید، همان پوشه را دستی حذف کنید یا اجرا کنید:\n"+
                        "Uninstall.exe /uninstall --purge-data --yes", true)
        return 0
}

/* خلاصهٔ محتوای داده‌ها — برای تصمیم آگاهانهٔ کاربر پیش از حذف کامل */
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

var _ = fmt.Sprintf
