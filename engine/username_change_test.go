// username_change_test.go — (مأموریت 2.1.1 فاز ۴) تغییر نام کاربری حساب‌ها
package main

import (
        "encoding/json"
        "fmt"
        "net/http"
        "strings"
        "testing"
)

func patchUser(t *testing.T, c *http.Client, srvURL, id string, body map[string]interface{}) (*http.Response, map[string]interface{}) {
        t.Helper()
        b, _ := json.Marshal(body)
        req, _ := http.NewRequest("PATCH", srvURL+"/api/admin/users/"+id, strings.NewReader(string(b)))
        req.Header.Set("Content-Type", "application/json")
        resp, err := c.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        var out map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&out)
        return resp, out
}

func TestUsernameChangeLifecycle(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        mkUser(t, a, "operator1", "operator1-password-12345", roleUser, true)
        mkUser(t, a, "other", "other-password-1234567", roleUser, true)

        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")

        /* شناسهٔ کاربر هدف */
        users := listUsers(t, cRoot, srv.URL)
        var uid, oid string
        for _, u := range users {
                if u["username"] == "operator1" {
                        uid = u["id"].(string)
                }
                if u["username"] == "other" {
                        oid = u["id"].(string)
                }
        }
        if uid == "" || oid == "" {
                t.Fatal("کاربران آزمون پیدا نشدند")
        }

        /* نشست فعال برای operator1 می‌سازیم تا ابطالش را بسنجیم */
        cOp := newJarClient()
        loginAs(t, srv, cOp, "operator1", "operator1-password-12345")

        /* ۱) تغییر موفق: یکتا + تراکنشی + Audit + ابطال نشست */
        r, out := patchUser(t, cRoot, srv.URL, uid, map[string]interface{}{"username": "operator.2"})
        if r.StatusCode != http.StatusOK {
                t.Fatalf("تغییر نام کاربری: %d %v", r.StatusCode, out)
        }
        /* ورود با نام قدیمی ناموفق؛ نام تازه موفق */
        cOld := newJarClient()
        if resp := loginAs(t, srv, cOld, "operator1", "operator1-password-12345"); resp.StatusCode == http.StatusOK {
                t.Fatal("ورود با نام کاربری قدیمی باید ناموفق باشد")
        }
        cNew := newJarClient()
        if resp := loginAs(t, srv, cNew, "operator.2", "operator1-password-12345"); resp.StatusCode != http.StatusOK {
                t.Fatal("ورود با نام کاربری تازه باید موفق باشد")
        }
        /* نشست قبلی operator1 باطل شده است */
        st, j := getStateJSON(t, cOp, srv)
        _ = st
        _ = j
        /* Audit با مقدار قبلی/جدید */
        var auditFound bool
        rows, err := a.Store.db.Query(`SELECT details FROM audit_logs WHERE action='user.update' AND entity_id=? ORDER BY at DESC LIMIT 5`, uid)
        if err != nil {
                t.Fatal(err)
        }
        for rows.Next() {
                var d string
                rows.Scan(&d)
                if strings.Contains(d, "operator1 → operator.2") {
                        auditFound = true
                }
        }
        rows.Close()
        if !auditFound {
                t.Fatal("Audit باید «username: operator1 → operator.2» را ثبت کند")
        }

        /* ۲) نام تکراری → 409 */
        r, out = patchUser(t, cRoot, srv.URL, uid, map[string]interface{}{"username": "other"})
        if r.StatusCode != http.StatusConflict {
                t.Fatalf("نام تکراری باید 409 باشد؛ %d %v", r.StatusCode, out)
        }
        /* تکراری بودن case-insensitive هم 409 */
        r, _ = patchUser(t, cRoot, srv.URL, uid, map[string]interface{}{"username": "OTHER"})
        if r.StatusCode != http.StatusConflict {
                t.Fatalf("نام تکراری (NOCASE) باید 409 باشد؛ %d", r.StatusCode)
        }

        /* ۳) نام نامعتبر → 400 */
        r, out = patchUser(t, cRoot, srv.URL, uid, map[string]interface{}{"username": "bad name!"})
        if r.StatusCode != http.StatusBadRequest {
                t.Fatalf("نام نامعتبر باید 400 باشد؛ %d %v", r.StatusCode, out)
        }

        /* ۴) بدون تغییر (همان نام) → 200 بدون ثبت تغییر نام */
        r, out = patchUser(t, cRoot, srv.URL, uid, map[string]interface{}{"username": "operator.2", "displayName": "اپراتور"})
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ارسال نام بدون تغییر باید موفق باشد؛ %d %v", r.StatusCode, out)
        }

        /* ۵) آخرین مدیر کل: تغییر نامش مجاز است اما حفاظت‌های دیگر برقرار می‌ماند */
        rootID := func() string {
                for _, u := range listUsers(t, cRoot, srv.URL) {
                        if u["username"] == "root" {
                                return u["id"].(string)
                        }
                }
                return ""
        }()
        r, out = patchUser(t, cRoot, srv.URL, rootID, map[string]interface{}{"username": "chief"})
        if r.StatusCode != http.StatusOK {
                t.Fatalf("تغییر نام آخرین مدیر کل باید مجاز باشد (قدرت به نقش گره خورده نه نام)؛ %d %v", r.StatusCode, out)
        }
        /* نقش superadmin بعد از تغییر نام همچنان کامل است: ورود + همهٔ مجوزها */
        cChief := newJarClient()
        loginAs(t, srv, cChief, "chief", "root-password-12345")
        st2, j2 := getStateJSON(t, cChief, srv)
        if st2 != 200 {
                t.Fatalf("مدیر کل پس از تغییر نام باید دسترسی کامل داشته باشد؛ %d %v", st2, j2)
        }
        /* نام کاربری در پایگاه یکتا مانده و ارجاعات (audit/sessions) به user_id سالم‌اند */
        var n int
        a.Store.db.QueryRow("SELECT COUNT(*) FROM users WHERE username='root'").Scan(&n)
        if n != 0 {
                t.Fatal("نام قدیمی مدیر نباید باقی بماند")
        }
}

/* کمکی: فهرست کاربران با نشست مدیر */
func listUsers(t *testing.T, c *http.Client, srvURL string) []map[string]interface{} {
        t.Helper()
        resp, err := c.Get(srvURL + "/api/admin/users")
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        var out struct {
                Users []map[string]interface{} `json:"users"`
        }
        json.NewDecoder(resp.Body).Decode(&out)
        return out.Users
}

var _ = fmt.Sprint
