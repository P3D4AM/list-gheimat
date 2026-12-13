// importdata.go — واردکردن دادهٔ نسخهٔ Portable به نسخهٔ نصب‌شده (بخش ۳ مأموریت)
//
// رابطهٔ CLI:  ListGheimat.exe --import-data "C:\Tools\ListGheimat\Data"
//
// قواعد (مطابق بخش ۳):
//   - فقط داخل Data «خالی» (بدون دیتابیس) وارد می‌شود → هرگز بدون اجازه چیزی
//     بازنویسی/ادغام نمی‌شود (idempotent: اجرای دوم خطای «قبلاً داده دارد» می‌دهد).
//   - فایل‌های زمان‌اجرا (لاگ/قفل/خطای راه‌اندازی) کپی نمی‌شوند.
//   - نتیجه در لاگ و stdout ثبت می‌شود.
package main

import (
        "fmt"
        "io"
        "io/fs"
        "log"
        "os"
        "path/filepath"
        "strings"
)

/* فایل‌ها/پوشه‌های زمان‌اجرا که معنی انتقالی ندارند */
var importSkip = map[string]bool{
        "logs":               true,
        LockName:             true,
        "engine.guard":       true,
        "STARTUP-ERROR.txt":  true,
        "RESTORE-RESULT.txt": true,
}

func looksLikeDataDir(p string) bool {
        if st, err := os.Stat(filepath.Join(p, "database")); err != nil || !st.IsDir() {
                return false
        }
        _, err := os.Stat(filepath.Join(p, "database", "list-gheimat.db"))
        return err == nil
}

func importDataFolder(dstRoot, srcPath string, lg *log.Logger) error {
        src, err := filepath.Abs(srcPath)
        if err != nil {
                return fmt.Errorf("مسیر مبدأ نامعتبر: %w", err)
        }
        st, err := os.Stat(src)
        if err != nil {
                return fmt.Errorf("پوشهٔ مبدأ پیدا نشد: %w", err)
        }
        if !st.IsDir() {
                return fmt.Errorf("مسیر مبدأ پوشه نیست: %s", src)
        }
        /* اگر کاربر پوشهٔ برنامه را داده، خودش وارد زیرپوشهٔ Data می‌شویم */
        if !looksLikeDataDir(src) {
                if looksLikeDataDir(filepath.Join(src, "Data")) {
                        src = filepath.Join(src, "Data")
                } else {
                        return fmt.Errorf("این مسیر شبیه پوشهٔ Data نیست (database/list-gheimat.db یافت نشد): %s", src)
                }
        }
        /* مقصد باید خالی از دیتابیس باشد — ادغام/بازنویسی بی‌اجازه ممنوع */
        if _, err := os.Stat(filepath.Join(dstRoot, "database", "list-gheimat.db")); err == nil {
                return fmt.Errorf("مقصد از قبل داده دارد؛ واردکردن فقط روی Data تازه انجام می‌شود (پیشنهاد: از پشتیبان ZIP بازیابی کنید)")
        }

        copied := 0
        bytes := int64(0)
        err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
                if err != nil {
                        return err
                }
                rel, rerr := filepath.Rel(src, path)
                if rerr != nil {
                        return rerr
                }
                if rel == "." {
                        return nil
                }
                top := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
                if importSkip[top] {
                        if d.IsDir() {
                                return fs.SkipDir
                        }
                        return nil
                }
                dst := filepath.Join(dstRoot, rel)
                if d.IsDir() {
                        return os.MkdirAll(dst, 0o755)
                }
                if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
                        return err
                }
                in, err := os.Open(path)
                if err != nil {
                        return err
                }
                out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
                if err != nil {
                        in.Close()
                        return err
                }
                n, err := io.Copy(out, in)
                in.Close()
                out.Close()
                if err != nil {
                        return err
                }
                copied++
                bytes += n
                return nil
        })
        if err != nil {
                return fmt.Errorf("کپی ناموفق (پیش از خطا %d فایل کپی شده بود): %w", copied, err)
        }
        if lg != nil {
                lg.Printf("واردکردن داده از %s → %s: %d فایل، %d بایت", src, dstRoot, copied, bytes)
        }
        fmt.Printf("واردکردن کامل شد: %d فایل از %s\nاکنون برنامه را باز کنید؛ داده‌ها همان‌جا در دسترس‌اند.\n", copied, src)
        return nil
}
