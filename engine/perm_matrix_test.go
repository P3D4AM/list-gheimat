// perm_matrix_test.go — (مأموریت 2.1.1 فاز ۱+۲) تست‌های سیستم جامع مجوزها
//
// پوشش:
//  1. کاتالوگ: کلیدهای تازهٔ tabs.* و ردیف‌های شرکت/تنظیمات در کاتالوگ و جدول permissions
//  2. مهاجرت v5: نصب 2.1.0 (اسکیمای v4) → ارتقا بدون پس‌رفتِ رفتار نقش‌ها
//  3. یک‌بارمصرفبودن seed پیش‌فرض نقش‌ها (رفع باگ بازگشت مجوز حذف‌شده)
//  4. فیلتر بخش‌های بدون مجوز دید در GET /api/state (و حفظ آن‌ها در PUT)
//  5. تفکیک ریز settings: واحد پول/عنوان سند (settings.output.update) در برابر قالب (pricelists.format)
//  6. دادهٔ نمونه (meta.seeded) → data.demo.manage
package main

import (
        "encoding/json"
        "fmt"
        "net/http"
        "net/http/cookiejar"
        "net/http/httptest"
        "strings"
        "testing"
)

/* ---------- ۱) کاتالوگ ---------- */

func TestPermMatrixCatalogKeys(t *testing.T) {
        must := map[string]bool{}
        for _, p := range permissionCatalog {
                must[p.Key] = true
        }
        for _, key := range []string{
                "tabs.company", "tabs.categories", "tabs.products", "tabs.preview", "tabs.admin",
                "settings.output.view", "settings.output.update",
                "data.demo.view", "data.demo.manage",
        } {
                if !must[key] {
                        t.Fatalf("مجوز %s باید در کاتالوگ باشد", key)
                }
        }
        /* کلیدهای تازه پس از بازکردن Store در جدول permissions هم هستند (FK) */
        s, _ := newTestStore(t)
        for _, key := range []string{"tabs.company", "data.demo.manage", "network.manage"} {
                var n int
                if err := s.db.QueryRow("SELECT COUNT(*) FROM permissions WHERE key=?", key).Scan(&n); err != nil || n != 1 {
                        t.Fatalf("permissions(%s): n=%d err=%v", key, n, err)
                }
        }
}

/* ---------- ۲) مهاجرت v5 از نصب 2.1.0 ---------- */

func TestPermMatrixMigrationFromV210(t *testing.T) {
        /* شبیه‌سازی دیتابیس 2.1.0: اسکیمای v4 + نقش سفارشی با مجوزهای قدیمی */
        s, root := newTestStore(t)
        custom := "role-custom-210"
        if _, err := s.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,'',?)",
                custom, "اپراتور 2.1.0", nowRFC3339()); err != nil {
                t.Fatal(err)
        }
        /* اپراتورِ 2.1.0: دید+ویرایش محصول و دید شرکت — بدون مجوز مدیریتی */
        for _, p := range []string{"products.view", "products.update", "company.view"} {
                if _, err := s.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(?,?)", custom, p); err != nil {
                        t.Fatal(err)
                }
        }
        /* مدیریت نقش کاربر عادی را هم شبیه می‌کنیم: seed اولیهٔ 2.1.0 + حذف عمدی exports.print */
        if err := s.seedDefaultRolePerms(); err != nil {
                t.Fatal(err)
        }
        s.db.Exec("DELETE FROM role_permissions WHERE role_id=? AND permission='exports.print'", roleUser)
        /* شبیه‌سازی دیتابیس 2.1.0: مهاجرت‌های v5 و v6 هنوز اعمال نشده‌اند
           (2.1.3: v6 idempotent است — CREATE TABLE IF NOT EXISTS + نشانگر داده) */
        if _, err := s.db.Exec("DELETE FROM schema_migrations WHERE version>=5"); err != nil {
                t.Fatal(err)
        }
        s.Close()
        /* بازکردن با کد 2.1.1 → مهاجرت v5 اجرا می‌شود */
        s2, err := openStore(root, testLogger)
        if err != nil {
                t.Fatal(err)
        }
        defer s2.Close()
        if s2.SchemaVersion() < 5 {
                t.Fatalf("اسکیمای %d — مهاجرت v5 اعمال نشد", s2.SchemaVersion())
        }
        has := func(role, perm string) bool {
                var n int
                s2.db.QueryRow("SELECT COUNT(*) FROM role_permissions WHERE role_id=? AND permission=?", role, perm).Scan(&n)
                return n == 1
        }
        /* نقش سفارشی: مجوزهای متناظر تازه بر اساس مجوزهای قدیمی‌اش */
        for _, c := range []struct{ old, nu string }{
                {"products.view", "tabs.products"},
                {"products.view", "data.demo.view"},
                {"products.update", "data.demo.manage"},
                {"company.view", "tabs.company"},
                {"company.view", "settings.output.view"},
        } {
                if !has(custom, c.nu) {
                        t.Fatalf("نقش سفارشی با %s باید %s بگیرد", c.old, c.nu)
                }
        }
        /* مجوزهای نگرفته: بدون مجوز مدیریتی → بدون tabs.admin؛ بدون format → بدون settings.output.update */
        if has(custom, "tabs.admin") {
                t.Fatal("نقش بدون مجوز مدیریتی نباید tabs.admin بگیرد")
        }
        if has(custom, "settings.output.update") {
                t.Fatal("نقش بدون pricelists.format نباید settings.output.update بگیرد")
        }
        /* حذف عمدی مدیر در 2.1.0 بازنمی‌گردد (exports.print از نقش کاربر) */
        if has(roleUser, "exports.print") {
                t.Fatal("حذف عمدیِ مجوز در 2.1.0 نباید با ارتقا بازگردد")
        }
        /* نقش کاربر (دارندهٔ company.view) رفتار خود را حفظ می‌کند: تب شرکت + ردیف‌ها */
        for _, p := range []string{"tabs.company", "tabs.products", "data.demo.view", "settings.output.view"} {
                if !has(roleUser, p) {
                        t.Fatalf("نقش کاربر باید برای حفظ رفتار 2.1.0 مجوز %s بگیرد", p)
                }
        }
}

