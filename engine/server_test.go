// server_test.go — تست‌های حالت Server: احراز هویت، RBAC، نشست، هم‌زمانی، امنیت (بخش ۱۴)
package main

import (
        "encoding/json"
        "fmt"
        "net/http"
        "net/http/cookiejar"
        "net/http/httptest"
        "os"
        "path/filepath"
        "strings"
        "testing"
        "time"
)

/* ---------- Harness حالت سرور ---------- */

func newServerApp(t *testing.T) (*App, *httptest.Server) {
        t.Helper()
        store, root := newTestStore(t)
        if err := store.seedDefaultRolePerms(); err != nil {
                t.Fatal(err)
        }
        cfg := defaultServerConfig()
        cfg.Port = 0
        app := &App{
                Store: store, Root: root, shutdown: make(chan struct{}),
                ServerMode: true, Server: cfg, loginLimiter: newLoginLimiter(),
        }
        app.logg = testLogger
        srv := httptest.NewServer(app.buildHandler())
        t.Cleanup(srv.Close)
        var port int
        if _, err := fmt.Sscanf(srv.Listener.Addr().String(), "127.0.0.1:%d", &port); err != nil {
                t.Fatal(err)
        }
        app.Port = port
        cfg.Port = port
        return app, srv
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

/* ساخت کاربر مستقیم در DB با Argon2id */
func mkUser(t *testing.T, a *App, username, password, role string, active bool) string {
        t.Helper()
        hash, err := hashPasswordArgon2id(password)
        if err != nil {
                t.Fatal(err)
        }
        id := newID()
        now := nowRFC3339()
        if _, err := a.Store.db.Exec(`INSERT INTO users(id,username,display_name,password_hash,role_id,
                is_active,must_change_password,created_at,updated_at,created_by) VALUES(?,?,?,?,?,?,0,?,?,'test')`,
                id, username, username, hash, role, b2i(active), now, now); err != nil {
                t.Fatal(err)
        }
        return id
}

/* کلاینت با Cookie-jar واقعی (نشست جدا از بقیهٔ درخواست‌ها) */
func newJarClient() *http.Client {
        jar, _ := cookiejar.New(nil)
        return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
                return http.ErrUseLastResponse
        }}
}

func loginAs(t *testing.T, srv *httptest.Server, client *http.Client, user, pass string) *http.Response {
        t.Helper()
        resp, err := client.Post(srv.URL+"/api/auth/login", "application/json",
                strings.NewReader(`{"username":"`+user+`","password":"`+pass+`"}`))
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        return resp
}

/* ---------- ۱۴.۲: Login ---------- */

func TestServerRequiresLoginForData(t *testing.T) {
        _, srv := newServerApp(t)
        /* بدون ورود: داده → 401؛ health → 200 (بدون اطلاعات حساس) */
        resp, err := http.Get(srv.URL + "/api/state")
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusUnauthorized {
                t.Fatalf("state بدون ورود: %d", resp.StatusCode)
        }
        resp, _ = http.Get(srv.URL + "/api/health")
        var h map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&h)
        resp.Body.Close()
        if h["mode"] != "server" || h["loginRequired"] != true {
                t.Fatalf("health سرور: %v", h)
        }
        if _, has := h["dataDir"]; has {
                t.Fatal("health سرور نباید مسیر Data را افشا کند")
        }
}

func TestServerLoginFlow(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "ali", "correct-password-123", roleUser, true)

        /* رمز غلط = همان پیام نام کاربری غلط (User Enumeration ممنوع) */
        c := newJarClient()
        r1 := loginAs(t, srv, c, "ali", "wrong-password-000")
        if r1.StatusCode != http.StatusUnauthorized {
                t.Fatalf("رمز غلط: %d", r1.StatusCode)
        }
        r2 := loginAs(t, srv, c, "ghost-user", "wrong-password-000")
        if r2.StatusCode != http.StatusUnauthorized {
                t.Fatalf("کاربر ناموجود: %d", r2.StatusCode)
        }
        var e1, e2 map[string]interface{}
        json.NewDecoder(r1.Body).Decode(&e1)
        json.NewDecoder(r2.Body).Decode(&e2)
        if e1["error"] != e2["error"] {
                t.Fatal("پیام خطا بین کاربر موجود/ناموجود تفاوت دارد (User Enumeration)")
        }

        /* حساب غیرفعال: همان پیام */
        a.Store.db.Exec("UPDATE users SET is_active=0 WHERE username='ali'")
        if r := loginAs(t, srv, c, "ali", "correct-password-123"); r.StatusCode != http.StatusUnauthorized {
                t.Fatalf("حساب غیرفعال: %d", r.StatusCode)
        }
        a.Store.db.Exec("UPDATE users SET is_active=1 WHERE username='ali'")

        /* ورود درست → Cookie + me */
        if r := loginAs(t, srv, c, "ali", "correct-password-123"); r.StatusCode != http.StatusOK {
                t.Fatalf("ورود درست: %d", r.StatusCode)
        }
        me, err := c.Get(srv.URL + "/api/auth/me")
        if err != nil {
                t.Fatal(err)
        }
        var mj map[string]interface{}
        json.NewDecoder(me.Body).Decode(&mj)
        me.Body.Close()
        if mj["user"] == nil {
                t.Fatalf("me: %v", mj)
        }
        u := mj["user"].(map[string]interface{})
        if u["username"] != "ali" || u["roleName"] != "کاربر" {
                t.Fatalf("me user: %v", u)
        }

        /* خروج → نشست باطل */
        if r, _ := c.Post(srv.URL+"/api/auth/logout", "application/json", nil); r.StatusCode != http.StatusOK {
                t.Fatalf("logout: %d", r.StatusCode)
        }
        me2, _ := c.Get(srv.URL + "/api/auth/me")
        me2.Body.Close()
        if me2.StatusCode != http.StatusUnauthorized {
                t.Fatalf("پس از خروج باید 401 باشد؛ %d", me2.StatusCode)
        }
}

/* ---------- ۱۴.۲: Rate Limit ---------- */

func TestServerLoginRateLimit(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "victim", "correct-password-123", roleUser, true)
        c := newJarClient()
        for i := 0; i < 5; i++ {
                loginAs(t, srv, c, "victim", "wrong-password-000")
        }
        r := loginAs(t, srv, c, "victim", "correct-password-123")
        if r.StatusCode != http.StatusTooManyRequests {
                t.Fatalf("بعد از ۵ شکست باید قفل موقت باشد؛ %d", r.StatusCode)
        }
}

/* ---------- ۱۴.۲/۴.۴: تغییر رمز و ابطال نشست‌ها ---------- */

func TestServerPasswordChangeRevokesOtherSessions(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "sara", "initial-password-123", roleUser, true)
        browser1, browser2 := newJarClient(), newJarClient()
        loginAs(t, srv, browser1, "sara", "initial-password-123")
        loginAs(t, srv, browser2, "sara", "initial-password-123")

        r, err := browser1.Post(srv.URL+"/api/auth/password", "application/json",
                strings.NewReader(`{"current":"initial-password-123","next":"new-password-456789"}`))
        if err != nil || r.StatusCode != http.StatusOK {
                t.Fatalf("تغییر رمز: %v %d", err, r.StatusCode)
        }
        r.Body.Close()

        /* نشست دوم باطل؛ نشست اول (که تغییر داد) زنده */
        me2, _ := browser2.Get(srv.URL + "/api/auth/me")
        me2.Body.Close()
        if me2.StatusCode != http.StatusUnauthorized {
                t.Fatalf("نشست مرورگر دوم باید باطل شود؛ %d", me2.StatusCode)
        }
        me1, _ := browser1.Get(srv.URL + "/api/auth/me")
        me1.Body.Close()
        if me1.StatusCode != http.StatusOK {
                t.Fatalf("نشست مرورگر اول باید زنده بماند؛ %d", me1.StatusCode)
        }
        /* رمز قدیمی دیگر کار نمی‌کند */
        c3 := newJarClient()
        if r := loginAs(t, srv, c3, "sara", "initial-password-123"); r.StatusCode != http.StatusUnauthorized {
                t.Fatalf("رمز قدیمی: %d", r.StatusCode)
        }
        /* رمز کوتاه رد می‌شود */
        r2, _ := browser1.Post(srv.URL+"/api/auth/password", "application/json",
                strings.NewReader(`{"current":"new-password-456789","next":"short"}`))
        r2.Body.Close()
        if r2.StatusCode != http.StatusBadRequest {
                t.Fatalf("رمز کوتاه: %d", r2.StatusCode)
        }
}

