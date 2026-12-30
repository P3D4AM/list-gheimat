// rbac.go — کنترل دسترسی نقش‌محور (بخش ۵ مأموریت)
//
// اصل: «پنهان‌کردن دکمه کنترل دسترسی نیست» — همهٔ بررسی‌ها در Backend و در
// Middleware مرکزی انجام می‌شود؛ UI فقط تجربهٔ کاربری را هموار می‌کند.
// سیاست: Deny by Default؛ نقش و مجوز فقط از نشست احراز‌هویت‌شدهٔ سمت سرور
// استخراج می‌شود، نه از هر داده‌ای که کلاینت می‌فرستد.
package main

import (
        "database/sql"
        "time"
)

/* ---------- کاتالوگ مجوزها (بخش ۵.۲) ---------- */

type permDef struct {
        Key  string `json:"key"`
        Desc string `json:"description"`
        Grp  string `json:"-"` /* فقط برای گروه‌بندی پنل مدیریت */
}

var permissionCatalog = []permDef{
        /* فضای کاری مشترک (مأموریت ۲.۱) — ایجاد اولین State مشترک */
        {"workspace.initialize", "ایجاد اولین فضای کاری مشترک (اولین ذخیره/مهاجرت)", "workspace"},
        /* دسته‌بندی‌ها */
        {"categories.view", "مشاهدهٔ دسته‌بندی‌ها", "categories"},
        {"categories.create", "ایجاد دسته‌بندی", "categories"},
        {"categories.update", "ویرایش دسته‌بندی", "categories"},
        {"categories.delete", "حذف دسته‌بندی", "categories"},
        /* محصولات */
        {"products.view", "مشاهدهٔ محصولات", "products"},
        {"products.create", "ثبت محصول", "products"},
        {"products.update", "ویرایش محصول", "products"},
        {"products.delete", "حذف محصول", "products"},
        {"products.images", "مدیریت تصاویر محصولات", "products"},
        {"products.import", "واردکردن اطلاعات", "products"},
        {"products.export", "خروجی گرفتن اطلاعات", "products"},
        /* لیست‌های قیمت */
        {"pricelists.view", "مشاهدهٔ لیست‌های قیمت", "pricelists"},
        {"pricelists.create", "ایجاد لیست قیمت", "pricelists"},
        {"pricelists.update", "ویرایش لیست قیمت", "pricelists"},
        {"pricelists.delete", "حذف لیست قیمت", "pricelists"},
        {"pricelists.format", "مدیریت تم و قالب‌بندی", "pricelists"},
        {"pricelists.preview", "پیش‌نمایش", "pricelists"},
        {"pricelists.publish", "انتشار و خروجی گرفتن لیست", "pricelists"},
        /* خروجی‌ها (هرکدام مستقل) */
        {"exports.pdf", "خروجی PDF", "exports"},
        {"exports.png", "خروجی PNG", "exports"},
        {"exports.zip", "خروجی ZIP", "exports"},
        {"exports.excel", "خروجی Excel", "exports"},
        {"exports.pptx", "خروجی PowerPoint", "exports"},
        {"exports.print", "چاپ", "exports"},
        /* شرکت و تنظیمات */
        {"company.view", "مشاهدهٔ اطلاعات شرکت", "company"},
        {"company.update", "ویرایش اطلاعات شرکت و لوگو", "company"},
        /* Backup و Restore */
        {"backup.view", "مشاهدهٔ پشتیبان‌ها", "backup"},
        {"backup.create", "ایجاد پشتیبان", "backup"},
        {"backup.download", "دانلود پشتیبان", "backup"},
        {"backup.restore", "بازیابی پشتیبان", "backup"},
        /* مدیریت کاربران */
        {"users.view", "مشاهدهٔ کاربران", "users"},
        {"users.create", "ایجاد کاربر", "users"},
        {"users.update", "ویرایش اطلاعات کاربر", "users"},
        {"users.disable", "فعال/غیرفعال‌کردن حساب", "users"},
        {"users.reset", "بازنشانی رمز عبور", "users"},
        {"sessions.view", "مشاهدهٔ نشست‌های فعال", "users"},
        {"sessions.revoke", "خاتمهٔ نشست", "users"},
        /* مدیریت نقش‌ها */
        {"roles.view", "مشاهدهٔ نقش‌ها", "roles"},
        {"roles.create", "ایجاد نقش سفارشی", "roles"},
        {"roles.update", "تخصیص مجوزهای نقش", "roles"},
        {"roles.delete", "حذف نقش استفاده‌نشده", "roles"},
        /* گزارش فعالیت */
        {"audit.view", "مشاهدهٔ گزارش فعالیت کاربران", "audit"},
        /* مدیریت سرور */
        {"server.status", "مشاهدهٔ وضعیت سرور", "server"},
        {"server.update", "تغییر تنظیمات عمومی سرور", "server"},
        {"network.manage", "فعال/غیرفعال‌کردن شبکه و TLS", "server"},
        /* (مأموریت 2.1.0 فاز ۴) WhatsApp */
        {"whatsapp.view", "مشاهدهٔ وضعیت و زمان‌بندی WhatsApp", "whatsapp"},
        {"whatsapp.manage", "مدیریت اتصال، زمان‌بندی و ارسال WhatsApp", "whatsapp"},
        /* (مأموریت 2.1.1 فاز ۱) نمایش مستقل تب‌های اصلی — مستقل از مجوز محتوا
           و عملیات؛ فقط «دیدن تب» را کنترل می‌کند. */
        {"tabs.company", "نمایش تب «شرکت و تنظیمات»", "tabs"},
        {"tabs.categories", "نمایش تب «دسته‌بندی‌ها»", "tabs"},
        {"tabs.products", "نمایش تب «محصولات»", "tabs"},
        {"tabs.preview", "نمایش تب «پیش‌نمایش و خروجی»", "tabs"},
        {"tabs.admin", "نمایش تب «مدیریت» (هر زیربخش مجوز خودش را می‌خواهد)", "tabs"},
        /* (مأموریت 2.1.1 فاز ۲) ردیف‌های مستقل شرکت و تنظیمات */
        {"settings.output.view", "مشاهدهٔ تنظیمات خروجی (واحد پول و عنوان سند)", "settings"},
        {"settings.output.update", "تغییر واحد پول و عنوان سند", "settings"},
        {"data.demo.view", "مشاهدهٔ وضعیت داده‌های نمونه", "data"},
        {"data.demo.manage", "بارگذاری دادهٔ نمونه / شروع از صفر", "data"},

}

