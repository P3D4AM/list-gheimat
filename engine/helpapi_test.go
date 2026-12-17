// helpapi_test.go — (مأموریت 2.1.1 فاز ۳) تست‌های مرکز راهنما هماهنگ با مجوزها
package main

import (
        "encoding/json"
        "net/http"
        "strings"
        "testing"
)

/* ۱) کاتالوگ از فایل embed بار می‌شود و قاعدهٔ مجوز دارد */

/* کمکی: GET با کلاینت نشست‌دار → پاسخ + بدنهٔ JSON خام */
func getJSONBody(t *testing.T, c *http.Client, url string) (*http.Response, []byte) {
        t.Helper()
        resp, err := c.Get(url)
        if err != nil {
                t.Fatal(err)
        }
        defer resp.Body.Close()
        buf := make([]byte, 0, 64*1024)
        tmp := make([]byte, 4096)
        for {
                n, err := resp.Body.Read(tmp)
                buf = append(buf, tmp[:n]...)
                if err != nil {
                        break
                }
        }
        return resp, buf
}

func TestHelpCatalogLoaded(t *testing.T) {
        c, err := loadHelpCatalog()
        if err != nil {
                t.Fatal(err)
        }
        if len(c.Topics) < 25 {
                t.Fatalf("کاتالوگ باید موضوعات کامل داشته باشد؛ %d", len(c.Topics))
        }
        if len(c.Groups) < 5 {
                t.Fatalf("گروه‌ها باید موجود باشند؛ %d", len(c.Groups))
        }
        /* هر موضوع شناسهٔ یکتا دارد */
        seen := map[string]bool{}
        for _, tp := range c.Topics {
                if tp.ID == "" || seen[tp.ID] {
                        t.Fatalf("شناسهٔ موضوع نامعتبر/تکراری: %q", tp.ID)
                }
                seen[tp.ID] = true
        }
}

/* ۲) فیلتر بر اساس مجوز — موضوع عمومی می‌ماند، محدود نمی‌آید */
func TestHelpCatalogPermFiltering(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        viewerRole := mkRoleWithPerms(t, a, "بینندهٔ خالص",
                "products.view", "tabs.products", "tabs.company", "company.view")
        mkUser(t, a, "viewer", "viewer-password-12345", viewerRole, true)

        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        /* مدیر کل: همهٔ موضوعات */
        r, body := getJSONBody(t, cRoot, srv.URL+"/api/help/catalog")
        if r.StatusCode != http.StatusOK {
                t.Fatalf("manager: %d", r.StatusCode)
        }
        var full helpCatalog
        json.Unmarshal(body, &full)
        if len(full.Topics) < 25 {
                t.Fatalf("مدیر کل باید همهٔ موضوعات را ببیند؛ %d", len(full.Topics))
        }

        /* بینندهٔ خالص: موضوعات سرور/پرتابل/خروجی‌ها حذف؛ عمومی‌ها می‌مانند */
        cV := newJarClient()
        loginAs(t, srv, cV, "viewer", "viewer-password-12345")
        r, body = getJSONBody(t, cV, srv.URL+"/api/help/catalog")
        if r.StatusCode != http.StatusOK {
                t.Fatalf("viewer: %d", r.StatusCode)
        }
        var filtered helpCatalog
        json.Unmarshal(body, &filtered)
        ids := map[string]bool{}
        for _, tp := range filtered.Topics {
                ids[tp.ID] = true
        }
        if !ids["start"] || !ids["server-login"] || !ids["offline-privacy"] {
                t.Fatal("موضوعات عمومی باید برای همه باشند")
        }
        if ids["server-network"] || ids["server-admin"] || ids["portable-data"] {
                t.Fatal("موضوعات مدیریتی/پرتابل نباید برای بینندهٔ خالص بیاید")
        }
        if ids["outputs-pdf"] || ids["outputs-office"] {
                t.Fatal("موضوعات خروجی بدون مجوز exports نباید بیاید")
        }
        /* متن/کلیدواژهٔ موضوع محدود هم در پاسخ نیست */
        if strings.Contains(string(body), "فایروال") && strings.Contains(string(body), "CIDR") {
                t.Fatal("محتوای موضوع غیرمجاد نباید در پاسخ باشد")
        }

        /* بدون نشست → 401 */
        r, _ = getJSONBody(t, newJarClient(), srv.URL+"/api/help/catalog")
        if r.StatusCode != http.StatusUnauthorized {
                t.Fatalf("بدون نشست باید 401 باشد؛ %d", r.StatusCode)
        }
}

/* ۳) مدیر شبکه موضوعات سرور را می‌بیند */
func TestHelpCatalogAdminSeesServerTopics(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        netRole := mkRoleWithPerms(t, a, "مدیر شبکه", "server.status", "network.manage")
        mkUser(t, a, "netman", "netman-password-12345", netRole, true)

        c := newJarClient()
        loginAs(t, srv, c, "netman", "netman-password-12345")
        r, body := getJSONBody(t, c, srv.URL+"/api/help/catalog")
        if r.StatusCode != http.StatusOK {
                t.Fatalf("netman: %d", r.StatusCode)
        }
        var filtered helpCatalog
        json.Unmarshal(body, &filtered)
        ids := map[string]bool{}
        for _, tp := range filtered.Topics {
                ids[tp.ID] = true
        }
        if !ids["server-network"] || !ids["server-vs-local"] {
                t.Fatal("دارندهٔ server.status باید موضوعات سرور را ببیند")
        }
        if ids["products"] {
                t.Fatal("بدون tabs.products موضوع محصولات نباید بیاید")
        }
}
