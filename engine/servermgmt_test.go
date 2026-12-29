// servermgmt_test.go — تست‌های مأموریت GUI: Wizard، چرخهٔ حیات سرور، شبکه،
// نشست‌ها/گزارش تکمیلی (بخش ۸ تست‌های الزامی)
package main

import (
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "net/http/httptest"
        "os"
        "path/filepath"
        "strings"
        "testing"
        "time"
)

/* ---------- Wizard (بخش ۲.۴) ---------- */

func TestSetupStatusAPI(t *testing.T) {
        a, srv := newServerApp(t)
        _ = a
        resp, err := http.Get(srv.URL + "/api/setup/status")
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("setup status: %d", resp.StatusCode)
        }
        var m map[string]interface{}
        if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
                t.Fatal(err)
        }
        if m["setupPending"] != true || m["superAdmin"] != false {
                t.Fatalf("setupPending باید true باشد پیش از ساخت مدیر: %v", m)
        }
        if m["dbOk"] != true {
                t.Fatalf("دیتابیس سالم باید گزارش شود: %v", m)
        }
        if m["dataDir"] == nil || m["version"] == nil {
                t.Fatalf("فیلدهای لازم غایب: %v", m)
        }
        /* نباید دادهٔ حساس (توکن/رمز) در وضعیت باشد */
        delete(m, "dataDir")
        for k, v := range m {
                s := fmt.Sprint(v)
                if len(s) > 20 && strings.Contains(strings.ToLower(s), "argon2") {
                        t.Fatalf("دادهٔ حساس در setup status: %s", k)
                }
        }
}

func TestSetupTokenLoopbackOnly(t *testing.T) {
        a, srv := newServerApp(t)

        /* ۱) از راه دور → 403 */
        req := httptest.NewRequest("POST", "/api/setup/token", strings.NewReader(`{}`))
        req.RemoteAddr = "192.168.1.50:40000"
        rec := httptest.NewRecorder()
        a.handleSetupToken(rec, req)
        if rec.Code != http.StatusForbidden {
                t.Fatalf("توکن از راه دور باید 403 باشد: %d", rec.Code)
        }

        /* ۲) از خودِ سرور → توکن یک‌بارمصرف */
        client := newJarClient()
        resp, err := client.Post(srv.URL+"/api/setup/token", "application/json", strings.NewReader(`{}`))
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("توکن Loopback: %d", resp.StatusCode)
        }
        var out map[string]interface{}
        if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
                t.Fatal(err)
        }
        tok, _ := out["token"].(string)
        if len(tok) < 20 {
                t.Fatalf("توکن تولید نشد: %v", out)
        }
        /* توکن خام در DB نیست؛ فقط Hash */
        var cnt int
        if err := a.Store.db.QueryRow(
                "SELECT COUNT(*) FROM system_settings WHERE value=?", tok).Scan(&cnt); err != nil {
                t.Fatal(err)
        }
        if cnt != 0 {
                t.Fatal("توکن خام نباید در DB ذخیره شود")
        }

        /* ۳) پس از ساخت مدیر کل → 403 */
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        resp2, err := client.Post(srv.URL+"/api/setup/token", "application/json", strings.NewReader(`{}`))
        if err != nil {
                t.Fatal(err)
        }
        resp2.Body.Close()
        if resp2.StatusCode != http.StatusForbidden {
                t.Fatalf("پس از setup باید 403 باشد: %d", resp2.StatusCode)
        }
}

