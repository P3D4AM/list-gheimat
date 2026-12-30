// importdata.go — درون‌ریزی امنِ دادهٔ نصب قبلی (Portable/نسخهٔ قدیمی) — ۳.۰
//
// رابطهٔ CLI:  VISTORA.exe --import-data "C:\Tools\Portable\Data"
//
// الگوی installer-grade (مطابق installer/datamigrate.go؛ مأموریت ۳.۰ فاز ۸):
//   ۱) مقصد باید خالی از دیتابیس باشد (ادغام/بازنویسی بی‌اجازه ممنوع)؛
//   ۲) اسنپ‌شات هش‌درخت مبدأ پیش از کپی (شکست = توقف)؛
//   ۳) کپی فایل‌به‌فایل با تأیید SHA-256 پس از هر فایل؛
//   ۴) پس از کپی: بازخوانی هش همهٔ فایل‌های مقصد و تطبیق با اسنپ‌شات؛
//   ۵) صحت‌سنجی دیتابیس مقصد با PRAGMA quick_check/integrity_check؛
//   ۶) گزارش کامل در Data/IMPORT-RESULT.txt (تعداد فایل، حجم، هش کل، نتیجه)؛
//   ۷) نشانگر idempotency: پس از موفقیت، اجرای دوم «قبلاً انجام شده» می‌دهد؛
//   ۸) Retry امن: شکست در هر مرحله → پاک‌سازی جزئیِ مقصد → اجرای دوباره ممکن است.
//
// منبع هرگز حذف یا تغییر نمی‌کند (ممکن است دادهٔ مهاجرت مجدد باشد).
package main

import (
        "crypto/sha256"
        "encoding/hex"
        "fmt"
        "io"
        "io/fs"
        "log"
        "os"
        "path/filepath"
        "sort"
        "strings"
        "time"
)

/* فایل‌ها/پوشه‌های زمان‌اجرا که معنی انتقالی ندارند */
var importSkip = map[string]bool{
        "logs":               true,
        LockName:             true,
        "data.guard.lock":    true,
	".restore-ops":       true,
	"engine.guard":       true,
        "STARTUP-ERROR.txt":  true,
        "RESTORE-RESULT.txt": true,
        "IMPORT-RESULT.txt":   true,
        "import-done.marker": true,
}

func looksLikeDataDir(p string) bool {
        if st, err := os.Stat(filepath.Join(p, "database")); err != nil || !st.IsDir() {
                return false
        }
        _, err := os.Stat(filepath.Join(p, "database", "list-gheimat.db"))
        return err == nil
}

/* fileHash — SHA-256 جریانی (بدون بارگذاری کامل در RAM) */
func fileHash(p string) (string, int64, error) {
        f, err := os.Open(p)
        if err != nil {
                return "", 0, err
        }
        defer f.Close()
        h := sha256.New()
        n, err := io.Copy(h, f)
        if err != nil {
                return "", 0, err
        }
        return hex.EncodeToString(h.Sum(nil)), n, nil
}

/* importSnapshot — نقشهٔ مسیر→(هش،حجم) از هر فایل‌های قابل‌انتقال مبدأ */
func importSnapshot(src string) (map[string][2]interface{}, error) {
        snap := map[string][2]interface{}{}
        err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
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
                if d.IsDir() {
                        return nil
                }
                sum, size, herr := fileHash(path)
                if herr != nil {
                        return fmt.Errorf("هش %s: %w", rel, herr)
                }
                snap[filepath.ToSlash(rel)] = [2]interface{}{sum, size}
                return nil
        })
        return snap, err
}

