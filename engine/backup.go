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

/*
RestoreBackup — اصل: «هیچ‌چیز تا موفقیت کامل اعتبارسنجی، جایگزین نمی‌شود».

	حالت عادی: دیتابیس فعلی سالم → پشتیبان خودکار از وضعیت فعلی → تعویض اتمیک.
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
		/* پشتیبان پیش از بازیابی → نامشان ارائهٔ نقششان مشخص شود */
		_ = os.Rename(filepath.Join(s.root, "backups", preName),
			filepath.Join(s.root, "backups", "pre-restore-"+preName))
		res.PreRestore = preName
	}
	_ = s.reopen() /* اتصال تازه: یا دیتابیس بازیابی‌شده یا همان قبلی بعد از بازگشت */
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
	root    string
	mf      *Manifest
	entries map[string][]byte
	stage   string
}

func prepareRestore(root string, zipBytes []byte) (*restorePlan, error) {
	_, mf, entries, err := parseBackup(zipBytes)
	if err != nil {
		return nil, err
	}
	/* hash و اندازهٔ همهٔ اعضا */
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

	/* استیجینگ در پوشهٔ موقت داخل Data */
	stage := filepath.Join(root, ".restore-staging")
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return nil, err
	}
	plan := &restorePlan{root: root, mf: mf, entries: entries, stage: stage}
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

	/* سلامت دیتابیس بازیابی‌شده — قبل از هر تعویضی */
	stagedDB := filepath.Join(stage, filepath.FromSlash(mf.DB.Path))
	if err := verifySQLite(stagedDB); err != nil {
		return nil, fmt.Errorf("دیتابیس بازیابی‌شده معتبر نیست: %w", err)
	}
	return plan, nil
}

func (p *restorePlan) cleanup() { _ = os.RemoveAll(p.stage) }

/* commit — تعویض اتمیک درخت‌ها، بازکردی اتصال تازه، راستی‌آزمایی شمارش‌ها. */
func (p *restorePlan) commit(rescue bool) (*RestoreResult, error) {
	root := p.root
	oldDir := filepath.Join(root, ".restore-old")
	_ = os.RemoveAll(oldDir)
	swapPlan := []struct{ src, dst string }{
		{filepath.Join(root, "database"), filepath.Join(oldDir, "database")},
		{filepath.Join(root, "images"), filepath.Join(oldDir, "images")},
		{filepath.Join(root, "documents"), filepath.Join(oldDir, "documents")},
	}
	moved := 0
	var swapErr error
	defer func() {
		if swapErr != nil {
			for i := moved - 1; i >= 0; i-- {
				_ = os.Rename(swapPlan[i].dst, swapPlan[i].src)
			}
		}
	}()
	for _, mv := range swapPlan {
		if _, err := os.Stat(mv.src); err == nil {
			if err := os.MkdirAll(filepath.Dir(mv.dst), 0o755); err != nil {
				swapErr = err
				break
			}
			if err := os.Rename(mv.src, mv.dst); err != nil {
				swapErr = err
				break
			}
			moved++
		}
	}
	if swapErr == nil {
		if err := os.Rename(filepath.Join(p.stage, "database"), filepath.Join(root, "database")); err != nil {
			swapErr = err
		} else {
			for _, tree := range []string{"images", "documents"} {
				src := filepath.Join(p.stage, tree)
				if _, err := os.Stat(src); err == nil {
					if err := copyTree(src, filepath.Join(root, tree)); err != nil {
						swapErr = err
						break
					}
				}
			}
		}
	}
	if swapErr != nil {
		return nil, fmt.Errorf("تعویض ناموفق (وضعیت قبلی حفظ شد): %w", swapErr)
	}

	/* بازکردی دیتابیس تازه + راستی‌آزمایی شمارش‌ها */
	st2, oerr := openStore(root, nil)
	if oerr != nil {
		/* بازگشت کامل وضعیت قبلی */
		for _, tree := range []string{"database", "images", "documents"} {
			_ = os.RemoveAll(filepath.Join(root, tree))
			_ = os.Rename(filepath.Join(oldDir, tree), filepath.Join(root, tree))
		}
		if rescue {
			return nil, fmt.Errorf("دیتابیس بازیابی‌شده باز نمی‌شود؛ درخت قبلی برگردانده شد: %v", oerr)
		}
		return nil, fmt.Errorf("دیتابیس بازیابی‌شده باز نمی‌شود؛ وضعیت قبلی برگردانده شد (%v). پشتیبان پیش از بازیابی در Data/backups هست", oerr)
	}
	newCounts, err := st2.Counts()
	if err != nil {
		st2.Close()
		return nil, err
	}
	res := &RestoreResult{
		Products: newCounts.Products, Categories: newCounts.Categories,
		Images: len(p.mf.Files), Files: len(p.mf.Files),
		PreRestore: "—",
	}
	if newCounts.Products != p.mf.Counts.Products || newCounts.Categories != p.mf.Counts.Categories {
		res.Notes = append(res.Notes, fmt.Sprintf("هشدار: شمارش رکوردها با manifest فرق دارد (منیفست: %d/%d، واقعی: %d/%d)",
			p.mf.Counts.Products, p.mf.Counts.Categories, newCounts.Products, newCounts.Categories))
	}
	_ = st2.SetMeta("last_restore_at", time.Now().UTC().Format(time.RFC3339))
	st2.Close()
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