/* ---------- نقش‌های سیستمی (بخش ۵.۱) ---------- */

const (
        roleSuperAdmin = "role-superadmin"
        roleAdmin      = "role-admin"
        roleUser       = "role-user"
)

type systemRole struct {
        ID     string
        Name   string
        System bool
        Desc   string
}

var systemRoles = []systemRole{
        {roleSuperAdmin, "مدیر کل", true, "همهٔ اختیارات سیستم؛ فقط با اختیار مدیر کل قابل اعطا"},
        {roleAdmin, "مدیر", true, "مجوزهای قابل تنظیم توسط مدیر کل"},
        {roleUser, "کاربر", true, "دسترسی محدود بر اساس مجوزهای تخصیصی"},
}

/* مجوزهای پیش‌فرض نقش «مدیر» و «کاربر» — مدیر کل بعداً قابل تنظیم می‌کند */
var defaultAdminPerms = []string{
        "tabs.company", "tabs.categories", "tabs.products", "tabs.preview", "tabs.admin",
        "categories.view", "categories.create", "categories.update", "categories.delete",
        "products.view", "products.create", "products.update", "products.delete",
        "products.images", "products.import", "products.export",
        "pricelists.view", "pricelists.create", "pricelists.update", "pricelists.delete",
        "pricelists.format", "pricelists.preview", "pricelists.publish",
        "exports.pdf", "exports.png", "exports.zip", "exports.excel", "exports.pptx", "exports.print",
        "company.view", "company.update",
        "settings.output.view", "settings.output.update",
        "data.demo.view", "data.demo.manage",
        "backup.view", "backup.create", "backup.download",
        "users.view", "users.create", "users.update", "users.disable", "users.reset",
        "server.status",
}