func importDataFolder(dstRoot, srcPath string, lg *log.Logger) error {
        started := time.Now()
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

        /* ۷) idempotency — اجرای موفق قبلی؟ */
        doneMarker := filepath.Join(dstRoot, "import-done.marker")
        if b, err := os.ReadFile(doneMarker); err == nil {
                return fmt.Errorf("درون‌ریزی از قبل با موفقیت انجام شده است (نشانگر: %s).\n"+
                        "برای درون‌ریزی مجدد، ابتدا Data را خالی کنید یا از بازیابی پشتیبان استفاده کنید.", strings.TrimSpace(string(b)))
        }

        /* مقصد باید خالی از دیتابیس باشد — ادغام/بازنویسی بی‌اجازه ممنوع */
        if _, err := os.Stat(filepath.Join(dstRoot, "database", "list-gheimat.db")); err == nil {
                return fmt.Errorf("مقصد از قبل داده دارد؛ درون‌ریزی فقط روی Data تازه انجام می‌شود (پیشنهاد: از بازیابی پشتیبان ZIP استفاده کنید)")
        }

        /* فایل‌های جزئی از تلاش قبلی؟ پاک‌سازی برای Retry امن */
        partialDir := filepath.Join(dstRoot, ".import-staging")
        _ = os.RemoveAll(partialDir)

        writeResult := func(ok bool, detail string) {
                report := fmt.Sprintf("VISTORA Engine %s — درون‌ریزی داده\nمبدأ: %s\nمقصد: %s\nزمان: %s\nنتیجه: %s\n%s\n",
                        EngineVersion, src, dstRoot, started.Format(time.RFC3339),
                        map[bool]string{true: "موفق", false: "ناموفق"}[ok], detail)
                _ = os.WriteFile(filepath.Join(dstRoot, "IMPORT-RESULT.txt"), []byte(report), 0o644)
        }

        /* ۲) اسنپ‌شات هش‌درخت مبدأ — شکست = توقف (بدون اسنپ‌شات، تأیید انتقال ممکن نیست) */
        snap, err := importSnapshot(src)
        if err != nil {
                writeResult(false, "خطای اسنپ‌شات مبدأ: "+err.Error())
                return fmt.Errorf("اسنپ‌شات مبدأ ناموفق: %w", err)
        }
        if len(snap) == 0 {
                writeResult(false, "هیچ فایل قابل‌انتقالی در مبدأ نیست")
                return fmt.Errorf("مبدأ هیچ فایل قابل‌انتقالی ندارد: %s", src)
        }

        /* ۳) کپی به staging با تأیید هش هر فایل */
        stageDir := partialDir
        copied := 0
        var totalBytes int64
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
                dst := filepath.Join(stageDir, rel)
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
                if _, err = io.Copy(out, in); err != nil {
                        in.Close()
                        out.Close()
                        return err
                }
                in.Close()
                out.Close()
                /* تأیید هش همان فایل */
                want := snap[filepath.ToSlash(rel)]
                got, _, herr := fileHash(dst)
                if herr != nil {
                        return herr
                }
                if fmt.Sprint(want[0]) != got {
                        return fmt.Errorf("عدم تطابق هش پس از کپی: %s", rel)
                }
                copied++
                totalBytes += toInt64(want[1])
                return nil
        })
        if err != nil {
                _ = os.RemoveAll(stageDir)
                writeResult(false, fmt.Sprintf("خطای کپی (پس از %d فایل): %v", copied, err))
                return fmt.Errorf("کپی ناموفق (پیش از خطا %d فایل کپی شده بود؛ staging پاک شد؛ دوباره اجرا کنید): %w", copied, err)
        }

        /* ۵) صحت‌سنجی دیتابیس کپی‌شده پیش از تعویض */
        stageDB := filepath.Join(stageDir, "database", "list-gheimat.db")
        if verr := verifySQLite(stageDB); verr != nil {
                _ = os.RemoveAll(stageDir)
                writeResult(false, "صحت‌سنجی دیتابیس ناموفق: "+verr.Error())
                return fmt.Errorf("دیتابیس مبدأ سالم نیست؛ درون‌ریزی متوقف شد: %w", verr)
        }

        /* ۴) بازخوانی هش کل staging و تطبیق با اسنپ‌شات (بار دوم، مستقل از کپی) */
        if len(snap) != copied {
                _ = os.RemoveAll(stageDir)
                writeResult(false, fmt.Sprintf("شمار فایل مطابق نیست: انتظار %d، کپی %d", len(snap), copied))
                return fmt.Errorf("شمار فایل منتقل‌شده (%d) با اسنپ‌شات (%d) مطابق نیست", copied, len(snap))
        }
        for rel, want := range snap {
                got, _, herr := fileHash(filepath.Join(stageDir, filepath.FromSlash(rel)))
                if herr != nil || fmt.Sprint(want[0]) != got {
                        _ = os.RemoveAll(stageDir)
                        writeResult(false, "تطبیق نهایی هش ناموفق: "+rel)
                        return fmt.Errorf("تطبیق نهایی هش ناموفق: %s", rel)
                }
        }

        /* تعویض اتمیک: staging → مقصد (فایل‌به‌فایل؛ مقصد هنوز دیتابیس ندارد) */
        err = filepath.WalkDir(stageDir, func(path string, d fs.DirEntry, err error) error {
                if err != nil {
                        return err
                }
                rel, rerr := filepath.Rel(stageDir, path)
                if rerr != nil || rel == "." {
                        return rerr
                }
                dst := filepath.Join(dstRoot, rel)
                if d.IsDir() {
                        return os.MkdirAll(dst, 0o755)
                }
                if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
                        return err
                }
                return os.Rename(path, dst)
        })
        if err != nil {
                _ = os.RemoveAll(stageDir)
                writeResult(false, "نهایی‌سازی ناموفق: "+err.Error())
                return fmt.Errorf("نهایی‌سازی درون‌ریزی ناموفق: %w", err)
        }
        _ = os.RemoveAll(stageDir)

        /* جمع‌بندی هش کل (هشِ مرتبِ هش‌ها) برای گزارش */
        keys := make([]string, 0, len(snap))
        for k := range snap {
                keys = append(keys, k)
        }
        sort.Strings(keys)
        treeHash := sha256.New()
        for _, k := range keys {
                treeHash.Write([]byte(k))
                treeHash.Write([]byte(fmt.Sprint(snap[k][0])))
        }
        treeHashHex := hex.EncodeToString(treeHash.Sum(nil))

        /* ۶) گزارش */
        detail := fmt.Sprintf("فایل‌ها: %d — حجم: %d بایت — هش کل: %s — مبدأ دست‌نخورده ماند", copied, totalBytes, treeHashHex)
        writeResult(true, detail)
        if err := os.WriteFile(doneMarker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"+src+"\n"+treeHashHex+"\n"), 0o600); err != nil {
                if lg != nil {
                        lg.Printf("هشدار: نوشتن نشانگر درون‌ریزی ناموفق: %v", err)
                }
        }
        if lg != nil {
                lg.Printf("درون‌ریزی امن از %s → %s: %d فایل، %d بایت (هش کل: %s)", src, dstRoot, copied, totalBytes, treeHashHex)
        }
        fmt.Printf("درون‌ریزی کامل و تأییدشده انجام شد: %d فایل از %s\nگزارش کامل: Data/IMPORT-RESULT.txt\n", copied, src)
        return nil
}

func toInt64(v interface{}) int64 {
        switch n := v.(type) {
        case int64:
                return n
        case int:
                return int64(n)
        default:
                return 0
        }
}

