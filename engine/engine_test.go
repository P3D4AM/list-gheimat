// engine_test.go — تست واحد موتور محلی: پایگاه داده، state، فایل‌ها،
// مهاجرت، بکاپ/بازیابی و امنیت مسیر (پوشش بخش ۱۰ مأموریت).
//
// هر تست روی یک پوشهٔ موقت Data کار می‌کند؛ هیچ State جهانی مشترک نیست.
package main

import (
        "archive/zip"
        "bytes"
        "database/sql"
        "encoding/base64"
        "encoding/json"
        "errors"
        "fmt"
        "io"
        "log"
        "net/http"
        "net/http/httptest"
        "os"
        "path/filepath"
        "strings"
        "testing"
        "time"
)

var testLogger = log.New(io.Discard, "", 0)

func newTestStore(t *testing.T) (*Store, string) {
        t.Helper()
        root := t.TempDir()
        if err := ensureDataDirs(root); err != nil {
                t.Fatal(err)
        }
        s, err := openStore(root, testLogger)
        if err != nil {
                t.Fatalf("openStore: %v", err)
        }
        t.Cleanup(func() { s.Close() })
        return s, root
}

/* PNG 1×1 و GIF 1×1 با محتوای متفاوت (برای تست‌های dedup و شکست IO) */
func png1x1() []byte {
        b64 := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
        b, _ := base64.StdEncoding.DecodeString(b64)
        return b
}

func gif1x1() []byte {
        b64 := "R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"
        b, _ := base64.StdEncoding.DecodeString(b64)
        return b
}

func dataURL(b []byte) string {
        return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
}

func gifDataURL(b []byte) string {
        return "data:image/gif;base64," + base64.StdEncoding.EncodeToString(b)
}

func floatPtr(f float64) *float64 { return &f }

func sampleState(nProducts int) *State {
        st := &State{V: 1}
        st.Company = Company{Name: "شرکت تست", Website: "example.com", Logo: dataURL(png1x1())}
        st.Settings = Settings{Currency: "toman", Layout: "table",
                DocTitle: "لیست تست", Mobile: false, Template: "nowruz", Format: "a4p"}
        st.Categories = []Category{{ID: "c1", Name: "دستهٔ یک"}, {ID: "c2", Name: "دستهٔ دو"}}
        st.Products = []Product{}
        for i := 0; i < nProducts; i++ {
                p := Product{
                        ID:   fmt.Sprintf("p%d", i+1),
                        Name: fmt.Sprintf("محصول %d", i+1),
                        Unit: "عدد", Brand: "برند", Warranty: "یک سال", Available: true,
                        Desc: "توضیح", Photo: dataURL(png1x1()),
                }
                cat := "c1"
                if i%2 == 1 {
                        cat = "c2"
                }
                p.CatID = &cat
                p.Price = floatPtr(float64(i+1) * 1000)
                if i == 0 {
                        p.OldPrice = floatPtr(9999)
                }
                st.Products = append(st.Products, p)
        }
        st.Meta = StateMeta{Seeded: "demo", DemoDismissed: true}
        return st
}

/* ---------- ۱) پایگاه داده ---------- */

func TestDBCreateAndMigrations(t *testing.T) {
        s, root := newTestStore(t)
        /* (۳.۰) اسکیما v7 = پاک‌سازی مجوزهای حالت Local حذف‌شده (Server-Only) */
        if s.SchemaVersion() != 7 {
                t.Fatalf("نسخهٔ اسکیما باید ۷ باشد؛ هست %d", s.SchemaVersion())
        }
        var v6Tables int
        if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'
                AND name IN ('shared_theme_settings','shared_theme_settings_history','user_prefs')`).Scan(&v6Tables); err != nil || v6Tables != 3 {
                t.Fatalf("جداول 2.1.3 باید ساخته شوند؛ count=%d err=%v", v6Tables, err)
        }
        _ = root
        var waTables int
        if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'
                AND name IN ('whatsapp_jobs','whatsapp_log')`).Scan(&waTables); err != nil || waTables != 2 {
                t.Fatalf("جداول WhatsApp باید ساخته شوند؛ count=%d err=%v", waTables, err)
        }
        _ = root
        /* v2: ستون کد کالا باید موجود باشد */
        var hasCode bool
        crows, cerr := s.db.Query("PRAGMA table_info(products)")
        if cerr != nil {
                t.Fatalf("PRAGMA table_info: %v", cerr)
        }
        for crows.Next() {
                var cid int
                var cname, ctype string
                var notnull int
                var dfltValue interface{}
                var pk int
                if err := crows.Scan(&cid, &cname, &ctype, &notnull, &dfltValue, &pk); err == nil && cname == "code" {
                        hasCode = true
                }
        }
        crows.Close()
        if !hasCode {
                t.Fatalf("ستون code در جدول products ساخته نشد")
        }
        var n int
        if err := s.db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n); err != nil || n < 1 {
                t.Fatalf("سطر مهاجرت ثبت نشد: %v n=%d", err, n)
        }
        s.Close()
        /* بازکردن مجدد: idempotent */
        s2, err := openStore(root, testLogger)
        if err != nil {
                t.Fatalf("بازکردن مجدد: %v", err)
        }
        defer s2.Close()
        if s2.SchemaVersion() != 7 {
                t.Fatalf("بازکردن مجدد نسخه را خراب کرد: %d", s2.SchemaVersion())
        }
}

func TestDBCorruptNotOverwritten(t *testing.T) {
        root := t.TempDir()
        if err := ensureDataDirs(root); err != nil {
                t.Fatal(err)
        }
        if err := os.WriteFile(dbPath(root), []byte("این اصلاً دیتابیس نیست — خراب!"), 0o644); err != nil {
                t.Fatal(err)
        }
        if _, err := openStore(root, testLogger); err == nil {
                t.Fatal("دیتابیس خراب باید خطا بدهد، نه بی‌سروصدا بازنویسی شود")
        }
        /* فایل باید دست‌نخورده مانده باشد (بدون بازنویسی!) */
        b, _ := os.ReadFile(dbPath(root))
        if !strings.Contains(string(b), "خراب") {
                t.Fatal("فایل خراب بازنویسی شده — نقض اصل حفظ داده")
        }
}

/* ---------- ۲) state رفت‌وبرگشت ---------- */

func TestStateRoundTrip(t *testing.T) {
        s, root := newTestStore(t)
        in := sampleState(3)
        res, err := s.SaveState(in, ValidateReport{})
        if err != nil {
                t.Fatalf("SaveState: %v", err)
        }
        if res.Products != 3 || res.Categories != 2 || res.Images != 4 {
                t.Fatalf("شمارش ذخیره اشتباه: %+v", res)
        }
        out, err := s.LoadState()
        if err != nil {
                t.Fatalf("LoadState: %v", err)
        }
        if out.Company.Name != in.Company.Name {
                t.Fatalf("نام شرکت از دست رفت: %q", out.Company.Name)
        }
        if !strings.HasPrefix(out.Company.Logo, "/files/images/company/") {
                t.Fatalf("لوگو باید آدرس فایل موتور باشد: %q", out.Company.Logo)
        }
        if len(out.Products) != 3 || out.Products[2].Name != in.Products[2].Name {
                t.Fatalf("محصولات رفت‌وبرگشت نشدند: %+v", out.Products)
        }
        if out.Products[0].Photo == "" || !strings.HasPrefix(out.Products[0].Photo, "/files/images/products/") {
                t.Fatalf("عکس محصول به فایل نگاشت نشد: %q", out.Products[0].Photo)
        }
        if out.Settings.DocTitle != in.Settings.DocTitle || out.Settings.Mobile != in.Settings.Mobile {
                t.Fatalf("تنظیمات رفت‌وبرگشت نشدند: %+v", out.Settings)
        }
        if out.Meta.Seeded != "demo" {
                t.Fatalf("meta از دست رفت")
        }
        if out.Products[1].CatID == nil || *out.Products[1].CatID != "c2" {
                t.Fatalf("ارتباط دسته حفظ نشد")
        }
        /* فایل واقعی روی دیسک هست؟ */
        var rel string
        _ = s.db.QueryRow("SELECT rel_path FROM files LIMIT 1").Scan(&rel)
        if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
                t.Fatalf("فایل عکس روی دیسک نیست: %v", err)
        }
        /* مسیرها نسبی‌اند (هرگز مطلق) */
        if strings.HasPrefix(rel, "/") || strings.Contains(rel, root) {
                t.Fatalf("مسیر مطلق در دیتابیس: %s", rel)
        }
}

/* ---------- v2: موتور پیش‌نمایش حرفه‌ای ---------- */