/* ---------- ۳) seed یک‌بارمصرف نقش‌های سیستمی ---------- */

func TestDefaultRolePermsSeedOnce(t *testing.T) {
        s, _ := newTestStore(t)
        defer s.Close()
        if err := s.seedDefaultRolePerms(); err != nil {
                t.Fatal(err)
        }
        /* مدیر حذف عمدی می‌کند */
        if _, err := s.db.Exec("DELETE FROM role_permissions WHERE role_id=? AND permission='exports.pdf'", roleUser); err != nil {
                t.Fatal(err)
        }
        /* ری‌استارت (اجرای دوبارهٔ seed) → نباید بازگردد */
        if err := s.seedDefaultRolePerms(); err != nil {
                t.Fatal(err)
        }
        var n int
        s.db.QueryRow("SELECT COUNT(*) FROM role_permissions WHERE role_id=? AND permission='exports.pdf'", roleUser).Scan(&n)
        if n != 0 {
                t.Fatal("seed دوباره نباید مجوز حذف‌شدهٔ مدیر را بازگرداند")
        }
}

/* ---------- ۴) فیلتر GET state + حفظ در PUT ---------- */

func mkRoleWithPerms(t *testing.T, a *App, name string, perms ...string) string {
        t.Helper()
        id := newID()
        if _, err := a.Store.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,'',?)",
                id, name, nowRFC3339()); err != nil {
                t.Fatal(err)
        }
        for _, p := range perms {
                if _, err := a.Store.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(?,?)", id, p); err != nil {
                        t.Fatal(err)
                }
        }
        return id
}

func getStateJSON(t *testing.T, c *http.Client, srv *httptest.Server) (int, map[string]interface{}) {
        t.Helper()
        resp, err := c.Get(srv.URL + "/api/state")
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        var out map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&out)
        return resp.StatusCode, out
}