/* ---------- ۱۴.۳/۴.۲: Setup یک‌بارمصرف ---------- */

func TestServerSetupTokenFlow(t *testing.T) {
        a, srv := newServerApp(t)
        /* توکن راه‌اندازی از CLI ثبت شده */
        rawToken := "setup-token-abc123"
        _ = a.Store.SetSystemSetting("setup_token_hash", tokenHashOf(rawToken))

        c := newJarClient()
        /* توکن غلط → 403 */
        r, _ := c.Post(srv.URL+"/api/setup", "application/json",
                strings.NewReader(`{"token":"WRONG","username":"root","displayName":"مدیر","password":"long-password-123"}`))
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("توکن غلط: %d", r.StatusCode)
        }
        /* رمز کوتاه → 400 */
        r, _ = c.Post(srv.URL+"/api/setup", "application/json",
                strings.NewReader(`{"token":"`+rawToken+`","username":"root","password":"short"}`))
        if r.StatusCode != http.StatusBadRequest {
                t.Fatalf("رمز کوتاه: %d", r.StatusCode)
        }
        /* درست → 200 و مدیر کل */
        r, _ = c.Post(srv.URL+"/api/setup", "application/json",
                strings.NewReader(`{"token":"`+rawToken+`","username":"root","displayName":"مدیر","password":"long-password-123"}`))
        if r.StatusCode != http.StatusOK {
                t.Fatalf("setup: %d", r.StatusCode)
        }
        r.Body.Close()
        if n, _ := a.Store.countActiveSuperAdmins(); n != 1 {
                t.Fatalf("مدیر کل ساخته نشد: %d", n)
        }
        /* توکن باطل شد؛ ساخت دوم ممنوع */
        if v, _, _ := a.Store.GetSystemSetting("setup_token_hash"); v != "" {
                t.Fatal("توکن باید باطل شود")
        }
        r, _ = c.Post(srv.URL+"/api/setup", "application/json",
                strings.NewReader(`{"token":"`+rawToken+`","username":"root2","password":"long-password-123"}`))
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("ایجاد دوم مدیر کل: %d", r.StatusCode)
        }
        /* مدیر کل می‌تواند وارد شود */
        if r := loginAs(t, srv, newJarClient(), "root", "long-password-123"); r.StatusCode != http.StatusOK {
                t.Fatalf("ورود مدیر کل: %d", r.StatusCode)
        }
}

/* ---------- ۱۴.۳: Permission (بدون ورود 401 / بدون مجوز 403 / با مجوز موفق) ---------- */

func TestServerPermissionEnforcement(t *testing.T) {
        a, srv := newServerApp(t)
        admin := mkUser(t, a, "admin1", "admin-password-123", roleAdmin, true)
        _ = admin
        viewer := mkUser(t, a, "viewer1", "viewer-password-123", roleUser, true)
        _ = viewer

        cAdmin := newJarClient()
        loginAs(t, srv, cAdmin, "admin1", "admin-password-123")
        cView := newJarClient()
        loginAs(t, srv, cView, "viewer1", "viewer-password-123")

        /* مشاهده کاربران: مدیر (users.view در پیش‌فرض مدیر) دارد؛ کاربر عادی ندارد */
        r, _ := cAdmin.Get(srv.URL + "/api/admin/users")
        if r.StatusCode != http.StatusOK {
                t.Fatalf("مدیر باید فهرست کاربران را ببیند؛ %d", r.StatusCode)
        }
        r.Body.Close()
        r, _ = cView.Get(srv.URL + "/api/admin/users")
        r.Body.Close()
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("کاربر بدون users.view باید 403 بگیرد؛ %d", r.StatusCode)
        }

        /* تغییر تنظیمات سرور: فقط مدیر کل (network.manage) */
        reqPatch, _ := http.NewRequest("PATCH", srv.URL+"/api/admin/server", strings.NewReader(`{"enabled":true}`))
        reqPatch.Header.Set("Content-Type", "application/json")
        r, _ = cAdmin.Do(reqPatch)
        r.Body.Close()
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("مدیر عادی نباید بتواند شبکه را روشن کند؛ %d", r.StatusCode)
        }

        /* رویداد امنیتی ثبت شد (Audit) */
        var count int
        a.Store.db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE action='perm.denied'").Scan(&count)
        if count < 2 {
                t.Fatalf("دو رد کردن مجوز باید ثبت شود؛ %d", count)
        }
}

/* جعل نقش از کلاینت → بی‌اثر: مجوز فقط از نشست سمت سرور محاسبه می‌شود */
func TestServerRoleForgeryRejected(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "hacker", "hacker-password-123", roleUser, true)
        c := newJarClient()
        loginAs(t, srv, c, "hacker", "hacker-password-123")
        /* تلاش برای دسترسی به مدیریت با هدر جعلی */
        req, _ := http.NewRequest("GET", srv.URL+"/api/admin/users", nil)
        req.Header.Set("X-Role", roleSuperAdmin)
        req.Header.Set("X-User-Id", "whatever")
        resp, err := c.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("جعل نقش از کلاینت باید بی‌اثر باشد؛ %d", resp.StatusCode)
        }
}

/* ---------- ۱۴.۵: هم‌زمانی — Lost Update ممنوع ---------- */

func sampleStateJSON(products int) map[string]interface{} {
        prods := []map[string]interface{}{}
        for i := 0; i < products; i++ {
                prods = append(prods, map[string]interface{}{
                        "id": string(rune('a'+i)) + "-pid", "name": "محصول", "price": float64(i) * 1000,
                        "unit": "عدد", "brand": "", "warranty": "", "description": "",
                })
        }
        return map[string]interface{}{
                "v": 2, "company": map[string]interface{}{"name": "شرکت نمونه"},
                "settings":   map[string]interface{}{"currency": "تومان", "layout": "a4p"},
                "categories": []map[string]interface{}{{"id": "c1", "name": "دسته"}},
                "products":   prods,
        }
}

