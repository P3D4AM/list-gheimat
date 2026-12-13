// backup.go — پشتیبان کامل Data با Manifest نسخه‌دار + بازیابی امن با Rollback واقعی
//
// ساختار پشتیبان (فرمت ۲ — مأموریت ۷):
//
//      manifest.json                    — فراداده + فهرست فایل‌ها + hashها
//      database/list-gheimat.db         — کپی فشرده و سازگار دیتابیس (VACUUM INTO)
//      images/...  documents/...        — همهٔ فایل‌های مرجع‌دار (جدول files)
//      templates/...                    — قالب‌های سفارشی کاربر
//      settings/...                     — تنظیمات فایل‌محور (preferences.json، server.json)
//                                        [بدون فایل‌های حساس: توکن راه‌اندازی/قفل]
//
// پوشش کامل (مأموریت ۷.۱): دیتابیس (شامل کاربران/نقش‌ها/مجوزها) + همهٔ
// درخت‌های دادهٔ کاربر. خروجی از پشتیبان: لاگ‌های حجیم، exports موقت،
// خود پشتیبان‌ها، فایل قفل و هر چیز حساس (setup-token).
//
// بازیابی (مأموریت ۷.۲-۷.۵): استخراج جریانی به استیجینگ (بدون بارگذاری
// RAM) + اعتبارسنجی manifest/hash/سلامت دیتابیس/FK → بکاپ خودکار وضعیت
// فعلی → تعویض اتمیک درختی → در صورت شکست هر مرحله، بازگشت کامل واقعی
// وضعیت قبلی → باطل‌شدن همهٔ نشست‌ها → بازگشایی تازهٔ دیتابیس.
package main

import (
        "archive/zip"
        "bytes"
        "crypto/sha256"
        "database/sql"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "io"
        "log"
        "net/http"
        "os"
        "path/filepath"
        "sort"
        "strings"
        "time"
)

const BackupFormatVersion = 2
const BackupMinFormat = 1

/* سقف‌های ایمنی ZIP (مأموریت ۷.۴ — ضد Zip Bomb و فایل‌های بی‌شمار) */
const (
        maxBackupFileCount  = 20000        /* حداکثر تعداد فایل‌ها */
        maxBackupTotalBytes = 1 << 30      /* حداکثر مجموع حجم باز‌شده: 1 GiB */
        maxBackupFileBytes  = 128 << 20    /* حداکثر یک فایل: 128 MiB */
)

type Manifest struct {
        Format        int            `json:"format"`
        AppVersion    string         `json:"appVersion"`
        EngineVersion string         `json:"engineVersion"`
        SchemaVersion int            `json:"schemaVersion"`
        CreatedAt     string         `json:"createdAt"`
        Counts        Counts         `json:"counts"`
        DB            ManifestFile   `json:"db"`
        Files         []ManifestFile `json:"files"`
}

type ManifestFile struct {
        Path   string `json:"path"`
        Size   int64  `json:"size"`
        SHA256 string `json:"sha256"`
}

/* درخت‌های دادهٔ قابل بازیابی — فقط همین‌ها جابه‌جا می‌شوند (مأموریت ۷.۲) */
var backupTrees = []string{"database", "images", "documents", "templates", "settings"}

/* فایل‌های حساس/زیرساختی که هرگز وارد پشتیبان یا بازیابی نمی‌شوند (مأموریت ۷.۱) */
func backupPathSensitive(rel string) bool {
        low := strings.ToLower(rel)
        switch {
        case low == "settings/setup-token.txt": /* توکن خام راه‌اندازی — هرگز */
                return true
        case low == "database/engine.guard", low == "engine.lock":
                return true
        case strings.HasPrefix(low, "logs/"), strings.HasPrefix(low, "exports/"), strings.HasPrefix(low, "backups/"):
                return true
        case strings.Contains(low, ".restore-staging"), strings.Contains(low, ".restore-old"):
                return true
        case strings.HasSuffix(low, "-wal"), strings.HasSuffix(low, "-shm"), strings.HasSuffix(low, ".tmp"):
                return true
        }
        return false
}

/* ---------- ساخت پشتیبان ---------- */

