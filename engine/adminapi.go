// adminapi.go — پنل مدیریت کاربران، نقش‌ها، نشست‌ها و گزارش فعالیت (بخش ۶ مأموریت)
//
// همهٔ بررسی‌ها سمت سرور؛ قواعد حفاظتی (بخش ۵.۱):
//   - آخرین مدیر کل فعال قابل حذف/غیرفعال‌سازی/تنزل نیست
//   - تغییر مدیران کل فقط به‌دست مدیر کل
//   - هر عمل مهم در Audit Log ثبت می‌شود
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

/* ---------- کاربران ---------- */

func (a *App) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.requirePerm("users.view", a.adminListUsers).ServeHTTP(w, r)
	case http.MethodPost:
		a.requirePerm("users.create", a.adminCreateUser).ServeHTTP(w, r)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (a *App) adminListUsers(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	roleF := r.URL.Query().Get("role")
	statusF := r.URL.Query().Get("status")
	rows, err := a.Store.db.Query(`SELECT u.id,u.username,u.display_name,u.role_id,r.name,u.is_active,
		u.must_change_password,u.created_at,u.last_login_at,
		(SELECT COUNT(*) FROM sessions s WHERE s.user_id=u.id AND s.revoked_at IS NULL AND s.expires_at>?) AS live_sessions
		FROM users u JOIN roles r ON r.id=u.role_id ORDER BY u.username`, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		writeErr(w, 500, "خطای دیتابیس")
		return
	}
	defer rows.Close()
	type userRow struct {
		ID, Username, DisplayName, RoleID, RoleName string
		Active, MustChange                          bool
		CreatedAt, LastLogin                        string
		LiveSessions                                int
	}
	list := []map[string]interface{}{}
	for rows.Next() {
		var x userRow
		var last sqlN
		if err := rows.Scan(&x.ID, &x.Username, &x.DisplayName, &x.RoleID, &x.RoleName, &x.Active,
			&x.MustChange, &x.CreatedAt, &last, &x.LiveSessions); err != nil {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(x.Username+" "+x.DisplayName), q) {
			continue
		}
		if roleF != "" && x.RoleID != roleF {
			continue
		}
		if statusF == "active" && !x.Active || statusF == "inactive" && x.Active {
			continue
		}
		list = append(list, map[string]interface{}{
			"id": x.ID, "username": x.Username, "displayName": x.DisplayName,
			"roleId": x.RoleID, "roleName": x.RoleName, "active": x.Active,
			"mustChangePassword": x.MustChange, "createdAt": x.CreatedAt,
			"lastLoginAt": last.s(), "activeSessions": x.LiveSessions,
		})
	}
	writeJSON(w, 200, map[string]interface{}{"users": list})
}

func (a *App) adminCreateUser(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	body, _ := readBody(r, 8192)
	var p struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		Role        string `json:"role"`
		Active      *bool  `json:"active"`
	}
	if json.Unmarshal(body, &p) != nil {
		writeErr(w, 400, "درخواست نامعتبر")
		return
	}
	username := sanitizeUsername(p.Username)
	if username == "" {
		writeErr(w, 400, "نام کاربری معتبر لازم است (حروف/رقم/نقطه/خط تیره).")
		return
	}
	if len(p.Password) < pwMinLen {
		writeErr(w, 400, fmt.Sprintf("رمز عبور اولیه باید حداقل %d کاراکتر باشد.", pwMinLen))
		return
	}
	role := p.Role
	if role == "" {
		role = roleUser
	}
	if !a.validRole(role) {
		writeErr(w, 400, "نقش معتبر نیست.")
		return
	}
	if role == roleSuperAdmin && !u.IsSuperAdmin {
		writeErr(w, 403, "اعطای نقش مدیر کل فقط به‌دست مدیر کل ممکن است.")
		return
	}
	hash, err := hashPasswordArgon2id(p.Password)
	if err != nil {
		writeErr(w, 500, "خطا در پردازش رمز")
		return
	}
	id := newID()
	now := time.Now().UTC().Format(time.RFC3339)
	active := true
	if p.Active != nil {
		active = *p.Active
	}
	ip, _ := clientMeta(r)
	if _, err := a.Store.db.Exec(`INSERT INTO users(id,username,display_name,password_hash,role_id,
		is_active,must_change_password,created_at,updated_at,created_by) VALUES(?,?,?,?,?,?,1,?,?,?)`,
		id, username, p.DisplayName, hash, role, active, now, now, u.Username); err != nil {
		writeErr(w, 400, "ایجاد کاربر ناموفق (نام کاربری تکراری؟)")
		return
	}
	a.Store.audit(u.ID, u.Username, "user.create", "user", id, ip, "ok", "username="+username+" role="+role)
	writeJSON(w, 200, map[string]interface{}{"ok": true, "id": id, "mustChangePassword": true})
}