func TestPreviewEngineRoundTrip(t *testing.T) {
        s, root := newTestStore(t)
        in := sampleState(2)
        in.Settings.Template = "yalda-night"
        in.Settings.Format = "a4l"
        in.Settings.Backgrounds = map[string]map[string]string{
                "yalda-night": {"a4l": dataURL(png1x1())},
        }
        in.Settings.Preview = map[string]interface{}{
                "fontScale": 1.15, "showCode": true, "promo": "تخفیف ویژهٔ هفته",
        }
        in.Products[0].Code = "SKU-1001"
        if _, err := s.SaveState(in, ValidateReport{}); err != nil {
                t.Fatalf("SaveState v2: %v", err)
        }
        out, err := s.LoadState()
        if err != nil {
                t.Fatalf("LoadState v2: %v", err)
        }
        if out.Settings.Template != "yalda-night" || out.Settings.Format != "a4l" {
                t.Fatalf("قالب/قالب‌بندی رفت‌وبرگشت نشد: %+v", out.Settings)
        }
        if out.Products[0].Code != "SKU-1001" {
                t.Fatalf("کد کالا رفت‌وبرگشت نشد: %q", out.Products[0].Code)
        }
        bg := out.Settings.Backgrounds["yalda-night"]["a4l"]
        if !strings.HasPrefix(bg, "/files/images/custom/") {
                t.Fatalf("پس‌زمینه باید به فایل نسبی نگاشت شود: %q", bg)
        }
        /* فایل واقعی روی دیسک؟ */
        if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(bg, "/files/")))); err != nil {
                t.Fatalf("فایل پس‌زمینه روی دیسک نیست: %v", err)
        }
        /* ذخیرهٔ دوباره با همان آدرس موتور → بدون تکرار فایل (Dedup) */
        var before int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM files").Scan(&before)
        if _, err := s.SaveState(out, ValidateReport{}); err != nil {
                t.Fatalf("SaveState دوباره: %v", err)
        }
        var after int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM files").Scan(&after)
        if after != before {
                t.Fatalf("تکرار فایل: قبل %d بعد %d", before, after)
        }
        /* گزینه‌های پیش‌نمایش با clamp رفت‌وبرگشت شوند */
        pv := out.Settings.Preview
        if v, _ := pv["fontScale"].(float64); v != 1.15 {
                t.Fatalf("fontScale رفت‌وبرگشت نشد: %v", pv["fontScale"])
        }
        if pv["showCode"] != true || pv["promo"] != "تخفیف ویژهٔ هفته" {
                t.Fatalf("گزینه‌های پیش‌نمایش رفت‌وبرگشت نشدند: %+v", pv)
        }
        /* حذف پس‌زمینه: خانهٔ خالی → کل خانه حذف می‌شود */
        out.Settings.Backgrounds = map[string]map[string]string{}
        if _, err := s.SaveState(out, ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        out2, _ := s.LoadState()
        if len(out2.Settings.Backgrounds["yalda-night"]) != 0 {
                t.Fatalf("حذف پس‌زمینه رفت‌وبرگشت نشد: %+v", out2.Settings.Backgrounds)
        }
}

/* v3 (v1.3.0): پیکربندی مستقل هر تم × هر قالب‌بندی — رفت‌وبرگشت کامل SQLite
   (مادهٔ ۱۰ مأموریت: تنظیمات تم‌ها در پرتابل گم نمی‌شوند؛ بکاپ/بازیابی هم همان جدول را می‌برد) */
func TestThemeConfigRoundTrip(t *testing.T) {
        s, _ := newTestStore(t)
        in := sampleState(1)
        in.Settings.ThemeConfig = map[string]map[string]map[string]interface{}{
                "yalda-night": {
                        "a4p": {
                                "bg":     map[string]interface{}{"opacity": 0.42, "zoom": 2, "x": 0.3, "y": 0.7, "fit": "contain"},
                                "surface": map[string]interface{}{"fill": "#fffaf3", "fillAlpha": 0.6, "vlines": true},
                                "table":  map[string]interface{}{"cols": []interface{}{"idx", "name", "price"}},
                                "fonts":  map[string]interface{}{"family": "shabnam", "title": 1.3},
                        },
                        "mobile": {
                                "bg": map[string]interface{}{"zoom": 1.8, "opacity": 0.8},
                        },
                },
        }
        if _, err := s.SaveState(in, ValidateReport{}); err != nil {
                t.Fatalf("SaveState v3: %v", err)
        }
        out, err := s.LoadState()
        if err != nil {
                t.Fatalf("LoadState v3: %v", err)
        }
        tc := out.Settings.ThemeConfig
        if len(tc) != 1 || tc["yalda-night"] == nil {
                t.Fatalf("themeConfig رفت‌وبرگشت نشد: %+v", tc)
        }
        slot := tc["yalda-night"]["a4p"]
        if slot == nil {
                t.Fatalf("قالب‌بندی a4p گم شد: %+v", tc["yalda-night"])
        }
        /* (2.1.3 §۲) استثناهای per-theme (bg.zoom/fit/x/y) رفت‌وبرگشت می‌شوند؛
           مسیر اشتراکی bg.opacity باید حذف شود (جای آن لایهٔ اندازه است) */
        if bg, _ := slot["bg"].(map[string]interface{}); bg["fit"] != "contain" || bg["zoom"] == nil {
                t.Fatalf("استثنای پس‌زمینه گم شد: %+v", slot["bg"])
        }
        if _, exists := slot["bg"].(map[string]interface{})["opacity"]; exists {
                t.Fatal("مسیر اشتراکی bg.opacity نباید در themeConfig بنشیند")
        }
        if z, _ := tc["yalda-night"]["mobile"]["bg"].(map[string]interface{})["zoom"].(float64); z != 1.8 {
                t.Fatalf("استقلال قالب‌بندی‌ها در رفت‌وبرگشت از بین رفت: %+v", tc["yalda-night"])
        }
        /* اعتبارسنجی شکل: شناسهٔ ناامن حذف؛ قالب‌بندی/گروه ناشنته حذف؛ سالم می‌ماند */
        bad := map[string]interface{}{
                "../evil": map[string]interface{}{"a4p": map[string]interface{}{"bg": map[string]interface{}{"zoom": 1.5}}},
                "nowruz": map[string]interface{}{
                        "a9":  map[string]interface{}{"bg": map[string]interface{}{"zoom": 1.5}},
                        "a4p": map[string]interface{}{"hax": map[string]interface{}{"x": 1}, "bg": map[string]interface{}{"zoom": 1.9, "opacity": 0.9}},
                },
        }
        got := validThemeConfig(bad)
        if len(got) != 1 || got["nowruz"] == nil {
                t.Fatalf("شناسهٔ ناامن حذف نشد یا تم سالم گم شد: %+v", got)
        }
        if len(got["nowruz"]) != 1 || got["nowruz"]["a4p"] == nil {
                t.Fatalf("قالب‌بندی ناشنته حذف نشد: %+v", got["nowruz"])
        }
        if bg, _ := got["nowruz"]["a4p"]["bg"].(map[string]interface{}); bg == nil || bg["zoom"] != 1.9 {
                t.Fatalf("استثنای سالم باید نگه داشته شود: %+v", got["nowruz"]["a4p"])
        }
        if _, ok := got["nowruz"]["a4p"]["hax"]; ok {
                t.Fatalf("گروه ناشنته حذف نشد: %+v", got["nowruz"]["a4p"])
        }
        if validThemeConfig("junk") != nil || validThemeConfig(nil) != nil {
                t.Fatalf("ورودی غیرمجاز باید nil شود")
        }
}

func TestValidateStateV2Whitelists(t *testing.T) {
        /* قالب با شناسهٔ ناامن رد؛ قالب‌بندی فقط سه کلید مجاز؛
           پس‌زمینه فقط تصویر سالم؛ کد کالا پاک‌سازی می‌شود */
        raw := map[string]interface{}{
                "company":  map[string]interface{}{"name": "تست"},
                "settings": map[string]interface{}{
                        "template": "../etc/passwd", "format": "a5", "layout": "editorial",
                        "backgrounds": map[string]interface{}{
                                "bad id": map[string]interface{}{"a4p": "data:image/png;base64,AAAA"},
                                "ok-tpl": map[string]interface{}{"a4p": "javascript:alert(1)", "mobile": dataURL(png1x1())},
                        },
                        "preview": map[string]interface{}{"fontScale": 99.0, "showCode": "yes", "promo": "x"},
                },
                "categories": []interface{}{},
                "products": []interface{}{
                        map[string]interface{}{"name": "P", "code": "  C1  "},
                },
        }
        st, rep, ok := ValidateState(raw)
        if !ok {
                t.Fatalf("state معتبر رد شد")
        }
        /* v1.4.0: سقوط امن تم = فصل جاری (تقویم شمسی) — هم‌ارز JS */
        if st.Settings.Template != seasonalTemplateNow() {
                t.Fatalf("شناسهٔ تم ناامن باید به فصل جاری برگردد: %q (انتظار %q)", st.Settings.Template, seasonalTemplateNow())
        }
        /* بدون پرچم mobile و قالب‌بندی نامعتبر → پیش‌فرض جدید لیست: mobile95 */
        if st.Settings.Format != "mobile95" {
                t.Fatalf("قالب‌بندی نامعتبر بدون پرچم mobile → mobile95: %q", st.Settings.Format)
        }
        if !st.Settings.Mobile {
                t.Fatalf("فرمت موبایل 9:19.5 باید پرچم mirror را روشن کند")
        }
        if st.Settings.Layout != "editorial" {
                t.Fatalf("layout=editorial باید پذبرده شود: %q", st.Settings.Layout)
        }
        if len(st.Settings.Backgrounds) != 1 || len(st.Settings.Backgrounds["ok-tpl"]) != 1 {
                t.Fatalf("پس‌زمینه‌های نامعتبر باید حذف شوند: %+v", st.Settings.Backgrounds)
        }
        if v := st.Settings.Backgrounds["ok-tpl"]["mobile"]; !strings.HasPrefix(v, "data:image/png") {
                t.Fatalf("پس‌زمینهٔ سالم باید بماند: %q", v)
        }
        if pv := st.Settings.Preview; pv["fontScale"].(float64) != 1.25 {
                t.Fatalf("fontScale باید clamp شود به ۱٫۲۵: %v", pv["fontScale"])
        }
        if st.Products[0].Code != "C1" {
                t.Fatalf("کد کالا باید trim شود: %q", st.Products[0].Code)
        }
        _ = rep
}