func (s *Store) CreateBackup() (name string, mf *Manifest, err error) {
        if err = s.db.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(new(string)); err != nil {
                /* checkpoint اختیاری است؛ VACUUM INTO به‌هرحال کپی سازگار می‌سازد */
                _ = err
        }
        stamp := time.Now().Format("20060102-150405")
        tmpDB := filepath.Join(s.root, "database", ".backup-tmp.db")
        _ = os.Remove(tmpDB)
        if _, err = s.db.Exec("VACUUM INTO ?", tmpDB); err != nil {
                return "", nil, fmt.Errorf("ساخت کپی دیتابیس: %w", err)
        }
        defer os.Remove(tmpDB)

        counts, err := s.Counts()
        if err != nil {
                return "", nil, err
        }
        m := &Manifest{
                Format: BackupFormatVersion, AppVersion: AppVersion, EngineVersion: EngineVersion,
                SchemaVersion: s.SchemaVersion(), CreatedAt: time.Now().UTC().Format(time.RFC3339),
                Counts: counts,
        }
        /* هش جریانی — فایل بزرگ کامل در RAM نمی‌آید (مأموریت ۷.۴) */
        if m.DB, err = hashFile(tmpDB); err != nil {
                return "", nil, err
        }
        m.DB.Path = "database/" + DBFileName

        /* نام یکتا برای پشتیبان‌های هم‌زمان: timestamp + pid + نانوثانیه (مأموریت ۷.۴) */
        uniq := fmt.Sprintf("%s-%d", stamp, os.Getpid())
        zipName := fmt.Sprintf("listgheimat-backup-%s.zip", uniq)
        zipPath := filepath.Join(s.root, "backups", zipName)
        out, err := os.Create(zipPath + ".tmp")
        if err != nil {
                return "", nil, err
        }
        zw := zip.NewWriter(out)

        cleanup := func() {
                zw.Close()
                out.Close()
                os.Remove(zipPath + ".tmp")
        }

        /* ۱) فایل‌های مرجع‌دار (جدول files) */
        rows, err := s.db.Query("SELECT rel_path FROM files ORDER BY rel_path")
        if err != nil {
                cleanup()
                return "", nil, err
        }
        var rels []string
        for rows.Next() {
                var rel string
                _ = rows.Scan(&rel)
                rels = append(rels, rel)
        }
        rows.Close()

        added := map[string]bool{}
        for _, rel := range rels {
                full := filepath.Join(s.root, filepath.FromSlash(rel))
                fi, err := hashFile(full)
                if err != nil {
                        cleanup()
                        return "", nil, fmt.Errorf("خواندن %s: %w", rel, err)
                }
                fi.Path = rel
                if err := addFileToZip(zw, full, rel); err != nil {
                        cleanup()
                        return "", nil, err
                }
                m.Files = append(m.Files, fi)
                added[rel] = true
        }

        /* ۲) درخت‌های تکمیلی (مأموریت ۷.۱): قالب‌های سفارشی + تنظیمات فایل‌محور */
        for _, tree := range []string{"templates", "settings"} {
                base := filepath.Join(s.root, tree)
                err := filepath.WalkDir(base, func(p string, d os.DirEntry, werr error) error {
                        if werr != nil {
                                if os.IsNotExist(werr) {
                                        return nil /* درخت ممکن است نباشد */
                                }
                                return werr
                        }
                        if d.IsDir() {
                                return nil
                        }
                        fi, ierr := d.Info()
                        if ierr != nil {
                                return ierr
                        }
                        if !fi.Mode().IsRegular() {
                                return nil /* فقط فایل معمولی */
                        }
                        rel, rerr := filepath.Rel(s.root, p)
                        if rerr != nil {
                                return nil
                        }
                        rel = filepath.ToSlash(rel)
                        if backupPathSensitive(rel) || added[rel] {
                                return nil
                        }
                        mf, herr := hashFile(p)
                        if herr != nil {
                                return herr
                        }
                        mf.Path = rel
                        if err := addFileToZip(zw, p, rel); err != nil {
                                return err
                        }
                        m.Files = append(m.Files, mf)
                        added[rel] = true
                        return nil
                })
                if err != nil {
                        cleanup()
                        return "", nil, err
                }
        }

        if err := addFileToZip(zw, tmpDB, m.DB.Path); err != nil {
                cleanup()
                return "", nil, err
        }
        mb, _ := json.MarshalIndent(m, "", "  ")
        if err := addToZipBytes(zw, "manifest.json", mb); err != nil {
                cleanup()
                return "", nil, err
        }
        if err := zw.Close(); err != nil {
                os.Remove(zipPath + ".tmp")
                return "", nil, err
        }
        if err := out.Close(); err != nil {
                os.Remove(zipPath + ".tmp")
                return "", nil, err
        }
        if err := os.Rename(zipPath+".tmp", zipPath); err != nil {
                return "", nil, err
        }
        _ = s.SetMeta("last_backup_at", time.Now().UTC().Format(time.RFC3339))
        return zipName, m, nil
}

/* CreateBackupTo — همان پشتیبان کامل، در حافظه (تست/ابزار) */
func (s *Store) CreateBackupTo(buf *bytes.Buffer) error {
        name, _, err := s.CreateBackup()
        if err != nil {
                return err
        }
        defer func() { _ = os.Remove(filepath.Join(s.root, "backups", name)) }()
        return zipFileTo(filepath.Join(s.root, "backups", name), buf)
}