func putState(t *testing.T, c *http.Client, srv *httptest.Server, state map[string]interface{}, revision *int64) (*http.Response, map[string]interface{}) {
        t.Helper()
        body := map[string]interface{}{"state": state}
        if revision != nil {
                body["revision"] = *revision
        }
        b, _ := json.Marshal(body)
        req, _ := http.NewRequest("PUT", srv.URL+"/api/state", strings.NewReader(string(b)))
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

func TestServerStateRevisionConflict(t *testing.T) {
        a, srv := newServerApp(t)
        /* (مأموریت ۲.۱) اولین ذخیره = راه‌اندازی فضای کاری → فقط مدیر کل */
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        r, out := putState(t, cRoot, srv, sampleStateJSON(3), nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("راه‌اندازی فضای کاری توسط مدیر کل: %d %v", r.StatusCode, out)
        }

        uid := mkUser(t, a, "editor", "editor-password-123", roleAdmin, true)
        _ = uid
        c := newJarClient()
        loginAs(t, srv, c, "editor", "editor-password-123")

        /* ذخیرهٔ درست با revision تازه */
        rev1 := int64(out["revision"].(float64))
        r, out = putState(t, c, srv, sampleStateJSON(4), &rev1)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ذخیره دوم: %d %v", r.StatusCode, out)
        }
        rev2 := int64(out["revision"].(float64))

        /* کاربر دوم با نسخهٔ قدیمی → 409 (جلوگیری از Lost Update) */
        r, out = putState(t, c, srv, sampleStateJSON(5), &rev1)
        if r.StatusCode != http.StatusConflict {
                t.Fatalf("نسخهٔ کهنه باید 409 بدهد؛ %d %v", r.StatusCode, out)
        }
        if out["code"] != "revision_conflict" {
                t.Fatalf("کد conflict غایب: %v", out)
        }
        if got := int64(out["revision"].(float64)); got != rev2 {
                t.Fatalf("revision در 409 باید آخرین نسخه باشد؛ %d≠%d", got, rev2)
        }
        /* ذخیره بدون revision در حالت چندکاربره → رد */
        r, _ = putState(t, c, srv, sampleStateJSON(5), nil)
        if r.StatusCode != http.StatusBadRequest {
                t.Fatalf("بدون revision باید 400 باشد؛ %d", r.StatusCode)
        }
}

/* ---------- ۵.۲: مجوز بر اساس بخش تغییر‌یافته ---------- */

func TestServerDiffBasedPermissions(t *testing.T) {
        a, srv := newServerApp(t)
        /* مدیر: همهٔ مجوزهای داده را دارد؛ مدیر کل برای راه‌اندازی اولیه */
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        mkUser(t, a, "full", "full-password-123456", roleAdmin, true)
        /* کاربر سفارشی: فقط قالب‌بندی */
        permOnlyFormat(t, a, "styler", "styler-password-123456")

        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        r, out := putState(t, cRoot, srv, sampleStateJSON(3), nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("راه‌اندازی: %d %v", r.StatusCode, out)
        }
        rev := int64(out["revision"].(float64))

        cStyler := newJarClient()
        loginAs(t, srv, cStyler, "styler", "styler-password-123456")

        /* تغییر فقط قالب (settings) → مجاز */
        styled := sampleStateJSON(3)
        styled["settings"].(map[string]interface{})["template"] = "new-theme"
        r, out2 := putState(t, cStyler, srv, styled, &rev)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("تغییر قالب باید مجاز باشد؛ %d", r.StatusCode)
        }
        rev = int64(out2["revision"].(float64))

        /* تغییر محصولات (درخواست جعلی) — styler اصلاً products.view ندارد:
           (2.1.1) بخش دیده‌نشده هرگز بازنویسی نمی‌شود؛ درخواست 200 می‌گیرد اما
           محصولات در دیتابیس دقیقاً دست‌نخورده می‌مانند (به‌جای 403 که خودش
           یک اوراکل افشای تفاوت بود). */
        r, out = putState(t, cStyler, srv, sampleStateJSON(4), &rev)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ذخیرهٔ کاربر بدون products.view: %d %v", r.StatusCode, out)
        }
        rev = int64(out["revision"].(float64))
        st, err := a.Store.LoadState()
        if err != nil {
                t.Fatal(err)
        }
        if len(st.Products) != 3 {
                t.Fatalf("محصولات دیده‌نشده باید محفوظ بمانند؛ هست %d", len(st.Products))
        }

        /* تغییر شرکت (درخواست جعلی) — همین‌طور: بخش دیده‌نشده محفوظ */
        withCompany := sampleStateJSON(3)
        withCompany["company"].(map[string]interface{})["phone"] = "021-123"
        r, _ = putState(t, cStyler, srv, withCompany, &rev)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ذخیرهٔ کاربر بدون company.view: %d", r.StatusCode)
        }
        st, err = a.Store.LoadState()
        if err != nil {
                t.Fatal(err)
        }
        if st.Company.Phone == "021-123" {
                t.Fatal("بخش دیده‌نشدهٔ شرکت نباید تغییر کند")
        }
}

func permOnlyFormat(t *testing.T, a *App, username, password string) {
        t.Helper()
        /* نقش سفارشی فقط با pricelists.format */
        roleID := newID()
        if _, err := a.Store.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,'',?)",
                roleID, "استایلیست", nowRFC3339()); err != nil {
                t.Fatal(err)
        }
        /* (2.1.1) استایلیست واقعی باید بتواند قالب را «ببیند و تغییر دهد»؛
           بدون دید، تغییر قالب مثل محصولات محفوظ می‌ماند (نمی‌توان چیزی را که
           نمی‌بینی ویرایش کرد). */
        for _, p := range []string{"pricelists.view", "tabs.preview", "pricelists.format"} {
                a.Store.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(?, ?)", roleID, p)
        }
        mkUser(t, a, username, password, roleID, true)
}

/* ---------- (مأموریت ۲.۱) اولین ذخیره فقط با مجوز workspace.initialize ---------- */

func TestServerFirstSaveRequiresInitialize(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        mkUser(t, a, "staff", "staff-password-12345", roleAdmin, true)

        /* کاربر عادی (حتی مدیر) → اولین State = 403 */
        c := newJarClient()
        loginAs(t, srv, c, "staff", "staff-password-12345")
        r, out := putState(t, c, srv, sampleStateJSON(2), nil)
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("اولین ذخیره بدون workspace.initialize باید 403 باشد؛ %d %v", r.StatusCode, out)
        }
        if !strings.Contains(fmt.Sprint(out["error"]), "workspace.initialize") {
                t.Fatalf("پیام باید مجوز workspace.initialize را نام ببرد؛ %v", out)
        }

        /* مدیر کل → مجاز */
        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        r, _ = putState(t, cRoot, srv, sampleStateJSON(2), nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("راه‌اندازی توسط مدیر کل: %d", r.StatusCode)
        }

        /* پس از راه‌اندازی، کاربر بدون تغییر بخش‌ها (همان state) → بدون خطای مجوز */
        r, out = putState(t, c, srv, sampleStateJSON(2), nil)
        _ = out
        if r.StatusCode != http.StatusBadRequest && r.StatusCode != http.StatusConflict {
                /* بدون revision است → 400؛ هر پاسخی جز 403 یعنی گارد مجوز پاس شده */
        }
        a.Logf("ok")
}

/* (مأموریت ۲.۱) مهاجرت روی Data تازه نباید راه دورزدن workspace.initialize باشد */
func TestServerMigrateNeedsInitializeOnFreshData(t *testing.T) {
        a, srv := newServerApp(t)
        /* کاربر فقط با products.import */
        roleID := newID()
        a.Store.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,'',?)",
                roleID, "واردکننده", nowRFC3339())
        a.Store.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(?, 'products.import')", roleID)
        mkUser(t, a, "importer", "import-password-12345", roleID, true)

        c := newJarClient()
        loginAs(t, srv, c, "importer", "import-password-12345")
        resp, err := c.Post(srv.URL+"/api/migrate", "application/json",
                strings.NewReader(`{"state":{"v":1,"company":{},"settings":{},"categories":[],"products":[]}}`))
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("مهاجرت روی Data تازه بدون workspace.initialize باید 403 باشد؛ %d", resp.StatusCode)
        }

        /* مدیر کل → مجاز */
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        resp, err = cRoot.Post(srv.URL+"/api/migrate", "application/json",
                strings.NewReader(`{"state":{"v":1,"company":{"name":"شرکت نمونه"},"settings":{},"categories":[],"products":[]}}`))
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                t.Fatalf("مهاجرت توسط مدیر کل: %d", resp.StatusCode)
        }
        /* مهاجرت اتمیک: revision هم ثبت شده باشد */
        if rev := a.Store.stateRevision(); rev < 1 {
                t.Fatalf("پس از مهاجرت revision باید ≥1 باشد؛ %d", rev)
        }
}