func (a *App) handleAdminUserItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
	switch {
	case id == "":
		http.NotFound(w, r)
	case r.Method == http.MethodPatch:
		a.requirePerm("users.update", a.adminUpdateUser(id)).ServeHTTP(w, r)
	case r.Method == http.MethodDelete:
		a.requirePerm("users.update", a.adminDeleteUser(id)).ServeHTTP(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/reset-password"):
		a.requirePerm("users.reset", a.adminResetPassword(strings.TrimSuffix(id, "/reset-password"))).ServeHTTP(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/revoke-sessions"):
		a.requirePerm("sessions.revoke", a.adminRevokeUserSessions(strings.TrimSuffix(id, "/revoke-sessions"))).ServeHTTP(w, r)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (a *App) adminUpdateUser(id string) func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	return func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		body, _ := readBody(r, 16384)
		var p struct {
			DisplayName *string         `json:"displayName"`
			Role        *string         `json:"role"`
			Active      *bool           `json:"active"`
			Permissions map[string]bool `json:"permissions"`
		}
		if json.Unmarshal(body, &p) != nil {
			writeErr(w, 400, "درخواست نامعتبر")
			return
		}
		var targetRoleID, targetUsername string
		var targetActive bool
		if err := a.Store.db.QueryRow("SELECT role_id, username, is_active FROM users WHERE id=?", id).
			Scan(&targetRoleID, &targetUsername, &targetActive); err != nil {
			writeErr(w, 404, "کاربر پیدا نشد")
			return
		}
		isTargetSuper := targetRoleID == roleSuperAdmin
		if (isTargetSuper || (p.Role != nil && *p.Role == roleSuperAdmin)) && !u.IsSuperAdmin {
			writeErr(w, 403, "تغییر مدیران کل فقط به‌دست مدیر کل ممکن است.")
			return
		}
		ip, _ := clientMeta(r)
		if p.Role != nil {
			if !a.validRole(*p.Role) {
				writeErr(w, 400, "نقش معتبر نیست.")
				return
			}
			if isTargetSuper && *p.Role != roleSuperAdmin {
				if n, _ := a.Store.countActiveSuperAdmins(); n <= 1 {
					writeErr(w, 403, "آخرین مدیر کل قابل تنزل نیست.")
					return
				}
			}
		}
		if p.Active != nil && !*p.Active {
			if isTargetSuper {
				if n, _ := a.Store.countActiveSuperAdmins(); n <= 1 {
					writeErr(w, 403, "آخرین مدیر کل قابل غیرفعال‌سازی نیست.")
					return
				}
			}
			if id == u.ID {
				writeErr(w, 403, "غیرفعال‌کردن حساب خودتان مجاز نیست.")
				return
			}
		}
		changes := []string{}
		now := time.Now().UTC().Format(time.RFC3339)
		if p.DisplayName != nil {
			if _, err := a.Store.db.Exec("UPDATE users SET display_name=?, updated_at=? WHERE id=?", *p.DisplayName, now, id); err == nil {
				changes = append(changes, "displayName")
			}
		}
		if p.Role != nil && *p.Role != targetRoleID {
			if _, err := a.Store.db.Exec("UPDATE users SET role_id=?, updated_at=? WHERE id=?", *p.Role, now, id); err == nil {
				changes = append(changes, "role="+*p.Role)
			}
		}
		if p.Active != nil && *p.Active != targetActive {
			if _, err := a.Store.db.Exec("UPDATE users SET is_active=?, updated_at=? WHERE id=?", *p.Active, now, id); err == nil {
				changes = append(changes, fmt.Sprintf("active=%v", *p.Active))
				if !*p.Active {
					_ = a.revokeUserSessions(id, "")
				}
			}
		}
		if p.Permissions != nil {
			if err := a.setUserOverrides(id, p.Permissions); err == nil {
				changes = append(changes, "permissions")
				_ = a.revokeUserSessions(id, "") /* تغییر مجوز → نشست‌ها تازه می‌شوند (بخش ۶.۳) */
			}
		}
		a.Store.audit(u.ID, u.Username, "user.update", "user", id, ip, "ok", strings.Join(changes, ","))
		writeJSON(w, 200, map[string]interface{}{"ok": true, "changed": changes})
	}
}

func (a *App) adminDeleteUser(id string) func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	return func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		var targetRole, targetUsername string
		if err := a.Store.db.QueryRow("SELECT role_id, username FROM users WHERE id=?", id).
			Scan(&targetRole, &targetUsername); err != nil {
			writeErr(w, 404, "کاربر پیدا نشد")
			return
		}
		if targetRole == roleSuperAdmin {
			if !u.IsSuperAdmin {
				writeErr(w, 403, "حذف مدیر کل فقط به‌دست مدیر کل ممکن است.")
				return
			}
			if n, _ := a.Store.countActiveSuperAdmins(); n <= 1 {
				writeErr(w, 403, "آخرین مدیر کل قابل حذف نیست.")
				return
			}
		}
		if id == u.ID {
			writeErr(w, 403, "حذف حساب خودتان مجاز نیست.")
			return
		}
		ip, _ := clientMeta(r)
		if _, err := a.Store.db.Exec("DELETE FROM users WHERE id=?", id); err != nil {
			writeErr(w, 500, "حذف ناموفق")
			return
		}
		a.Store.audit(u.ID, u.Username, "user.delete", "user", id, ip, "ok", "username="+targetUsername)
		writeJSON(w, 200, map[string]interface{}{"ok": true})
	}
}