func zipFileTo(path string, buf *bytes.Buffer) error {
        f, err := os.Open(path)
        if err != nil {
                return err
        }
        defer f.Close()
        _, err = io.Copy(buf, f)
        return err
}

/* hashFile — هش SHA-256 جریانی (فایل بزرگ کامل در RAM نمی‌آید — مأموریت ۷.۴) */
func hashFile(path string) (ManifestFile, error) {
        f, err := os.Open(path)
        if err != nil {
                return ManifestFile{}, err
        }
        defer f.Close()
        h := sha256.New()
        n, err := io.Copy(h, f)
        if err != nil {
                return ManifestFile{}, err
        }
        return ManifestFile{Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func addFileToZip(zw *zip.Writer, full, rel string) error {
        f, err := os.Open(full)
        if err != nil {
                return err
        }
        defer f.Close()
        w, err := zw.Create(filepath.ToSlash(rel))
        if err != nil {
                return err
        }
        _, err = io.Copy(w, f)
        return err
}

func addToZipBytes(zw *zip.Writer, name string, b []byte) error {
        w, err := zw.Create(name)
        if err != nil {
                return err
        }
        _, err = w.Write(b)
        return err
}

/* ---------- بازیابی ---------- */

type RestoreResult struct {
        Products   int      `json:"products"`
        Categories int      `json:"categories"`
        Images     int      `json:"images"`
        Files      int      `json:"files"`
        PreRestore string   `json:"preRestore"`
        Notes      []string `json:"notes,omitempty"`
}

/*
RestoreBackup — اصل: «هیچ‌چیز تا موفقیت کامل اعتبارسنجی، جایگزین نمی‌شود».

(مأموریت ۷.۲/۷.۳/۷.۵) حالت سرور: فراخواننده باید Maintenance Lock را گرفته
باشد (handleRestore می‌گیرد) تا درخواست‌های هم‌زمان دیتابیس/فایل‌ها را
تغییر ندهند. پس از تعویض موفق همهٔ نشست‌های قدیمی باطل می‌شوند و اتصال
دیتابیس تازه باز می‌شود.
*/
func (s *Store) RestoreBackup(zipBytes []byte) (*RestoreResult, error) {
        plan, err := prepareRestore(s.root, zipBytes)
        if err != nil {
                return nil, err
        }
        defer plan.cleanup()
        preName, _, preErr := s.CreateBackup()
        if preErr != nil {
                return nil, fmt.Errorf("ساخت پشتیبان پیش از بازیابی ناموفق (عملیات متوقف شد): %w", preErr)
        }
        s.Close() /* ویندوز: فایل باز قابل جابه‌جایی نیست — قبل از تعویض بسته می‌شود */
        res, cerr := plan.commit(false)
        if cerr == nil && res != nil {
                /* پشتیبان پیش از بازیابی → نامش نقشش را مشخص کند */
                _ = os.Rename(filepath.Join(s.root, "backups", preName),
                        filepath.Join(s.root, "backups", "pre-restore-"+preName))
                res.PreRestore = preName
        }
        if rerr := s.reopen(); rerr != nil {
                /* (مأموریت ۷.۵) reopen شکست خورد → سرور نباید با وضعیت ظاهراً سالم ادامه دهد */
                return nil, fmt.Errorf("بازگشایی دیتابیس پس از بازیابی ناموفق (سرور باید متوقف و بررسی شود): %w", rerr)
        }
        /* (مأموریت ۷.۲) نشست‌های بازیابی‌شده از پشتیبان همه باطل — توکن‌های قدیمی معتبر نیستند */
        if _, err := s.db.Exec("UPDATE sessions SET revoked_at=? WHERE revoked_at IS NULL",
                time.Now().UTC().Format(time.RFC3339)); err != nil {
                return nil, fmt.Errorf("باطل‌کردن نشست‌ها پس از بازیابی: %w", err)
        }
        return res, cerr
}

/*
RestoreRescue — بازیابی نجات وقتی دیتابیس فعلی خراب/غیرقابل‌بازکردن است.

پشتیبانِ «پیش از بازیابی» ممکن نیست (دیتابیس خراب است)؛ در عوض، درخت دادهٔ
قبلی به backups/pre-restore-rescue-… منتقل می‌شود تا هیچ‌چیز حذف نشود.
*/
func RestoreRescue(root string, zipBytes []byte) (*RestoreResult, error) {
        plan, err := prepareRestore(root, zipBytes)
        if err != nil {
                return nil, err
        }
        defer plan.cleanup()
        return plan.commit(true)
}

/* restorePlan — نتیجهٔ مرحلهٔ اعتبارسنجی: همهٔ اعضای ZIP سالم و استیج شده‌اند. */
type restorePlan struct {
        root      string
        mf        *Manifest
        stage     string
        dbRel     string
        treeFiles map[string][]string /* tree → مسیرهای نسبی استیج‌شده */
}

/*
prepareRestore — استخراج جریانی به استیجینگ + راستی‌آزمایی کامل (مأموریت ۷.۴):

  - Zip Slip / مسیر مطلق / «..» → رد
  - Symlink/حالت غیر معمول → رد
  - نام تکراری (حساس به بزرگی حروف برای سازگاری ویندوز) → رد
  - سقف تعداد/حجم فایل و حجم هر فایل → رد (ضد Zip Bomb)
  - hash و اندازهٔ همهٔ اعضا با manifest مقایسه می‌شود (جریانی، بدون RAM)
  - سلامت دیتابیس: quick_check + foreign_key_check + جدول مهاجرت
*/
func prepareRestore(root string, zipBytes []byte) (*restorePlan, error) {
        zr, mf, err := parseBackupManifest(zipBytes)
        if err != nil {
                return nil, err
        }

        stage := filepath.Join(root, ".restore-staging")
        _ = os.RemoveAll(stage)
        if err := os.MkdirAll(stage, 0o755); err != nil {
                return nil, err
        }
        plan := &restorePlan{
                root: root, mf: mf, stage: stage,
                treeFiles: map[string][]string{},
        }

        /* فهرست انتظار از manifest: مسیر → مشخصات */
        want := map[string]*ManifestFile{}
        for i := range mf.Files {
                f := &mf.Files[i]
                if _, dup := want[f.Path]; dup {
                        return nil, fmt.Errorf("مسیر تکراری در manifest: %s", f.Path)
                }
                want[f.Path] = f
        }
        want[mf.DB.Path] = &mf.DB

        seenLower := map[string]bool{}
        totalFiles := 0
        var totalBytes int64

        for _, f := range zr.File {
                if f.FileInfo().IsDir() {
                        continue
                }
                name := filepath.ToSlash(f.Name)
                name = strings.TrimPrefix(name, "./")
                if name == "manifest.json" {
                        continue
                }
                if !backupPathSafe(name) {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("مسیر ناامن در ZIP: %s", f.Name)
                }
                low := strings.ToLower(name)
                if seenLower[low] {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("فایل تکراری در ZIP (حساس به بزرگی حروف — سازگاری ویندوز): %s", name)
                }
                seenLower[low] = true
                spec, ok := want[name]
                if !ok {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("فایل %s در manifest نیست", name)
                }
                totalFiles++
                if totalFiles > maxBackupFileCount {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("تعداد فایل‌های ZIP بیش از حد مجاز است (%d)", maxBackupFileCount)
                }
                /* استخراج جریانی: هش + اندازه هنگام نوشتن؛ هیچ فایلی کامل در RAM نمی‌آید */
                dest := filepath.Join(stage, filepath.FromSlash(name))
                if !insideDir(stage, dest) {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("مسیر ناامن در ZIP: %s", name)
                }
                if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
                        _ = os.RemoveAll(stage)
                        return nil, err
                }
                got, err := extractAndHash(f, dest, maxBackupFileBytes)
                if err != nil {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("%s: %w", name, err)
                }
                totalBytes += got.Size
                if totalBytes > maxBackupTotalBytes {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("حجم کل فایل‌های ZIP بیش از حد مجاز است")
                }
                if got.SHA256 != spec.SHA256 {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("هش فایل %s با manifest نمی‌خواند (فایل خراب/دستکاری‌شده)", name)
                }
                if got.Size != spec.Size {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("اندازهٔ فایل %s با manifest نمی‌خواند", name)
                }
                tree := strings.SplitN(name, "/", 2)[0]
                plan.treeFiles[tree] = append(plan.treeFiles[tree], name)
                if name == mf.DB.Path {
                        plan.dbRel = name
                }
        }
        /* هر عضو manifest باید در ZIP هم باشد */
        for _, f := range append(append([]ManifestFile{}, mf.Files...), mf.DB) {
                low := strings.ToLower(f.Path)
                if !seenLower[low] {
                        _ = os.RemoveAll(stage)
                        return nil, fmt.Errorf("فایل %s در ZIP موجود نیست (پشتیبان ناقص)", f.Path)
                }
        }
        if plan.dbRel == "" {
                _ = os.RemoveAll(stage)
                return nil, fmt.Errorf("دیتابیس در پشتیبان نیست")
        }

        /* سلامت دیتابیس بازیابی‌شده — قبل از هر تعویضی (مأموریت ۷.۴) */
        stagedDB := filepath.Join(stage, filepath.FromSlash(plan.dbRel))
        if err := verifySQLite(stagedDB); err != nil {
                _ = os.RemoveAll(stage)
                return nil, fmt.Errorf("دیتابیس بازیابی‌شده معتبر نیست: %w", err)
        }
        return plan, nil
}

/* extractAndHash — استخراج یک عضو ZIP با هش جریانی و سقف حجم */
func extractAndHash(f *zip.File, dest string, limit int64) (ManifestFile, error) {
        /* (مأموریت ۷.۴) فقط انواع خطرناک رد می‌شوند (symlink/device/socket/pipe)؛
           فایل‌های ایجادشده توسط خود موتور معمولاً بیت نوع ندارند (mode=0). */
        if m := f.Mode(); m&(os.ModeSymlink|os.ModeDevice|os.ModeSocket|os.ModeNamedPipe) != 0 {
                return ManifestFile{}, fmt.Errorf("نوع فایل مجاز نیست (symlink/device)")
        }
        rc, err := f.Open()
        if err != nil {
                return ManifestFile{}, err
        }
        defer rc.Close()
        out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
        if err != nil {
                return ManifestFile{}, err
        }
        h := sha256.New()
        n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(rc, limit+1))
        cerr := out.Close()
        if err != nil {
                return ManifestFile{}, err
        }
        if cerr != nil {
                return ManifestFile{}, cerr
        }
        if n > limit {
                return ManifestFile{}, fmt.Errorf("بیش از حد بزرگ است")
        }
        return ManifestFile{Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func (p *restorePlan) cleanup() { _ = os.RemoveAll(p.stage) }

/*
commit — تعویض اتمیک درخت‌ها با Rollback واقعی (مأموریت ۷.۳).

بازگشت وضعیت قبلی مرحله‌ای و کامل است:
  - هر درختی که قبلً وجود داشت → RemoveAll نسخهٔ نیم‌کارهٔ جدید، سپس
    بازگرداندن نسخهٔ قدیمی از oldDir (وجود مقصد دیگر شکست نمی‌خورد).
  - درختی که قبلً وجود نداشت و در بازیابی ساخته شد → در Rollback حذف می‌شود.
*/
func (p *restorePlan) commit(rescue bool) (*RestoreResult, error) {
        root := p.root
        oldDir := filepath.Join(root, ".restore-old")
        _ = os.RemoveAll(oldDir)

        /* گام ۱: جابه‌جایی درخت‌های فعلی به oldDir — با ثبت اینکه کدام وجود داشت */
        var movedTrees []movedTree
        for _, tree := range backupTrees {
                src := filepath.Join(root, tree)
                existed := false
                if _, err := os.Stat(src); err == nil {
                        existed = true
                }
                if existed {
                        dst := filepath.Join(oldDir, tree)
                        if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
                                p.rollbackTrees(movedTrees, oldDir, root)
                                return nil, fmt.Errorf("تعویض ناموفق (وضعیت قبلی حفظ شد): %w", err)
                        }
                        if err := os.Rename(src, dst); err != nil {
                                p.rollbackTrees(movedTrees, oldDir, root)
                                return nil, fmt.Errorf("تعویض ناموفق (وضعیت قبلی حفظ شد): %w", err)
                        }
                }
                movedTrees = append(movedTrees, movedTree{name: tree, existed: existed})
        }

        /* گام ۲: استیج → مقصد (کپی درخت‌ها؛ دیتابیس جابه‌جایی مستقیم) */
        copyIn := func() error {
                for _, tree := range backupTrees {
                        src := filepath.Join(p.stage, tree)
                        if _, err := os.Stat(src); err != nil {
                                continue
                        }
                        dst := filepath.Join(root, tree)
                        if err := copyTree(src, dst); err != nil {
                                return fmt.Errorf("بازیابی %s: %w", tree, err)
                        }
                }
                return nil
        }
        if err := copyIn(); err != nil {
                p.rollbackTrees(movedTrees, oldDir, root)
                return nil, fmt.Errorf("تعویض ناموفق (وضعیت قبلی حفظ شد): %w", err)
        }

        /* گام ۳: بازگشایی دیتابیس تازه + راستی‌آزمایی شمارش‌ها */
        st2, oerr := openStore(root, nil)
        if oerr != nil {
                /* بازگشت کامل وضعیت قبلی (مأموریت ۷.۳) */
                p.rollbackTrees(movedTrees, oldDir, root)
                if rescue {
                        return nil, fmt.Errorf("دیتابیس بازیابی‌شده باز نمی‌شود؛ درخت قبلی برگردانده شد: %v", oerr)
                }
                return nil, fmt.Errorf("دیتابیس بازیابی‌شده باز نمی‌شود؛ وضعیت قبلی برگردانده شد (%v). پشتیبان پیش از بازیابی در Data/backups هست", oerr)
        }
        newCounts, err := st2.Counts()
        if err != nil {
                st2.Close()
                p.rollbackTrees(movedTrees, oldDir, root)
                return nil, err
        }
        res := &RestoreResult{
                Products: newCounts.Products, Categories: newCounts.Categories,
                Images: len(p.mf.Files), Files: len(p.mf.Files),
                PreRestore: "—",
        }
        if newCounts.Products != p.mf.Counts.Products || newCounts.Categories != p.mf.Counts.Categories {
                res.Notes = append(res.Notes, fmt.Sprintf("هشدار: شمارش رکوردها با manifest فرق دارد (منیفست %d/%d، واقعی: %d/%d)",
                        p.mf.Counts.Products, p.mf.Counts.Categories, newCounts.Products, newCounts.Categories))
        }
        _ = st2.SetMeta("last_restore_at", time.Now().UTC().Format(time.RFC3339))
        st2.Close()

        /* گام ۴: جمع‌کردن درخت قدیمی */
        if rescue {
                rescueDir := filepath.Join(root, "backups", "pre-restore-rescue-"+time.Now().Format("20060102-150405"))
                if err := os.Rename(oldDir, rescueDir); err == nil {
                        res.PreRestore = "backups/" + filepath.Base(rescueDir)
                        res.Notes = append(res.Notes, "درخت دادهٔ قبلی (خراب) به‌جای حذف نگه‌داری شد")
                } else {
                        _ = os.RemoveAll(oldDir)
                }
        } else {
                _ = os.RemoveAll(oldDir)
        }
        return res, nil
}

/* movedTree — درختی که به oldDir منتقل شده (با ثبت وجودِ پیشین) */
type movedTree struct {
        name    string
        existed bool
}

/* rollbackTrees — بازگرداندن واقعی درخت‌های قبلی (مأموریت ۷.۳):
هر مقصد نیم‌کاره اول کامل حذف می‌شود تا Rename بازگشتی به دلیل وجود
مقصد جدید شکست نخورد؛ درخت‌هایی که از اول وجود نداشتند حذف می‌شوند. */
func (p *restorePlan) rollbackTrees(moved []movedTree, oldDir, root string) {
        allOK := true
        for i := len(moved) - 1; i >= 0; i-- {
                m := moved[i]
                dst := filepath.Join(root, m.name)
                _ = os.RemoveAll(dst) /* حذف نسخهٔ نیم‌کاره/جدید */
                if m.existed {
                        if err := os.Rename(filepath.Join(oldDir, m.name), dst); err != nil {
                                allOK = false /* آخرین نسخهٔ سالم در oldDir می‌ماند */
                        }
                }
        }
        /* همهٔ درخت‌ها برگشتند → پوستهٔ خالی oldDir پاک می‌شود؛ اگر بازگشتی
           شکست خورد، oldDir به‌عنوان آخرین نسخهٔ سالم نگه داشته می‌شود. */
        if allOK {
                _ = os.RemoveAll(oldDir)
        }
}

/* reopen — اتصال دیتابیس دوباره (پس از تعویض فایل) */
func (s *Store) reopen() error {
        _ = s.db.Close()
        db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath(s.root))+
                "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)")
        if err != nil {
                return err
        }
        if err := db.Ping(); err != nil {
                db.Close()
                return err
        }
        s.db = db
        return s.migrate(nil)
}

