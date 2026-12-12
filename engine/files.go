// files.go — مدیریت فایل‌های کاربر: عکس‌ها و پیوست‌ها به‌صورت فایل واقعی در Data
//
// اصول (بخش ۵.۲ مأموریت):
//   - هر فایل شناسهٔ مستقل دارد (کلید files.id)
//   - MIME و اندازه اعتبارسنجی می‌شود
//   - نام امن و یکتا تولید می‌شود (id خودموتیو + پسوند سفت‌شده؛ نام کاربر هرگز استفاده نمی‌شود)
//   - فقط مسیر نسبی در دیتابیس ذخیره می‌شود (هرگز مسیر مطلق)
//   - ارتباط فایل با محصول/شرکت در SQLite نگه داشته می‌شود (FK + شمارش مرجع)
//   - فایل‌های بی‌مرجع شناسایی می‌شوند (orphaned) و حذفشان با احتیاط انجام می‌شود
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

/* kind → پوشهٔ نسبی در Data */
var kindDirs = map[string]string{
	"product":     "images/products",
	"category":    "images/categories",
	"company":     "images/company",
	"custom":      "images/custom",
	"description": "documents/descriptions",
	"attachment":  "documents/attachments",
}

const (
	maxUploadBytes = 25 * 1024 * 1024 // سقف آپلود مستقیم (API آینده)
)

type FileRec struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	RelPath    string  `json:"relPath"`
	Mime       string  `json:"mime"`
	Size       int64   `json:"size"`
	SHA256     string  `json:"sha256"`
	CreatedAt  string  `json:"createdAt"`
	LastSeenAt *string `json:"lastSeenAt"`
	RefCount   int     `json:"refCount"`
	Orphaned   bool    `json:"orphaned"`
}

func newFileID() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashBytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

/*
ensureFile: bytes → فایل در پوشهٔ مناسب + سطر files.

	Dedup: فایل با محتوای یکسان (sha) در همان kind فقط یک بار ذخیره می‌شود.
*/
func ensureFile(tx *sql.Tx, root, kind string, data []byte, mime, ext string) (*FileRec, error) {
	dirRel, ok := kindDirs[kind]
	if !ok {
		return nil, fmt.Errorf("نوع فایل نامعتبر: %s", kind)
	}
	sha := hashBytes(data)
	/* جستجوی هم‌محتوا در همان kind (مرجع‌ها را به اشتباه با نوع دیگر قاطی نکنیم) */
	var existing FileRec
	var lastSeen sql.NullString
	err := tx.QueryRow(`SELECT id, rel_path, mime, size, sha256, created_at, last_seen_at, ref_count FROM files
		WHERE sha256=? AND kind=? LIMIT 1`, sha, kind).
		Scan(&existing.ID, &existing.RelPath, &existing.Mime, &existing.Size, &existing.SHA256,
			&existing.CreatedAt, &lastSeen, &existing.RefCount)
	if err == nil {
		if lastSeen.Valid {
			s := lastSeen.String
			existing.LastSeenAt = &s
		}
		existing.Kind = kind
		return &existing, nil
	}
	if err != sql.ErrNoRows {
		return nil, fmt.Errorf("جستجوی فایل هم‌محتوا: %w", err)
	}

	id := newFileID()
	name := id + ext
	rel := dirRel + "/" + name
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return nil, err
	}
	/* نوشتن اتمیک: اول tmp بعد rename — ضد خرابی در قطع ناگهانی */
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, full); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`INSERT INTO files(id,kind,rel_path,mime,size,sha256,created_at,ref_count,orphaned)
		VALUES(?,?,?,?,?,?,?,0,0)`, id, kind, rel, mime, len(data), sha, now); err != nil {
		_ = os.Remove(full)
		return nil, err
	}
	return &FileRec{ID: id, Kind: kind, RelPath: rel, Mime: mime, Size: int64(len(data)),
		SHA256: sha, CreatedAt: now, RefCount: 0}, nil
}

/*
resolveEngineImage: آدرس /files/... ورودی → FileRec موجود (یا nil اگر وجود ندارد).

	JSON از موتور دیگر بازیابی شده ممکن است به فایل‌های ناموجود اشاره کند → حذف امن.
*/
func resolveEngineImage(tx *sql.Tx, url string) *FileRec {
	rel := imgPathOf(url)
	if rel == "" || !relPathSafe(rel) {
		return nil
	}
	var f FileRec
	err := tx.QueryRow(`SELECT id, kind, rel_path, mime, size, sha256, created_at, ref_count FROM files
		WHERE rel_path=? LIMIT 1`, rel).
		Scan(&f.ID, &f.Kind, &f.RelPath, &f.Mime, &f.Size, &f.SHA256, &f.CreatedAt, &f.RefCount)
	if err != nil {
		return nil
	}
	return &f
}

