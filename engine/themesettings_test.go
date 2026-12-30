// themesettings_test.go — (مأموریت 2.1.3) تست‌های لایهٔ اشتراکی تنظیمات تم
//
// پوشش (§۱۱ مأموریت):
//  ۱) پاک‌سازی مسیر-به-مسیر (۴۰ مسیر اشتراکی + رد مسیرهای استثنا از لایه)
//  ۲) ذخیرهٔ لایه با Version + تعارض (Optimistic Concurrency لایه‌ای)
//  ۳) مهاجرت v6: تعارض با قاعدهٔ قطعی + پشتیبان خام + گزارش + idempotent
//  ۴) API: GET/PUT محلی، مجوزها در حالت سرور، تاریخچه/بازگردانی، نبض
//  ۵) (§۸) الزام Revision برای PUT /api/state در کل حالت engine
package main

import (
        "bytes"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "net/http/cookiejar"
        "strings"
        "testing"
)

/* ---------- ۱) پاک‌سازی لایه ---------- */

func TestCleanSharedLayerWhitelistAndClamp(t *testing.T) {
        raw := map[string]interface{}{
                "bg":     map[string]interface{}{"opacity": 7.0, "zoom": 2.5}, /* zoom استثنا → در لایه پذیرفته نمی‌شود */
                "surface": map[string]interface{}{
                        "fill": "#FFF8F0", "fillAlpha": -3.0, "lineW": 99.0, "radius": -2.0,
                        "cardGapH": 18.5, "cardGapV": 400.0, "zebra": true, "vlines": "junk",
                        "rowH": 3.0, "padX": 0.1,
                },
                "table": map[string]interface{}{
                        "cols":     []interface{}{"zzz", "price", "name"},
                        "widths":   map[string]interface{}{"name": 9.0, "bad": 1.0},
                        "alignH":   "middle", /* نامعتبر enum */
                        "alignV":   "bottom",
                        "wrap":     "truncate",
                        "price":    map[string]interface{}{"highlight": true, "color": "#aabbcc", "showOld": "x"},
                },
                "fonts": map[string]interface{}{
                        "family": "shabnam", "lh": 99.0, "title": -1.0,
                        "colorText": "#112233", "align": "center", "evil": 1,
                        /* (3.1.2) فونت/تراز مستقل سرصفحه/پاصفحه */
                        "familyTitle": "sahel", "familyCo": "comic-sans", "familyFoot": "",
                        "alignTitle": "right", "alignCo": "diagonal", "alignFoot": "center",
                },
                "region":  map[string]interface{}{"x": 0.5, "y": 0.4, "w": 2.0, "h": 0.5},
                "hax":     map[string]interface{}{"a": 1}, /* گروه ناشناخته */
        }
        clean, dropped := cleanSharedLayer(raw)
        if clean == nil {
                t.Fatal("لایه کاملاً خالی شد")
        }
        bg := clean["bg"].(map[string]interface{})
        if bg["opacity"] != 1.0 {
                t.Fatalf("bg.opacity باید clamp به ۱ شود: %v", bg["opacity"])
        }
        if _, ok := bg["zoom"]; ok {
                t.Fatal("bg.zoom مسیر استثنا است و نباید در لایه بنشیند")
        }
        su := clean["surface"].(map[string]interface{})
        if su["fill"] != "#fff8f0" {
                t.Fatalf("رنگ باید lowercase شود: %v", su["fill"])
        }
        if su["fillAlpha"] != 0.0 || su["lineW"] != 4.0 || su["radius"] != 0.0 {
                t.Fatalf("گیراندن محدوده‌ها خراب: %v", su)
        }
        if su["cardGapH"] != 18.5 || su["cardGapV"] != 40.0 {
                t.Fatalf("فاصلهٔ کارت‌ها: %v", su)
        }
        if _, ok := su["vlines"]; ok {
                t.Fatal("مقدار غیربولین باید حذف شود")
        }
        if su["rowH"] != 1.6 || su["padX"] != 0.5 {
                t.Fatalf("rowH/padX: %v", su)
        }
        tb := clean["table"].(map[string]interface{})
        /* ورودی: [zzz, price, name] → zzz حذف؛ name/price موجودند (ترتیب حفظ ورودی معتبر) */
        var cols []string
        switch v := tb["cols"].(type) {
        case []string:
                cols = v
        case []interface{}:
                cols = toStrings(v)
        }
        if len(cols) != 2 || cols[0] != "price" || cols[1] != "name" {
                t.Fatalf("ستون نامعتبر حذف و name/price تضمین: %v", cols)
        }
        w := tb["widths"].(map[string]interface{})
        if w["name"] != 6.0 {
                t.Fatalf("عرض ستون clamp نشد: %v", w)
        }
        if _, ok := w["bad"]; ok {
                t.Fatal("کلید نامعتبر عرض ستون حذف نشد")
        }
        if _, ok := tb["alignH"]; ok {
                t.Fatal("alignH نامعتبر باید حذف شود")
        }
        if tb["alignV"] != "bottom" || tb["wrap"] != "truncate" {
                t.Fatalf("enumهای معتبر: %v", tb)
        }
        pr := tb["price"].(map[string]interface{})
        if pr["highlight"] != true || pr["color"] != "#aabbcc" {
                t.Fatalf("قیمت: %v", pr)
        }
        if _, ok := pr["showOld"]; ok {
                t.Fatal("showOld غیربولین حذف نشد")
        }
        fo := clean["fonts"].(map[string]interface{})
        if fo["family"] != "shabnam" || fo["lh"] != 2.2 || fo["title"] != 0.7 {
                t.Fatalf("فونت: %v", fo)
        }
        if fo["colorText"] != "#112233" || fo["align"] != "center" {
                t.Fatalf("فونت رنگ/تراز: %v", fo)
        }
        if _, ok := fo["evil"]; ok {
                t.Fatal("کلید ناشناخته فونت حذف نشد")
        }
        /* (3.1.2) فونت/تراز مستقل سرصفحه/پاصفحه — مقدار خالی معتبر است (تبعیت از فونت کلی) */
        if fo["familyTitle"] != "sahel" || fo["familyFoot"] != "" {
                t.Fatalf("فونت مستقل سرصفحه/پاصفحه: %v", fo)
        }
        if _, ok := fo["familyCo"]; ok {
                t.Fatal("familyCo نامعتبر باید حذف شود")
        }
        if fo["alignTitle"] != "right" || fo["alignFoot"] != "center" {
                t.Fatalf("تراز مستقل سرصفحه/پاصفحه: %v", fo)
        }
        if _, ok := fo["alignCo"]; ok {
                t.Fatal("alignCo نامعتبر باید حذف شود")
        }
        rg := clean["region"].(map[string]interface{})
        if rg["w"].(float64)+rg["x"].(float64) > 0.99+1e-9 {
                t.Fatalf("پوشش منطقی region رعایت نشد: %v", rg)
        }
        if _, ok := clean["hax"]; ok {
                t.Fatal("گروه ناشناخته باید حذف شود")
        }
        if dropped < 8 {
                t.Fatalf("موارد حذف‌شده کمتر از حد انتظار: %d", dropped)
        }
}