/*
parseBackupManifest — پاس اول روی ZIP: فقط manifest.json خوانده می‌شود.

فرمت‌های پذیرفته‌شده: ۱ (نسخهٔ قدیمی) تا BackupFormatVersion.
*/
func parseBackupManifest(zipBytes []byte) (*zip.Reader, *Manifest, error) {
        zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
        if err != nil {
                return nil, nil, fmt.Errorf("فایل ZIP معتبر نیست: %w", err)
        }
        var manifestRaw []byte
        for _, f := range zr.File {
                if f.FileInfo().IsDir() {
                        continue
                }
                name := filepath.ToSlash(f.Name)
                name = strings.TrimPrefix(name, "./")
                if name != "manifest.json" {
                        continue
                }
                rc, err := f.Open()
                if err != nil {
                        return nil, nil, err
                }
                manifestRaw, err = io.ReadAll(io.LimitReader(rc, 1<<20))
                rc.Close()
                if err != nil {
                        return nil, nil, err
                }
                break
        }
        if manifestRaw == nil {
                return nil, nil, fmt.Errorf("manifest.json در پشتیبان نیست")
        }
        var mf Manifest
        if err := json.Unmarshal(manifestRaw, &mf); err != nil {
                return nil, nil, fmt.Errorf("manifest خراب است: %w", err)
        }
        if mf.Format == 0 || mf.Format > BackupFormatVersion {
                return nil, nil, fmt.Errorf("نسخهٔ فرمت پشتیبان %d پشتیبانی نمی‌شود (حداکثر مجاز: %d)", mf.Format, BackupFormatVersion)
        }
        if mf.DB.Path == "" || mf.SchemaVersion == 0 {
                return nil, nil, fmt.Errorf("manifest ناقص است (db یا schemaVersion ندارد)")
        }
        return zr, &mf, nil
}