/*
recomputeRefs: پس از هر ذخیرهٔ state، شمارش مرجع و پرچم orphan تازه محاسبه می‌شود.
  - last_seen_at فایل‌های دارای مرجع به الان به‌روز می‌شود (برای هرس امن بعدی).
  - فایل بدون مرجع → orphaned=1 (حذف نمی‌شود؛ فقط شناسایی می‌شود).
*/
func recomputeRefs(tx *sql.Tx) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := tx.Exec(`
		UPDATE files SET
			ref_count = (
				(SELECT COUNT(*) FROM products  WHERE products.image_id  = files.id) +
				(SELECT COUNT(*) FROM categories WHERE categories.image_id = files.id) +
				(SELECT COUNT(*) FROM company   WHERE company.logo_image_id  = files.id)
			),
			orphaned = 0`)
	if err != nil {
		return err
	}
	/* فایل‌های بدون مرجعِ «قبلاً مرجع‌دار» یا صورت‌حساب مهاجرت → orphan */
	_, err = tx.Exec(`UPDATE files SET orphaned=1 WHERE ref_count=0`)
	if err != nil {
		return err
	}
	/* بدون مرجع ولی «سفارشی» (آپلود دستی آینده) محافظت می‌شود */
	_, err = tx.Exec(`UPDATE files SET orphaned=0 WHERE kind='custom'`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE files SET last_seen_at=? WHERE ref_count>0`, now)
	return err
}

/* Orphans: فهرست فایل‌های بی‌مرجع (برای گزارش/هرس) */
func (s *Store) Orphans() ([]FileRec, error) {
	rows, err := s.db.Query(`SELECT id, kind, rel_path, mime, size, sha256, created_at, last_seen_at, ref_count
		FROM files WHERE orphaned=1 ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFiles(rows)
}

/*
PruneOrphans: حذف فایل‌های بی‌مرجعی که بیش از minAgeDays از آخرین مرجع‌داری‌شان می‌گذرد.

	فایل‌های مشترک یا دارای مرجع هرگز حذف نمی‌شوند (فقط orphaned=1 و مرجع=0).
*/
func (s *Store) PruneOrphans(minAgeDays int) (removed []string, err error) {
	if minAgeDays < 0 {
		minAgeDays = 30
	}
	cutoff := time.Now().AddDate(0, 0, -minAgeDays).UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.Query(`SELECT id, rel_path, last_seen_at FROM files
		WHERE orphaned=1 AND ref_count=0 AND kind!='custom' AND last_seen_at IS NOT NULL AND last_seen_at < ?`, cutoff)
	if err != nil {
		return nil, err
	}
	type victim struct {
		id, rel string
	}
	var victims []victim
	for rows.Next() {
		var v victim
		if err := rows.Scan(&v.id, &v.rel, new(sql.NullString)); err != nil {
			rows.Close()
			return nil, err
		}
		victims = append(victims, v)
	}
	rows.Close()
	for _, v := range victims {
		full := filepath.Join(s.root, filepath.FromSlash(v.rel))
		if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
			return removed, err
		}
		if _, err := tx.Exec("DELETE FROM files WHERE id=? AND ref_count=0 AND orphaned=1", v.id); err != nil {
			return removed, err
		}
		removed = append(removed, v.rel)
	}
	return removed, tx.Commit()
}

func scanFiles(rows *sql.Rows) ([]FileRec, error) {
	var out []FileRec
	for rows.Next() {
		var f FileRec
		var lastSeen sql.NullString
		var orphaned int
		if err := rows.Scan(&f.ID, &f.Kind, &f.RelPath, &f.Mime, &f.Size, &f.SHA256,
			&f.CreatedAt, &lastSeen, &f.RefCount, &orphaned); err != nil {
			return nil, err
		}
		if lastSeen.Valid {
			s := lastSeen.String
			f.LastSeenAt = &s
		}
		f.Orphaned = orphaned == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

/* قدم اولیهٔ files مهاجرت/ذخیره: مرجع‌دهی به فایل موجود از رله‌پث */
func (s *Store) FileByRelPath(rel string) (*FileRec, error) {
	row := s.db.QueryRow(`SELECT id, kind, rel_path, mime, size, sha256, created_at, last_seen_at, ref_count, orphaned
		FROM files WHERE rel_path=?`, rel)
	var f FileRec
	var lastSeen sql.NullString
	var orphaned int
	err := row.Scan(&f.ID, &f.Kind, &f.RelPath, &f.Mime, &f.Size, &f.SHA256, &f.CreatedAt, &lastSeen, &f.RefCount, &orphaned)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if lastSeen.Valid {
		sv := lastSeen.String
		f.LastSeenAt = &sv
	}
	f.Orphaned = orphaned == 1
	return &f, nil
}