func TestSetupDataFolderValidation(t *testing.T) {
        a, _ := newServerApp(t)
        call := func(body, remote string) *httptest.ResponseRecorder {
                req := httptest.NewRequest("POST", "/api/setup/data-folder", strings.NewReader(body))
                req.RemoteAddr = remote
                rec := httptest.NewRecorder()
                a.handleSetupDataFolder(rec, req)
                return rec
        }

        /* از راه دور → رد */
        if rec := call(`{"path":"/tmp/x"}`, "192.168.1.5:1234"); rec.Code != 403 {
                t.Fatalf("تغییر مسیر از راه دور: %d", rec.Code)
        }

        /* زیرمجموعهٔ Data فعلی → رد */
        if rec := call(fmt.Sprintf(`{"path":%q}`, filepath.Join(a.Root, "sub")), "127.0.0.1:9"); rec.Code != 400 {
                t.Fatalf("مسیر تودرتو باید رد شود: %d", rec.Code)
        }

        /* مسیر تازه معتبر → restart=true */
        tmp := t.TempDir()
        target := filepath.Join(tmp, "newdata")
        rec := call(fmt.Sprintf(`{"path":%q}`, target), "127.0.0.1:9")
        if rec.Code != 200 {
                t.Fatalf("مسیر معتبر: %d %s", rec.Code, rec.Body.String())
        }
        var out map[string]interface{}
        if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
                t.Fatal(err)
        }
        if out["restart"] != true {
                t.Fatalf("تغییر مسیر باید restart بخواهد: %v", out)
        }
        /* پوشه‌های پایه ساخته شده‌اند */
        if st, err := os.Stat(filepath.Join(target, "database")); err != nil || !st.IsDir() {
                t.Fatal("پوشهٔ database در مسیر جدید ساخته نشد")
        }

        /* همان مسیر فعلی → بدون restart */
        rec = call(fmt.Sprintf(`{"path":%q}`, a.Root), "127.0.0.1:9")
        if rec.Code != 200 {
                t.Fatalf("مسیر فعلی: %d", rec.Code)
        }
        var same map[string]interface{}
        _ = json.NewDecoder(rec.Body).Decode(&same)
        if same["restart"] != false {
                t.Fatalf("همان مسیر نباید restart بخواهد: %v", same)
        }
}

/* ---------- چرخهٔ حیات (بخش ۲.۳) ---------- */

func TestServerRestartEndpoint(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)

        /* تزریق فرایند بازاجرای ساختگی */
        reexecCalled := false
        orig := reexecServerSelf
        reexecServerSelf = func(args []string) error {
                reexecCalled = true
                if len(args) == 0 || !strings.Contains(strings.Join(args, " "), "--server") {
                        t.Errorf("آرگومان‌های بازاجرا غلط: %v", args)
                }
                return nil
        }
        t.Cleanup(func() { reexecServerSelf = orig })

        client := newJarClient()
        loginAs(t, srv, client, "root", "pass-pass-pass-1")
        resp, err := client.Post(srv.URL+"/api/admin/server/restart", "application/json", nil)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("restart: %d", resp.StatusCode)
        }
        if !reexecCalled {
                t.Fatal("بازاجرای نمونهٔ جدید انجام نشد")
        }
        /* درخواست Restart ثبت شده است */
        wanted, _ := restartPending()
        if !wanted {
                t.Fatal("نیت restart ثبت نشد")
        }
        clearRestart()

        /* کاربر بدون مجوز → 403 */
        mkUser(t, a, "u2", "pass-pass-pass-2", roleUser, true)
        c2 := newJarClient()
        loginAs(t, srv, c2, "u2", "pass-pass-pass-2")
        resp2, err := c2.Post(srv.URL+"/api/admin/server/restart", "application/json", nil)
        if err != nil {
                t.Fatal(err)
        }
        resp2.Body.Close()
        if resp2.StatusCode != http.StatusForbidden {
                t.Fatalf("restart بدون مجوز باید 403 باشد: %d", resp2.StatusCode)
        }
}

func TestServerStopEndpoint(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        client := newJarClient()
        loginAs(t, srv, client, "root", "pass-pass-pass-1")

        resp, err := client.Post(srv.URL+"/api/admin/server/stop", "application/json", nil)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("stop: %d", resp.StatusCode)
        }
        /* کانال خاموشی پس از پاسخ بسته می‌شود (۲۵۰ms تأخیر) */
        select {
        case <-a.shutdown:
        case <-time.After(3 * time.Second):
                t.Fatal("خاموشی درخواستی هرگز فعال نشد")
        }
}

/* ---------- شبکه (بخش ۲.۱ و ۲.۲) ---------- */