func toStrings(xs []interface{}) []string {
        out := []string{}
        for _, x := range xs {
                out = append(out, x.(string))
        }
        return out
}

func numAsInt(v interface{}) int64 {
        switch n := v.(type) {
        case float64:
                return int64(n)
        case int64:
                return n
        case int:
                return int64(n)
        }
        return -1
}

/* ---------- ۲) ذخیرهٔ لایه + تعارض لایه‌ای ---------- */

func TestSaveThemeLayerVersioningAndConflict(t *testing.T) {
        s, _ := newTestStore(t)
        defer s.Close()
        /* لایهٔ جدید: version 0 → 1 */
        res, _, err := s.SaveThemeLayer(2480, 3508, map[string]interface{}{
                "fonts": map[string]interface{}{"lh": 1.8},
        }, 0, "u-test", "save")
        if err != nil || res.Version != 1 {
                t.Fatalf("اولین ذخیره: err=%v version=%d", err, res.Version)
        }
        if res.GlobalVersion != 1 {
                t.Fatalf("نسخهٔ کلی باید ۱ باشد: %d", res.GlobalVersion)
        }
        /* ذخیرهٔ صحیح با نسخهٔ ۱ → نسخهٔ ۲ */
        res, _, err = s.SaveThemeLayer(2480, 3508, map[string]interface{}{
                "fonts": map[string]interface{}{"lh": 1.9},
        }, 1, "u-test", "save")
        if err != nil || res.Version != 2 {
                t.Fatalf("دومین ذخیره: err=%v version=%d", err, res.Version)
        }
        /* تعارض: نسخهٔ کهنه → errThemeConflict + آخرین لایه */
        _, latest, err := s.SaveThemeLayer(2480, 3508, map[string]interface{}{
                "fonts": map[string]interface{}{"lh": 2.0},
        }, 1, "u-test", "save")
        if err != errThemeConflict {
                t.Fatalf("باید تعارض بگیرد: %v", err)
        }
        if latest.Version != 2 {
                t.Fatalf("آخرین نسخه در تعارض برنگشت: %d", latest.Version)
        }
        if fo, ok := latest.Settings["fonts"].(map[string]interface{}); !ok || fo["lh"] != 1.9 {
                t.Fatalf("آخرین تنظیمات در تعارض برنگشت: %v", latest.Settings)
        }
        /* لایهٔ دیگر (اندازهٔ دیگر) مستقل است — بدون تعارض */
        res2, _, err := s.SaveThemeLayer(1440, 2560, map[string]interface{}{
                "fonts": map[string]interface{}{"lh": 1.2},
        }, 0, "u-test", "save")
        if err != nil || res2.Version != 1 {
                t.Fatalf("اندازهٔ مستقل نباید تعارض بگیرد: %v", err)
        }
        /* تاریخچه: نسخه‌های ۱ و ۲ ثبت شده‌اند */
        hist, err := s.ThemeLayerHistory(2480, 3508, 10)
        if err != nil || len(hist) < 3 {
                t.Fatalf("تاریخچه ناقص: n=%d err=%v", len(hist), err)
        }
        if numAsInt(hist[0]["version"]) != 2 && numAsInt(hist[len(hist)-1]["version"]) != 1 {
                t.Fatalf("ترتیب تاریخچه خراب: %v", hist)
        }
        /* نسخهٔ کلی با هر ذخیرهٔ موفق زیاد شده */
        if s.themeSettingsVersion() < 2 {
                t.Fatalf("نسخهٔ کلی: %d", s.themeSettingsVersion())
        }
}