/* بازنشانی رمز: رمز موقت یک‌بارمصرف تولید و به مدیر (نه لاگ) نشان داده می‌شود */
func (a *App) adminResetPassword(id string) func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	return func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		var targetRole, targetUsername string
		if err := a.Store.db.QueryRow("SELECT role_id, username FROM users WHERE id=?", id).
			Scan(&targetRole, &targetUsername); err != nil {
			writeErr(w, 404, "کاربر پیدا نشد")
			return
		}
		if targetRole == roleSuperAdmin && !u.IsSuperAdmin {
			writeErr(w, 403, "بازنشانی رمز مدیر کل فقط به‌دست مدیر کل ممکن است.")
			return
		}
		temp, err := randomTempPassword()
		if err != nil {
			writeErr(w, 500, "خطا در تولید رمز")
			return
		}
		hash, err := hashPasswordArgon2id(temp)
		if err != nil {
			writeErr(w, 500, "خطا در پردازش رمز")
			return
		}
		if _, err := a.Store.db.Exec(
			"UPDATE users SET password_hash=?, must_change_password=1, updated_at=? WHERE id=?",
			hash, time.Now().UTC().Format(time.RFC3339), id); err != nil {
			writeErr(w, 500, "ذخیرهٔ رمز ناموفق")
			return
		}
		_ = a.revokeUserSessions(id, "")
		ip, _ := clientMeta(r)
		a.Store.audit(u.ID, u.Username, "user.reset_password", "user", id, ip, "ok", "target="+targetUsername)
		/* رمز موقت فقط در همین پاسخ نمایش داده می‌شود؛ در هیچ لاگی ثبت نمی‌شود */
		writeJSON(w, 200, map[string]interface{}{"ok": true, "tempPassword": temp, "mustChangePassword": true})
	}
}

func (a *App) adminRevokeUserSessions(id string) func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	return func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		if err := a.Store.db.QueryRow("SELECT id FROM users WHERE id=?", id).Scan(new(string)); err != nil {
			writeErr(w, 404, "کاربر پیدا نشد")
			return
		}
		_ = a.revokeUserSessions(id, "")
		ip, _ := clientMeta(r)
		a.Store.audit(u.ID, u.Username, "user.revoke_sessions", "user", id, ip, "ok", "")
		writeJSON(w, 200, map[string]interface{}{"ok": true})
	}
}