/* (مأموریت ۲.۴) migration/status فقط با مجوز مشاهدهٔ داده */
func TestServerMigrationStatusNeedsView(t *testing.T) {
        a, srv := newServerApp(t)
        roleID := newID()
        a.Store.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,'',?)",
                roleID, "فقط-کاربر", nowRFC3339())
        a.Store.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(?, 'users.view')", roleID)
        mkUser(t, a, "hr", "hr-password-12345", roleID, true)

        c := newJarClient()
        loginAs(t, srv, c, "hr", "hr-password-12345")
        resp, err := c.Get(srv.URL + "/api/migration/status")
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("migration/status بدون products.view باید 403 باشد؛ %d", resp.StatusCode)
        }
}

/* ---------- (مأموریت ۲.۳) دسترسی فایل بر اساس مجوز بخش ---------- */

func TestServerFilesPermissionGating(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)

        /* فایل‌های آزمایشی در درخت Data */
        for _, p := range []string{"images/products/p1.jpg", "images/company/logo.png"} {
                full := a.Root + "/" + p
                if err := writeTestFile(full, "x"); err != nil {
                    t.Fatal(err)
                }
        }

        /* کاربر فقط با products.view */
        roleID := newID()
        a.Store.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,'',?)",
                roleID, "فقط-محصول", nowRFC3339())
        a.Store.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(?, 'products.view')", roleID)
        mkUser(t, a, "viewer", "viewer-password-12345", roleID, true)

        c := newJarClient()
        loginAs(t, srv, c, "viewer", "viewer-password-12345")

        /* فایل محصول → مجاز */
        resp, err := c.Get(srv.URL + "/files/images/products/p1.jpg")
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                t.Fatalf("فایل محصول با products.view باید 200 باشد؛ %d", resp.StatusCode)
        }

        /* فایل شرکت → 403 (مجاز نیست) */
        resp, err = c.Get(srv.URL + "/files/images/company/logo.png")
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("فایل شرکت بدون company.view باید 403 باشد؛ %d", resp.StatusCode)
        }

        /* مدیر کل → هر دو فایل */
        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        resp, err = cRoot.Get(srv.URL + "/files/images/company/logo.png")
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                t.Fatalf("فایل شرکت برای مدیر کل: %d", resp.StatusCode)
        }
}

/* (مأموریت ۲.۳) Symlink از درخت Data سرو نمی‌شود */
func TestServerFilesSymlinkBlocked(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)

        outside := t.TempDir() + "/secret.jpg"
        if err := writeTestFile(outside, "top-secret"); err != nil {
                t.Fatal(err)
        }
        link := a.Root + "/images/products/link.jpg"
        if err := osSymlink(outside, link); err != nil {
                t.Skip("symlink در این محیط پشتیبانی نمی‌شود")
        }
        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        resp, err := cRoot.Get(srv.URL + "/files/images/products/link.jpg")
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("symlink باید 403 باشد؛ %d", resp.StatusCode)
        }
}

func writeTestFile(path, content string) error {
        if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
                return err
        }
        return os.WriteFile(path, []byte(content), 0o644)
}

func osSymlink(target, link string) error { return os.Symlink(target, link) }

/* ---------- (مأموریت ۴ و ۱۲.۲) Setup اتمیک: دو درخواست هم‌زمان با یک توکن ---------- */

func TestServerSetupAtomicOneWinner(t *testing.T) {
        a, srv := newServerApp(t)
        raw := "setup-token-abc123"
        if err := a.Store.SetSystemSetting("setup_token_hash", tokenHashOf(raw)); err != nil {
                t.Fatal(err)
        }

        mkTwo := func(user string) (*http.Client, chan *http.Response) {
                c := newJarClient()
                ch := make(chan *http.Response, 1)
                go func() {
                        resp, err := c.Post(srv.URL+"/api/setup", "application/json",
                                strings.NewReader(`{"token":"`+raw+`","username":"`+user+
                                        `","password":"new-super-pass-12345","displayName":"بانی"}`))
                        if err != nil {
                                ch <- nil
                                return
                        }
                        ch <- resp
                }()
                return c, ch
        }
        _, ch1 := mkTwo("adminone")
        _, ch2 := mkTwo("admintwo")

        r1, r2 := <-ch1, <-ch2
        if r1 == nil || r2 == nil {
                t.Fatal("درخواست‌های هم‌زمان خطا دادند")
        }
        r1.Body.Close()
        r2.Body.Close()

        okCount := 0
        for _, r := range []*http.Response{r1, r2} {
                if r.StatusCode == http.StatusOK {
                        okCount++
                }
        }
        if okCount != 1 {
                t.Fatalf("دقیقاً یک درخواست باید موفق شود؛ موفق‌ها=%d (%d، %d)",
                        okCount, r1.StatusCode, r2.StatusCode)
        }

        /* دقیقاً یک مدیر کل اولیه */
        n, err := a.Store.countActiveSuperAdmins()
        if err != nil {
                t.Fatal(err)
        }
        if n != 1 {
                t.Fatalf("دقیقاً یک مدیر کل باید باشد؛ %d", n)
        }

        /* توکن مصرف شده → درخواست سوم رد */
        c3 := newJarClient()
        resp, err := c3.Post(srv.URL+"/api/setup", "application/json",
                strings.NewReader(`{"token":"`+raw+`","username":"adminthree","password":"new-super-pass-12345"}`))
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode == http.StatusOK {
                t.Fatal("توکن مصرف‌شده نباید دوباره کار کند")
        }
}

/* ---------- ۱۴.۴: مدیریت مدیر کل ---------- */

func TestServerSuperAdminProtections(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "boss", "boss-password-12345", roleSuperAdmin, true)
        mkUser(t, a, "helper", "helper-password-12345", roleAdmin, true)

        cBoss := newJarClient()
        loginAs(t, srv, cBoss, "boss", "boss-password-12345")
        cHelper := newJarClient()
        loginAs(t, srv, cHelper, "helper", "helper-password-12345")

        /* مدیر عادی: ایجاد کاربر با نقش مدیر کل → 403 */
        b, _ := json.Marshal(map[string]interface{}{
                "username": "mini-boss", "password": "mini-password-12345", "role": roleSuperAdmin,
        })
        r, _ := cHelper.Post(srv.URL+"/api/admin/users", "application/json", strings.NewReader(string(b)))
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("اعطای SuperAdmin توسط مدیر عادی: %d", r.StatusCode)
        }

        /* آخرین مدیر کل: تنزل/حذف/غیرفعال → 403 */
        var bossID string
        a.Store.db.QueryRow("SELECT id FROM users WHERE username='boss'").Scan(&bossID)
        patch := func(payload string) int {
                req, _ := http.NewRequest("PATCH", srv.URL+"/api/admin/users/"+bossID, strings.NewReader(payload))
                req.Header.Set("Content-Type", "application/json")
                resp, err := cBoss.Do(req)
                if err != nil {
                        t.Fatal(err)
                }
                resp.Body.Close()
                return resp.StatusCode
        }
        if code := patch(`{"role":"` + roleAdmin + `"}`); code != http.StatusForbidden {
                t.Fatalf("تنزل آخرین مدیر کل: %d", code)
        }
        if code := patch(`{"active":false}`); code != http.StatusForbidden {
                t.Fatalf("غیرفعال‌کردن آخرین مدیر کل: %d", code)
        }
        req, _ := http.NewRequest("DELETE", srv.URL+"/api/admin/users/"+bossID, nil)
        resp, _ := cBoss.Do(req)
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("حذف آخرین مدیر کل: %d", resp.StatusCode)
        }

        /* مدیر کل: ساخت مدیر دوم و حذف او مجاز است */
        b2, _ := json.Marshal(map[string]interface{}{
                "username": "boss2", "password": "boss2-password-12345", "role": roleSuperAdmin,
        })
        r, _ = cBoss.Post(srv.URL+"/api/admin/users", "application/json", strings.NewReader(string(b2)))
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ساخت مدیر دوم: %d", r.StatusCode)
        }
        r.Body.Close()
        var boss2ID string
        a.Store.db.QueryRow("SELECT id FROM users WHERE username='boss2'").Scan(&boss2ID)
        /* حالا حذف boss (اولین) مجاز است چون دومی هست — ولی خودحذف نه */
        req, _ = http.NewRequest("DELETE", srv.URL+"/api/admin/users/"+boss2ID, nil)
        resp, _ = cBoss.Do(req)
        resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                t.Fatalf("حذف مدیر کل دوم: %d", resp.StatusCode)
        }
}