func TestValidateStateLegacyMobileMigration(t *testing.T) {
        /* state قدیمی (v1) بدون format → موبایل روشن یعنی فرمت موبایل؛ mobile آینه می‌ماند */
        raw := map[string]interface{}{
                "company":  map[string]interface{}{"name": "تست"},
                "settings": map[string]interface{}{"mobile": true},
                "products": []interface{}{map[string]interface{}{"name": "P"}},
        }
        st, _, ok := ValidateState(raw)
        if !ok {
                t.Fatal("state قدیمی معتبر است")
        }
        if st.Settings.Format != "mobile" || !st.Settings.Mobile {
                t.Fatalf("مهاجرت فرمت قدیمی نشد: %+v", st.Settings)
        }
        raw["settings"] = map[string]interface{}{"mobile": false}
        st, _, _ = ValidateState(raw)
        if st.Settings.Format != "a4p" || st.Settings.Mobile {
                t.Fatalf("مهاجرت فرمت a4p نشد: %+v", st.Settings)
        }
}

func TestStateUpdateDeleteOrphan(t *testing.T) {
        s, _ := newTestStore(t)
        if _, err := s.SaveState(sampleState(4), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        /* فایل‌های عکس مرجع‌دار — dedup: ۴ عکس هم‌محتوا → ۱ فایل + ۱ لوگو = ۲ */
        var ref int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM files WHERE ref_count>0").Scan(&ref)
        if ref != 2 {
                t.Fatalf("فایل‌های مرجع‌دار: %d", ref)
        }
        /* حذف: فقط یک محصول بدون عکس/لوگو بماند → هر دو فایل بی‌مرجع (orphan) می‌شوند */
        one := sampleState(1)
        one.Products[0].Photo = ""
        one.Company.Logo = ""
        if _, err := s.SaveState(one, ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        var prods int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM products").Scan(&prods)
        if prods != 1 {
                t.Fatalf("حذف محصولات اعمال نشد: %d", prods)
        }
        var orph int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM files WHERE orphaned=1 AND ref_count=0").Scan(&orph)
        if orph != 2 {
                t.Fatalf("فایل‌های بی‌مرجع شناسایی نشدند: %d", orph)
        }
        /* HasData */
        has, _ := s.HasData()
        if !has {
                t.Fatal("HasData باید true باشد")
        }
}

func TestSaveStateAtomicRollback(t *testing.T) {
        s, root := newTestStore(t)
        if _, err := s.SaveState(sampleState(2), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        var before int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM products").Scan(&before)
        /* خرابی میانی: پوشهٔ عکس‌ها را به فایل تبدیل می‌کنیم تا MkdirAll شکست بخورد */
        imgDir := filepath.Join(root, "images", "products")
        if err := os.RemoveAll(imgDir); err != nil {
                t.Fatal(err)
        }
        if err := os.WriteFile(imgDir, []byte("x"), 0o644); err != nil {
                t.Fatal(err)
        }
        broken := sampleState(1)
        /* عکس «جدید» (محتوای متفاوت) تا ensureFile مجبور به نوشتن فایل تازه شود
           و روی پوشهٔ خراب (فایل به‌جای پوشه) شکست بخورد */
        broken.Products[0].Photo = gifDataURL(gif1x1())
        broken.Products[0].Name = "باید ذخیره نشود"
        if _, err := s.SaveState(broken, ValidateReport{}); err == nil {
                t.Fatal("ذخیره باید شکست می‌خورد")
        }
        var after int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM products").Scan(&after)
        if after != before {
                t.Fatalf("تراکنش rollback نشد: قبل=%d بعد=%d", before, after)
        }
        var name string
        _ = s.db.QueryRow("SELECT name FROM products LIMIT 1").Scan(&name)
        if name == "باید ذخیره نشود" {
                t.Fatal("دادهٔ ناقص وارد شد")
        }
        /* بازگرداندن پوشه برای بقیهٔ تست‌ها */
        os.Remove(imgDir)
        _ = os.MkdirAll(imgDir, 0o755)
}

func TestImageDedup(t *testing.T) {
        s, _ := newTestStore(t)
        in := sampleState(3)
        in.Company.Logo = dataURL(png1x1())
        for i := range in.Products {
                in.Products[i].Photo = dataURL(png1x1()) // همه هم‌محتوا
        }
        if _, err := s.SaveState(in, ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        var n int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM files").Scan(&n)
        /* دو kind مختلف: لوگو (company) و عکس محصول (product) → ۲ فایل؛ نه ۴ */
        if n != 2 {
                t.Fatalf("dedup کار نکرد: %d فایل به‌جای ۲", n)
        }
        /* مرجع‌دهی درست؟ لوگو ۱ مرجع، عکس محصول ۳ مرجع */
        var ref int
        _ = s.db.QueryRow("SELECT ref_count FROM files WHERE kind='product'").Scan(&ref)
        if ref != 3 {
                t.Fatalf("ref_count عکس محصول باید ۳ باشد؛ %d", ref)
        }
}

func TestEngineFileRefUnknownDropped(t *testing.T) {
        s, _ := newTestStore(t)
        in := sampleState(1)
        in.Products[0].Photo = "/files/images/products/nonexistent-ghost.jpg"
        res, err := s.SaveState(in, ValidateReport{})
        if err != nil {
                t.Fatal(err)
        }
        if res.Dropped != 1 {
                t.Fatalf("عکس ناموجود باید dropped شود: %+v", res)
        }
        out, _ := s.LoadState()
        if out.Products[0].Photo != "" {
                t.Fatalf("عکس ناموجود باید حذف شود: %q", out.Products[0].Photo)
        }
}

/* ---------- ۳) امنیت مسیر/فایل ---------- */

func TestPathTraversalSafety(t *testing.T) {
        root := t.TempDir()
        os.MkdirAll(filepath.Join(root, "files"), 0o755)
        cases := []struct {
                rel  string
                want bool
        }{
                {"images/products/ab12.jpg", true},
                {"documents/descriptions/x.txt", true},
                {"images/../database/list-gheimat.db", false},
                {"../../etc/passwd", false},
                {"images/products/..%2fx", false},
                {"images/products/.hidden", false},
                {"images/products/x.exe", false}, /* پسوند غیرمجاز در سرو */
                {"", false},
        }
        for _, c := range cases {
                if got := filesServeAllowed(c.rel); got != c.want {
                        t.Errorf("filesServeAllowed(%q)=%v want=%v", c.rel, got, c.want)
                }
        }
        for _, bad := range []string{"../x", "a/../../b", "/abs"} {
                if relPathSafe(bad) {
                        t.Errorf("relPathSafe(%q) باید false باشد", bad)
                }
                if _, ok := safeJoin(root, "files", bad); ok && !strings.HasPrefix(filepath.ToSlash(bad), "files/") {
                        t.Errorf("safeJoin نباید اجازه بدهد: %q", bad)
                }
        }
        /* safeJoin اثبات‌شده روی مبنای واقعی */
        ok1, k := safeJoin(root, "files", "images/ok.jpg")
        if !k || !strings.HasPrefix(ok1, root) {
                t.Errorf("safeJoin سالم رد شد")
        }
        _ = ok1
}

func TestPruneOrphansOnlyOld(t *testing.T) {
        s, _ := newTestStore(t)
        if _, err := s.SaveState(sampleState(2), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        /* حذف مرجع → orphan با last_seen جدید؛ هرس ۳۰ روزه نباید بزند */
        one := sampleState(0)
        one.Products = nil
        one.Company.Logo = ""
        if _, err := s.SaveState(one, ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        removed, err := s.PruneOrphans(30)
        if err != nil {
                t.Fatal(err)
        }
        if len(removed) != 0 {
                t.Fatalf("فایل تازهٔ بی‌مرجع نباید حذف شود: %v", removed)
        }
        /* حالا last_seen را قدیمی می‌کنیم → هرس می‌زند */
        if _, err := s.db.Exec("UPDATE files SET last_seen_at='2020-01-01T00:00:00Z' WHERE orphaned=1"); err != nil {
                t.Fatal(err)
        }
        removed, err = s.PruneOrphans(30)
        if err != nil {
                t.Fatal(err)
        }
        if len(removed) == 0 {
                t.Fatal("فایل قدیمیِ بی‌مرجع باید هرس شود")
        }
        var n int
        _ = s.db.QueryRow("SELECT COUNT(*) FROM files WHERE ref_count=0").Scan(&n)
        if n != 0 {
                t.Fatalf("سطرهای هرس‌شده از دیتابیس حذف نشدند: %d", n)
        }
}

/* ---------- ۴) مهاجرت ---------- */

func stateToMap(st *State) map[string]interface{} {
        b, _ := json.Marshal(st)
        var m map[string]interface{}
        json.Unmarshal(b, &m)
        return m
}

func TestMigrationFlow(t *testing.T) {
        s, _ := newTestStore(t)
        has, _ := s.HasData()
        if has {
                t.Fatal("دیتابیس تازه نباید داده داشته باشد")
        }
        in := sampleState(5)
        raw := stateToMap(in)
        st, rep, ok := ValidateState(raw)
        if !ok {
                t.Fatal("state نمونه معتبر شناخته نشد")
        }
        res, err := s.SaveState(&st, rep)
        if err != nil {
                t.Fatal(err)
        }
        if res.Products != 5 {
                t.Fatalf("مهاجرت باید ۵ محصول بنویسد: %+v", res)
        }
        _ = s.SetMeta("migration_done", "1")
        _ = s.SetMeta("migration_fingerprint", hashBytes([]byte("FP1")))
        /* idempotent: همان fingerprint → بدون تغییر */
        if v, ok2, _ := s.GetMeta("migration_done"); !ok2 || v != "1" {
                t.Fatal("پرچم مهاجرت ثبت نشد")
        }
        c, _ := s.Counts()
        if c.Products != 5 {
                t.Fatalf("مهاجرت: ۵ محصول انتظار می‌رفت؛ %d", c.Products)
        }
}

func TestValidateStateDropsInvalid(t *testing.T) {
        raw := map[string]interface{}{
                "company":  map[string]interface{}{"name": "شرکت", "evil": 1},
                "settings": map[string]interface{}{"currency": "HACK"},
                "categories": []interface{}{
                        map[string]interface{}{"id": "c1", "name": "خوب"},
                        "junk",
                        map[string]interface{}{"id": "x", "name": ""},
                },
                "products": []interface{}{
                        map[string]interface{}{"id": "p1", "name": "سالم", "catId": "c1", "price": 100.0, "photo": dataURL(png1x1())},
                        map[string]interface{}{"id": "p2", "price": 5}, /* بدون نام → حذف */
                        map[string]interface{}{"id": "p3", "name": "عکس‌خراب", "photo": "javascript:alert(1)"},
                        "junk",
                },
                "meta": map[string]interface{}{"seeded": "demo"},
        }
        st, rep, ok := ValidateState(raw)
        if !ok {
                t.Fatal("state باید ok باشد")
        }
        if len(st.Products) != 2 {
                t.Fatalf("باید ۲ محصول معتبر بماند: %d", len(st.Products))
        }
        if st.Settings.Currency != "toman" {
                t.Fatalf("واحد هکری باید به پیش‌فرض برگردد: %s", st.Settings.Currency)
        }
        if st.Products[1].Photo != "" {
                t.Fatalf("عکس javascript: باید حذف شود: %q", st.Products[1].Photo)
        }
        if rep.Dropped < 3 {
                t.Fatalf("موارد حذف‌شده باید گزارش شوند: %+v", rep)
        }
        if len(st.Categories) != 1 {
                t.Fatalf("دستهٔ بی‌نام حذف شود: %+v", st.Categories)
        }
}

func TestValidateStateRejectsNonState(t *testing.T) {
        for _, raw := range []map[string]interface{}{nil, {}, {"x": 1}} {
                if _, _, ok := ValidateState(raw); ok {
                        t.Errorf("ورودی غیرstate پذیرفته شد: %v", raw)
                }
        }
}

/* ---------- ۵) بکاپ و بازیابی ---------- */

func TestBackupRestoreRoundTrip(t *testing.T) {
        s, root := newTestStore(t)
        if _, err := s.SaveState(sampleState(4), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        name, mf, err := s.CreateBackup()
        if err != nil {
                t.Fatal(err)
        }
        if !strings.HasPrefix(name, "listgheimat-backup-") || !strings.HasSuffix(name, ".zip") {
                t.Fatalf("نام پشتیبان معیار ندارد: %s", name)
        }
        if mf.Format != BackupFormatVersion || mf.SchemaVersion == 0 || mf.Counts.Products != 4 {
                t.Fatalf("manifest ناقص: %+v", mf)
        }
        zipPath := filepath.Join(root, "backups", name)
        zr, err := zip.OpenReader(zipPath)
        if err != nil {
                t.Fatal(err)
        }
        var hasManifest bool
        for _, f := range zr.File {
                if f.Name == "manifest.json" {
                        hasManifest = true
                }
        }
        zr.Close()
        if !hasManifest {
                t.Fatal("manifest.json در zip نیست")
        }

        /* تغییر وضعیت فعلی → بازیابی باید وضعیت قبلی را برگرداند */
        sabotage := sampleState(1)
        sabotage.Company.Name = "خرابکاری"
        sabotage.Company.Logo = ""
        if _, err := s.SaveState(sabotage, ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        zipBytes, _ := os.ReadFile(zipPath)
        res, err := s.RestoreBackup(zipBytes)
        if err != nil {
                t.Fatalf("RestoreBackup: %v", err)
        }
        if res.Products != 4 || res.Images == 0 {
                t.Fatalf("نتیجهٔ بازیابی: %+v", res)
        }
        out, _ := s.LoadState()
        if len(out.Products) != 4 || out.Company.Name != "شرکت تست" {
                t.Fatalf("بازیابی state را برنگرداند: %d محصول، نام=%q", len(out.Products), out.Company.Name)
        }
        if out.Products[0].Photo == "" {
                t.Fatal("عکس‌ها بعد از بازیابی گم شدند")
        }
        /* pre-restore ساخته شده؟ */
        if !strings.HasPrefix(res.PreRestore, "pre-restore-") {
                t.Fatalf("پشتیبان پیش از بازیابی ثبت نشد: %q", res.PreRestore)
        }
}

/*
        بازیابی نجات: دیتابیس فعلی خراب → RestoreRescue باید کار کند

(مسیر پیشنهادی STARTUP-ERROR: VISTORA.exe --restore …)
*/
func TestRestoreRescueOnCorruptDB(t *testing.T) {
        s, root := newTestStore(t)
        if _, err := s.SaveState(sampleState(2), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        /* پشتیبان سالم */
        var zipBytes bytes.Buffer
        if err := s.CreateBackupTo(&zipBytes); err != nil {
                t.Fatal(err)
        }
        /* خراب‌کردن دیتابیس + بستن */
        s.Close()
        if err := os.WriteFile(dbPath(root), []byte("CORRUPT - NOT A DATABASE"), 0o644); err != nil {
                t.Fatal(err)
        }
        /* بازیابی معمول غیرممکن؛ نجات باید انجام شود */
        res, err := RestoreRescue(root, zipBytes.Bytes())
        if err != nil {
                t.Fatalf("بازیابی نجات ناموفق: %v", err)
        }
        if res.Products != 2 {
                t.Fatalf("بعد از نجات باید ۲ محصول باشد: %+v", res)
        }
        /* درخت قبلی حذف نشده و نگه‌داری شده */
        found := false
        entries, _ := os.ReadDir(filepath.Join(root, "backups"))
        for _, e := range entries {
                if strings.HasPrefix(e.Name(), "pre-restore-rescue-") {
                        found = true
                }
        }
        if !found {
                t.Fatal("درخت دادهٔ قبلی باید به‌جای حذف نگه‌داری شود")
        }
        /* دیتابیس تازه سالم است */
        s2, err := openStore(root, testLogger)
        if err != nil {
                t.Fatalf("بازکردی پس از نجات: %v", err)
        }
        defer s2.Close()
        c, _ := s2.Counts()
        if c.Products != 2 {
                t.Fatalf("شمارش پس از نجات: %+v", c)
        }
}

func TestRestoreRejectsCorruptZip(t *testing.T) {
        s, _ := newTestStore(t)
        if _, err := s.SaveState(sampleState(1), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        if _, err := s.RestoreBackup([]byte("این اصلاً ZIP نیست")); err == nil {
                t.Fatal("ZIP خراب باید رد شود")
        }
        /* state دست‌نخورده */
        out, _ := s.LoadState()
        if len(out.Products) != 1 {
                t.Fatal("state بعد از رد ZIP خراب تغییر کرد")
        }
}

func TestRestoreRejectsWrongHash(t *testing.T) {
        s, root := newTestStore(t)
        if _, err := s.SaveState(sampleState(2), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        name, _, err := s.CreateBackup()
        if err != nil {
                t.Fatal(err)
        }
        zipPath := filepath.Join(root, "backups", name)
        /* یک بایت از اولین فایل تصویری داخل zip را خراب می‌کنیم و دوباره می‌بندیم */
        zr, err := zip.OpenReader(zipPath)
        if err != nil {
                t.Fatal(err)
        }
        var buf bytes.Buffer
        zw := zip.NewWriter(&buf)
        for _, f := range zr.File {
                rc, _ := f.Open()
                content, _ := io.ReadAll(rc)
                rc.Close()
                if strings.HasPrefix(f.Name, "images/") && len(content) > 30 {
                        content[10] ^= 0xFF
                }
                w, _ := zw.Create(f.Name)
                w.Write(content)
        }
        zw.Close()
        zr.Close()
        if _, err := s.RestoreBackup(buf.Bytes()); err == nil {
                t.Fatal("hash اشتباه باید رد شود")
        }
        out, _ := s.LoadState()
        if len(out.Products) != 2 {
                t.Fatal("state بعد از رد hash اشتباه تغییر کرد")
        }
}

func TestRestoreRejectsMissingManifest(t *testing.T) {
        s, _ := newTestStore(t)
        var buf bytes.Buffer
        zw := zip.NewWriter(&buf)
        w, _ := zw.Create("database/list-gheimat.db")
        w.Write([]byte("fake"))
        zw.Close()
        if _, err := s.RestoreBackup(buf.Bytes()); err == nil {
                t.Fatal("بدون manifest باید رد شود")
        }
}

func TestRestoreZipSlipBlocked(t *testing.T) {
        s, _ := newTestStore(t)
        var buf bytes.Buffer
        zw := zip.NewWriter(&buf)
        w, _ := zw.Create("../../evil.txt")
        w.Write([]byte("pwn"))
        zw.Close()
        if _, err := s.RestoreBackup(buf.Bytes()); err == nil {
                t.Fatal("zip-slip باید رد شود")
        }
        if _, err := os.Stat("evil.txt"); err == nil {
                t.Fatal("فایل بیرون از Data نوشته شد!")
        }
}

func TestRestoreRollbackOnBadDB(t *testing.T) {
        s, root := newTestStore(t)
        if _, err := s.SaveState(sampleState(2), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        name, mf, err := s.CreateBackup()
        if err != nil {
                t.Fatal(err)
        }
        /* پشتیبان معتبر از نظر ساختار ولی با دیتابیس خراب:
           manifest را با hash همان db خراب بازسازی می‌کنیم */
        zr, _ := zip.OpenReader(filepath.Join(root, "backups", name))
        defer zr.Close()
        var buf bytes.Buffer
        zw := zip.NewWriter(&buf)
        var corruptedDB []byte = []byte("پیش هم SQLite بود، دیگر نیست!")
        for _, f := range zr.File {
                rc, _ := f.Open()
                content, _ := io.ReadAll(rc)
                rc.Close()
                if f.Name == "manifest.json" {
                        mf.DB.Path = "database/" + DBFileName
                        h := hashBytes(corruptedDB)
                        mf.DB.SHA256 = h
                        mf.DB.Size = int64(len(corruptedDB))
                        mb, _ := json.Marshal(mf)
                        content = mb
                }
                if f.Name == "database/"+DBFileName {
                        content = corruptedDB
                }
                w, _ := zw.Create(f.Name)
                w.Write(content)
        }
        zw.Close()

        if _, err := s.RestoreBackup(buf.Bytes()); err == nil {
                t.Fatal("db خراب باید رد شود")
        }
        /* state قبلی باید دست‌نخورده مانده باشد */
        out, err := s.LoadState()
        if err != nil {
                t.Fatalf("پس از رد بازیابی، دیتابیس باز نمی‌شود: %v", err)
        }
        if len(out.Products) != 2 || out.Company.Name != "شرکت تست" {
                t.Fatalf("وضعیت قبلی برنگشت: %+v", out.Company)
        }
}

/* ---------- ۶) خروجی JSON با عکس درون‌سازی‌شده ---------- */

func TestExportJSONInlinesImages(t *testing.T) {
        s, _ := newTestStore(t)
        if _, err := s.SaveState(sampleState(1), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        st, _ := s.LoadState()
        if st.Company.Logo == "" || !strings.HasPrefix(st.Company.Logo, "/files/") {
                t.Fatalf("لوگو فایل نیست: %q", st.Company.Logo)
        }
        /* دادهٔ فایل → Data URL (تابع اشتراکی موتور) */
        app := &App{Store: s, Root: s.root}
        d, err := app.readAsDataURL(st.Company.Logo)
        if err != nil {
                t.Fatal(err)
        }
        if !strings.HasPrefix(d, "data:image/png;base64,") {
                t.Fatalf("Data URL ساخته نشد: %.40s", d)
        }
}

/* ---------- ۷) سرور: امنیت و API ---------- */

/*
newTestApp — (۳.۰) هارنس سرور مونتاژ‌شده برای تست‌های منطق داده.

اپ کامل سروری ساخته می‌شود (همان buildHandler واقعی) + مدیر کل آزمایشی؛
و «کوکی نشست معتبر» در لایهٔ تست به همهٔ درخواست‌ها تزریق می‌شود تا تست‌های
منطق (state/تم/مهاجرت) بدون درگیری با جریان ورود، مسیرهای واقعی را بسننجند.
امنیتِ خودِ احراز هویت در server_test.go با نشست واقعی آزموده می‌شود.
*/
func newTestApp(t *testing.T) (*App, *httptest.Server) {
        s, root := newTestStore(t)
        if err := s.seedDefaultRolePerms(); err != nil {
                t.Fatal(err)
        }
        cfg := defaultServerConfig()
        app := &App{Store: s, Root: root, shutdown: make(chan struct{}),
                ServerMode: true, Server: cfg, loginLimiter: newLoginLimiter(), apiLimiter: newAPILimiter()}
        app.logg = testLogger

        /* مدیر کل آزمایشی + نشست تزریقی */
        hash, err := hashPasswordArgon2id("test-password-12345")
        if err != nil {
                t.Fatal(err)
        }
        uid := newID()
        now := time.Now().UTC().Format(time.RFC3339)
        if _, err := s.db.Exec(`INSERT INTO users(id,username,display_name,password_hash,role_id,
                is_active,must_change_password,created_at,updated_at,created_by) VALUES(?,?,?,?,?,1,0,?,?,'test')`,
                uid, "tester", "tester", hash, roleSuperAdmin, now, now); err != nil {
                t.Fatal(err)
        }
        raw, stok := newSessionToken()
        if _, err := s.db.Exec(`INSERT INTO sessions(id,user_id,token_hash,created_at,last_seen_at,expires_at,ip,user_agent)
                VALUES(?,?,?,?,?,?,?,?)`,
                newID(), uid, stok, now, now, time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339), "127.0.0.1", "test"); err != nil {
                t.Fatal(err)
        }

        inner := app.buildHandler()
        srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                r.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
                inner.ServeHTTP(w, r)
        }))
        t.Cleanup(srv.Close)
        var port int
        fmt.Sscanf(srv.Listener.Addr().String(), "127.0.0.1:%d", &port)
        app.Port = port
        cfg.Port = port
        return app, srv
}

func TestServerHealth(t *testing.T) {
        _, srv := newTestApp(t)
        /* health بدون Origin (GET) */
        resp, err := http.Get(srv.URL + "/api/health")
        if err != nil {
                t.Fatal(err)
        }
        var h map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&h)
        resp.Body.Close()
        if h["ok"] != true || h["mode"] != "server" {
                t.Fatalf("health: %v", h)
        }
        if h["schemaVersion"].(float64) < 1 {
                t.Fatal("schemaVersion غایب")
        }
        if h["setupPending"] != false {
                t.Fatalf("پس از ساخت مدیرکل setupPending باید false باشد: %v", h)
        }
        /* (۳.۰) مسیر نبض حذف شده است → 404 (نه 405/204) */
        req, _ := http.NewRequest("POST", srv.URL+"/api/heartbeat", nil)
        req.Header.Set("Origin", srv.URL)
        hr, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        hr.Body.Close()
        if hr.StatusCode != http.StatusNotFound {
                t.Fatalf("heartbeat در ۳.۰ باید ۴۰۴ باشد: %d", hr.StatusCode)
        }
}

func TestServerHostAndOriginChecks(t *testing.T) {
        _, srv := newTestApp(t)
        /* Host ناشناس (DNS-rebinding) */
        req, _ := http.NewRequest("GET", srv.URL+"/api/health", nil)
        req.Host = "evil.example.com"
        resp, _ := http.DefaultClient.Do(req)
        if resp.StatusCode != 403 {
                t.Fatalf("Host ناشناس باید ۴۰۳ شود؛ %d", resp.StatusCode)
        }
        resp.Body.Close()
        /* Origin ناشناس روی PUT */
        req2, _ := http.NewRequest("PUT", srv.URL+"/api/state", strings.NewReader(`{"state":{}}`))
        req2.Header.Set("Origin", "http://evil.example.com")
        resp2, _ := http.DefaultClient.Do(req2)
        if resp2.StatusCode != 403 {
                t.Fatalf("Origin ناشناس باید ۴۰۳ شود؛ %d", resp2.StatusCode)
        }
        resp2.Body.Close()
        /* Sec-Fetch-Site مخرب */
        req3, _ := http.NewRequest("POST", srv.URL+"/api/backup", nil)
        req3.Header.Set("Sec-Fetch-Site", "cross-site")
        resp3, _ := http.DefaultClient.Do(req3)
        if resp3.StatusCode != 403 {
                t.Fatalf("Sec-Fetch-Site متقاطع باید ۴۰۳ شود؛ %d", resp3.StatusCode)
        }
        resp3.Body.Close()
}

func TestServerStatePutGet(t *testing.T) {
        app, srv := newTestApp(t)
        st := sampleState(2)
        b, _ := json.Marshal(map[string]interface{}{"state": st})
        req, _ := http.NewRequest("PUT", srv.URL+"/api/state", bytes.NewReader(b))
        req.Header.Set("Origin", srv.URL)
        req.Header.Set("Content-Type", "application/json")
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        var out map[string]interface{}
        json.NewDecoder(resp.Body).Decode(&out)
        resp.Body.Close()
        if resp.StatusCode != 200 || out["ok"] != true {
                t.Fatalf("PUT /api/state: %d %v", resp.StatusCode, out)
        }
        /* GET برگرداند؟ */
        g, _ := http.Get(srv.URL + "/api/state")
        var payload struct {
                State State `json:"state"`
        }
        json.NewDecoder(g.Body).Decode(&payload)
        g.Body.Close()
        if len(payload.State.Products) != 2 {
                t.Fatalf("GET /api/state: %+v", payload.State)
        }
        if payload.State.Company.Logo == "" || !strings.HasPrefix(payload.State.Company.Logo, "/files/") {
                t.Fatalf("عکس در GET: %q", payload.State.Company.Logo)
        }
        c, _ := app.Store.Counts()
        /* dedup: دو عکس محصول هم‌محتوا → ۱ فایل + ۱ لوگو = ۲ */
        if c.Files != 2 {
                t.Fatalf("فایل‌ها: %+v", c)
        }
}

/*
        Data تازه: GET /api/state باید state=null بدهد (مثل localStorage خالی)

تا UI جریان اولین اجرا (مهاجرت/seed) را طی کند؛ بعد از اولین PUT، state همیشه برمی‌گردد.
*/
func TestFreshDataStateNullThenAlive(t *testing.T) {
        app, srv := newTestApp(t)
        /* پیش‌فرض meta روی Data تازه: demoDismissed=false (غایب‌بودن سطر ≠ true) */
        fresh, lerr := app.Store.LoadState()
        if lerr != nil {
                t.Fatal(lerr)
        }
        if fresh.Meta.DemoDismissed {
                t.Fatal("پیش‌فرض demoDismissed روی Data تازه نباید true باشد")
        }
        /* قبل از هر ذخیره‌ای */
        resp, err := http.Get(srv.URL + "/api/state")
        if err != nil {
                t.Fatal(err)
        }
        var out struct {
                State *State `json:"state"`
        }
        json.NewDecoder(resp.Body).Decode(&out)
        resp.Body.Close()
        if out.State != nil {
                t.Fatalf("روی Data تازه state باید null باشد: %+v", out.State)
        }
        /* اولین ذخیره */
        st := sampleState(1)
        b, _ := json.Marshal(map[string]interface{}{"state": st})
        req, _ := http.NewRequest("PUT", srv.URL+"/api/state", bytes.NewReader(b))
        req.Header.Set("Origin", srv.URL)
        resp2, err := http.DefaultClient.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        resp2.Body.Close()
        if resp2.StatusCode != 200 {
                t.Fatalf("PUT اول: %d", resp2.StatusCode)
        }
        /* حالا state برمی‌گردد — حتی اگر بعداً کاربر «شروع از صفر» کند */
        resp3, _ := http.Get(srv.URL + "/api/state")
        var out2 struct {
                State *State `json:"state"`
        }
        json.NewDecoder(resp3.Body).Decode(&out2)
        resp3.Body.Close()
        if out2.State == nil {
                t.Fatal("بعد از ذخیره، state نباید null باشد")
        }
        if len(out2.State.Products) != 1 {
                t.Fatalf("محصول ذخیره‌شده برنگشت: %+v", out2.State.Products)
        }
}

func TestServerMigrateIdempotent(t *testing.T) {
        _, srv := newTestApp(t)
        st := sampleState(3)
        b, _ := json.Marshal(map[string]interface{}{"state": st})
        doPost := func() (int, map[string]interface{}) {
                req, _ := http.NewRequest("POST", srv.URL+"/api/migrate", bytes.NewReader(b))
                req.Header.Set("Origin", srv.URL)
                resp, err := http.DefaultClient.Do(req)
                if err != nil {
                        t.Fatal(err)
                }
                var out map[string]interface{}
                json.NewDecoder(resp.Body).Decode(&out)
                resp.Body.Close()
                return resp.StatusCode, out
        }
        code, out := doPost()
        if code != 200 {
                t.Fatalf("مهاجرت اول: %d %v", code, out)
        }
        /* دوباره همان داده → idempotent (بدون تکثیر) */
        code2, out2 := doPost()
        if code2 != 200 {
                t.Fatalf("مهاجرت دوم باید alreadyDone شود: %d %v", code2, out2)
        }
        if out2["alreadyDone"] != true {
                t.Fatalf("مهاجرت دوم باید alreadyDone باشد: %v", out2)
        }
        /* دادهٔ دیگر → 409 */
        other := sampleState(1)
        ob, _ := json.Marshal(map[string]interface{}{"state": other})
        req, _ := http.NewRequest("POST", srv.URL+"/api/migrate", bytes.NewReader(ob))
        req.Header.Set("Origin", srv.URL)
        resp, _ := http.DefaultClient.Do(req)
        resp.Body.Close()
        if resp.StatusCode != 409 {
                t.Fatalf("مهاجرت دادهٔ متفاوت باید ۴۰۹ شود؛ %d", resp.StatusCode)
        }
}

func TestServerMigrateInvalidRejected(t *testing.T) {
        app, srv := newTestApp(t)
        b, _ := json.Marshal(map[string]interface{}{"state": map[string]interface{}{"junk": true}})
        req, _ := http.NewRequest("POST", srv.URL+"/api/migrate", bytes.NewReader(b))
        req.Header.Set("Origin", srv.URL)
        resp, _ := http.DefaultClient.Do(req)
        body, _ := io.ReadAll(resp.Body)
        resp.Body.Close()
        if resp.StatusCode != 400 {
                t.Fatalf("دادهٔ نامعتبر باید ۴۰۰ شود؛ %d %s", resp.StatusCode, body)
        }
        /* دیتابیس دست‌نخورده: هیچ ردیفی وارد نشده */
        c, _ := app.Store.Counts()
        if c.Products != 0 {
                t.Fatalf("دادهٔ نامعتبر نباید نوشته شود: %+v", c)
        }
}

func TestServerFilesTraversal403(t *testing.T) {
        _, srv := newTestApp(t)
        for _, p := range []string{
                "/files/../../etc/passwd",
                "/files/images/../../database/list-gheimat.db",
                "/files/",
        } {
                resp, err := http.Get(srv.URL + p)
                if err != nil {
                        t.Fatal(err)
                }
                resp.Body.Close()
                if resp.StatusCode == 200 {
                        t.Fatalf("traversal نباید ۲۰۰ بدهد: %s", p)
                }
        }
}

/* SQL خام — اطمینان از FK enforcing */
func TestForeignKeyEnforced(t *testing.T) {
        s, _ := newTestStore(t)
        if _, err := s.SaveState(sampleState(1), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        /* FK خام روشن است: درج محصول با category ناشناخته باید رد شود */
        _, err := s.db.Exec("INSERT INTO products(id,category_id,name) VALUES('px','no-such-cat','x')")
        if err == nil {
                t.Fatal("FK باید فعال باشد (درج دستهٔ ناشناخته رد نشد)")
        }
        if _, err := s.db.Exec("INSERT INTO products(id,name) VALUES('pk','ok')"); err != nil {
                t.Fatalf("درج سالم نباید خطا بدهد: %v", err)
        }
        var _ = sql.ErrNoRows
}

/* ================= v1.4.0 — تقویم شمسی + تم فصلی + فرمت mobile95 ================= */

/* مرجع: همان تبدیل‌های تست واحد JS (utils.js — jalaali-js/MIT) */
func TestJalaliYMD(t *testing.T) {
        cases := []struct {
                gy, gm, gd int
                jy, jm, jd int
        }{
                {2025, 3, 21, 1404, 1, 1},   // نوروز
                {2025, 6, 21, 1404, 3, 31},  // آخر خرداد (روز آخر بهار)
                {2026, 7, 2, 1405, 4, 11},   // تیر
                {2025, 9, 23, 1404, 7, 1},   // اول مهر
                {2026, 12, 12, 1405, 9, 21}, // ۲۱ آذر (روز آخر پاییز)
                {2025, 12, 22, 1404, 10, 1}, // اول دی
        }
        for _, c := range cases {
                tm := time.Date(c.gy, time.Month(c.gm), c.gd, 12, 0, 0, 0, time.Local)
                jy, jm, jd := jalaliYMD(tm)
                if jy != c.jy || jm != c.jm || jd != c.jd {
                        t.Fatalf("%04d-%02d-%02d → %d/%d/%d (انتظار %d/%d/%d)", c.gy, c.gm, c.gd, jy, jm, jd, c.jy, c.jm, c.jd)
                }
        }
}

/* فصل شمسی: بازه‌های مأموریت (۱ فروردین–۳۰ خرداد و …) */
func TestSeasonalTemplateFor(t *testing.T) {
        cases := []struct {
                gy, gm, gd int
                want       string
        }{
                {2025, 3, 21, "spring"},
                {2025, 6, 21, "spring"},
                {2026, 7, 2, "summer"},
                {2025, 9, 23, "autumn"},
                {2026, 12, 12, "autumn"},
                {2025, 12, 22, "winter"},
        }
        for _, c := range cases {
                tm := time.Date(c.gy, time.Month(c.gm), c.gd, 12, 0, 0, 0, time.Local)
                if got := seasonalTemplateFor(tm); got != c.want {
                        t.Fatalf("%04d-%02d-%02d → %q (انتظار %q)", c.gy, c.gm, c.gd, got, c.want)
                }
        }
}

/* چهار قالب‌بندی مستقل: mobile95 حفظ می‌شود + mirror + استقلال themeConfig */
func TestValidateFormatsV14(t *testing.T) {
        raw := func(extra map[string]interface{}) map[string]interface{} {
                base := map[string]interface{}{
                        "company": map[string]interface{}{"name": "ت"},
                        "settings": map[string]interface{}{
                                "template": "yalda-night", "format": "mobile95",
                        },
                        "categories": []interface{}{},
                        "products":   []interface{}{map[string]interface{}{"name": "P"}},
                }
                for k, v := range extra {
                        base["settings"].(map[string]interface{})[k] = v
                }
                return base
        }
        st, _, ok := ValidateState(raw(nil))
        if !ok || st.Settings.Format != "mobile95" || !st.Settings.Mobile {
                t.Fatalf("mobile95 باید حفظ و mirror روشن شود: %+v", st.Settings)
        }
        if st.Settings.Template != "yalda-night" {
                t.Fatalf("تم ذخیره‌شده باید دست‌نخورده بماند: %q", st.Settings.Template)
        }
        /* legacy: mobile=true → 9:16 */
        st2, _, ok2 := ValidateState(raw(map[string]interface{}{"format": nil, "mobile": true}))
        if !ok2 || st2.Settings.Format != "mobile" {
                t.Fatalf("legacy mobile=true → 9:16: %+v", st2.Settings)
        }
        /* legacy: mobile=false → a4p */
        st3, _, ok3 := ValidateState(raw(map[string]interface{}{"format": nil, "mobile": false}))
        if !ok3 || st3.Settings.Format != "a4p" || st3.Settings.Mobile {
                t.Fatalf("legacy mobile=false → a4p: %+v", st3.Settings)
        }
        /* themeConfig با اسلات mobile95 و mobile و a4p مستقل — رفت‌وبرگشت کامل
           (2.1.3: themeConfig فقط استثناهای per-theme است — bg.zoom/fit/x/y؛
           bg.opacity مسیر اشتراکی است و باید حذف شود → لایهٔ اندازه) */
        rawCfg := raw(map[string]interface{}{
                "themeConfig": map[string]interface{}{
                        "nowruz": map[string]interface{}{
                                "mobile95": map[string]interface{}{"bg": map[string]interface{}{"zoom": 1.31, "opacity": 0.31}},
                                "mobile":   map[string]interface{}{"bg": map[string]interface{}{"zoom": 1.83}},
                                "a4p":      map[string]interface{}{"bg": map[string]interface{}{"zoom": 1.55}},
                                "a9":       map[string]interface{}{"bg": map[string]interface{}{"zoom": 1.2}}, // ناشناخته → حذف
                        },
                },
        })
        st4, _, ok4 := ValidateState(rawCfg)
        if !ok4 {
                t.Fatal("state با themeConfig چهارقالبی رد شد")
        }
        tc := st4.Settings.ThemeConfig["nowruz"]
        if tc["mobile95"]["bg"].(map[string]interface{})["zoom"] != 1.31 ||
                tc["mobile"]["bg"].(map[string]interface{})["zoom"] != 1.83 ||
                tc["a4p"]["bg"].(map[string]interface{})["zoom"] != 1.55 {
                t.Fatalf("استقلال سه فرمت خراب است: %+v", tc)
        }
        if _, exists := tc["a9"]; exists {
                t.Fatal("قالب‌بندی ناشناخته باید حذف شود")
        }
        /* (2.1.3 §۲) مسیر اشتراکی (bg.opacity) نباید در themeConfig بنشیند */
        if _, exists := tc["mobile95"]["bg"].(map[string]interface{})["opacity"]; exists {
                t.Fatal("مسیر اشتراکی bg.opacity باید از themeConfig حذف شود (لایهٔ اندازه)")
        }
        /* پس‌زمینهٔ سفارشی برای mobile95 */
        st5, _, ok5 := ValidateState(raw(map[string]interface{}{
                "backgrounds": map[string]interface{}{
                        "nowruz": map[string]interface{}{"mobile95": dataURL(png1x1())},
                },
        }))
        if !ok5 || st5.Settings.Backgrounds["nowruz"]["mobile95"] == "" {
                t.Fatalf("پس‌زمینهٔ mobile95 باید حفظ شود: %+v", st5.Settings.Backgrounds)
        }
}

/* لیست جدید بدون هیچ تنظیمات → تم فصل جاری + mobile95 (هم‌ارز blankState در JS) */
func TestNewListDefaultsV14(t *testing.T) {
        st, _, ok := ValidateState(map[string]interface{}{
                "company":    map[string]interface{}{"name": "جدید"},
                "categories": []interface{}{},
                "products":   []interface{}{},
        })
        if !ok {
                t.Fatal("state خالی رد شد")
        }
        if st.Settings.Template != seasonalTemplateNow() {
                t.Fatalf("لیست جدید باید تم فصل جاری بگیرد: %q (انتظار %q)", st.Settings.Template, seasonalTemplateNow())
        }
        if st.Settings.Format != "mobile95" {
                t.Fatalf("لیست جدید باید با mobile95 شروع شود: %q", st.Settings.Format)
        }
}

/* ---------- (مأموریت ۷.۱ و ۱۲.۴) پشتیبان کامل Workspace و بازیابی آن ---------- */

func TestBackupRestoreFullWorkspace(t *testing.T) {
        s, root := newTestStore(t)

        /* Workspace کامل: ۲۵ محصول + دسته + لوگو + قالب سفارشی + تنظیمات + کاربر/نقش سفارشی */
        st := sampleState(25)
        st.Company.Logo = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
        if _, err := s.SaveState(st, ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        /* قالب سفارشی + تنظیمات فایل‌محور */
        tplDir := filepath.Join(root, "templates", "custom")
        if err := os.MkdirAll(tplDir, 0o755); err != nil {
                t.Fatal(err)
        }
        tplContent := []byte("custom-template-data-" + nowRFC3339())
        if err := os.WriteFile(filepath.Join(tplDir, "report.html"), tplContent, 0o644); err != nil {
                t.Fatal(err)
        }
        if err := os.WriteFile(filepath.Join(root, "settings", "server.json"),
                []byte(`{"enabled":false,"listen":"127.0.0.1","port":47700,"sessionIdleMinutes":240,"sessionMaxHours":168}`), 0o600); err != nil {
                t.Fatal(err)
        }
        /* کاربر/نقش سفارشی — بازیابی باید نقش‌ها/کاربران/مجوزها را برگرداند (مأموریت ۷.۱) */
        if _, err := s.db.Exec("INSERT INTO roles(id,name,is_system,description,created_at) VALUES('role-x','نقش الف',0,'',?)", nowRFC3339()); err != nil {
                t.Fatal(err)
        }
        if _, err := s.db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES('role-x','products.view')"); err != nil {
                t.Fatal(err)
        }
        hash, err := hashPasswordArgon2id("user-x-password-12345")
        if err != nil {
                t.Fatal(err)
        }
        if _, err := s.db.Exec(`INSERT INTO users(id,username,display_name,password_hash,role_id,is_active,must_change_password,created_at,updated_at,created_by)
                VALUES('user-x','userx','کاربر ایکس',?,'role-x',1,0,?,?,'test')`, hash, nowRFC3339(), nowRFC3339()); err != nil {
                t.Fatal(err)
        }

        name, mf, err := s.CreateBackup()
        if err != nil {
                t.Fatal(err)
        }
        /* پوشش کامل: دیتابیس + فایل مرجع‌دار + قالب سفارشی + تنظیمات */
        var hasDB, hasTpl, hasSettings bool
        for _, f := range mf.Files {
                if f.Path == "templates/custom/report.html" {
                        hasTpl = true
                }
                if f.Path == "settings/server.json" {
                        hasSettings = true
                }
        }
        hasDB = mf.DB.Path == "database/"+DBFileName
        if !hasDB || !hasTpl || !hasSettings {
                t.Fatalf("پشتیبان ناقص است (db=%v tpl=%v settings=%v)", hasDB, hasTpl, hasSettings)
        }
        /* فایل حساس نباید در پشتیبان باشد */
        if err := os.WriteFile(filepath.Join(root, "settings", "setup-token.txt"), []byte("SECRET"), 0o600); err != nil {
                t.Fatal(err)
        }
        name2, mf2, err := s.CreateBackup()
        if err != nil {
                t.Fatal(err)
        }
        for _, f := range mf2.Files {
                if strings.Contains(strings.ToLower(f.Path), "setup-token") {
                        t.Fatal("فایل حساس setup-token در پشتیبان نشت کرده است")
                }
        }
        _ = name2

        /* انتقال به محیط آزمایشی و بازیابی */
        zipBytes, err := os.ReadFile(filepath.Join(root, "backups", name))
        if err != nil {
                t.Fatal(err)
        }
        s2, root2 := newTestStore(t)
        defer os.RemoveAll(root2)
        if _, err := s2.SaveState(sampleState(1), ValidateReport{}); err != nil { /* دادهٔ دیگری که جایگزین می‌شود */
                t.Fatal(err)
        }
        res, err := s2.RestoreBackup(zipBytes)
        if err != nil {
                t.Fatalf("Restore: %v", err)
        }
        if res.Products != 25 {
                t.Fatalf("محصولات بازیابی‌شده: %d", res.Products)
        }
        out, _ := s2.LoadState()
        if len(out.Products) != 25 {
                t.Fatalf("state بازیابی: %d محصول", len(out.Products))
        }
        /* قالب سفارشی برگشته؟ */
        got, err := os.ReadFile(filepath.Join(root2, "templates", "custom", "report.html"))
        if err != nil || !bytes.Equal(got, tplContent) {
                t.Fatalf("قالب سفارشی بازیابی نشد (err=%v)", err)
        }
        /* کاربر/نقش برگشته؟ */
        var n int
        if err := s2.db.QueryRow("SELECT COUNT(*) FROM users WHERE username='userx' AND role_id='role-x'").Scan(&n); err != nil || n != 1 {
                t.Fatalf("کاربر/نقش سفارشی بازیابی نشد: %d %v", n, err)
        }
        if ok, _ := verifyPasswordArgon2id("user-x-password-12345", func() string {
                var h string
                s2.db.QueryRow("SELECT password_hash FROM users WHERE username='userx'").Scan(&h)
                return h
        }()); !ok {
                t.Fatal("رمز بازیابی‌شده معتبر نیست")
        }
        /* تنظیمات فایل‌محور برگشته؟ */
        if _, err := os.Stat(filepath.Join(root2, "settings", "server.json")); err != nil {
                t.Fatal("server.json بازیابی نشد")
        }
}

/* ---------- (مأموریت ۷.۳) شکست وسط تعویض → بازگشت کامل واقعی ---------- */

func TestRestoreRollbackOnPartialCopy(t *testing.T) {
        s, root := newTestStore(t)
        if _, err := s.SaveState(sampleState(2), ValidateReport{}); err != nil {
                t.Fatal(err)
        }
        name, _, err := s.CreateBackup()
        if err != nil {
                t.Fatal(err)
        }
        zipBytes, _ := os.ReadFile(filepath.Join(root, "backups", name))

        before, _ := s.LoadState()
	plan, err := prepareRestore(root, zipBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer plan.cleanup()
	originalCopy := restoreCopyTree
	restoreCopyTree = func(src, dst string) error {
		if filepath.Base(src) == "images" {
			return errors.New("injected copy failure")
		}
		return originalCopy(src, dst)
	}
	defer func() { restoreCopyTree = originalCopy }()


        /* تزریق شکست وسط کپی: اجازهٔ خواندن دایرکتوری استیج‌شدهٔ images را
           می‌بندیم — copyTree در وسط کار (پس از جابه‌جایی database) شکست می‌خورد
           و commit باید «کل» درخت قبلی را واقعاً برگرداند (مأموریت ۷.۳). */
		if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	guard, err := acquireDataGuard(root)
	if err != nil {
		t.Fatal(err)
	}
	j := newRestoreJournal(root, newID(), "cli", hashBytes(zipBytes), "")
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	_, cerr := commitRestoreJournal(root, j, plan, false)
	releaseDataGuard(guard)
	if cerr == nil {
		t.Fatal("باید شکست بخورد")
	}
	if j.RollbackStatus != restoreRollbackCompleted || j.State != restoreStateFailed {
		t.Fatalf("Rollback باید واقعا و صادقانه ثبت شود: state=%s rollback=%s err=%v", j.State, j.RollbackStatus, cerr)
	}
/* وضعیت قبلی باید کامل برقرار باشد */
        after, aerr := openStore(root, testLogger)
        if aerr != nil {
                t.Fatalf("بعد از rollback دیتابیس باز نمی‌شود: %v", aerr)
        }
        st, _ := after.LoadState()
        if len(st.Products) != len(before.Products) {
                t.Fatalf("بازگشت کامل نشد: قبل %d محصول، بعد %d", len(before.Products), len(st.Products))
        }
        if st.Company.Name != before.Company.Name {
                t.Fatalf("شرکت برنگشت: %q", st.Company.Name)
        }
        for _, p := range st.Products {
                if p.Photo != "" {
                        if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(p.Photo, "/files/")))); serr != nil {
                                t.Fatalf("فایل عکس پس از rollback گم شد: %s", p.Photo)
                        }
                }
        }
        after.Close()

}

/* rollbackTrees واحد: مقصدِ نیم‌کاره نباید بازگشت را بشکند (باگ v1.6.0-rc.1) */
func TestRestoreRollbackTreesUnit(t *testing.T) {
        _, root := newTestStore(t)
        oldDir := filepath.Join(root, ".restore-old")
        _ = os.MkdirAll(filepath.Join(oldDir, "images", "old"), 0o755)
        if err := os.WriteFile(filepath.Join(oldDir, "images", "old", "keep.png"), []byte("old"), 0o644); err != nil {
                t.Fatal(err)
        }
        /* «باقی‌ماندهٔ نیم‌کارهٔ بازیابی» در مقصد — قبلاً Rename روی این شکست می‌خورد */
        if err := os.MkdirAll(filepath.Join(root, "images", "new-partial"), 0o755); err != nil {
                t.Fatal(err)
        }
        if err := os.WriteFile(filepath.Join(root, "images", "new-partial", "half.png"), []byte("new"), 0o644); err != nil {
                t.Fatal(err)
        }
        p := &restorePlan{root: root}
        p.rollbackTrees([]movedTree{{Name: "images", Existed: true}}, oldDir, root)
        data, err := os.ReadFile(filepath.Join(root, "images", "old", "keep.png"))
        if err != nil || string(data) != "old" {
                t.Fatalf("بازگشت درخت با مقصد موجود شکست خورد: %v", err)
        }
        if _, serr := os.Stat(filepath.Join(root, "images", "new-partial")); !os.IsNotExist(serr) {
                t.Fatal("باقی‌ماندهٔ نیم‌کاره حذف نشد")
        }
        /* درختی که از اول نبود → در rollback فقط حذف می‌شود */
        os.MkdirAll(filepath.Join(root, "templates", "fresh"), 0o755)
        p.rollbackTrees([]movedTree{{Name: "templates", Existed: false}}, oldDir, root)
        if _, serr := os.Stat(filepath.Join(root, "templates")); !os.IsNotExist(serr) {
                t.Fatal("درخت غیرموجودِ پیشین باید حذف شود نه بازگشت داده")
        }
}

/* ---------- (مأموریت ۷.۵) حین بازیابی، درخواست تغییردهنده 503 ---------- */

func TestServerMaintenanceDuringRestore(t *testing.T) {
        a, srv := newServerApp(t)
        mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
        cRoot := newJarClient()
        loginAs(t, srv, cRoot, "root", "root-password-12345")
        r, _ := putState(t, cRoot, srv, sampleStateJSON(2), nil)
        if r.StatusCode != http.StatusOK {
                t.Fatalf("راه‌اندازی: %d", r.StatusCode)
        }
        name, _, err := a.Store.CreateBackup()
        if err != nil {
                t.Fatal(err)
        }
        zipBytes, _ := os.ReadFile(filepath.Join(a.Root, "backups", name))

        a.maintMu.Lock() /* شبیه‌سازی بازیابی در جریان */
        done := make(chan int, 1)
        go func() {
                body := bytes.NewReader(zipBytes)
                req, _ := http.NewRequest("POST", srv.URL+"/api/restore", body)
                req.Header.Set("Content-Type", "application/zip")
                resp, err := cRoot.Do(req)
                if err != nil {
                        done <- -1
                        return
                }
                resp.Body.Close()
                done <- resp.StatusCode
        }()
        /* درخواست تغییردهندهٔ هم‌زمان → 503 روشن */
        req, _ := http.NewRequest("PUT", srv.URL+"/api/state", strings.NewReader(`{"state":{},"revision":1}`))
        resp, err := cRoot.Do(req)
        if err != nil {
                t.Fatal(err)
        }
        if resp.StatusCode != http.StatusServiceUnavailable {
                t.Fatalf("در حالت بازیابی PUT state باید 503 باشد؛ %d", resp.StatusCode)
        }
        resp.Body.Close()
        a.maintMu.Unlock()
        code := <-done
        if code == -1 || code >= 500 {
                t.Fatalf("restore پس از رهاشدن قفل باید موفق شود؛ %d", code)
        }
}