func TestStateSectionFilteringByViewPerms(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        /* بازرگان: فقط دید محصولات — نه شرکت، نه دسته، نه قالب */
        merchantRole := mkRoleWithPerms(t, a, "بازرگان", "products.view", "tabs.products")
        mkUser(t, a, "merchant", "merchant-password-12345", merchantRole, true)

        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        r, out := putState(t, cRoot, srv, sampleStateJSON(3), nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("راه‌اندازی: %d", r.StatusCode)
        }
        rev := int64(out["revision"].(float64))

        jar, _ := cookiejar.New(nil)
        cMerchant := &http.Client{Jar: jar}
        loginAs(t, srv, cMerchant, "merchant", "merchant-password-12345")

        st, out2 := getStateJSON(t, cMerchant, srv)
        _ = st
        state := out2["state"].(map[string]interface{})
        /* محصولات: دیده می‌شود */
        if prods, ok := state["products"].([]interface{}); !ok || len(prods) != 3 {
                t.Fatalf("دارندهٔ products.view باید محصولات را ببیند؛ %v", state["products"])
        }
        /* شرکت: کاملاً خالی — نه نام، نه تلفن */
        comp := state["company"].(map[string]interface{})
        if comp["name"] != "" || comp["phone"] != "" {
                t.Fatalf("بدون company.view نباید اطلاعات شرکت بیاید؛ %v", comp)
        }
        /* دسته‌ها: خالی */
        if cats, ok := state["categories"].([]interface{}); !ok || len(cats) != 0 {
                t.Fatalf("بدون categories.view نباید دسته‌ها بیاید؛ %v", state["categories"])
        }
        /* تنظیمات قالب: خالی (بدون pricelists.view) اما ساختار موجود */
        sett := state["settings"].(map[string]interface{})
        if sett["template"] != "" || sett["format"] != "" {
                t.Fatalf("بدون pricelists.view نباید قالب بیاید؛ %v", sett)
        }

        /* ذخیرهٔ بازرگان: نباید شرکت/قالب واقعی را بازنویسی کند */
        edited := sampleStateJSON(3)
        edited["company"].(map[string]interface{})["name"] = "شرکت جعلی"
        r, out3 := putState(t, cMerchant, srv, edited, &rev)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ذخیرهٔ بازرگان: %d %v", r.StatusCode, out3)
        }
        stt, err := a.Store.LoadState()
        if err != nil {
                t.Fatal(err)
        }
        if stt.Company.Name == "شرکت جعلی" {
                t.Fatal("کاربر بدون دیدِ شرکت نباید بتواند شرکت را بازنویسی کند")
        }
}

/* ---------- ۵) تفکیک ریز settings ---------- */

func TestSettingsOutputPermSplit(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        /* حسابدار: فقط واحد پول/عنوان سند — استایلیست: فقط قالب */
        acctRole := mkRoleWithPerms(t, a, "حسابدار", "settings.output.view", "settings.output.update", "tabs.company")
        mkUser(t, a, "acct", "acct-password-1234567", acctRole, true)
        stylerRole := mkRoleWithPerms(t, a, "استایلیست۲", "pricelists.view", "pricelists.format", "tabs.preview")
        mkUser(t, a, "styler2", "styler2-password-12345", stylerRole, true)

        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        base := sampleStateJSON(1)
        base["settings"] = map[string]interface{}{
                "currency": "toman", "docTitle": "لیست قیمت", "template": "nowruz", "format": "a4p",
        }
        r, out := putState(t, cRoot, srv, base, nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("راه‌اندازی: %d", r.StatusCode)
        }
        rev := int64(out["revision"].(float64))

        /* حسابدار: تغییر واحد پول مجاز */
        cAcct := newJarClient()
        loginAs(t, srv, cAcct, "acct", "acct-password-1234567")
        st := sampleStateJSON(1)
        st["settings"] = map[string]interface{}{
                "currency": "rial", "docTitle": "لیست قیمت", "template": "nowruz", "format": "a4p",
        }
        r, outRev := putState(t, cAcct, srv, st, &rev)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("تغییر واحد پول با settings.output.update باید مجاز باشد؛ %d", r.StatusCode)
        }
        rev = int64(outRev["revision"].(float64))

        /* حسابدار: تغییر قالب (درخواست جعلی) — pricelists.view ندارد؛ یعنی
           قالب برای او فیلتر شده و تغییرش بی‌اثر محفوظ می‌ماند (نه 403 که خودش
           اوراکل تفاوت است) — صحت با دیتابیس راستی‌آزمایی می‌شود. */
        st2 := sampleStateJSON(1)
        st2["settings"] = map[string]interface{}{
                "currency": "rial", "docTitle": "لیست قیمت", "template": "yalda", "format": "a4p",
        }
        r, outRev2 := putState(t, cAcct, srv, st2, &rev)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ذخیرهٔ حسابدار: %d", r.StatusCode)
        }
        rev = int64(outRev2["revision"].(float64))
        if cur, err := a.Store.LoadState(); err != nil || cur.Settings.Template == "yalda" {
                t.Fatalf("قالب دیده‌نشده نباید تغییر کند؛ err=%v tpl=%q", err, cur.Settings.Template)
        }

        /* استایلیست: تغییر قالب مجاز (قالب را می‌بیند و مجوز تغییر دارد) */
        cStyler := newJarClient()
        loginAs(t, srv, cStyler, "styler2", "styler2-password-12345")
        st3 := sampleStateJSON(1)
        st3["settings"] = map[string]interface{}{
                "currency": "rial", "docTitle": "لیست قیمت", "template": "yalda", "format": "a4p",
        }
        r, out3 := putState(t, cStyler, srv, st3, &rev)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("تغییر قالب با pricelists.format باید مجاز باشد؛ %d %v", r.StatusCode, out3)
        }
        if cur, err := a.Store.LoadState(); err != nil || cur.Settings.Template != "yalda" {
                t.Fatalf("تغییر قالب باید ثبت شود؛ err=%v tpl=%q", err, cur.Settings.Template)
        }
        rev = int64(out3["revision"].(float64))

        /* استایلیست: تغییر واحد پول (درخواست جعلی) — currency را نمی‌بیند → محفوظ */
        st4 := sampleStateJSON(1)
        st4["settings"] = map[string]interface{}{
                "currency": "usd", "docTitle": "لیست قیمت", "template": "yalda", "format": "a4p",
        }
        r, outRev4 := putState(t, cStyler, srv, st4, &rev)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("ذخیرهٔ استایلیست: %d", r.StatusCode)
        }
        rev = int64(outRev4["revision"].(float64))
        if cur, err := a.Store.LoadState(); err != nil || cur.Settings.Currency != "rial" {
                t.Fatalf("واحد پول دیده‌نشده نباید تغییر کند؛ err=%v cur=%q", err, cur.Settings.Currency)
        }

        /* بینندهٔ خروجی: می‌بیند ولی ویرایش ندارد → تغییر دستی → 403 صریح */
        viewerRole := mkRoleWithPerms(t, a, "بینندهٔ خروجی", "settings.output.view", "tabs.company")
        mkUser(t, a, "outviewer", "outviewer-pass-12345", viewerRole, true)
        cViewer := newJarClient()
        loginAs(t, srv, cViewer, "outviewer", "outviewer-pass-12345")
        st5 := sampleStateJSON(1)
        st5["settings"] = map[string]interface{}{
                "currency": "eur", "docTitle": "لیست قیمت", "template": "yalda", "format": "a4p",
        }
        r, out5 := putState(t, cViewer, srv, st5, &rev)
        if r.StatusCode != http.StatusForbidden || !strings.Contains(fmt.Sprint(out5["error"]), "settings.output.update") {
                t.Fatalf("تغییر واحد پول بدون settings.output.update باید 403 باشد؛ %d %v", r.StatusCode, out5)
        }
}