func TestNetworkInterfacesEndpoint(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        client := newJarClient()
        loginAs(t, srv, client, "root", "pass-pass-pass-1")

        resp, err := client.Get(srv.URL + "/api/admin/network/interfaces")
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("interfaces: %d", resp.StatusCode)
        }
        var m map[string]interface{}
        if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
                t.Fatal(err)
        }
        list, _ := m["interfaces"].([]interface{})
        foundLoopback := false
        for _, it := range list {
                info := it.(map[string]interface{})
                if info["loopback"] == true {
                        foundLoopback = true
                }
        }
        if !foundLoopback {
                t.Fatalf("IP حلقهٔ برگشتی در فهرست نیست: %v", list)
        }

        /* کاربر عادی → 403 */
        mkUser(t, a, "u2", "pass-pass-pass-2", roleUser, true)
        c2 := newJarClient()
        loginAs(t, srv, c2, "u2", "pass-pass-pass-2")
        resp2, _ := c2.Get(srv.URL + "/api/admin/network/interfaces")
        resp2.Body.Close()
        if resp2.StatusCode != http.StatusForbidden {
                t.Fatalf("interfaces بدون مجوز: %d", resp2.StatusCode)
        }
        _ = a
}

func TestNetworkTestEndpoint(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        client := newJarClient()
        loginAs(t, srv, client, "root", "pass-pass-pass-1")

        resp, err := client.Post(srv.URL+"/api/admin/network/test", "application/json", nil)
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("nettest: %d", resp.StatusCode)
        }
        var m map[string]interface{}
        if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
                t.Fatal(err)
        }
        for _, k := range []string{"selfTests", "firewall", "note", "port", "enabled"} {
                if _, ok := m[k]; !ok {
                        t.Fatalf("فیلد %s در نتیجهٔ تست شبکه نیست: %v", k, m)
                }
        }
        /* در لینوکس فایروال windows پشتیبانی نمی‌شود — گزارش صادقانه */
        if m["firewallError"] == "" && m["firewall"] == nil {
                t.Fatal("وضعیت فایروال باید مقدار داشته باشد")
        }
}

func TestAdminServerStatusExtras(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        client := newJarClient()
        loginAs(t, srv, client, "root", "pass-pass-pass-1")

        resp, err := client.Get(srv.URL + "/api/admin/server")
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        var m map[string]interface{}
        if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
                t.Fatal(err)
        }
        for _, k := range []string{
                "localIPs", "activeSessions", "restartNeeded", "lastStartupError",
                "service", "mode", "transportWarning", "clientUrls",
        } {
                if _, ok := m[k]; !ok {
                        t.Fatalf("فیلد %s در وضعیت سرور نیست", k)
                }
        }
        if m["mode"] != "console" {
                t.Fatalf("حالت اجرا (غیر از سرویس) باید console باشد: %v", m["mode"])
        }
        if m["restartNeeded"] != false {
                t.Fatalf("بدون تغییر، نباید restart لازم باشد: %v", m["restartNeeded"])
        }
        if m["transportWarning"] == "" {
                t.Fatal("هشدار HTTP باید همیشه در حالت بدون TLS موجود باشد")
        }

        /* تغییر تنظیمات → restartNeeded=true در وضعیت تازه */
        body := `{"enabled":true,"listen":"127.0.0.1"}`
        req, _ := http.NewRequest("PATCH", srv.URL+"/api/admin/server", strings.NewReader(body))
        resp2, err := client.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp2.Body.Close()
        if resp2.StatusCode != 200 {
                t.Fatalf("PATCH سرور: %d", resp2.StatusCode)
        }
        resp3, _ := client.Get(srv.URL + "/api/admin/server")
        var m3 map[string]interface{}
        _ = json.NewDecoder(resp3.Body).Decode(&m3)
        resp3.Body.Close()
        if m3["restartNeeded"] != true {
                t.Fatalf("پس از تغییر bind، restartNeeded باید true باشد: %v", m3["restartNeeded"])
        }
        /* بازگرداندن برای تست‌های بعدی */
        req2, _ := http.NewRequest("PATCH", srv.URL+"/api/admin/server", strings.NewReader(`{"enabled":false}`))
        resp4, _ := client.Do(req2)
        resp4.Body.Close()
}

func TestDescribeCIDRHumanRange(t *testing.T) {
        m := describeCIDR("192.168.1.0/24")
        if m == nil || m["from"] != "192.168.1.0" || m["to"] != "192.168.1.255" || m["hosts"] != uint64(254) {
                t.Fatalf("بازهٔ CIDR غلط: %v", m)
        }
        if describeCIDR("not-a-cidr") != nil {
                t.Fatal("CIDR نامعتبر باید nil باشد")
        }
}