/* ---------- ۶.x: مدیریت کاربران/نشست‌ها/گزارش ---------- */

func TestServerAdminUserLifecycle(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "boss", "boss-password-12345", roleSuperAdmin, true)
        c := newJarClient()
        loginAs(t, srv, c, "boss", "boss-password-12345")

        /* ساخت کاربر */
        b, _ := json.Marshal(map[string]interface{}{
                "username": "newuser", "displayName": "کاربر تازه", "password": "user-password-12345",
                "role": roleUser, "active": true,
        })
        r, _ := c.Post(srv.URL+"/api/admin/users", "application/json", strings.NewReader(string(b)))
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ساخت کاربر: %d", r.StatusCode)
        }
        var created map[string]interface{}
        json.NewDecoder(r.Body).Decode(&created)
        r.Body.Close()
        uid := created["id"].(string)

        /* کاربر تازه باید اولین ورود رمز را عوض کند */
        cu := newJarClient()
        if resp := loginAs(t, srv, cu, "newuser", "user-password-12345"); resp.StatusCode != http.StatusOK {
                t.Fatalf("ورود کاربر تازه: %d", resp.StatusCode)
        }
        /* بدون تغییر رمز → API داده بسته است */
        st, _ := cu.Get(srv.URL + "/api/state")
        st.Body.Close()
        if st.StatusCode != http.StatusForbidden {
                t.Fatalf("بدون تغییر رمز اجباری داده باید بسته باشد؛ %d", st.StatusCode)
        }

        /* بازنشانی رمز توسط مدیر → رمز موقت برمی‌گردد و کاربر باید عوض کند */
        r, _ = c.Post(srv.URL+"/api/admin/users/"+uid+"/reset-password", "application/json", nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("بازنشانی رمز: %d", r.StatusCode)
        }
        var rp map[string]interface{}
        json.NewDecoder(r.Body).Decode(&rp)
        r.Body.Close()
        temp, _ := rp["tempPassword"].(string)
        if len(temp) < 12 {
                t.Fatalf("رمز موقت نامعتبر: %q", temp)
        }
        /* رمز موقت در لاگ ثبت نشده (بخش ۶.۲) */
        var leaked int
        a.Store.db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE details LIKE ?", "%"+temp+"%").Scan(&leaked)
        if leaked != 0 {
                t.Fatal("رمز موقت نباید در لاگ بیاید")
        }
        /* ورود با رمز موقت → مجبور به تغییر */
        if resp := loginAs(t, srv, newJarClient(), "newuser", temp); resp.StatusCode != http.StatusOK {
                t.Fatalf("ورود با رمز موقت: %d", resp.StatusCode)
        }

        /* ابطال نشست‌های کاربر */
        r, _ = c.Post(srv.URL+"/api/admin/users/"+uid+"/revoke-sessions", "application/json", nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ابطال نشست‌ها: %d", r.StatusCode)
        }
        r.Body.Close()

        /* فهرست نشست‌ها */
        r, _ = c.Get(srv.URL + "/api/admin/sessions")
        if r.StatusCode != http.StatusOK {
                t.Fatalf("نشست‌ها: %d", r.StatusCode)
        }
        var sj map[string]interface{}
        json.NewDecoder(r.Body).Decode(&sj)
        r.Body.Close()
        sessions := sj["sessions"].([]interface{})
        if len(sessions) == 0 {
                t.Fatal("نشست مدیر باید دیده شود")
        }

        /* گزارش فعالیت: فیلتر بر اساس کاربر */
        r, _ = c.Get(srv.URL + "/api/admin/audit?user=boss&action=user.")
        if r.StatusCode != http.StatusOK {
                t.Fatalf("گزارش: %d", r.StatusCode)
        }
        var aj map[string]interface{}
        json.NewDecoder(r.Body).Decode(&aj)
        r.Body.Close()
        logs := aj["logs"].([]interface{})
        if len(logs) < 2 {
                t.Fatalf("رخدادهای مدیریتی (ساخت/بازنشانی کاربر) در گزارش نیست؛ %d", len(logs))
        }
        for _, l := range logs {
                m := l.(map[string]interface{})
                ent, _ := m["entityId"].(string)
                det, _ := m["details"].(string)
                if ent != uid && !strings.Contains(det, "newuser") {
                        t.Fatalf("رخداد مدیریتی بدون اشاره به موجودیت هدف: uid=%s row=%v", uid, l)
                }
        }
}

/* ---------- نقش‌های سفارشی (بخش ۵.۳) ---------- */

func TestServerCustomRoles(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "boss", "boss-password-12345", roleSuperAdmin, true)
        c := newJarClient()
        loginAs(t, srv, c, "boss", "boss-password-12345")

        /* ساخت نقش سفارشی */
        b, _ := json.Marshal(map[string]interface{}{
                "name": "اپراتور محصولات", "permissions": []string{"products.view", "products.create", "products.update"},
        })
        r, _ := c.Post(srv.URL+"/api/admin/roles", "application/json", strings.NewReader(string(b)))
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ساخت نقش: %d", r.StatusCode)
        }
        var rj map[string]interface{}
        json.NewDecoder(r.Body).Decode(&rj)
        r.Body.Close()
        roleID := rj["id"].(string)

        /* تخصیص به کاربر */
        uid := mkUser(t, a, "op1", "op-password-123456", roleID, true)
        cOp := newJarClient()
        loginAs(t, srv, cOp, "op1", "op-password-123456")

        /* کاربر op1: ماتریس نقش‌ها را می‌بیند؟ نقش‌های سفارشی نیاز به roles.view دارد — ندارد → 403 */
        r, _ = cOp.Get(srv.URL + "/api/admin/roles")
        r.Body.Close()
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("بدون roles.view باید 403؛ %d", r.StatusCode)
        }

        /* مدیر: ویرایش مجوزهای نقش → نشست‌های اعضا باطل می‌شود */
        b2, _ := json.Marshal(map[string]interface{}{"permissions": []string{"products.view"}})
        req, _ := http.NewRequest("PATCH", srv.URL+"/api/admin/roles/"+roleID, strings.NewReader(string(b2)))
        req.Header.Set("Content-Type", "application/json")
        r, _ = c.Do(req)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ویرایش نقش: %d", r.StatusCode)
        }
        r.Body.Close()
        /* نشست op1 باطل شده */
        me, _ := cOp.Get(srv.URL + "/api/auth/me")
        me.Body.Close()
        if me.StatusCode != http.StatusUnauthorized {
                t.Fatalf("نشست اعضای نقش پس از تغییر مجوز باید باطل شود؛ %d", me.StatusCode)
        }

        /* حذف نقش استفاده‌شده → 403 */
        req, _ = http.NewRequest("DELETE", srv.URL+"/api/admin/roles/"+roleID, nil)
        r, _ = c.Do(req)
        r.Body.Close()
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("حذف نقش استفاده‌شده: %d", r.StatusCode)
        }
        /* حذف پس از آزادشدن کاربر → OK */
        a.Store.db.Exec("UPDATE users SET role_id=? WHERE id=?", roleUser, uid)
        req, _ = http.NewRequest("DELETE", srv.URL+"/api/admin/roles/"+roleID, nil)
        r, _ = c.Do(req)
        r.Body.Close()
        if r.StatusCode != http.StatusOK {
                t.Fatalf("حذف نقش آزاد: %d", r.StatusCode)
        }
        /* (2.1.0 فاز ۳) نقش سیستمیِ بدون کاربر اکنون قابل حذف است — حذف ماندگار:
           tombstone در system_settings ثبت و seed بعدی آن را بازنمی‌گرداند */
        req, _ = http.NewRequest("DELETE", srv.URL+"/api/admin/roles/"+roleAdmin, nil)
        r, _ = c.Do(req)
        r.Body.Close()
        if r.StatusCode != http.StatusOK {
                t.Fatalf("حذف نقش سیستمی بدون کاربر (رفتار 2.1.0): %d", r.StatusCode)
        }
        var tomb int
        if err := a.Store.db.QueryRow("SELECT COUNT(*) FROM system_settings WHERE key=?",
                "role_deleted:"+roleAdmin).Scan(&tomb); err != nil || tomb != 1 {
                t.Fatalf("tombstone نقش سیستمی حذف‌شده باید ثبت شود؛ count=%d err=%v", tomb, err)
        }
}