var defaultUserPerms = []string{
        "tabs.company", "tabs.categories", "tabs.products", "tabs.preview",
        "categories.view", "products.view", "pricelists.view",
        "pricelists.preview", "pricelists.publish",
        "exports.pdf", "exports.png", "exports.excel", "exports.print",
        "company.view",
        "settings.output.view", "data.demo.view",
}

/* seedDefaultRolePerms: مجوزهای پیش‌فرض نقش‌های سیستمی
   (2.1.0 فاز ۳) نقش حذف‌شده → مجوزها هم دوباره seed نمی‌شوند (بازگشت‌ناپذیری حذف).
   (2.1.1 فاز ۲) هر نقش فقط «یک بار» پیش‌فرض می‌گیرد (نشانگر role_defaults_seeded
   در system_settings). در 2.1.0 این تابع در هر راه‌اندازی مجدداً پیش‌فرض‌ها را
   درج می‌کرد؛ یعنی حذف یک مجوز پیش‌فرض از نقش سیستمی پس از ری‌استارت
   بی‌صدا بازمی‌گشت — نقض «اعمال تغییر مجوزها بدون ساخت مجدد نقش».
   برای نقش‌های موجودِ ارتقا‌یافته، نشانگر در مهاجرت v5 ثبت می‌شود؛ بنابراین
   فقط نصب تازه seed می‌شود و مجموعهٔ مجوزهای هر نقش پس از اولین seed،
   قطعیاً در اختیار مدیر است. */
func (s *Store) seedDefaultRolePerms() error {
        sets := map[string][]string{roleAdmin: defaultAdminPerms, roleUser: defaultUserPerms}
        for role, perms := range sets {
                if s.roleDeleted(role) || !s.roleExists(role) {
                        continue
                }
                var seeded int
                if err := s.db.QueryRow("SELECT COUNT(*) FROM system_settings WHERE key=?",
                        "role_defaults_seeded:"+role).Scan(&seeded); err != nil {
                        return err
                }
                if seeded > 0 {
                        continue /* قبلاً seed شده — تغییرات مدیر مرجع است */
                }
                for _, p := range perms {
                        if _, err := s.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(?,?) "+
                                "ON CONFLICT(role_id,permission) DO NOTHING", role, p); err != nil {
                                return err
                        }
                }
                if _, err := s.db.Exec("INSERT INTO system_settings(key,value) VALUES(?,?)",
                        "role_defaults_seeded:"+role, "1"); err != nil {
                        return err
                }
        }
        return nil
}

/* ---------- کاربر در نشست ---------- */

type SessionUser struct {
        ID             string          `json:"id"`
        Username       string          `json:"username"`
        DisplayName    string          `json:"displayName"`
        RoleID         string          `json:"-"`
        RoleName       string          `json:"roleName"`
        IsSuperAdmin   bool            `json:"isSuperAdmin"`
        MustChangePass bool            `json:"mustChangePassword"`
        EffectivePerms map[string]bool `json:"-"`
        SessionID      string          `json:"-"`
}

func (u *SessionUser) Can(perm string) bool {
        if u == nil {
                return false
        }
        if u.IsSuperAdmin {
                return true /* تنها نقش با مجوز کامل غیرقابل‌محدودسازی */
        }
        return u.EffectivePerms[perm]
}