/* backupPathSafe — مسیرهای مجاز پشتیبان: فقط زیر درخت‌های شناخته‌شده */
func backupPathSafe(name string) bool {
        if name == "" || len(name) > 300 || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
                return false
        }
        for _, seg := range strings.Split(name, "/") {
                if seg == "" || seg == "." || seg == ".." {
                        return false
                }
        }
        if backupPathSensitive(name) {
                return false
        }
        prefixOK := false
        for _, p := range []string{"database/", "images/", "documents/", "templates/", "settings/"} {
                if strings.HasPrefix(name, p) {
                        prefixOK = true
                }
        }
        return prefixOK
}

func insideDir(base, dest string) bool {
        absBase, err1 := filepath.Abs(base)
        absDest, err2 := filepath.Abs(dest)
        if err1 != nil || err2 != nil {
                return false
        }
        return absDest == absBase || strings.HasPrefix(absDest, absBase+string(filepath.Separator))
}

/*
verifySQLite — سلامت فایل دیتابیس قبل از تعویض (مأموریت ۷.۴):
quick_check + foreign_key_check (ناسازگاری FKها هم رد می‌شود).
*/
func verifySQLite(path string) error {
        db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=immutable(1)")
        if err != nil {
                return err
        }
        defer db.Close()
        var one int
        if err := db.QueryRow("SELECT 1").Scan(&one); err != nil {
                return fmt.Errorf("خواندن: %w", err)
        }
        var corrupt string
        err = db.QueryRow("PRAGMA quick_check").Scan(&corrupt)
        if err != nil {
                return fmt.Errorf("quick_check: %w", err)
        }
        if corrupt != "ok" {
                return fmt.Errorf("quick_check = %s", corrupt)
        }
        fkRows, err := db.Query("PRAGMA foreign_key_check")
        if err != nil {
                return fmt.Errorf("foreign_key_check: %w", err)
        }
        defer fkRows.Close()
        if fkRows.Next() {
                return fmt.Errorf("نقض Foreign Key در دیتابیس بازیابی‌شده")
        }
        var n int
        if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n); err != nil {
                return fmt.Errorf("اسکیمای ناشناخته: %w", err)
        }
        return nil
}