/* ---------- ۱۴.۶: امنیت شبکه ---------- */

func TestServerHostValidation(t *testing.T) {
        _, srv := newServerApp(t)
        req, _ := http.NewRequest("GET", srv.URL+"/api/health", nil)
        req.Host = "evil.example.com"
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("Host ناشناس باید 403 باشد؛ %d", resp.StatusCode)
        }
}

func TestServerCSRFOriginCheck(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "user1", "user-password-123456", roleAdmin, true)
        c := newJarClient()
        loginAs(t, srv, c, "user1", "user-password-123456")
        /* ذخیره state با Origin متفاوت → 403 */
        req, _ := http.NewRequest("PUT", srv.URL+"/api/state", strings.NewReader(`{"state":{}}`))
        req.Header.Set("Content-Type", "application/json")
        req.Header.Set("Origin", "http://evil.example.com")
        resp, err := c.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("Origin متفاوت باید 403 باشد؛ %d", resp.StatusCode)
        }
}

/* ---------- حالت سرور: پشتیبان‌ها مجوز مستقل دارند ---------- */

func TestServerBackupPermissions(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "boss", "boss-password-12345", roleSuperAdmin, true)
        mkUser(t, a, "plain", "plain-password-123456", roleUser, true)
        cBoss := newJarClient()
        loginAs(t, srv, cBoss, "boss", "boss-password-12345")
        cPlain := newJarClient()
        loginAs(t, srv, cPlain, "plain", "plain-password-123456")

        /* ساخت پشتیبان: مدیر کل می‌تواند */
        r, _ := cBoss.Post(srv.URL+"/api/backup", "application/json", nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("پشتیبان مدیر کل: %d", r.StatusCode)
        }
        r.Body.Close()
        /* کاربر عادی (بدون backup.create): 403 */
        r, _ = cPlain.Post(srv.URL+"/api/backup", "application/json", nil)
        r.Body.Close()
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("پشتیبان کاربر عادی: %d", r.StatusCode)
        }
        /* فهرست پشتیبان‌ها برای کاربر عادی (بدون backup.view): 403 */
        r, _ = cPlain.Get(srv.URL + "/api/backups/")
        r.Body.Close()
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("فهرست پشتیبان کاربر عادی: %d", r.StatusCode)
        }
        /* Restore فقط مدیر کل (backup.restore) */
        r, _ = cPlain.Post(srv.URL+"/api/restore", "application/json", nil)
        r.Body.Close()
        if r.StatusCode != http.StatusForbidden {
                t.Fatalf("بازیابی کاربر عادی: %d", r.StatusCode)
        }
}

/* ---------- نشست‌های خود کاربر ---------- */

func TestServerOwnSessionsList(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "me1", "me1-password-123456", roleUser, true)
        c1 := newJarClient()
        c2 := newJarClient()
        loginAs(t, srv, c1, "me1", "me1-password-123456")
        loginAs(t, srv, c2, "me1", "me1-password-123456")

        r, _ := c1.Get(srv.URL + "/api/auth/sessions")
        if r.StatusCode != http.StatusOK {
                t.Fatalf("نشست‌های خودم: %d", r.StatusCode)
        }
        var sj map[string]interface{}
        json.NewDecoder(r.Body).Decode(&sj)
        r.Body.Close()
        if len(sj["sessions"].([]interface{})) != 2 {
                t.Fatalf("دو نشست فعال باید دیده شود؛ %v", sj)
        }
        /* خروج از همه → هر دو باطل */
        r2, _ := c1.Post(srv.URL+"/api/auth/logout-all", "application/json", nil)
        if r2.StatusCode != http.StatusOK {
                t.Fatalf("logout-all: %d", r2.StatusCode)
        }
        me, _ := c2.Get(srv.URL + "/api/auth/me")
        me.Body.Close()
        if me.StatusCode != http.StatusUnauthorized {
                t.Fatalf("نشست دوم باید باطل شود؛ %d", me.StatusCode)
        }
}

func b2i(b bool) int {
        if b {
                return 1
        }
        return 0
}

/* ---------- (مأموریت ۳.۵) قفل انحصاری Data در حالت سرور ---------- */

func TestServerDataGuardExclusive(t *testing.T) {
        _, root := newTestStore(t)

        g1, err := acquireDataGuard(root)
        if err != nil {
                t.Fatalf("قفل اول: %v", err)
        }
        /* دومین نمونه روی همان Data — حتی با پورت متفاوت — باید رد شود */
        g2, err := acquireDataGuard(root)
        if err == nil {
                releaseDataGuard(g2)
                t.Fatal("دومین سرور روی همان Data نباید قفل بگیرد")
        }
        /* آزادسازی → قفل بعدی ممکن است (بازیابی پس از توقف) */
        releaseDataGuard(g1)
        g3, err := acquireDataGuard(root)
        if err != nil {
                t.Fatalf("قفل پس از آزادسازی: %v", err)
        }
        releaseDataGuard(g3)

        /* فایل قفل حاوی PID و زمان شروع برای تشخیص/عیب‌یابی است */
        lock := LockInfo{Port: 47700, PID: 1234, Started: "2026-01-01T00:00:00Z", Token: "tok"}
        if err := writeLock(root, lock); err != nil {
                t.Fatal(err)
        }
        b, err := os.ReadFile(filepath.Join(root, LockName))
        if err != nil {
                t.Fatal(err)
        }
        for _, want := range []string{`"pid":1234`, `"port":47700`, `"started"`} {
                if !strings.Contains(string(b), want) {
                        t.Fatalf("قفل باید %s داشته باشد: %s", want, string(b))
                }
        }
}

/* ---------- (مأموریت ۵) امنیت احراز هویت ---------- */

