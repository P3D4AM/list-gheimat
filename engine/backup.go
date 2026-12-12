// backup.go — پشتیبان کامل ZIP با Manifest نسخه‌دار + بازیابی امن با Rollback
//
// ساختار پشتیبان (فرمت ۱):
//
//	manifest.json                    — فراداده + فهرست فایل‌ها + hashها
//	database/list-gheimat.db         — کپی فشرده و سازگار دیتابیس (VACUUM INTO)
//	images/...  documents/...        — همهٔ فایل‌های مرجع‌دار
//
// بازیابی: اعتبارسنجی manifest → بررسی hash همهٔ فایل‌ها → بکاپ خودکار از
// وضعیت فعلی → استیجینگ → تعویض اتمیک → بازگشت در صورت خطا.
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

const BackupFormatVersion = 1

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
	if m.DB, err = fileManifest(tmpDB); err != nil {
		return "", nil, err
	}
	m.DB.Path = "database/" + DBFileName

	rows, err := s.db.Query("SELECT rel_path FROM files ORDER BY rel_path")
	if err != nil {
		return "", nil, err
	}
	var rels []string
	for rows.Next() {
		var rel string
		_ = rows.Scan(&rel)
		rels = append(rels, rel)
	}
	rows.Close()

	zipName := fmt.Sprintf("listgheimat-backup-%s.zip", stamp)
	zipPath := filepath.Join(s.root, "backups", zipName)
	out, err := os.Create(zipPath + ".tmp")
	if err != nil {
		return "", nil, err
	}
	zw := zip.NewWriter(out)

	for _, rel := range rels {
		full := filepath.Join(s.root, filepath.FromSlash(rel))
		fi, err := fileManifest(full)
		if err != nil {
			zw.Close()
			out.Close()
			os.Remove(zipPath + ".tmp")
			return "", nil, fmt.Errorf("خواندن %s: %w", rel, err)
		}
		fi.Path = rel
		if err := addFileToZip(zw, full, rel); err != nil {
			zw.Close()
			out.Close()
			os.Remove(zipPath + ".tmp")
			return "", nil, err
		}
		m.Files = append(m.Files, fi)
	}
	if err := addFileToZip(zw, tmpDB, m.DB.Path); err != nil {
		zw.Close()
		out.Close()
		os.Remove(zipPath + ".tmp")
		return "", nil, err
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	if err := addToZipBytes(zw, "manifest.json", mb); err != nil {
		zw.Close()
		out.Close()
		os.Remove(zipPath + ".tmp")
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

func fileManifest(path string) (ManifestFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ManifestFile{}, err
	}
	sum := sha256.Sum256(data)
	st, _ := os.Stat(path)
	var size int64
	if st != nil {
		size = st.Size()
	}
	return ManifestFile{Size: size, SHA256: hex.EncodeToString(sum[:])}, nil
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

/* RestoreBackup — اصل: «هیچ‌چیز تا موفقیت کامل اعتبارسنجی، جایگزین نمی‌شود». */
func (s *Store) RestoreBackup(zipBytes []byte) (*RestoreResult, error) {
	_, mf, entries, err := parseBackup(zipBytes)
	if err != nil {
		return nil, err
	}

	/* ۱) hash همهٔ اعضا */
	for path, data := range entries {
		var mfFile *ManifestFile
		if path == mf.DB.Path {
			mfFile = &mf.DB
		} else {
			for i := range mf.Files {
				if mf.Files[i].Path == path {
					mfFile = &mf.Files[i]
				}
			}
		}
		if mfFile == nil {
			return nil, fmt.Errorf("فایل %s در manifest نیست", path)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != mfFile.SHA256 {
			return nil, fmt.Errorf("هش فایل %s با manifest نمی‌خواند (فایل خراب/دستکاری‌شده)", path)
		}
		if int64(len(data)) != mfFile.Size {
			return nil, fmt.Errorf("اندازهٔ فایل %s با manifest نمی‌خواند", path)
		}
	}
	for _, mFile := range append(mf.Files, mf.DB) {
		if _, ok := entries[mFile.Path]; !ok {
			return nil, fmt.Errorf("فایل %s در ZIP موجود نیست (پشتیبان ناقص)", mFile.Path)
		}
	}

	/* ۲) بکاپ خودکار از وضعیت فعلی (پیش از تعویض) */
	preName, preCount, preErr := s.CreateBackup()
	if preErr != nil {
		return nil, fmt.Errorf("ساخت پشتیبان پیش از بازیابی ناموفق (عملیات متوقف شد): %w", preErr)
	}

	/* ۳) استیجینگ در پوشهٔ موقت داخل Data */
	stage := filepath.Join(s.root, ".restore-staging")
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	for path, data := range entries {
		dest := filepath.Join(stage, filepath.FromSlash(path))
		/* ضد zip-slip: مقصد باید داخل استیج بماند (parseBackup هم مسیرها را چک کرده) */
		if !insideDir(stage, dest) {
			return nil, fmt.Errorf("مسیر ناامن در ZIP: %s", path)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return nil, err
		}
	}

	/* ۴) تعویض اتمیک دیتابیس + درخت فایل‌ها (با بازگشت در صورت خطا) */
	s.Close() // اتصال فعلی بسته می‌شود تا فایل قابل جابه‌جایی باشد

	stagedDB := filepath.Join(stage, filepath.FromSlash(mf.DB.Path))
	if err := verifySQLite(stagedDB); err != nil {
		s.reopen()
		return nil, fmt.Errorf("دیتابیس بازیابی‌شده معتبر نیست: %w", err)
	}

	oldDir := filepath.Join(s.root, ".restore-old")
	_ = os.RemoveAll(oldDir)
	swapPlan := []struct{ src, dst string }{
		{filepath.Join(s.root, "database"), filepath.Join(oldDir, "database")},
		{filepath.Join(s.root, "images"), filepath.Join(oldDir, "images")},
		{filepath.Join(s.root, "documents"), filepath.Join(oldDir, "documents")},
	}
	moved := 0
	var rollbackErr error
	defer func() {
		if rollbackErr != nil {
			for i := moved - 1; i >= 0; i-- {
				_ = os.Rename(swapPlan[i].dst, swapPlan[i].src)
			}
		}
	}()
	for _, mv := range swapPlan {
		if _, err := os.Stat(mv.src); err == nil {
			if err := os.MkdirAll(filepath.Dir(mv.dst), 0o755); err != nil {
				rollbackErr = err
				break
			}
			if err := os.Rename(mv.src, mv.dst); err != nil {
				rollbackErr = err
				break
			}
			moved++
		}
	}
	if rollbackErr == nil {
		if err := os.Rename(filepath.Join(stage, "database"), filepath.Join(s.root, "database")); err != nil {
			rollbackErr = err
		} else {
			for _, tree := range []string{"images", "documents"} {
				src := filepath.Join(stage, tree)
				if _, err := os.Stat(src); err == nil {
					if err := copyTree(src, filepath.Join(s.root, tree)); err != nil {
						rollbackErr = err
						break
					}
				}
			}
		}
	}
	if rollbackErr != nil {
		s.reopen()
		return nil, fmt.Errorf("تعویض ناموفق (وضعیت قبلی حفظ شد): %w", rollbackErr)
	}

	/* ۵) بازگشایی + راستی‌آزمایی شمارش‌ها */
	if err := s.reopen(); err != nil {
		/* تلاش برای بازگشت کامل وضعیت قبلی */
		rollbackErr2 := s.fullRollback(oldDir)
		if rollbackErr2 != nil {
			return nil, fmt.Errorf("بازگشایی دیتابیس جدید ناموفق و بازگشت هم ناموفق (%v / %v) — پشتیبان قبل از بازیابی: %s", err, rollbackErr2, preName)
		}
		return nil, fmt.Errorf("دیتابیس بازیابی‌شده باز نمی‌شود؛ وضعیت قبلی برگردانده شد. پشتیبان قبلی: %s", preName)
	}
	newCounts, err := s.Counts()
	if err != nil {
		return nil, err
	}
	res := &RestoreResult{
		Products: newCounts.Products, Categories: newCounts.Categories,
		Images: len(mf.Files), Files: len(mf.Files),
		PreRestore: preName,
	}
	if newCounts.Products != mf.Counts.Products || newCounts.Categories != mf.Counts.Categories {
		res.Notes = append(res.Notes, fmt.Sprintf("هشدار: شمارش رکوردها با manifest فرق دارد (منیفست: %d/%d، واقعی: %d/%d)",
			mf.Counts.Products, mf.Counts.Categories, newCounts.Products, newCounts.Categories))
	}
	/* موفق: نسخهٔ قدیمی پاک شود */
	_ = os.RemoveAll(oldDir)
	_ = os.Rename(filepath.Join(s.root, "backups", preName), filepath.Join(s.root, "backups", "pre-restore-"+preName))
	_ = s.SetMeta("last_restore_at", time.Now().UTC().Format(time.RFC3339))
	_ = preCount
	return res, nil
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

func (s *Store) fullRollback(oldDir string) error {
	_ = s.db.Close()
	for _, tree := range []string{"database", "images", "documents"} {
		_ = os.RemoveAll(filepath.Join(s.root, tree))
		_ = os.Rename(filepath.Join(oldDir, tree), filepath.Join(s.root, tree))
	}
	return s.reopen()
}

/* parseBackup — خواندن ZIP، اعتبارسنجی manifest و امنیت مسیرها */
func parseBackup(zipBytes []byte) (*zip.Reader, *Manifest, map[string][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("فایل ZIP معتبر نیست: %w", err)
	}
	entries := map[string][]byte{}
	var manifestRaw []byte
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(f.Name)
		name = strings.TrimPrefix(name, "./")
		/* ضد zip-slip: فقط مسیرهای نسبیِ امن مجازند؛
		   manifest.json عضو ساختاری ثابت پشتیبان است (نه مسیر داده) */
		if name != "manifest.json" && !backupPathSafe(name) {
			return nil, nil, nil, fmt.Errorf("مسیر ناامن در ZIP: %s", f.Name)
		}
		if f.UncompressedSize64 > maxBodyBytes {
			return nil, nil, nil, fmt.Errorf("فایل داخل ZIP بیش از حد بزرگ است: %s", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, nil, nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxBodyBytes+1))
		rc.Close()
		if err != nil {
			return nil, nil, nil, err
		}
		if int64(len(data)) > maxBodyBytes {
			return nil, nil, nil, fmt.Errorf("فایل داخل ZIP بیش از حد بزرگ است: %s", name)
		}
		if name == "manifest.json" {
			manifestRaw = data
			continue
		}
		if _, exists := entries[name]; exists {
			return nil, nil, nil, fmt.Errorf("فایل تکراری در ZIP: %s", name)
		}
		entries[name] = data
	}
	if manifestRaw == nil {
		return nil, nil, nil, fmt.Errorf("manifest.json در پشتیبان نیست")
	}
	var mf Manifest
	if err := json.Unmarshal(manifestRaw, &mf); err != nil {
		return nil, nil, nil, fmt.Errorf("manifest خراب است: %w", err)
	}
	if mf.Format == 0 || mf.Format > BackupFormatVersion {
		return nil, nil, nil, fmt.Errorf("نسخهٔ فرمت پشتیبان %d پشتیبانی نمی‌شود (حداکثر مجاز: %d)", mf.Format, BackupFormatVersion)
	}
	if mf.DB.Path == "" || mf.SchemaVersion == 0 {
		return nil, nil, nil, fmt.Errorf("manifest ناقص است (db یا schemaVersion ندارد)")
	}
	if len(entries) == 0 {
		return nil, nil, nil, fmt.Errorf("ZIP هیچ داده‌ای ندارد")
	}
	return zr, &mf, entries, nil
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

/* verifySQLite — سلامت فایل دیتابیس قبل از تعویض */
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
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n); err != nil {
		return fmt.Errorf("اسکیمای ناشناخته: %w", err)
	}
	return nil
}

/* copyTree — کپی درختی فایل‌ها (بازیابی images/documents) */
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

/* ---------- هندلرهای HTTP بکاپ/بازیابی ---------- */

func (a *App) handleBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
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
	res, err := a.Store.RestoreBackup(body)
	if err != nil {
		a.Logf("بازیابی ناموفق: %v", err)
		writeErr(w, 422, err.Error())
		return
	}
	a.Logf("بازیابی موفق: %+v", res)
	writeJSON(w, 200, res)
}

/* ---------- بازیابی از خط فرمان (بدون UI) ---------- */

func CLIRestore(root, zipPath string, lg *log.Logger) (*RestoreResult, error) {
	data, err := os.ReadFile(zipPath)
	if err != nil {
		return nil, err
	}
	st, err := openStore(root, lg)
	if err != nil {
		return nil, fmt.Errorf("دیتابیس فعلی باز نمی‌شود (%v)؛ بازیابی مستقیم روی فایل انجام می‌شود", err)
	}
	defer st.Close()
	res, err := st.RestoreBackup(data)
	if err != nil {
		return nil, err
	}
	return res, nil
}