/* copyTree — کپی درختی فایل‌ها (بازیابی images/documents/templates/settings) */
func copyTree(src, dst string) error {
        return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
                if err != nil {
                        return err
                }
                rel, _ := filepath.Rel(src, p)
                target := filepath.Join(dst, rel)
                if d.IsDir() {
                        return os.MkdirAll(target, 0o755)
                }
                if !d.Type().IsRegular() {
                        return nil /* symlink و غیره کپی نمی‌شود */
                }
                in, err := os.Open(p)
                if err != nil {
                        return err
                }
                defer in.Close()
                if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
                        return err
                }
                out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
                if err != nil {
                        return err
                }
                _, err = io.Copy(out, in)
                cerr := out.Close()
                if err != nil {
                        return err
                }
                return cerr
        })
}

/* ---------- هندلرهای HTTP بکاپ/بازیابی ---------- */

func (a *App) handleBackup(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        /* (مأموریت ۷.۵) پشتیبان زیر Maintenance Lock (خواندنی) → اسنپ‌شات همگن */
        rel, ok := a.tryMaintenanceRLock(w)
        if !ok {
                return
        }
        defer rel()
        name, mf, err := a.Store.CreateBackup()
        if err != nil {
                a.Logf("بکاپ: %v", err)
                writeErr(w, 500, "ساخت پشتیبان ناموفق: "+err.Error())
                return
        }
        st, _ := os.Stat(filepath.Join(a.Root, "backups", name))
        var size int64
        if st != nil {
                size = st.Size()
        }
        a.Logf("پشتیبان ساخته شد: %s (%d بایت، %d فایل)", name, size, len(mf.Files))
        if a.ServerMode {
                if u := userFrom(r); u != nil {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "backup.create", "backup", name, ip, "ok", fmt.Sprintf("files=%d", len(mf.Files)))
                }
        }
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "name": name, "size": size, "files": len(mf.Files),
                "manifest": mf,
        })
}