/* ---------- ۳) مهاجرت v6 ---------- */

func TestMigrateThemeSettingsDeterministicConflict(t *testing.T) {
        s, _ := newTestStore(t)
        defer s.Close()
        /* شبیه‌سازی دیتابیس ۲.۱.۲: مهاجرت v6 هنوز اجرا نشده (نشانگر حذف)
           ولی جداول با CREATE IF NOT EXISTS موجودند */
        if _, err := s.db.Exec(`DELETE FROM meta WHERE key IN ('theme_settings_migrated','theme_settings_global_version')`); err != nil {
                t.Fatal(err)
        }
        /* شبیه‌سازی themeConfig قدیمی با تعارض بین دو تم هم‌اندازه */
        legacy := map[string]interface{}{
                "nowruz": map[string]interface{}{
                        "a4p": map[string]interface{}{
                                "bg":      map[string]interface{}{"opacity": 0.4, "zoom": 1.7, "x": 0.6},
                                "surface": map[string]interface{}{"rowH": 1.1},
                                "fonts":   map[string]interface{}{"family": "shabnam"},
                        },
                        "a4l": map[string]interface{}{
                                "surface": map[string]interface{}{"rowH": 1.2},
                        },
                },
                "spring": map[string]interface{}{
                        "a4p": map[string]interface{}{
                                "bg":      map[string]interface{}{"opacity": 0.8, "zoom": 1.1, "y": 0.4},
                                "surface": map[string]interface{}{"rowH": 1.1},
                                "fonts":   map[string]interface{}{"family": "tahoma"},
                        },
                },
        }
        b, _ := json.Marshal(legacy)
        if _, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES('themeConfig',?)`, string(b)); err != nil {
                t.Fatal(err)
        }
        /* تم فعال = spring (قاعدهٔ قطعی برندهٔ تعارض) */
        if _, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES('template','spring')`); err != nil {
                t.Fatal(err)
        }
        /* اجرای مهاجرت داخل تراکنش باز */
        tx, err := s.db.Begin()
        if err != nil {
                t.Fatal(err)
        }
        if err := migrateThemeSettings(tx, testLogger); err != nil {
                tx.Rollback()
                t.Fatalf("مهاجرت: %v", err)
        }
        if err := tx.Commit(); err != nil {
                t.Fatal(err)
        }
        /* لایهٔ a4p (2480x3508): برندهٔ تعارض = مقدار تم فعال spring */
        layers, err := s.LoadThemeLayers()
        if err != nil {
                t.Fatal(err)
        }
        a4p, ok := layers["2480x3508"]
        if !ok {
                t.Fatal("لایهٔ a4p ساخته نشد")
        }
        bg := a4p.Settings["bg"].(map[string]interface{})
        if bg["opacity"] != 0.8 {
                t.Fatalf("تعارض opacity باید با تم فعال (spring=0.8) حل شود: %v", bg)
        }
        su := a4p.Settings["surface"].(map[string]interface{})
        if su["rowH"] != 1.1 {
                t.Fatalf("مقدار بدون تعارض باید منتقل شود: %v", su)
        }
        fo := a4p.Settings["fonts"].(map[string]interface{})
        if fo["family"] != "tahoma" {
                t.Fatalf("تعارض فونت با تم فعال حل شود: %v", fo)
        }
        /* a4l مستقل */
        if _, ok := layers["3508x2480"]; !ok {
                t.Fatal("لایهٔ a4l ساخته نشد")
        }
        /* themeConfig بعد از مهاجرت = فقط استثناها (bg.zoom/x/y) */
        var tcRaw string
        _ = s.db.QueryRow(`SELECT value FROM settings WHERE key='themeConfig'`).Scan(&tcRaw)
        tc := map[string]map[string]map[string]interface{}{}
        if err := json.Unmarshal([]byte(tcRaw), &tc); err != nil {
                t.Fatalf("themeConfig بعد از مهاجرت خراب: %v", err)
        }
        nowruzA4p := tc["nowruz"]["a4p"]
        if nowruzA4p == nil {
                t.Fatal("استثناهای nowruz باید بمانند")
        }
        nbg := nowruzA4p["bg"].(map[string]interface{})
        if nbg["zoom"] != 1.7 || nbg["x"] != 0.6 {
                t.Fatalf("استثناهای per-theme گم شدند: %v", nbg)
        }
        if _, ok := nowruzA4p["surface"]; ok {
                t.Fatal("مسیر اشتراکی باید از themeConfig حذف شود")
        }
        if _, ok := nbg["opacity"]; ok {
                t.Fatal("bg.opacity اشتراکی است و باید حذف شود")
        }
        /* پشتیبان خام + گزارش */
        var backup string
        if err := s.db.QueryRow(`SELECT value FROM meta WHERE key='themeconfig_v2.1.2_backup'`).Scan(&backup); err != nil || backup == "" {
                t.Fatal("پشتیبان خام themeConfig ثبت نشد")
        }
        var report string
        if err := s.db.QueryRow(`SELECT value FROM meta WHERE key='theme_settings_migration_report'`).Scan(&report); err != nil || !strings.Contains(report, "conflicts") {
                t.Fatal("گزارش مهاجرت ثبت نشد")
        }
        var rep ThemeMigrationReport
        if err := json.Unmarshal([]byte(report), &rep); err != nil {
                t.Fatal(err)
        }
        if len(rep.Conflicts) < 2 {
                t.Fatalf("تعارض‌ها باید در گزارش ثبت شوند: %+v", rep)
        }
        if rep.LayersCreated != 2 || rep.PathsMoved != 7 || rep.PathsKept != 4 {
                t.Fatalf("گزارش مهاجرت نادرست: %+v", rep)
        }
        /* idempotent: اجرای دوباره هیچ تغییری نمی‌دهد */
        tx2, _ := s.db.Begin()
        if err := migrateThemeSettings(tx2, testLogger); err != nil {
                tx2.Rollback()
                t.Fatal(err)
        }
        tx2.Commit()
        layers2, _ := s.LoadThemeLayers()
        if layers2["2480x3508"].Version != a4p.Version {
                t.Fatalf("اجرای دوبارهٔ مهاجرت نباید نسخه را تغییر دهد: %d → %d", a4p.Version, layers2["2480x3508"].Version)
        }
}