/* computeEffectivePerms: مجوز مؤثر = (مجوزهای نقش) ادغام (Overrideهای کاربر) */
func (s *Store) computeEffectivePerms(userID, roleID string, isSuper bool) (map[string]bool, error) {
        if isSuper {
                out := map[string]bool{}
                for _, p := range permissionCatalog {
                        out[p.Key] = true
                }
                return out, nil
        }
        out := map[string]bool{}
        rows, err := s.db.Query("SELECT permission FROM role_permissions WHERE role_id=?", roleID)
        if err != nil {
                return nil, err
        }
        for rows.Next() {
                var p string
                if err := rows.Scan(&p); err != nil {
                        rows.Close()
                        return nil, err
                }
                out[p] = true
        }
        rows.Close()
        orows, err := s.db.Query("SELECT permission, allowed FROM user_permission_overrides WHERE user_id=?", userID)
        if err != nil {
                return nil, err
        }
        defer orows.Close()
        for orows.Next() {
                var p string
                var allowed bool
                if err := orows.Scan(&p, &allowed); err != nil {
                        return nil, err
                }
                if allowed {
                        out[p] = true
                } else {
                        delete(out, p)
                }
        }
        return out, nil
}

/* loadSessionUser از user_id (بدون داده‌ی کلاینت) */
func (s *Store) loadSessionUser(userID string) (*SessionUser, error) {
        var u SessionUser
        var isActive bool
        err := s.db.QueryRow(`SELECT u.id, u.username, u.display_name, u.role_id, u.must_change_password,
                u.is_active, r.name, r.id = ?
                FROM users u JOIN roles r ON r.id = u.role_id WHERE u.id=?`,
                roleSuperAdmin, userID).Scan(&u.ID, &u.Username, &u.DisplayName, &u.RoleID,
                &u.MustChangePass, &isActive, &u.RoleName, &u.IsSuperAdmin)
        if err != nil {
                return nil, err
        }
        if !isActive {
                return nil, sql.ErrNoRows /* حساب غیرفعال = نشست نامعتبر */
        }
        perms, err := s.computeEffectivePerms(u.ID, u.RoleID, u.IsSuperAdmin)
        if err != nil {
                return nil, err
        }
        u.EffectivePerms = perms
        return &u, nil
}

/* ---------- قواعد حفاظتی SuperAdmin (بخش ۵.۱) ---------- */

func (s *Store) countActiveSuperAdmins() (int, error) {
        var n int
        err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role_id=? AND is_active=1`, roleSuperAdmin).Scan(&n)
        return n, err
}

/* ---------- Audit Log (بخش ۹) ---------- */

func (s *Store) auditWithError(userID, username, action, entity, entityID, ip, result, details string) error {
	_, err := s.db.Exec(`INSERT INTO audit_logs(user_id,username,action,entity,entity_id,at,ip,result,details)
		VALUES(?,?,?,?,?,?,?,?,?)`, userID, username, action, entity, entityID,
		time.Now().UTC().Format(time.RFC3339), ip, result, details)
	return err
}

func (s *Store) audit(userID, username, action, entity, entityID, ip, result, details string) {
        _, _ = s.db.Exec(`INSERT INTO audit_logs(user_id,username,action,entity,entity_id,at,ip,result,details)
                VALUES(?,?,?,?,?,?,?,?,?)`,
                userID, username, action, entity, entityID,
                time.Now().UTC().Format(time.RFC3339), ip, result, details)
}

/* (مأموریت GUI ۲.۱) شمار نشست‌های فعال — برای نمایش وضعیت سرور */
func (s *Store) activeSessionCount() (int, error) {
        var n int
        err := s.db.QueryRow(`SELECT COUNT(*) FROM sessions
                WHERE revoked_at IS NULL AND expires_at > ?`,
                time.Now().UTC().Format(time.RFC3339)).Scan(&n)
        return n, err
}