/* ---------- ۶) دادهٔ نمونه ---------- */

func TestDemoSeedRequiresManagePerm(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        editorRole := mkRoleWithPerms(t, a, "ویرایشگر",
                "products.view", "products.update", "categories.view", "categories.update",
                "tabs.products", "tabs.categories", "data.demo.view")
        mkUser(t, a, "editor", "editor-password-12345", editorRole, true)

        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        r, out := putState(t, cRoot, srv, sampleStateJSON(2), nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("راه‌اندازی: %d", r.StatusCode)
        }
        rev := int64(out["revision"].(float64))

        /* ویرایشگر دادهٔ نمونه را بارگذاری می‌کند (meta.seeded='demo') → 403 بدون data.demo.manage */
        cEd := newJarClient()
        loginAs(t, srv, cEd, "editor", "editor-password-12345")
        demo := sampleStateJSON(2)
        demo["meta"] = map[string]interface{}{"seeded": "demo", "demoDismissed": true}
        r, out2 := putState(t, cEd, srv, demo, &rev)
        if r.StatusCode != http.StatusForbidden || !strings.Contains(fmt.Sprint(out2["error"]), "data.demo.manage") {
                t.Fatalf("بارگذاری دادهٔ نمونه بدون data.demo.manage: %d %v", r.StatusCode, out2)
        }
        /* رد/بستن نوار دادهٔ نمونه (demoDismissed) مجوز نمی‌خواهد */
        dism := sampleStateJSON(2)
        dism["meta"] = map[string]interface{}{"seeded": "", "demoDismissed": true}
        r, out3 := putState(t, cEd, srv, dism, &rev)
        if r.StatusCode == http.StatusForbidden {
                t.Fatalf("demoDismissed نباید مجوز بخواهد؛ %d", r.StatusCode)
        }
        _ = out3
}

/* (۳.۰) مجوزهای منسوخ حالت Local در اسکیمای v7 حذف می‌شوند */
func TestServerOnlyPermsPurged(t *testing.T) {
        s, _ := newTestStore(t)
        for _, key := range []string{"data.portable.view", "engine.autostart", "server.activation"} {
                var n int
                if err := s.db.QueryRow("SELECT COUNT(*) FROM permissions WHERE key=?", key).Scan(&n); err != nil || n != 0 {
                        t.Fatalf("permissions(%s) باید در ۳.۰ حذف شده باشد: n=%d", key, n)
                }
                var g int
                if err := s.db.QueryRow("SELECT COUNT(*) FROM role_permissions WHERE permission=?", key).Scan(&g); err != nil || g != 0 {
                        t.Fatalf("role_permissions(%s) باید خالی باشد: n=%d", key, g)
                }
        }
}