/* ---------- نشست‌ها و گزارش (بخش ۵) ---------- */

func TestSessionsRevokeAll(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        mkUser(t, a, "u1", "pass-pass-pass-2", roleUser, true)
        mkUser(t, a, "u2", "pass-pass-pass-3", roleUser, true)

        c0 := newJarClient()
        loginAs(t, srv, c0, "root", "pass-pass-pass-1")
        c1 := newJarClient()
        loginAs(t, srv, c1, "u1", "pass-pass-pass-2")
        c2 := newJarClient()
        loginAs(t, srv, c2, "u2", "pass-pass-pass-3")

        /* همه باید فعال باشند */
        var n int
        if err := a.Store.db.QueryRow(
                "SELECT COUNT(*) FROM sessions WHERE revoked_at IS NULL").Scan(&n); err != nil {
                t.Fatal(err)
        }
        if n < 3 {
                t.Fatalf("نشست‌های فعال: %d", n)
        }

        /* ابطال همه — نشست خودِ مدیر هم باطل می‌شود */
        req, _ := http.NewRequest("DELETE", srv.URL+"/api/admin/sessions", nil)
        resp, err := c0.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("revoke-all: %d", resp.StatusCode)
        }
        var out map[string]interface{}
        _ = json.NewDecoder(resp.Body).Decode(&out)
        if rev, _ := out["revoked"].(float64); rev < 3 {
                t.Fatalf("شمار ابطال: %v", out)
        }
        var n2 int
        if err := a.Store.db.QueryRow(
                "SELECT COUNT(*) FROM sessions WHERE revoked_at IS NULL").Scan(&n2); err != nil {
                t.Fatal(err)
        }
        if n2 != 0 {
                t.Fatalf("نشست فعال باقی مانده: %d", n2)
        }
        /* ثبت در گزارش فعالیت */
        var act int
        if err := a.Store.db.QueryRow(
                "SELECT COUNT(*) FROM audit_logs WHERE action='session.revoke_all'").Scan(&act); err != nil {
                t.Fatal(err)
        }
        if act != 1 {
                t.Fatalf("audit revoke_all: %d", act)
        }
}

func TestAuditResultFilterAndCSVExport(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        mkUser(t, a, "u1", "pass-pass-pass-2", roleUser, true)

        a.Store.audit("", "u1", "auth.login", "auth", "", "127.0.0.1", "ok", "ورود")
        a.Store.audit("", "u1", "perm.denied", "api", "/api/x", "127.0.0.1", "denied", "مجوز")
        a.Store.audit("", "u1", "user.update", "user", "u2", "127.0.0.1", "failed", "خطا")

        client := newJarClient()
        loginAs(t, srv, client, "root", "pass-pass-pass-1")

        /* فیلتر نتیجه */
        resp, err := client.Get(srv.URL + "/api/admin/audit?result=denied&limit=10")
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        var m map[string]interface{}
        _ = json.NewDecoder(resp.Body).Decode(&m)
        logs, _ := m["logs"].([]interface{})
        if len(logs) != 1 {
                t.Fatalf("فیلتر denied باید یک ردیف بدهد: %v", logs)
        }
        row := logs[0].(map[string]interface{})
        if row["action"] != "perm.denied" {
                t.Fatalf("ردیف غلط: %v", row)
        }

        /* خروجی CSV */
        resp2, err := client.Get(srv.URL + "/api/admin/audit?format=csv&limit=10")
        if err != nil {
                t.Fatal(err)
        }
        defer resp2.Body.Close()
        if ct := resp2.Header.Get("Content-Type"); !strings.Contains(ct, "text/csv") {
                t.Fatalf("Content-Type خروجی: %s", ct)
        }
        if cd := resp2.Header.Get("Content-Disposition"); !strings.Contains(cd, "listgheimat-audit.csv") {
                t.Fatalf("Content-Disposition: %s", cd)
        }
        body, _ := io.ReadAll(resp2.Body)
        if !strings.HasPrefix(string(body), "\ufeff") {
                t.Fatal("CSV باید با BOM شروع شود (اکسل فارسی)")
        }
        if !strings.Contains(string(body), "perm.denied") {
                t.Fatal("CSV باید ردیف‌های گزارش را داشته باشد")
        }

        /* کاربر بدون مجوز audit.view → 403 */
        c2 := newJarClient()
        loginAs(t, srv, c2, "u1", "pass-pass-pass-2")
        resp3, _ := c2.Get(srv.URL + "/api/admin/audit")
        resp3.Body.Close()
        if resp3.StatusCode != http.StatusForbidden {
                t.Fatalf("audit بدون مجوز: %d", resp3.StatusCode)
        }
}