/* ---------- ۴) API — حالت محلی ---------- */

func TestThemeSettingsAPIEngineMode(t *testing.T) {
        _, srv := newTestApp(t)
        /* PUT بدون version → 400 */
        body, _ := json.Marshal(map[string]interface{}{"settings": map[string]interface{}{}})
        req, _ := http.NewRequest("PUT", srv.URL+"/api/theme-settings/2480/3508", bytes.NewReader(body))
        req.Header.Set("Origin", srv.URL)
        req.Header.Set("Content-Type", "application/json")
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp.Body.Close()
        if resp.StatusCode != 400 {
                t.Fatalf("PUT بدون version باید 400 باشد: %d", resp.StatusCode)
        }
        /* PUT صحیح → version 1 */
        put := func(ver int64, settings map[string]interface{}) (int, map[string]interface{}) {
                b, _ := json.Marshal(map[string]interface{}{"settings": settings, "version": ver})
                r, _ := http.NewRequest("PUT", srv.URL+"/api/theme-settings/2480/3508", bytes.NewReader(b))
                r.Header.Set("Origin", srv.URL)
                r.Header.Set("Content-Type", "application/json")
                rs, e := http.DefaultClient.Do(r)
                if e != nil {
                        t.Fatal(e)
                }
                var j map[string]interface{}
                json.NewDecoder(rs.Body).Decode(&j)
                rs.Body.Close()
                return rs.StatusCode, j
        }
        code, j := put(0, map[string]interface{}{"fonts": map[string]interface{}{"lh": 1.7}})
        if code != 200 || j["version"].(float64) != 1 {
                t.Fatalf("PUT اول: code=%d j=%v", code, j)
        }
        /* تعارض نسخه → 409 + latest */
        code, j = put(0, map[string]interface{}{"fonts": map[string]interface{}{"lh": 1.8}})
        if code != 409 || j["code"] != "theme_settings_conflict" {
                t.Fatalf("PUT تعارض: code=%d j=%v", code, j)
        }
        latest, _ := j["latest"].(map[string]interface{})
        if latest["version"].(float64) != 1 {
                t.Fatalf("آخرین نسخه در 409 برنگشت: %v", j)
        }
        /* PUT با نسخهٔ درست → 2 */
        code, j = put(1, map[string]interface{}{"fonts": map[string]interface{}{"lh": 1.75}})
        if code != 200 || j["version"].(float64) != 2 {
                t.Fatalf("PUT دوم: code=%d j=%v", code, j)
        }
        /* GET index */
        gr, err := http.Get(srv.URL + "/api/theme-settings")
        if err != nil {
                t.Fatal(err)
        }
        var gj map[string]interface{}
        json.NewDecoder(gr.Body).Decode(&gj)
        gr.Body.Close()
        layers := gj["layers"].(map[string]interface{})
        if layers["2480x3508"] == nil {
                t.Fatal("لایه در GET index نیست")
        }
        /* GET تک‌لایه */
        gr2, _ := http.Get(srv.URL + "/api/theme-settings/2480/3508")
        var gj2 map[string]interface{}
        json.NewDecoder(gr2.Body).Decode(&gj2)
        gr2.Body.Close()
        if gj2["version"].(float64) != 2 {
                t.Fatalf("GET تک‌لایه: %v", gj2)
        }
        /* history */
        gr3, _ := http.Get(srv.URL + "/api/theme-settings/2480/3508/history")
        var gj3 map[string]interface{}
        json.NewDecoder(gr3.Body).Decode(&gj3)
        gr3.Body.Close()
        items := gj3["items"].([]interface{})
        if len(items) < 2 {
                t.Fatalf("history: %v", gj3)
        }
        /* restore نسخهٔ ۱ */
        rb, _ := json.Marshal(map[string]interface{}{"version": 1})
        rq, _ := http.NewRequest("POST", srv.URL+"/api/theme-settings/2480/3508/restore", bytes.NewReader(rb))
        rq.Header.Set("Origin", srv.URL)
        rq.Header.Set("Content-Type", "application/json")
        rr, err := http.DefaultClient.Do(rq)
        if err != nil {
                t.Fatal(err)
                return
        }
        var rj map[string]interface{}
        json.NewDecoder(rr.Body).Decode(&rj)
        rr.Body.Close()
        if rr.StatusCode != 200 || rj["version"].(float64) != 3 {
                t.Fatalf("restore: code=%d j=%v", rr.StatusCode, rj)
        }
        /* health در حالت محلی شامل themeSettingsVersion است (§۶) */
        hr, _ := http.Get(srv.URL + "/api/health")
        var hj map[string]interface{}
        json.NewDecoder(hr.Body).Decode(&hj)
        hr.Body.Close()
        if _, ok := hj["themeSettingsVersion"]; !ok {
                t.Fatal("نبض باید themeSettingsVersion داشته باشد")
        }
}