func (a *App) setUserOverrides(userID string, perms map[string]bool) error {
	if _, err := a.Store.db.Exec("DELETE FROM user_permission_overrides WHERE user_id=?", userID); err != nil {
		return err
	}
	for perm, allowed := range perms {
		if !a.knownPermission(perm) {
			continue
		}
		var v int
		if allowed {
			v = 1
		}
		if _, err := a.Store.db.Exec(
			"INSERT OR REPLACE INTO user_permission_overrides(user_id,permission,allowed) VALUES(?,?,?)",
			userID, perm, v); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) validRole(id string) bool {
	var n int
	if err := a.Store.db.QueryRow("SELECT COUNT(*) FROM roles WHERE id=?", id).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

func (a *App) knownPermission(key string) bool {
	for _, p := range permissionCatalog {
		if p.Key == key {
			return true
		}
	}
	return false
}

func randomTempPassword() (string, error) {
	const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 16)
	if _, err := readRand(b); err != nil {
		return "", err
	}
	out := make([]byte, 16)
	for i, v := range b {
		out[i] = alphabet[int(v)%len(alphabet)]
	}
	return string(out), nil
}

/* ---------- نقش‌ها و ماتریس مجوزها ---------- */

func (a *App) handleAdminRoles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.requirePerm("roles.view", a.adminListRoles).ServeHTTP(w, r)
	case http.MethodPost:
		a.requirePerm("roles.create", a.adminCreateRole).ServeHTTP(w, r)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (a *App) handleAdminRoleItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/roles/")
	switch {
	case id == "":
		http.NotFound(w, r)
	case r.Method == http.MethodPatch:
		a.requirePerm("roles.update", a.adminUpdateRole(id)).ServeHTTP(w, r)
	case r.Method == http.MethodDelete:
		a.requirePerm("roles.delete", a.adminDeleteRole(id)).ServeHTTP(w, r)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (a *App) adminListRoles(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	rows, err := a.Store.db.Query(`SELECT id,name,is_system,description,
		(SELECT COUNT(*) FROM users WHERE role_id=roles.id) AS user_count FROM roles ORDER BY is_system DESC, name`)
	if err != nil {
		writeErr(w, 500, "خطای دیتابیس")
		return
	}
	defer rows.Close()
	type roleOut struct {
		ID, Name, Desc string
		System         bool
		UserCount      int
		Permissions    []string `json:",omitempty"`
	}
	roles := []roleOut{}
	for rows.Next() {
		var x roleOut
		if rows.Scan(&x.ID, &x.Name, &x.System, &x.Desc, &x.UserCount) == nil {
			roles = append(roles, x)
		}
	}
	for i := range roles {
		if roles[i].ID == roleSuperAdmin {
			all := []string{}
			for _, p := range permissionCatalog {
				all = append(all, p.Key)
			}
			roles[i].Permissions = all
			continue
		}
		prows, err := a.Store.db.Query("SELECT permission FROM role_permissions WHERE role_id=? ORDER BY permission", roles[i].ID)
		if err != nil {
			continue
		}
		perms := []string{}
		for prows.Next() {
			var p string
			if prows.Scan(&p) == nil {
				perms = append(perms, p)
			}
		}
		prows.Close()
		roles[i].Permissions = perms
	}
	writeJSON(w, 200, map[string]interface{}{"roles": roles})
}

func (a *App) handleAdminPermissions(w http.ResponseWriter, r *http.Request) {
	a.requirePerm("roles.view", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		writeJSON(w, 200, map[string]interface{}{"permissions": permissionCatalog})
	}).ServeHTTP(w, r)
}

func (a *App) adminCreateRole(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	body, _ := readBody(r, 16384)
	var p struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if json.Unmarshal(body, &p) != nil {
		writeErr(w, 400, "درخواست نامعتبر")
		return
	}
	name := trimSpaces(p.Name)
	if name == "" || len(name) > 40 {
		writeErr(w, 400, "نام نقش لازم است (حداکثر ۴۰ نویسه).")
		return
	}
	id := newID()
	ip, _ := clientMeta(r)
	if _, err := a.Store.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,?,?)",
		id, name, p.Description, time.Now().UTC().Format(time.RFC3339)); err != nil {
		writeErr(w, 400, "ایجاد نقش ناموفق (نام تکراری؟)")
		return
	}
	for _, perm := range p.Permissions {
		if a.knownPermission(perm) {
			_, _ = a.Store.db.Exec("INSERT OR IGNORE INTO role_permissions(role_id,permission) VALUES(?,?)", id, perm)
		}
	}
	a.Store.audit(u.ID, u.Username, "role.create", "role", id, ip, "ok", "name="+name)
	writeJSON(w, 200, map[string]interface{}{"ok": true, "id": id})
}

