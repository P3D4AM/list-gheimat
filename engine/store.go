// store.go — لایهٔ SQLite: بازکردن ایمن، PRAGMAها، مهاجرت اسکیما، meta
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const DBFileName = "list-gheimat.db"

/* ---------- بازکردن ---------- */

type Store struct {
	db   *sql.DB
	root string
}

func dbPath(root string) string { return filepath.Join(root, "database", DBFileName) }

func openStore(root string, lg *log.Logger) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(dbPath(root)) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("بازکردن SQLite: %w", err)
	}
	/* اتصال تستی — خرابی فایل همین‌جا معلوم می‌شود (بدون بازنویسی!) */
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("دسترسی به فایل دیتابیس: %w", err)
	}
	/* سنجش خوانایی: ErrNoRows یعنی دیتابیس «تازه و خالی» است (طبیعی؛
	   migrate جداول را می‌سازد)؛ هر خطای دیگر یعنی فایل خراب/نامعتبر. */
	var broken string
	if err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' LIMIT 1").Scan(&broken); err != nil && err != sql.ErrNoRows {
		db.Close()
		return nil, fmt.Errorf("دیتابیس خواندنی نیست (احتمالاً خراب): %w", err)
	}
	s := &Store{db: db, root: root}
	if err := s.migrate(lg); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

/* ---------- مهاجرت اسکیمای نسخه‌دار ---------- */

type migration struct {
	version int
	name    string
	sql     []string
}

// v1 — اسکیمای اولیهٔ نسخهٔ Portable (فاز ۲)
var migrations = []migration{
	{version: 1, name: "portable-base", sql: []string{
		/* schema_migrations را خود migrate() با IF NOT EXISTS می‌سازد */
		`CREATE TABLE meta (
                        key   TEXT PRIMARY KEY,
                        value TEXT NOT NULL
                )`,
		`CREATE TABLE files (
                        id          TEXT PRIMARY KEY,
                        kind        TEXT NOT NULL,
                        rel_path    TEXT NOT NULL UNIQUE,
                        mime        TEXT NOT NULL,
                        size        INTEGER NOT NULL,
                        sha256      TEXT NOT NULL,
                        created_at  TEXT NOT NULL,
                        last_seen_at TEXT,
                        ref_count   INTEGER NOT NULL DEFAULT 0,
                        orphaned    INTEGER NOT NULL DEFAULT 0
                )`,
		`CREATE INDEX idx_files_kind ON files(kind)`,
		`CREATE INDEX idx_files_sha ON files(sha256)`,
		`CREATE TABLE categories (
                        id         TEXT PRIMARY KEY,
                        name       TEXT NOT NULL,
                        sort_order INTEGER NOT NULL DEFAULT 0,
                        image_id   TEXT REFERENCES files(id) ON DELETE SET NULL
                )`,
		`CREATE TABLE products (
                        id          TEXT PRIMARY KEY,
                        category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
                        name        TEXT NOT NULL,
                        price       REAL,
                        old_price   REAL,
                        unit        TEXT NOT NULL DEFAULT '',
                        brand       TEXT NOT NULL DEFAULT '',
                        warranty    TEXT NOT NULL DEFAULT '',
                        available   INTEGER NOT NULL DEFAULT 1,
                        description TEXT NOT NULL DEFAULT '',
                        image_id    TEXT REFERENCES files(id) ON DELETE SET NULL,
                        sort_order  INTEGER NOT NULL DEFAULT 0
                )`,
		`CREATE INDEX idx_products_cat ON products(category_id)`,
		`CREATE TABLE company (
                        id            INTEGER PRIMARY KEY CHECK (id = 1),
                        name          TEXT NOT NULL DEFAULT '',
                        tagline       TEXT NOT NULL DEFAULT '',
                        phone         TEXT NOT NULL DEFAULT '',
                        mobile        TEXT NOT NULL DEFAULT '',
                        email         TEXT NOT NULL DEFAULT '',
                        website       TEXT NOT NULL DEFAULT '',
                        instagram     TEXT NOT NULL DEFAULT '',
                        telegram      TEXT NOT NULL DEFAULT '',
                        address       TEXT NOT NULL DEFAULT '',
                        logo_image_id TEXT REFERENCES files(id) ON DELETE SET NULL
                )`,
		`CREATE TABLE settings (
                        key   TEXT PRIMARY KEY,
                        value TEXT NOT NULL
                )`,
	}},
	/* v2 — موتور پیش‌نمایش حرفه‌ای: کد کالا در جدول محصولات.
	   تنظیمات جدید (template/format/backgrounds/preview) در جدول key-value ذخیره می‌شوند
	   و به مهاجرت ستون نیاز ندارند. */
	{version: 2, name: "preview-engine-code", sql: []string{
		`ALTER TABLE products ADD COLUMN code TEXT NOT NULL DEFAULT ''`,
	}},
}

func (s *Store) migrate(lg *log.Logger) error {
	/* جدول مهاجرت — خودش در v1 ساخته می‌شود؛ برای بازکردنِ دیتابیس تازه لازم است */
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
                version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
		return fmt.Errorf("ساخت جدول مهاجرت: %w", err)
	}
	var cur int
	if err := s.db.QueryRow("SELECT COALESCE(MAX(version),0) FROM schema_migrations").Scan(&cur); err != nil {
		return fmt.Errorf("خواندن نسخهٔ اسکیما: %w", err)
	}
	for _, m := range migrations {
		if m.version <= cur {
			continue
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		for _, q := range m.sql {
			if _, err := tx.Exec(q); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("مهاجرت v%d (%s): %w", m.version, m.name, err)
			}
		}
		_, err = tx.Exec("INSERT INTO schema_migrations(version,name,applied_at) VALUES(?,?,?)",
			m.version, m.name, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("ثبت مهاجرت v%d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit مهاجرت v%d: %w", m.version, err)
		}
		if lg != nil {
			lg.Printf("مهاجرت اسکیما v%d «%s» اعمال شد", m.version, m.name)
		}
	}
	return nil
}

func (s *Store) SchemaVersion() int {
	var v int
	_ = s.db.QueryRow("SELECT COALESCE(MAX(version),0) FROM schema_migrations").Scan(&v)
	if v == 0 {
		return 1
	}
	return v
}

/* ---------- meta (key-value) ---------- */

func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec("INSERT INTO meta(key,value) VALUES(?,?) "+
		"ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}

func (s *Store) GetMeta(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow("SELECT value FROM meta WHERE key=?", key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

/* ---------- شمارش‌ها (سلامت/گزارش) ---------- */

type Counts struct {
	Products   int `json:"products"`
	Categories int `json:"categories"`
	Files      int `json:"files"`
	Settings   int `json:"settings"`
}

func (s *Store) Counts() (Counts, error) {
	var c Counts
	err := s.db.QueryRow(`SELECT
                (SELECT COUNT(*) FROM products),
                (SELECT COUNT(*) FROM categories),
                (SELECT COUNT(*) FROM files),
                (SELECT COUNT(*) FROM settings)`).
		Scan(&c.Products, &c.Categories, &c.Files, &c.Settings)
	if err != nil {
		return Counts{0, 0, 0, 0}, err
	}
	return c, nil
}

/* ---------- تراکنش کمکی ---------- */

func (s *Store) Begin() (*sql.Tx, error) { return s.db.Begin() }

/* ---------- JSON کمکی ---------- */

func jsonMarshal(v interface{}) ([]byte, error) {
	return json.Marshal(v)
}
