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
        if err := s.seedMultiuser(); err != nil {
                db.Close()
                return nil, err
        }
        return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

/* آیا قبلاً state اولیه ذخیره شده؟ (تفاوت «راه‌اندازی اول» با «ویرایش») */
func (s *Store) hasInitializedState() bool {
        v, _, _ := s.GetMeta("state_initialized")
        return v == "1"
}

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
        /* v3 — سامانهٔ چندکاربره (Server / Client مأموریت):
           کاربران، نقش‌ها، مجوزها، نشست‌ها، گزارش فعالیت و تنظیمات سرور.
           idempotent و قابل تکرار؛ فیلدهای کسب‌وکار موجود دست‌نخورده می‌مانند. */
        {version: 3, name: "multiuser-core", sql: []string{
                `CREATE TABLE roles (
                        id          TEXT PRIMARY KEY,
                        name        TEXT NOT NULL UNIQUE COLLATE NOCASE,
                        is_system   INTEGER NOT NULL DEFAULT 0,
                        description TEXT NOT NULL DEFAULT '',
                        created_at  TEXT NOT NULL
                )`,
                `CREATE TABLE users (
                        id                   TEXT PRIMARY KEY,
                        username             TEXT NOT NULL UNIQUE COLLATE NOCASE,
                        display_name         TEXT NOT NULL DEFAULT '',
                        password_hash        TEXT NOT NULL,
                        role_id              TEXT NOT NULL REFERENCES roles(id),
                        is_active            INTEGER NOT NULL DEFAULT 1,
                        must_change_password INTEGER NOT NULL DEFAULT 0,
                        created_at           TEXT NOT NULL,
                        updated_at           TEXT NOT NULL,
                        created_by           TEXT NOT NULL DEFAULT 'legacy-system',
                        last_login_at        TEXT
                )`,
                `CREATE INDEX idx_users_role ON users(role_id)`,
                `CREATE TABLE permissions (
                        key         TEXT PRIMARY KEY,
                        description TEXT NOT NULL DEFAULT ''
                )`,
                `CREATE TABLE role_permissions (
                        role_id    TEXT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
                        permission TEXT NOT NULL REFERENCES permissions(key) ON DELETE CASCADE,
                        PRIMARY KEY (role_id, permission)
                )`,
                `CREATE TABLE user_permission_overrides (
                        user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                        permission TEXT NOT NULL REFERENCES permissions(key) ON DELETE CASCADE,
                        allowed    INTEGER NOT NULL,
                        PRIMARY KEY (user_id, permission)
                )`,
                `CREATE TABLE sessions (
                        id           TEXT PRIMARY KEY,
                        user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                        token_hash   TEXT NOT NULL UNIQUE,
                        created_at   TEXT NOT NULL,
                        last_seen_at TEXT NOT NULL,
                        expires_at   TEXT NOT NULL,
                        revoked_at   TEXT,
                        ip           TEXT NOT NULL DEFAULT '',
                        user_agent   TEXT NOT NULL DEFAULT ''
                )`,
                `CREATE INDEX idx_sessions_user ON sessions(user_id)`,
                `CREATE TABLE audit_logs (
                        id       INTEGER PRIMARY KEY AUTOINCREMENT,
                        user_id  TEXT NOT NULL DEFAULT '',
                        username TEXT NOT NULL DEFAULT '',
                        action   TEXT NOT NULL,
                        entity   TEXT NOT NULL DEFAULT '',
                        entity_id TEXT NOT NULL DEFAULT '',
                        at       TEXT NOT NULL,
                        ip       TEXT NOT NULL DEFAULT '',
                        result   TEXT NOT NULL DEFAULT 'ok',
                        details  TEXT NOT NULL DEFAULT ''
                )`,
                `CREATE INDEX idx_audit_at ON audit_logs(at)`,
                `CREATE INDEX idx_audit_user ON audit_logs(user_id)`,
                `CREATE TABLE system_settings (
                        key   TEXT PRIMARY KEY,
                        value TEXT NOT NULL
                )`,
        }},
        /* v4 — (مأموریت 2.1.0 فاز ۴) WhatsApp: کارهای زمان‌بندی‌شدهٔ ارسال
           و گزارش ارسال با کلید یکتای رخداد (Idempotency). */
        {version: 4, name: "whatsapp", sql: []string{
                `CREATE TABLE IF NOT EXISTS whatsapp_jobs (
                        id            TEXT PRIMARY KEY,
                        title         TEXT NOT NULL DEFAULT '',
                        chat_id       TEXT NOT NULL,
                        chat_name     TEXT NOT NULL DEFAULT '',
                        kind          TEXT NOT NULL,
                        time_hhmm     TEXT NOT NULL,
                        weekdays      TEXT NOT NULL DEFAULT '',
                        month_day     INTEGER NOT NULL DEFAULT 1,
                        payload_mode  TEXT NOT NULL DEFAULT 'text',
                        attachment    TEXT,
                        caption       TEXT,
                        header        TEXT,
                        enabled       INTEGER NOT NULL DEFAULT 1,
                        created_at    TEXT NOT NULL,
                        updated_at    TEXT NOT NULL,
                        last_run_at   TEXT,
                        last_status   TEXT,
                        last_message_id TEXT
                )`,
                `CREATE INDEX IF NOT EXISTS idx_wa_jobs_enabled ON whatsapp_jobs(enabled)`,
                `CREATE TABLE IF NOT EXISTS whatsapp_log (
                        key        TEXT PRIMARY KEY,
                        job_id     TEXT NOT NULL,
                        occurrence TEXT NOT NULL,
                        at         TEXT NOT NULL,
                        ok         INTEGER NOT NULL DEFAULT 0,
                        status     TEXT NOT NULL DEFAULT '',
                        message_id TEXT NOT NULL DEFAULT '',
                        error      TEXT NOT NULL DEFAULT ''
                )`,
                `CREATE INDEX IF NOT EXISTS idx_wa_log_job ON whatsapp_log(job_id, occurrence)`,
        }},
        /* v5 — (مأموریت 2.1.1 فاز ۱+۲) ماتریس کامل مجوزها:
           نمایش مستقل تب‌ها + ردیف‌های مستقل شرکت/تنظیمات. مجوزهای تازه فقط
           به نقش‌هایی داده می‌شود که مجوز متناظر قدیمی را داشتند تا رفتار
           نصب‌های موجود پس از ارتقا بدون پس‌رفت حفظ شود؛ نقش‌های بدون مجوز
           مبنا، همان‌طور محدود می‌مانند. یک‌بار اجرا (نسخهٔ اسکیما)؛ حذف‌های
           بعدی مدیر هرگز باز‌نمی‌گردند. */
        {version: 5, name: "perm-matrix", sql: []string{
                /* کلیدهای تازه — پیش از اتصال FK باید در permissions باشند */
                `INSERT OR IGNORE INTO permissions(key,description) VALUES
                        ('tabs.company','نمایش تب «شرکت و تنظیمات»'),
                        ('tabs.categories','نمایش تب «دسته‌بندی‌ها»'),
                        ('tabs.products','نمایش تب «محصولات»'),
                        ('tabs.preview','نمایش تب «پیش‌نمایش و خروجی»'),
                        ('tabs.admin','نمایش تب «مدیریت»'),
                        ('settings.output.view','مشاهدهٔ تنظیمات خروجی'),
                        ('settings.output.update','تغییر واحد پول و عنوان سند'),
                        ('data.demo.view','مشاهدهٔ وضعیت داده‌های نمونه'),
                        ('data.demo.manage','بارگذاری دادهٔ نمونه / شروع از صفر'),
                        ('data.portable.view','مشاهدهٔ کارت داده‌های پرتابل'),
                        ('engine.autostart','تغییر اجرای خودکار با ویندوز'),
                        ('server.activation','فعال‌سازی حالت سرور')`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'tabs.company' FROM role_permissions WHERE permission='company.view'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'tabs.categories' FROM role_permissions WHERE permission='categories.view'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'tabs.products' FROM role_permissions WHERE permission='products.view'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'tabs.preview' FROM role_permissions WHERE permission IN ('pricelists.view','pricelists.preview','pricelists.publish')`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'tabs.admin' FROM role_permissions
                        WHERE permission IN ('users.view','roles.view','audit.view','server.status','sessions.view','whatsapp.view')`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'settings.output.view' FROM role_permissions WHERE permission='company.view'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'settings.output.update' FROM role_permissions WHERE permission='pricelists.format'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'data.demo.view' FROM role_permissions WHERE permission='products.view'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'data.demo.manage' FROM role_permissions WHERE permission='products.update'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'data.portable.view' FROM role_permissions WHERE permission='company.view'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'engine.autostart' FROM role_permissions WHERE permission='server.status'`,
                `INSERT OR IGNORE INTO role_permissions(role_id,permission)
                        SELECT DISTINCT role_id,'server.activation' FROM role_permissions WHERE permission='server.status'`,
                /* نقش‌های سیستمی موجود، پیش‌تر پیش‌فرض‌های خود را گرفته‌اند؛
                   نشانگر seed تا seedDefaultRolePerms پس از ارتقا، مجموعهٔ
                   فعلی (که مرجع مدیر است) را بازنویسی نکند. */
                `INSERT OR IGNORE INTO system_settings(key,value)
                        SELECT 'role_defaults_seeded:'||id,'1' FROM roles
                        WHERE id IN ('role-admin','role-user')`,
        }},
        /* v6 — (مأموریت 2.1.3) معماری متمرکز §۲/§۷/§۹:
           لایهٔ اشتراکی تنظیمات تم بر اساس اندازهٔ خروجی + تاریخچهٔ نسخه‌ای +
           ترجیحات UI هر کاربر (جایگزین localStorage). جداول فقط ساخته می‌شوند؛
           انتقال دادهٔ themeConfig قدیمی در همان تراکنش توسط migrateThemeSettings
           انجام می‌شود (پایین همین migration). */
        {version: 6, name: "theme-settings-shared", sql: []string{
                `CREATE TABLE IF NOT EXISTS shared_theme_settings (
                        width      INTEGER NOT NULL,
                        height     INTEGER NOT NULL,
                        settings   TEXT    NOT NULL DEFAULT '{}',
                        version    INTEGER NOT NULL DEFAULT 1,
                        updated_at TEXT    NOT NULL,
                        updated_by TEXT    NOT NULL DEFAULT '',
                        PRIMARY KEY (width, height)
                )`,
                `CREATE TABLE IF NOT EXISTS shared_theme_settings_history (
                        id       INTEGER PRIMARY KEY AUTOINCREMENT,
                        width    INTEGER NOT NULL,
                        height   INTEGER NOT NULL,
                        settings TEXT    NOT NULL,
                        version  INTEGER NOT NULL,
                        user_id  TEXT    NOT NULL DEFAULT '',
                        username TEXT    NOT NULL DEFAULT '',
                        at       TEXT    NOT NULL,
                        source   TEXT    NOT NULL DEFAULT ''
                )`,
                `CREATE INDEX IF NOT EXISTS idx_tsh_size ON shared_theme_settings_history(width, height, version)`,
                `CREATE TABLE IF NOT EXISTS user_prefs (
                        user_id TEXT NOT NULL,
                        key     TEXT NOT NULL,
                        value   TEXT NOT NULL,
                        PRIMARY KEY (user_id, key)
                )`,
        }},
        /* v7 — (۳.۰ Server-Only) پاک‌سازی مجوزهای حالت Local حذف‌شده:
           data.portable.view / engine.autostart / server.activation دیگر
           مفهومی ندارند؛ از کاتالوگ و همهٔ grants حذف می‌شوند تا ماتریس
           تمیز بماند. حذف فقط «کلیدهای منسوخ» است و به مجوزهای دیگر دست نمی‌زند. */
        {version: 7, name: "server-only-perms", sql: []string{
                `DELETE FROM role_permissions WHERE permission IN
                        ('data.portable.view','engine.autostart','server.activation')`,
                `DELETE FROM user_permission_overrides WHERE permission IN
                        ('data.portable.view','engine.autostart','server.activation')`,
                `DELETE FROM permissions WHERE key IN
                        ('data.portable.view','engine.autostart','server.activation')`,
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
                /* (مأموریت 2.1.3 §۹) انتقال دادهٔ themeConfig قدیمی → لایه‌های
                   اشتراکی، در همان تراکنش v6 (تکرارپذیر + پشتیبان خام + گزارش) */
                if m.version == 6 {
                        if err := migrateThemeSettings(tx, lg); err != nil {
                                _ = tx.Rollback()
                                return fmt.Errorf("مهاجرت تنظیمات تم (v6): %w", err)
                        }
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

/* seedMultiuser: کاتالوگ مجوزها و نقش‌های سیستمی (idempotent — هر بار بازشدن همگام می‌شود)
 *
 * (2.1.0 فاز ۳) تغییرات مهم:
 *  - seed بر مبنای «id» است (نه name) تا تغییرنام نقش سیستمی با seed بعدی
 *    هم‌زیست‌پذیر باشد (قبلاً ON CONFLICT(name) با PK تصادم می‌کرد).
 *  - نقش سیستمیِ «حذف‌شده» باز‌نمی‌گردد (tombstone در system_settings) —
 *    حذف واقعی است، نه دکمهٔ فیک که seed دوباره بیاورد.
 *  - مجوزدهی superadmin فقط وقتی ردیف نقش موجود است (پس از حذفِ بی‌کاربرِ
 *    آن، seed خطای FK نمی‌دهد؛ ویزارد هنگام ساخت اولین مدیر کل ردیف را بازمی‌سازد). */
func (s *Store) seedMultiuser() error {
        for _, p := range permissionCatalog {
                if _, err := s.db.Exec("INSERT INTO permissions(key,description) VALUES(?,?) "+
                        "ON CONFLICT(key) DO UPDATE SET description=excluded.description", p.Key, p.Desc); err != nil {
                        return fmt.Errorf("ثبت مجوز %s: %w", p.Key, err)
                }
        }
        for _, r := range systemRoles {
                if s.roleDeleted(r.ID) {
                        continue /* نقش سیستمی حذف‌شده عمداً باز‌نمی‌گردد */
                }
                if _, err := s.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,?,?,?) "+
                        "ON CONFLICT(id) DO NOTHING",
                        r.ID, r.Name, r.System, r.Desc, time.Now().UTC().Format(time.RFC3339)); err != nil {
                        return fmt.Errorf("ثبت نقش سیستمی %s: %w", r.ID, err)
                }
        }
        /* مجوزهای نقش‌های سیستمی همیشه با کاتالوگ هم‌گام می‌شوند (superadmin = همه) */
        if s.roleExists(roleSuperAdmin) {
                for _, p := range permissionCatalog {
                        if _, err := s.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(?,?) "+
                                "ON CONFLICT(role_id,permission) DO NOTHING",
                                roleSuperAdmin, p.Key); err != nil {
                                return fmt.Errorf("مجوز superadmin %s: %w", p.Key, err)
                        }
                }
        }
        return nil
}

/* roleExists — آیا ردیف نقش با این id موجود است؟ */
func (s *Store) roleExists(id string) bool {
        var n int
        if err := s.db.QueryRow("SELECT COUNT(*) FROM roles WHERE id=?", id).Scan(&n); err != nil {
                return false
        }
        return n > 0
}

/* roleDeleted — tombstone نقش سیستمی حذف‌شده (کلید role_deleted:<id>) */
func (s *Store) roleDeleted(id string) bool {
        var n int
        if err := s.db.QueryRow("SELECT COUNT(*) FROM system_settings WHERE key=?", "role_deleted:"+id).Scan(&n); err != nil {
                return false
        }
        return n > 0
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