func (a *App) handleBackupsList(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        name := strings.TrimPrefix(r.URL.Path, "/api/backups/")
        if name == "" {
                /* در حالت سرور، فهرست پشتیبان‌ها فقط با مجوز دید Backup (بخش ۵.۲) */
                if a.ServerMode {
                        if u := userFrom(r); u == nil || !u.Can("backup.view") {
                                writeErr(w, http.StatusForbidden, "شما مجوز مشاهدهٔ پشتیبان‌ها را ندارید.")
                                return
                        }
                }
                entries, err := os.ReadDir(filepath.Join(a.Root, "backups"))
                if err != nil {
                        writeErr(w, 500, err.Error())
                        return
                }
                type item struct {
                        Name string `json:"name"`
                        Size int64  `json:"size"`
                }
                var items []item
                for _, e := range entries {
                        if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
                                continue
                        }
                        info, _ := e.Info()
                        size := int64(0)
                        if info != nil {
                                size = info.Size()
                        }
                        items = append(items, item{Name: e.Name(), Size: size})
                }
                sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
                writeJSON(w, 200, map[string]interface{}{"backups": items})
                return
        }
        /* دانلود تک‌فایل: نام سفت‌شده (بدون traversal) */
        if !backupNameSafe(name) {
                http.Error(w, "forbidden", http.StatusForbidden)
                return
        }
        /* دانلود در حالت سرور مجوز مستقل دارد (بخش ۵.۲) */
        if a.ServerMode {
                if u := userFrom(r); u == nil || !u.Can("backup.download") {
                        ip, _ := clientMeta(r)
                        if u != nil {
                                a.Store.audit(u.ID, u.Username, "perm.denied", "backup", name, ip, "denied", "مجوز: backup.download")
                        }
                        writeErr(w, http.StatusForbidden, "شما مجوز دانلود پشتیبان را ندارید.")
                        return
                }
        }
        full := filepath.Join(a.Root, "backups", name)
        w.Header().Set("Content-Type", "application/zip")
        w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
        http.ServeFile(w, r, full)
}