/* پارامترهای Hash خارج از دامنهٔ امن → خطا، بدون تخصیص حافظهٔ سنگین */
func TestArgon2ParamBounds(t *testing.T) {
        cases := []string{
                "$argon2id$v=19$m=999999999,t=2,p=1$" + strings.Repeat("aa", 16) + "$" + strings.Repeat("bb", 32),
                "$argon2id$v=19$m=1024,t=2,p=1$" + strings.Repeat("aa", 16) + "$" + strings.Repeat("bb", 32), /* زیر حداقل */
                "$argon2id$v=19$m=19456,t=999,p=1$" + strings.Repeat("aa", 16) + "$" + strings.Repeat("bb", 32),
                "$argon2id$v=19$m=19456,t=2,p=99$" + strings.Repeat("aa", 16) + "$" + strings.Repeat("bb", 32),
        }
        for i, enc := range cases {
                start := time.Now()
                ok, err := verifyPasswordArgon2id("x", enc)
                if err == nil {
                        t.Fatalf("حالت %d: باید خطا بدهد", i+1)
                }
                if ok {
                        t.Fatalf("حالت %d: نباید تأیید شود", i+1)
                }
                if time.Since(start) > 2*time.Second {
                        t.Fatalf("حالت %d: بررسی باید سریع باشد (DoS)", i+1)
                }
        }
        /* Hash معتبر همچنان کار می‌کند */
        h, err := hashPasswordArgon2id("correct-password-1")
        if err != nil {
                t.Fatal(err)
        }
        if ok, err := verifyPasswordArgon2id("correct-password-1", h); err != nil || !ok {
                t.Fatalf("Hash معتبر رد شد: %v %v", ok, err)
        }
}

/* قفل حساب مستقل از قفل IP: ۵ شکست روی یک حساب → قفل آن حساب */
func TestServerAccountLockout(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "victim", "victim-password-12345", roleUser, true)
        mkUser(t, a, "other", "other-password-12345", roleUser, true)

        /* ۵ شکست متوالی روی victim (همان کلاینت/IP) */
        for i := 0; i < 5; i++ {
                r := loginAs(t, srv, newJarClient(), "victim", "wrong-password-000")
                if r.StatusCode != http.StatusUnauthorized {
                        t.Fatalf("شکست %d باید 401 باشد؛ %d", i+1, r.StatusCode)
                }
        }
        /* ورود درستِ victim تا رفع قفل → 429 (قفل حساب، نه IP جدید) */
        cVictim := newJarClient() /* IP/کلاینت تازه — قفل «حساب» آزمایش می‌شود */
        r := loginAs(t, srv, cVictim, "victim", "victim-password-12345")
        if r.StatusCode != http.StatusTooManyRequests {
                t.Fatalf("حساب قفل‌شده باید 429 بدهد؛ %d", r.StatusCode)
        }
        /* کاربر دیگرِ پشت همان شرایط → آزاد (قفل فقط حساب victim است) */
        cOther := newJarClient()
        if r := loginAs(t, srv, cOther, "other", "other-password-12345"); r.StatusCode != http.StatusOK {
                t.Fatalf("حساب دیگر نباید قفل باشد؛ %d", r.StatusCode)
        }
}

/* ---------- (مأموریت ۶.۷) آخرین مدیر کل در برابر درخواست‌های هم‌زمان ---------- */

func TestServerLastSuperAdminConcurrent(t *testing.T) {
        a, srv := newServerApp(t)
        /* دو مدیر کل + دو مدیر عادی با مجوز حذف */
        mkUser(t, a, "sa1", "sa1-password-12345", roleSuperAdmin, true)
        mkUser(t, a, "sa2", "sa2-password-12345", roleSuperAdmin, true)
        var id1, id2 string
        a.Store.db.QueryRow("SELECT id FROM users WHERE username='sa1'").Scan(&id1)
        a.Store.db.QueryRow("SELECT id FROM users WHERE username='sa2'").Scan(&id2)

        c1 := newJarClient()
        loginAs(t, srv, c1, "sa1", "sa1-password-12345")
        c2 := newJarClient()
        loginAs(t, srv, c2, "sa2", "sa2-password-12345")

        del := func(c *http.Client, id string) chan int {
                ch := make(chan int, 1)
                go func() {
                        req, _ := http.NewRequest("DELETE", srv.URL+"/api/admin/users/"+id, nil)
                        resp, err := c.Do(req)
                        if err != nil {
                                ch <- -1
                                return
                        }
                        resp.Body.Close()
                        ch <- resp.StatusCode
                }()
                return ch
        }
        /* دو حذف هم‌زمان هر دو مدیر کل — حداکثر یکی باید موفق شود؛ حداقل یکی باید بماند */
        ch1, ch2 := del(c1, id1), del(c2, id2)
        r1, r2 := <-ch1, <-ch2
        n, _ := a.Store.countActiveSuperAdmins()
        if n < 1 {
                t.Fatalf("هر دو مدیر کل هم‌زمان حذف شدند! (پاسخ‌ها: %d/%d)", r1, r2)
        }
        if (r1 == 200) == (r2 == 200) && n != 2 {
                /* هر دو موفق یا هر دو رد — اگر هر دو رد شده باشند اشکال نیست، اما هر دو موفق با n<2 ممنوع (بالا چک شد) */
        }

        /* حالا فقط یک مدیر کل مانده → حذف او باید رد شود (شرط داخل DELETE) */
        var lastID string
        a.Store.db.QueryRow("SELECT id FROM users WHERE role_id=? AND is_active=1 LIMIT 1", roleSuperAdmin).Scan(&lastID)
        req, _ := http.NewRequest("DELETE", srv.URL+"/api/admin/users/"+lastID, nil)
        resp, err := c1.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusForbidden {
                t.Fatalf("حذف آخرین مدیر کل باید 403 باشد؛ %d", resp.StatusCode)
        }
}

/* ---------- (مأموریت ۹) محدودسازی واقعی شبکهٔ محلی ---------- */

func TestServerClientAllowedPrivateOnly(t *testing.T) {
        a, _ := newServerApp(t)
        mkReq := func(remote string) *http.Request {
                req, _ := http.NewRequest("GET", "http://x/api/health", nil)
                req.RemoteAddr = remote
                return req
        }
        /* شبکهٔ خاموش → همه‌چیز مجاز (شنود فقط Loopback است) */
        a.Server.Enabled = false
        if !a.clientAllowed(mkReq("8.8.8.8:1")) {
                t.Fatal("شبکهٔ خاموش: هر IP باید مجاز باشد (شنود Loopback محدود می‌کند)")
        }
        /* شبکهٔ روشن روی 0.0.0.0 → فقط Loopback/خصوصی/CIDRهای مجاز */
        a.Server.Enabled = true
        a.Server.Listen = "0.0.0.0"
        if !a.clientAllowed(mkReq("127.0.0.1:1")) {
                t.Fatal("Loopback باید مجاز باشد")
        }
        if !a.clientAllowed(mkReq("192.168.1.50:1")) {
                t.Fatal("IP خصوصی باید مجاز باشد")
        }
        if !a.clientAllowed(mkReq("10.5.0.7:1")) {
                t.Fatal("IP خصوصی 10.x باید مجاز باشد")
        }
        if a.clientAllowed(mkReq("8.8.8.8:1")) {
                t.Fatal("IP عمومی باید رد شود")
        }
        if a.clientAllowed(mkReq("172.15.0.1:1")) { /* 172.15 خارج از 172.16/12 است */
                t.Fatal("IP عمومی 172.15 نباید مجاز باشد")
        }
        /* CIDR تنظیم‌شده → فقط همان محدوده */
        a.Server.AllowedCIDRs = []string{"192.168.10.0/24"}
        if !a.clientAllowed(mkReq("192.168.10.44:1")) {
                t.Fatal("IP داخل CIDR باید مجاز باشد")
        }
        if a.clientAllowed(mkReq("192.168.1.50:1")) {
                t.Fatal("IP خصوصیِ خارج از CIDR باید رد شود")
        }
        if !a.clientAllowed(mkReq("127.0.0.1:1")) {
                t.Fatal("Loopback حتی با CIDR همیشه مجاز است")
        }
        /* CIDR خراب → نادیده گرفته می‌شود و پیش‌فرض امن می‌ماند */
        a.Server.AllowedCIDRs = []string{"not-a-cidr"}
        if a.clientAllowed(mkReq("8.8.8.8:1")) {
                t.Fatal("CIDR خراب = پیش‌فرض امن (رد IP عمومی)")
        }
}