func (a *App) adminUpdateRole(id string) func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	return func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		var isSystem bool
		if err := a.Store.db.QueryRow("SELECT is_system FROM roles WHERE id=?", id).Scan(&isSystem); err != nil {
			writeErr(w, 404, "نقش پیدا نشد")
			return
		}
		if id == roleSuperAdmin {
			writeErr(w, 403, "مجوزهای مدیر کل قابل تغییر نیست.")
			return
		}
		body, _ := readBody(r, 32768)
		var p struct {
			Description *string   `json:"description"`
			Permissions *[]string `json:"permissions"`
		}
		if json.Unmarshal(body, &p) != nil {
			writeErr(w, 400, "درخواست نامعتبر")
			return
		}
		ip, _ := clientMeta(r)
		if p.Description != nil {
			_, _ = a.Store.db.Exec("UPDATE roles SET description=? WHERE id=?", *p.Description, id)
		}
		if p.Permissions != nil {
			if _, err := a.Store.db.Exec("DELETE FROM role_permissions WHERE role_id=?", id); err != nil {
				writeErr(w, 500, "خطای دیتابیس")
				return
			}
			for _, perm := range *p.Permissions {
				if a.knownPermission(perm) {
					_, _ = a.Store.db.Exec("INSERT OR IGNORE INTO role_permissions(role_id,permission) VALUES(?,?)", id, perm)
				}
			}
			/* نشست‌های کاربران این نقست باطل تا مجوز تازه اعمال شود (بخش ۶.۳) */
			_, _ = a.Store.db.Exec(`UPDATE sessions SET revoked_at=? WHERE user_id IN
				(SELECT id FROM users WHERE role_id=?) AND revoked_at IS NULL`,
				time.Now().UTC().Format(time.RFC3339), id)
		}
		a.Store.audit(u.ID, u.Username, "role.update", "role", id, ip, "ok", "")
		writeJSON(w, 200, map[string]interface{}{"ok": true})
	}
}

func (a *App) adminDeleteRole(id string) func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	return func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		var isSystem bool
		var count int
		if err := a.Store.db.QueryRow("SELECT is_system,(SELECT COUNT(*) FROM users WHERE role_id=?) FROM roles WHERE id=?", id, id).
			Scan(&isSystem, &count); err != nil {
			writeErr(w, 404, "نقش پیدا نشد")
			return
		}
		if isSystem {
			writeErr(w, 403, "نقش‌های سیستمی قابل حذف نیستند.")
			return
		}
		if count > 0 {
			writeErr(w, 403, "این نقش به کاربران اختصاص یافته است و حذفنش مجاز نیست.")
			return
		}
		ip, _ := clientMeta(r)
		if _, err := a.Store.db.Exec("DELETE FROM roles WHERE id=?", id); err != nil {
			writeErr(w, 500, "حذف ناموفق")
			return
		}
		a.Store.audit(u.ID, u.Username, "role.delete", "role", id, ip, "ok", "")
		writeJSON(w, 200, map[string]interface{}{"ok": true})
	}
}

/* ---------- نشست‌ها (نمای مدیر) ---------- */