/* ---------- ۵) API — حالت سرور: مجوزها (§۴/§۱۱ امنیت) ---------- */

func TestThemeSettingsAPIPermissions(t *testing.T) {
        app, srv := newServerApp(t)
        mkRole(t, app, "role-viewer2", "viewer2")
        mkRole(t, app, "role-editor2", "editor2")
        /* viewer: فقط pricelists.view — editor: pricelists.view + pricelists.format */
        app.Store.db.Exec(`INSERT INTO role_permissions(role_id,permission) VALUES('role-viewer2','pricelists.view')`)
        app.Store.db.Exec(`INSERT INTO role_permissions(role_id,permission) VALUES('role-editor2','pricelists.view')`)
        app.Store.db.Exec(`INSERT INTO role_permissions(role_id,permission) VALUES('role-editor2','pricelists.format')`)
        uidV := mkUser(t, app, "viewer2", "pass123456", "role-viewer2", true)
        uidE := mkUser(t, app, "editor2", "pass123456", "role-editor2", true)
        _ = uidV
        _ = uidE

        jarV, _ := cookiejar.New(nil)
        cv := &http.Client{Jar: jarV}
        loginAs(t, srv, cv, "viewer2", "pass123456")
        jarE, _ := cookiejar.New(nil)
        ce := &http.Client{Jar: jarE}
        loginAs(t, srv, ce, "editor2", "pass123456")

        /* بدون ورود → 401 (آزمون امنیتی ۱) */
        anon := &http.Client{}
        r, _ := http.Get(srv.URL + "/api/theme-settings")
        r.Body.Close()
        if r.StatusCode != 401 {
                t.Fatalf("بدون ورود GET باید 401 باشد: %d", r.StatusCode)
        }
        b, _ := json.Marshal(map[string]interface{}{"settings": map[string]interface{}{}, "version": 0})
        rq, _ := http.NewRequest("PUT", srv.URL+"/api/theme-settings/2480/3508", bytes.NewReader(b))
        rq.Header.Set("Content-Type", "application/json")
        rq.Header.Set("Origin", srv.URL)
        r2, err := anon.Do(rq)
        if err != nil {
                t.Fatal(err)
        }
        r2.Body.Close()
        if r2.StatusCode != 401 {
                t.Fatalf("بدون ورود PUT باید 401 باشد: %d", r2.StatusCode)
        }

        /* viewer: GET مجاز، PUT ممنوع (آزمون امنیتی ۲ — اعمال واقعی در Backend) */
        r3, err := cv.Get(srv.URL + "/api/theme-settings")
        if err != nil {
                t.Fatal(err)
        }
        r3.Body.Close()
        if r3.StatusCode != 200 {
                t.Fatalf("viewer با pricelists.view باید GET بتواند: %d", r3.StatusCode)
        }
        r4, _ := http.NewRequest("PUT", srv.URL+"/api/theme-settings/2480/3508", bytes.NewReader(b))
        r4.Header.Set("Content-Type", "application/json")
        r4.Header.Set("Origin", srv.URL)
        respV, err := cv.Do(r4)
        if err != nil {
                t.Fatal(err)
        }
        respV.Body.Close()
        if respV.StatusCode != 403 {
                t.Fatalf("viewer بدون pricelists.format نباید PUT بتواند: %d", respV.StatusCode)
        }
        /* رد مجوز در audit ثبت شد (entity='api' + مسیر theme-settings در entity_id) */
        var n int
        app.Store.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action='perm.denied' AND entity_id LIKE '/api/theme-settings%'`).Scan(&n)
        if n < 1 {
                t.Fatal("رد مجوز PUT در گزارش فعالیت ثبت نشد")
        }
        /* editor: PUT مجاز + audit با مسیر/مقدار */
        r5, _ := http.NewRequest("PUT", srv.URL+"/api/theme-settings/2480/3508", bytes.NewReader(
                mustJSON(map[string]interface{}{"settings": map[string]interface{}{
                        "fonts": map[string]interface{}{"lh": 1.66},
                }, "version": 0})))
        r5.Header.Set("Content-Type", "application/json")
        r5.Header.Set("Origin", srv.URL)
        respE, err := ce.Do(r5)
        if err != nil {
                t.Fatal(err)
        }
        var j map[string]interface{}
        json.NewDecoder(respE.Body).Decode(&j)
        respE.Body.Close()
        if respE.StatusCode != 200 || j["version"].(float64) != 1 {
                t.Fatalf("editor PUT: code=%d j=%v", respE.StatusCode, j)
        }
        if j["updatedByName"] != "editor2" {
                t.Fatalf("نام تغییردهنده برنگشت: %v", j)
        }
        var auditDetail string
        _ = app.Store.db.QueryRow(`SELECT details FROM audit_logs WHERE action='theme_settings.update'`).Scan(&auditDetail)
        if !strings.Contains(auditDetail, "fonts.lh") {
                t.Fatalf("جزئیات audit باید مسیر تغییر را داشته باشد: %s", auditDetail)
        }
        /* نبض سرور شامل themeSettingsVersion برای کاربر واردشده (§۶) */
        r6, err := ce.Get(srv.URL + "/api/health")
        if err != nil {
                t.Fatal(err)
        }
        var hj map[string]interface{}
        json.NewDecoder(r6.Body).Decode(&hj)
        r6.Body.Close()
        if _, ok := hj["themeSettingsVersion"]; !ok {
                t.Fatal("نبض سرور باید themeSettingsVersion داشته باشد")
        }
        /* تاریخچه برای viewer (فقط pricelists.format) → 403 */
        r7, err := cv.Get(srv.URL + "/api/theme-settings/2480/3508/history")
        if err != nil {
                t.Fatal(err)
        }
        r7.Body.Close()
        if r7.StatusCode != 403 {
                t.Fatalf("history نیاز به pricelists.format دارد: %d", r7.StatusCode)
        }
        /* بازگردانی مجوزدار — بدون دورزدن مجوزها (§۷) */
        r8, _ := http.NewRequest("POST", srv.URL+"/api/theme-settings/2480/3508/restore",
                bytes.NewReader(mustJSON(map[string]interface{}{"version": 1})))
        r8.Header.Set("Content-Type", "application/json")
        r8.Header.Set("Origin", srv.URL)
        respR, err := cv.Do(r8)
        if err != nil {
                t.Fatal(err)
        }
        respR.Body.Close()
        if respR.StatusCode != 403 {
                t.Fatalf("restore بدون pricelists.format باید 403 باشد: %d", respR.StatusCode)
        }
}

func mkRole(t *testing.T, a *App, id, name string) {
        t.Helper()
        if _, err := a.Store.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES(?,?,0,'',?)",
                id, name, nowRFC3339()); err != nil {
                t.Fatal(err)
        }
}

func mustJSON(v interface{}) []byte {
        b, err := json.Marshal(v)
        if err != nil {
                panic(err)
        }
        return b
}

/* ---------- ۶) §۸: Revision در PUT /api/state حالت محلی ---------- */

func TestLocalStateRevisionEnforced(t *testing.T) {
        _, srv := newTestApp(t)
        /* اولین state بدون revision → مجاز (راه‌اندازی اول) */
        st := sampleState(1)
        b, _ := json.Marshal(map[string]interface{}{"state": st})
        req, _ := http.NewRequest("PUT", srv.URL+"/api/state", bytes.NewReader(b))
        req.Header.Set("Origin", srv.URL)
        req.Header.Set("Content-Type", "application/json")
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        var j map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&j)
        resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("اولین ذخیره بدون revision باید مجاز باشد: %d %v", resp.StatusCode, j)
        }
        rev1 := int64(j["revision"].(float64))
        /* ذخیرهٔ دوم بدون revision → 400 (دو تب کنترل شوند) */
        req2, _ := http.NewRequest("PUT", srv.URL+"/api/state", bytes.NewReader(b))
        req2.Header.Set("Origin", srv.URL)
        req2.Header.Set("Content-Type", "application/json")
        resp2, _ := http.DefaultClient.Do(req2)
        var j2 map[string]interface{}
        json.NewDecoder(resp2.Body).Decode(&j2)
        resp2.Body.Close()
        if resp2.StatusCode != 400 {
                t.Fatalf("ذخیرهٔ بعدی بدون revision باید 400 باشد: %d", resp2.StatusCode)
        }
        /* revision کهنه → 409 */
        b3, _ := json.Marshal(map[string]interface{}{"state": st, "revision": rev1 - 1})
        req3, _ := http.NewRequest("PUT", srv.URL+"/api/state", bytes.NewReader(b3))
        req3.Header.Set("Origin", srv.URL)
        req3.Header.Set("Content-Type", "application/json")
        resp3, _ := http.DefaultClient.Do(req3)
        resp3.Body.Close()
        if resp3.StatusCode != 409 {
                t.Fatalf("revision کهنه باید 409 باشد: %d", resp3.StatusCode)
        }
        /* revision درست → موفق */
        b4, _ := json.Marshal(map[string]interface{}{"state": st, "revision": rev1})
        req4, _ := http.NewRequest("PUT", srv.URL+"/api/state", bytes.NewReader(b4))
        req4.Header.Set("Origin", srv.URL)
        req4.Header.Set("Content-Type", "application/json")
        resp4, _ := http.DefaultClient.Do(req4)
        var j4 map[string]interface{}
        json.NewDecoder(resp4.Body).Decode(&j4)
        resp4.Body.Close()
        if resp4.StatusCode != 200 || int64(j4["revision"].(float64)) != rev1+1 {
                t.Fatalf("revision درست باید موفق باشد: %d %v", resp4.StatusCode, j4)
        }
}

/* ---------- ۷) هم‌ارزی نقشهٔ اندازه با JS ---------- */

func TestSizeOfFormatParity(t *testing.T) {
        expect := map[string][2]int{
                "a4p": {2480, 3508}, "a4l": {3508, 2480},
                "mobile95": {1440, 3120}, "mobile": {1440, 2560},
        }
        for fk, e := range expect {
                w, h, ok := sizeOfFormat(fk)
                if !ok || w != e[0] || h != e[1] {
                        t.Fatalf("%s: %dx%d (انتظار %dx%d)", fk, w, h, e[0], e[1])
                }
        }
        if _, _, ok := sizeOfFormat("a9"); ok {
                t.Fatal("قالب‌بندی ناشناخته باید رد شود")
        }
}

/* ---------- ۸) مهاجرت LocalStorage قدیمی از طریق /api/migrate (§۹) ---------- */

func TestMigrateLegacyBrowserStateCarriesSharedPaths(t *testing.T) {
        app, srv := newTestApp(t)
        _ = app
        /* state خام قدیمی با themeConfig شامل مسیرهای اشتراکی + استثنا */
        legacy := map[string]interface{}{
                "v": 3,
                "company": map[string]interface{}{"name": "شرکت قدیمی"},
                "settings": map[string]interface{}{
                        "template": "nowruz", "format": "a4p",
                        "themeConfig": map[string]interface{}{
                                "nowruz": map[string]interface{}{
                                        "a4p": map[string]interface{}{
                                                "bg":      map[string]interface{}{"opacity": 0.42, "zoom": 1.9},
                                                "fonts":   map[string]interface{}{"family": "shabnam"},
                                        },
                                },
                        },
                },
                "categories": []interface{}{},
                "products":   []interface{}{},
        }
        b, _ := json.Marshal(map[string]interface{}{"state": legacy})
        req, _ := http.NewRequest("POST", srv.URL+"/api/migrate", bytes.NewReader(b))
        req.Header.Set("Origin", srv.URL)
        req.Header.Set("Content-Type", "application/json")
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        var j map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&j)
        resp.Body.Close()
        if resp.StatusCode != 200 {
                t.Fatalf("مهاجرت ناموفق: %d %v", resp.StatusCode, j)
        }
        if j["themeLayers"].(float64) < 1 {
                t.Fatalf("لایهٔ اشتراکی از مهاجرت ساخته نشد: %v", j)
        }
        /* لایه شامل مسیرهای اشتراکی است */
        layers, _ := app.Store.LoadThemeLayers()
        a4p, ok := layers["2480x3508"]
        if !ok {
                t.Fatal("لایهٔ a4p پس از مهاجرت مرورگر موجود نیست")
        }
        bg := a4p.Settings["bg"].(map[string]interface{})
        fo := a4p.Settings["fonts"].(map[string]interface{})
        if bg["opacity"] != 0.42 || fo["family"] != "shabnam" {
                t.Fatalf("مسیرهای اشتراکی مهاجرت نشدند: %v", a4p.Settings)
        }
        /* themeConfig ذخیره‌شده فقط استثنا دارد (zoom) */
        var tcRaw string
        _ = app.Store.db.QueryRow(`SELECT value FROM settings WHERE key='themeConfig'`).Scan(&tcRaw)
        if !strings.Contains(tcRaw, "zoom") || strings.Contains(tcRaw, "shabnam") {
                t.Fatalf("themeConfig پس از مهاجرت باید فقط استثنا داشته باشد: %s", tcRaw)
        }
        _, _ = io.Discard, fmt.Sprint()
}