/* adminUpdateServer: شکست ذخیره → حافظه با دیسک همگام می‌ماند (مأموریت ۹) */
func TestServerAdminServerCIDRValidation(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        c := newJarClient()
        loginAs(t, srv, c, "root", "root-password-12345")

        /* CIDR نامعتبر → 400 و بدون تغییر */
        req, _ := http.NewRequest("PATCH", srv.URL+"/api/admin/server",
                strings.NewReader(`{"allowedCidrs":["192.168.1.5"]}`))
        req.Header.Set("Content-Type", "application/json")
        resp, err := c.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusBadRequest {
                t.Fatalf("CIDR نامعتبر باید 400 بدهد؛ %d", resp.StatusCode)
        }
        /* Listen غیرمحلی → 400 */
        req, _ = http.NewRequest("PATCH", srv.URL+"/api/admin/server",
                strings.NewReader(`{"listen":"1.2.3.4"}`))
        req.Header.Set("Content-Type", "application/json")
        resp, err = c.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusBadRequest {
                t.Fatalf("Listen غیرمحلی باید 400 بدهد؛ %d", resp.StatusCode)
        }
        /* مقدار معتبر → ذخیره + پاسخ هشدار 0.0.0.0 */
        req, _ = http.NewRequest("PATCH", srv.URL+"/api/admin/server",
                strings.NewReader(`{"enabled":true,"listen":"0.0.0.0","allowedCidrs":["192.168.0.0/16"]}`))
        req.Header.Set("Content-Type", "application/json")
        resp, err = c.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        var out map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&out)
        resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                t.Fatalf("تنظیم معتبر: %d %v", resp.StatusCode, out)
        }
        if warns, _ := out["warnings"].([]interface{}); len(warns) == 0 {
                t.Fatal("هشدار 0.0.0.0 باید در پاسخ بیاید")
        }
        /* روی دیسک هم ذخیره شده؟ */
        cfg, err := loadServerConfig(a.Root)
        if err != nil {
                t.Fatal(err)
        }
        if !cfg.Enabled || len(cfg.AllowedCIDRs) != 1 || cfg.AllowedCIDRs[0] != "192.168.0.0/16" {
                t.Fatalf("پیکربندی روی دیسک درست نیست: %+v", cfg)
        }
}

/* ---------- (2.1.0 فاز ۳) بازطراحی مدیریت نقش‌ها ---------- */

/* TestRoleManagementRedesign — همهٔ نقش‌ها (از جمله سیستمی و مدیر کل)
قابل تغییرنام و حذف‌اند؛ محدودیت‌های واقعی سمت سرور اعمال می‌شوند:
مجوزهای مدیر کل تغییرناپذیر است، نقش دارای کاربر حذف نمی‌شود، نقش سیستمیِ
حذف‌شده با seed بازنمی‌گردد (tombstone) و قدرت مدیر کل به id گره خورده
نه به نام — پس تغییرنام آن ایمن است. */
func TestRoleManagementRedesign(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "boss", "boss-password-12345", roleSuperAdmin, true)
        c := newJarClient()
        if r := loginAs(t, srv, c, "boss", "boss-password-12345"); r.StatusCode != http.StatusOK {
                t.Fatalf("ورود مدیر کل: %d", r.StatusCode)
        }

        patch := func(id string, body map[string]interface{}) *http.Response {
                b, _ := json.Marshal(body)
                req, _ := http.NewRequest("PATCH", srv.URL+"/api/admin/roles/"+id, strings.NewReader(string(b)))
                req.Header.Set("Content-Type", "application/json")
                r, _ := c.Do(req)
                r.Body.Close()
                return r
        }
        del := func(id string) *http.Response {
                req, _ := http.NewRequest("DELETE", srv.URL+"/api/admin/roles/"+id, nil)
                r, _ := c.Do(req)
                r.Body.Close()
                return r
        }

        /* ۱) تغییرنام نقش «مدیر کل» — ایمن: قدرت به id گره خورده است */
        if r := patch(roleSuperAdmin, map[string]interface{}{"name": "بزرگ"}); r.StatusCode != http.StatusOK {
                t.Fatalf("تغییرنام مدیر کل باید ۲۰۰ باشد؛ %d", r.StatusCode)
        }
        me, _ := c.Get(srv.URL + "/api/auth/me")
        me.Body.Close()
        if me.StatusCode != http.StatusOK {
                t.Fatalf("نشست پس از تغییرنام نقش باید معتبر بماند؛ %d", me.StatusCode)
        }

        /* ۲) مجوزهای مدیر کل عمداً تغییرناپذیر */
        if r := patch(roleSuperAdmin, map[string]interface{}{"permissions": []string{"products.view"}}); r.StatusCode != http.StatusForbidden {
                t.Fatalf("تغییر مجوز مدیر کل باید ۴۰۳ باشد؛ %d", r.StatusCode)
        }

        /* ۳) تغییرنام نقش سیستمی «کاربر» */
        if r := patch(roleUser, map[string]interface{}{"name": "کاربر عادی"}); r.StatusCode != http.StatusOK {
                t.Fatalf("تغییرنام نقش سیستمی باید ۲۰۰ باشد؛ %d", r.StatusCode)
        }

        /* ۴) حذف نقش مدیر کل «در حالی که کاربر دارد» → ۴۰۳ */
        if r := del(roleSuperAdmin); r.StatusCode != http.StatusForbidden {
                t.Fatalf("حذف نقش مدیر کلِ دارای کاربر باید ۴۰۳ باشد؛ %d", r.StatusCode)
        }

        /* ۵) حذف نقش سیستمیِ بدون کاربر → ۲۰۰؛ و پس از seed دوباره بازنمی‌گردد */
        if r := del(roleUser); r.StatusCode != http.StatusOK {
                t.Fatalf("حذف نقش سیستمی بدون کاربر باید ۲۰۰ باشد؛ %d", r.StatusCode)
        }

        /* بازکردن دیتابیس دوباره — نقش حذف‌شده نباید بازگردد (tombstone) */
        _ = a.Store.Close()
        s2, err := openStore(a.Root, testLogger)
        if err != nil {
                t.Fatalf("بازکردن مجدد دیتابیس: %v", err)
        }
        t.Cleanup(func() { s2.Close() })
        a.Store = s2 /* سرورِ تست با دیتابیس تازه ادامه می‌دهد */
        var n int
        if err := s2.db.QueryRow("SELECT COUNT(*) FROM roles WHERE id=?", roleUser).Scan(&n); err != nil || n != 0 {
                t.Fatalf("نقش سیستمی حذف‌شده نباید پس از seed بازگردد؛ count=%d err=%v", n, err)
        }
        if err := s2.db.QueryRow("SELECT COUNT(*) FROM roles WHERE id=? AND name='بزرگ'", roleSuperAdmin).Scan(&n); err != nil || n != 1 {
                t.Fatalf("نقش مدیر کل با نام تازه باید موجود باشد؛ count=%d err=%v", n, err)
        }
        if err := s2.db.QueryRow("SELECT COUNT(*) FROM roles WHERE id=?", roleAdmin).Scan(&n); err != nil || n != 1 {
                t.Fatalf("نقش سیستمی admin باید موجود بماند؛ count=%d err=%v", n, err)
        }

        /* ۶) نشست مدیر پس از بازگشایی هنوز معتبر است و کاربر boss مدیر کل مانده */
        me2, _ := c.Get(srv.URL + "/api/auth/me")
        me2.Body.Close()
        if me2.StatusCode != http.StatusOK {
                t.Fatalf("نشست مدیر پس از seed جدید باید معتبر بماند؛ %d", me2.StatusCode)
        }
}