func (a *App) handleAdminSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	a.requirePerm("sessions.view", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		rows, err := a.Store.db.Query(`SELECT s.id, s.user_id, u.username, u.display_name, s.created_at,
			s.last_seen_at, s.expires_at, s.ip, s.user_agent
			FROM sessions s JOIN users u ON u.id=s.user_id
			WHERE s.revoked_at IS NULL AND s.expires_at>? ORDER BY s.last_seen_at DESC`,
			time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			writeErr(w, 500, "خطای دیتابیس")
			return
		}
		defer rows.Close()
		list := []map[string]interface{}{}
		for rows.Next() {
			var sid, uid, uname, disp, created, last, expires, ip, ua string
			if rows.Scan(&sid, &uid, &uname, &disp, &created, &last, &expires, &ip, &ua) == nil {
				list = append(list, map[string]interface{}{
					"id": sid, "userId": uid, "username": uname, "displayName": disp,
					"createdAt": created, "lastSeenAt": last, "expiresAt": expires,
					"ip": ip, "userAgent": shortUA(ua),
				})
			}
		}
		writeJSON(w, 200, map[string]interface{}{"sessions": list})
	}).ServeHTTP(w, r)
}

func (a *App) handleAdminSessionItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	sid := strings.TrimPrefix(r.URL.Path, "/api/admin/sessions/")
	a.requirePerm("sessions.revoke", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		var uname string
		if err := a.Store.db.QueryRow(
			"SELECT u.username FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.id=?", sid).Scan(&uname); err != nil {
			writeErr(w, 404, "نشست پیدا نشد")
			return
		}
		_, _ = a.Store.db.Exec("UPDATE sessions SET revoked_at=? WHERE id=?",
			time.Now().UTC().Format(time.RFC3339), sid)
		ip, _ := clientMeta(r)
		a.Store.audit(u.ID, u.Username, "session.revoke", "session", sid, ip, "ok", "user="+uname)
		writeJSON(w, 200, map[string]interface{}{"ok": true})
	}).ServeHTTP(w, r)
}

/* ---------- گزارش فعالیت (بخش ۹) ---------- */

func (a *App) handleAdminAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	a.requirePerm("audit.view", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
		q := r.URL.Query()
		limit := 100
		if n := intQuery(q.Get("limit")); n > 0 && n <= 1000 {
			limit = n
		}
		offset := intQuery(q.Get("offset"))
		where, args := "1=1", []interface{}{}
		if v := q.Get("user"); v != "" {
			where += " AND (username=? OR user_id=?)"
			args = append(args, v, v)
		}
		if v := q.Get("action"); v != "" {
			where += " AND action LIKE ?"
			args = append(args, v+"%")
		}
		if v := q.Get("from"); v != "" {
			where += " AND at >= ?"
			args = append(args, v)
		}
		if v := q.Get("to"); v != "" {
			where += " AND at <= ?"
			args = append(args, v)
		}
		args = append(args, limit, offset)
		rows, err := a.Store.db.Query(`SELECT id,user_id,username,action,entity,entity_id,at,ip,result,details
			FROM audit_logs WHERE `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
		if err != nil {
			writeErr(w, 500, "خطای دیتابیس")
			return
		}
		defer rows.Close()
		list := []map[string]interface{}{}
		for rows.Next() {
			var id int
			var uid, uname, action, entity, entityID, at, ip, result, details string
			if rows.Scan(&id, &uid, &uname, &action, &entity, &entityID, &at, &ip, &result, &details) == nil {
				list = append(list, map[string]interface{}{
					"id": id, "userId": uid, "username": uname, "action": action, "entity": entity,
					"entityId": entityID, "at": at, "ip": ip, "result": result, "details": details,
				})
			}
		}
		writeJSON(w, 200, map[string]interface{}{"logs": list})
	}).ServeHTTP(w, r)
}

/* ---------- وضعیت و تنظیمات سرور ---------- */