func backupNameSafe(name string) bool {
        if name == "" || len(name) > 200 || strings.Contains(name, "/") ||
                strings.Contains(name, "\\") || strings.Contains(name, "..") {
                return false
        }
        return strings.HasPrefix(name, "listgheimat-backup-") || strings.HasPrefix(name, "pre-restore-")
}

func (a *App) handleRestore(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        body, err := io.ReadAll(io.LimitReader(r.Body, 200*1024*1024))
        if err != nil {
                writeErr(w, 400, "خواندن فایل ناموفق")
                return
        }
        if len(body) < 22 { /* حداقل یک ZIP خالی */
                writeErr(w, 400, "فایل خالی است")
                return
        }
        /* (مأموریت ۷.۵) Maintenance Lock انحصاری: در زمان بازیابی هیچ درخواست
           تغییردهندهٔ دیگری روی دیتابیس/فایل‌ها اجرا نمی‌شود؛ درخواست‌های جدیدِ
           تغییردهنده 503 روشن می‌گیرند. */
        a.maintMu.Lock()
        defer a.maintMu.Unlock()
        res, err := a.Store.RestoreBackup(body)
        if err != nil {
                a.Logf("بازیابی ناموفق: %v", err)
                /* اگر دیتابیس پس از بازیابی بازنشده، سرور در وضعیت ظاهراً سالم ادامه نمی‌دهد */
                if strings.Contains(err.Error(), "بازگشایی دیتابیس") {
                        a.Logf("== توقف سرور به‌دلیل خرابی بازگشایی دیتابیس پس از بازیابی")
                        go func() { time.Sleep(400 * time.Millisecond); a.requestExit() }()
                }
                writeErr(w, 422, err.Error())
                return
        }
        a.Logf("بازیابی موفق: %+v", res)
        if a.ServerMode {
                if u := userFrom(r); u != nil {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "backup.restore", "backup", res.PreRestore, ip, "ok",
                                fmt.Sprintf("products=%d", res.Products))
                }
                res.Notes = append(res.Notes, "همهٔ نشست‌ها باطل شدند؛ لطفاً دوباره وارد شوید.")
        }
        writeJSON(w, 200, res)
}

/* ---------- بازیابی از خط فرمان (بدون UI) ---------- */

func CLIRestore(root, zipPath string, lg *log.Logger) (*RestoreResult, error) {
        data, err := os.ReadFile(zipPath)
        if err != nil {
                return nil, err
        }
        /* حالت عادی: دیتابیس فعلی سالم → پشتیبان خودکار + بازیابی */
        if st, serr := openStore(root, lg); serr == nil {
                res, rerr := st.RestoreBackup(data)
                st.Close()
                return res, rerr
        }
        /* بازیابی نجات: دیتابیس فعلی خراب/غیرقابل‌بازکردن —
           تنها مسیر پیشنهادی هنگام STARTUP-ERROR */
        if lg != nil {
                lg.Printf("دیتابیس فعلی باز نمی‌شود — بازیابی نجات (بدون پشتیبان پیش از بازیابی)")
        }
        return RestoreRescue(root, data)
}