func TestUsersListLastActivity(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        uid := mkUser(t, a, "u1", "pass-pass-pass-2", roleUser, true)
        a.Store.audit(uid, "u1", "products.update", "product", "p1", "127.0.0.1", "ok", "قیمت")

        client := newJarClient()
        loginAs(t, srv, client, "root", "pass-pass-pass-1")
        resp, err := client.Get(srv.URL + "/api/admin/users")
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        var m map[string]interface{}
        _ = json.NewDecoder(resp.Body).Decode(&m)
        users, _ := m["users"].([]interface{})
        found := false
        for _, it := range users {
                u := it.(map[string]interface{})
                if u["username"] == "u1" {
                        found = true
                        la, _ := u["lastActivityAt"].(string)
                        if la == "" {
                                t.Fatalf("آخرین فعالیت u1 خالی است: %v", u)
                        }
                }
        }
        if !found {
                t.Fatal("u1 در فهرست نیست")
        }
}

func TestCreateUserWithMustChangeFlag(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)
        client := newJarClient()
        loginAs(t, srv, client, "root", "pass-pass-pass-1")

        /* بدون الزام تغییر رمز */
        body := `{"username":"u1","displayName":"یکی","password":"pass-pass-pass-2","role":"role-user","mustChangePassword":false}`
        resp, err := client.Post(srv.URL+"/api/admin/users", "application/json", strings.NewReader(body))
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        if resp.StatusCode != 200 {
                b, _ := io.ReadAll(resp.Body)
                t.Fatalf("ایجاد کاربر: %d %s", resp.StatusCode, b)
        }
        var out map[string]interface{}
        _ = json.NewDecoder(resp.Body).Decode(&out)
        if out["mustChangePassword"] != false {
                t.Fatalf("پاسخ mustChangePassword: %v", out)
        }
        /* ورود → بدون الزام تغییر رمز */
        c1 := newJarClient()
        loginAs(t, srv, c1, "u1", "pass-pass-pass-2")
        respMe, err := c1.Get(srv.URL + "/api/auth/me")
        if err != nil {
                t.Fatal(err)
        }
        defer respMe.Body.Close()
        var meWrap map[string]interface{}
        _ = json.NewDecoder(respMe.Body).Decode(&meWrap)
        me, _ := meWrap["user"].(map[string]interface{})
        if me["mustChangePassword"] != false {
                t.Fatalf("me: %v", me)
        }

        /* الزام تغییر رمزِ کاربر موجود از طریق PATCH */
        var uid string
        if err := a.Store.db.QueryRow("SELECT id FROM users WHERE username='u1'").Scan(&uid); err != nil {
                t.Fatal(err)
        }
        req, _ := http.NewRequest("PATCH", srv.URL+"/api/admin/users/"+uid,
                strings.NewReader(`{"mustChangePassword":true}`))
        resp2, err := client.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp2.Body.Close()
        if resp2.StatusCode != 200 {
                t.Fatalf("PATCH mustChange: %d", resp2.StatusCode)
        }
        /* نشست قبلی باطل شده؛ ورود دوباره → الزام فعال */
        c2 := newJarClient()
        loginAs(t, srv, c2, "u1", "pass-pass-pass-2")
        respMe2, err := c2.Get(srv.URL + "/api/auth/me")
        if err != nil {
                t.Fatal(err)
        }
        var me2Wrap map[string]interface{}
        _ = json.NewDecoder(respMe2.Body).Decode(&me2Wrap)
        respMe2.Body.Close()
        me2, _ := me2Wrap["user"].(map[string]interface{})
        if me2["mustChangePassword"] != true {
                t.Fatalf("me پس از الزام: %v", me2)
        }
}