func (a *App) handleAdminServer(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.requirePerm("server.status", func(w http.ResponseWriter, r *http.Request, u *SessionUser) {
			writeJSON(w, 200, map[string]interface{}{
				"version": EngineVersion, "port": a.Port,
				"listen": a.Server.Listen, "enabled": a.Server.Enabled,
				"tls":                a.Server.TLSEnabled(),
				"publicHost":         a.Server.PublicHost,
				"allowedHosts":       a.Server.AllowedHosts,
				"sessionIdleMinutes": a.Server.SessionIdleMinutes,
				"sessionMaxHours":    a.Server.SessionMaxHours,
				"uptimeSec":          int(time.Since(a.startedAt).Seconds()),
				"dataDir":            a.Root,
			})
		}).ServeHTTP(w, r)
	case http.MethodPatch:
		a.requirePerm("network.manage", a.adminUpdateServer).ServeHTTP(w, r)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (a *App) adminUpdateServer(w http.ResponseWriter, r *http.Request, u *SessionUser) {
	body, _ := readBody(r, 16384)
	var p struct {
		Enabled            *bool     `json:"enabled"`
		Listen             *string   `json:"listen"`
		Port               *int      `json:"port"`
		PublicHost         *string   `json:"publicHost"`
		AllowedHosts       *[]string `json:"allowedHosts"`
		TLSCertFile        *string   `json:"tlsCertFile"`
		TLSKeyFile         *string   `json:"tlsKeyFile"`
		SessionIdleMinutes *int      `json:"sessionIdleMinutes"`
		SessionMaxHours    *int      `json:"sessionMaxHours"`
	}
	if json.Unmarshal(body, &p) != nil {
		writeErr(w, 400, "درخواست نامعتبر")
		return
	}
	ip, _ := clientMeta(r)
	changes := []string{}
	if p.Enabled != nil {
		a.Server.Enabled = *p.Enabled
		changes = append(changes, fmt.Sprintf("enabled=%v", *p.Enabled))
	}
	if p.Listen != nil {
		host := trimSpaces(*p.Listen)
		if host != "127.0.0.1" && host != "localhost" && host != "0.0.0.0" {
			/* IP مشخص interface — باید متعلق به همین ماشین باشد */
			if !a.isLocalIP(host) {
				writeErr(w, 400, "نشانی شنود باید 127.0.0.1 یا 0.0.0.0 یا IP همین ماشین باشد.")
				return
			}
		}
		a.Server.Listen = host
		changes = append(changes, "listen="+host)
	}
	if p.Port != nil {
		if *p.Port < 1024 || *p.Port > 65535 {
			writeErr(w, 400, "پورت باید بین ۱۰۲۴ و ۶۵۵۳۵ باشد.")
			return
		}
		a.Server.Port = *p.Port
		changes = append(changes, fmt.Sprintf("port=%d", *p.Port))
	}
	if p.PublicHost != nil {
		a.Server.PublicHost = trimSpaces(*p.PublicHost)
		changes = append(changes, "publicHost")
	}
	if p.AllowedHosts != nil {
		a.Server.AllowedHosts = *p.AllowedHosts
		changes = append(changes, "allowedHosts")
	}
	if p.TLSCertFile != nil {
		a.Server.TLSCertFile = trimSpaces(*p.TLSCertFile)
		changes = append(changes, "tlsCert")
	}
	if p.TLSKeyFile != nil {
		a.Server.TLSKeyFile = trimSpaces(*p.TLSKeyFile)
		changes = append(changes, "tlsKey")
	}
	if p.SessionIdleMinutes != nil {
		if *p.SessionIdleMinutes < 5 {
			writeErr(w, 400, "مهلت بی‌کاری حداقل ۵ دقیقه است.")
			return
		}
		a.Server.SessionIdleMinutes = *p.SessionIdleMinutes
		changes = append(changes, "sessionIdle")
	}
	if p.SessionMaxHours != nil {
		if *p.SessionMaxHours < 1 || *p.SessionMaxHours > 24*90 {
			writeErr(w, 400, "عمر حداکثری نشست باید بین ۱ ساعت و ۹۰ روز باشد.")
			return
		}
		a.Server.SessionMaxHours = *p.SessionMaxHours
		changes = append(changes, "sessionMax")
	}
	if err := saveServerConfig(a.Root, a.Server); err != nil {
		writeErr(w, 500, "ذخیرهٔ تنظیمات ناموفق")
		return
	}
	serverTrustedProxies = a.Server.TrustedProxies
	a.Store.audit(u.ID, u.Username, "server.settings", "server", "", ip, "ok", strings.Join(changes, ","))
	writeJSON(w, 200, map[string]interface{}{
		"ok": true, "changed": changes,
		"restartNeeded": containsAny(changes, "enabled", "listen", "port", "tlsCert", "tlsKey"),
	})
}

func containsAny(list []string, keys ...string) bool {
	for _, item := range list {
		for _, k := range keys {
			if strings.HasPrefix(item, k) {
				return true
			}
		}
	}
	return false
}

func intQuery(s string) int {
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}
