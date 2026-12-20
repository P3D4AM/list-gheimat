// stateio.go — تبدیل state ↔ جداول SQLite (تراکنشی، با استخراج عکس به فایل)
//
// PUT /api/state → SaveState: تجزیهٔ state به جداول + استخراج Data URLهای عکس
//
//      به فایل واقعی + شمارش مرجع؛ همه در «یک تراکنش».
//
// GET /api/state → LoadState: بازسازی state از جداول؛ عکس‌ها به‌صورت
//
//      آدرس نسبی /files/... (هرگز Data URL بزرگ در JSON نیست).
package main

import (
        "database/sql"
        "encoding/json"
        "fmt"
)

type SaveResult struct {
        Products   int `json:"products"`
        Categories int `json:"categories"`
        Images     int `json:"images"`
        Dropped    int `json:"dropped"`
}

/*
imageFor: مقدار عکس state → FileRec. data: → استخراج/کپی؛ /files/ → نگاشت.

        خطای سیستمی (نوشتن فایل/IO) بازگردانده می‌شود تا SaveState کل تراکنش را
        rollback کند — هرگز عکس کاربر بی‌سروصدا حذف نمی‌شود.
        خطای «نامعتبر» (ok=false, err=nil) فقط همان مقدار را کنار می‌گذارد.
*/
func imageFor(tx *sql.Tx, root, kind, val string) (*FileRec, bool, error) {
        if val == "" {
                return nil, true, nil
        }
        if len(val) > 5 && (val[0] == 'd' || val[0] == 'D') {
                data, mime, ext, derr := decodeDataImage(val)
                if derr != nil {
                        return nil, false, nil
                }
                if len(data) > maxUploadBytes {
                        return nil, false, nil
                }
                f, ferr := ensureFile(tx, root, kind, data, mime, ext)
                if ferr != nil {
                        return nil, false, fmt.Errorf("نوشتن فایل تصویر در Data: %w", ferr)
                }
                return f, true, nil
        }
        if len(val) > 7 && val[0] == '/' {
                f := resolveEngineImage(tx, val)
                if f == nil {
                        return nil, false, nil /* فایل موتورِ ناموجود → عکس دور ریخته می‌شود نه state */
                }
                return f, true, nil
        }
        return nil, false, nil
}

/* SaveState — تمام تغییرات در یک تراکنش؛ خرابی → rollback کامل (دیتابیس سالم می‌ماند). */
func (s *Store) SaveState(st *State, rep ValidateReport) (SaveResult, error) {
        res := SaveResult{Dropped: rep.Dropped}
        tx, err := s.db.Begin()
        if err != nil {
                return res, err
        }
        /* (کشف CI ویندوز) بدون Rollback، تراکنشِ شکست‌خورده اتصال را نگه
           می‌دارد و روی ویندوز فایل دیتابیس قفل می‌ماند. */
        defer func() {
                if err != nil {
                        _ = tx.Rollback()
                }
        }()
        res, err = saveStateTx(tx, s.root, st, rep)
        if err != nil {
                return res, err
        }
        if err = tx.Commit(); err != nil {
                return res, err
        }
        return res, nil
}

/*
SaveStateAtomic — ذخیرهٔ State + افزایش Revision + متاهای اضافی، همگی در «یک تراکنش».

(مأموریت ۳.۳) اصل: «Revision بدون ذخیرهٔ واقعی افزایش نمی‌یابد و ذخیرهٔ موفق
بدون افزایش پایدار Revision مجاز نیست.» اگر هر بخش شکست بخورد، کل تراکنش
Rollback می‌شود و Revision قبلی معتبر می‌ماند — در نتیجه پاسخ 409 همیشه
Revision معتبر و آخرین نسخه را برمی‌گرداند.

extraMeta برای مهاجرت استفاده می‌شود (migration_done/fingerprint/at) تا
«ذخیرهٔ State مهاجرت + ثبت Revision + علامت مهاجرت» اتمیک باشند (مأموریت ۳.۲).
*/
func (s *Store) SaveStateAtomic(st *State, rep ValidateReport, extraMeta map[string]string) (SaveResult, int64, error) {
        res := SaveResult{Dropped: rep.Dropped}
        tx, err := s.db.Begin()
        if err != nil {
                return res, 0, err
        }
        defer func() {
                if err != nil {
                        _ = tx.Rollback()
                }
        }()
        res, err = saveStateTx(tx, s.root, st, rep)
        if err != nil {
                return res, 0, err
        }
        /* Revision = قدیمی+۱ — در همان تراکنشِ ذخیرهٔ State (بخش ۷.۲) */
        var curRaw string
        if qerr := tx.QueryRow("SELECT value FROM meta WHERE key='state_revision'").Scan(&curRaw); qerr == nil {
                next := parseRevision(curRaw) + 1
                if _, err = tx.Exec(`INSERT INTO meta(key,value) VALUES('state_revision',?)
                        ON CONFLICT(key) DO UPDATE SET value=excluded.value`, fmt.Sprintf("%d", next)); err != nil {
                        return res, 0, fmt.Errorf("ثبت Revision: %w", err)
                }
        } else {
                if _, err = tx.Exec(`INSERT INTO meta(key,value) VALUES('state_revision','1')
                        ON CONFLICT(key) DO UPDATE SET value='1'`); err != nil {
                        return res, 0, fmt.Errorf("ثبت Revision: %w", err)
                }
        }
        for k, v := range extraMeta {
                if _, err = tx.Exec(`INSERT INTO meta(key,value) VALUES(?,?)
                        ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
                        return res, 0, fmt.Errorf("ثبت متای %s: %w", k, err)
                }
        }
        if err = tx.Commit(); err != nil {
                return res, 0, err
        }
        return res, s.stateRevision(), nil
}

/* stateRevision — مقدار فعلی Revision (پس از commit مطمئن در بازخوانی) */
func (s *Store) stateRevision() int64 {
        v, ok, _ := s.GetMeta("state_revision")
        if !ok {
                return 0
        }
        return parseRevision(v)
}

func parseRevision(v string) int64 {
        n := int64(0)
        for _, c := range v {
                if c < '0' || c > '9' {
                        return 0
                }
                n = n*10 + int64(c-'0')
        }
        return n
}

/* saveStateTx — بدنهٔ مشترک ذخیرهٔ State روی یک تراکنش باز */
func saveStateTx(tx *sql.Tx, root string, st *State, rep ValidateReport) (SaveResult, error) {
        res := SaveResult{Dropped: rep.Dropped}
        var err error
        defer func() {
                if err != nil {
                        _ = tx.Rollback()
                }
        }()

        /* ---- شرکت (ردیف singleton=1) ---- */
        var logoID sql.NullString
        if f, ok, ferr := imageFor(tx, root, "company", st.Company.Logo); ferr != nil {
                return res, ferr
        } else if ok {
                if f != nil {
                        logoID = sql.NullString{String: f.ID, Valid: true}
                        res.Images++
                }
        } else {
                res.Dropped++
        }
        c := st.Company
        if _, err = tx.Exec(`INSERT INTO company(id,name,tagline,phone,mobile,email,website,instagram,telegram,address,logo_image_id)
                VALUES(1,?,?,?,?,?,?,?,?,?,?)
                ON CONFLICT(id) DO UPDATE SET name=excluded.name, tagline=excluded.tagline, phone=excluded.phone,
                mobile=excluded.mobile, email=excluded.email, website=excluded.website, instagram=excluded.instagram,
                telegram=excluded.telegram, address=excluded.address, logo_image_id=excluded.logo_image_id`,
                c.Name, c.Tagline, c.Phone, c.Mobile, c.Email, c.Website, c.Instagram, c.Telegram, c.Address, logoID); err != nil {
                return res, fmt.Errorf("ذخیرهٔ شرکت: %w", err)
        }

        /* ---- دسته‌ها: sync کامل (insert/update/delete در همان تراکنش) ---- */
        existingCats := map[string]bool{}
        rows, qerr := tx.Query("SELECT id FROM categories")
        if qerr != nil {
                return res, qerr
        }
        for rows.Next() {
                var id string
                _ = rows.Scan(&id)
                existingCats[id] = true
        }
        rows.Close()
        seenCats := map[string]bool{}
        for i, cat := range st.Categories {
                if _, err = tx.Exec(`INSERT INTO categories(id,name,sort_order) VALUES(?,?,?)
                        ON CONFLICT(id) DO UPDATE SET name=excluded.name, sort_order=excluded.sort_order`,
                        cat.ID, cat.Name, i); err != nil {
                        return res, fmt.Errorf("ذخیرهٔ دستهٔ %s: %w", cat.ID, err)
                }
                seenCats[cat.ID] = true
        }
        for id := range existingCats {
                if !seenCats[id] {
                        if _, err = tx.Exec("DELETE FROM categories WHERE id=?", id); err != nil {
                                return res, err
                        }
                }
        }
        res.Categories = len(st.Categories)

        /* ---- محصولات ---- */
        existingProds := map[string]bool{}
        rows, qerr = tx.Query("SELECT id FROM products")
        if qerr != nil {
                return res, qerr
        }
        for rows.Next() {
                var id string
                _ = rows.Scan(&id)
                existingProds[id] = true
        }
        rows.Close()
        seenProds := map[string]bool{}
        for i, p := range st.Products {
                var imgID sql.NullString
                if f, ok, ferr := imageFor(tx, root, "product", p.Photo); ferr != nil {
                        return res, ferr
                } else if ok {
                        if f != nil {
                                imgID = sql.NullString{String: f.ID, Valid: true}
                                res.Images++
                        }
                } else {
                        res.Dropped++
                }
                var catID sql.NullString
                if p.CatID != nil {
                        catID = sql.NullString{String: *p.CatID, Valid: true}
                }
                var price, oldPrice sql.NullFloat64
                if p.Price != nil {
                        price = sql.NullFloat64{Float64: *p.Price, Valid: true}
                }
                if p.OldPrice != nil {
                        oldPrice = sql.NullFloat64{Float64: *p.OldPrice, Valid: true}
                }
                avail := 0
                if p.Available {
                        avail = 1
                }
                if _, err = tx.Exec(`INSERT INTO products(id,category_id,name,price,old_price,unit,brand,warranty,available,description,image_id,code,sort_order)
                        VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
                        ON CONFLICT(id) DO UPDATE SET category_id=excluded.category_id, name=excluded.name, price=excluded.price,
                        old_price=excluded.old_price, unit=excluded.unit, brand=excluded.brand, warranty=excluded.warranty,
                        available=excluded.available, description=excluded.description, image_id=excluded.image_id,
                        code=excluded.code, sort_order=excluded.sort_order`,
                        p.ID, catID, p.Name, price, oldPrice, p.Unit, p.Brand, p.Warranty, avail, p.Desc, imgID, p.Code, i); err != nil {
                        return res, fmt.Errorf("ذخیرهٔ محصول %s: %w", p.ID, err)
                }
                seenProds[p.ID] = true
        }
        for id := range existingProds {
                if !seenProds[id] {
                        if _, err = tx.Exec("DELETE FROM products WHERE id=?", id); err != nil {
                                return res, err
                        }
                }
        }
        res.Products = len(st.Products)

        /* ---- تنظیمات + متا (key-value JSON) — v3: season/style حذف؛ themeConfig اضافه ---- */
        settings := map[string]interface{}{
                "currency": st.Settings.Currency,
                "layout": st.Settings.Layout,
                "docTitle": st.Settings.DocTitle, "mobile": st.Settings.Mobile,
                "template": st.Settings.Template, "format": st.Settings.Format,
                "meta.seeded": st.Meta.Seeded, "meta.demoDismissed": st.Meta.DemoDismissed,
        }
        /* v2: پس‌زمینه‌های قالب — Data URL → فایل واقعی در Data/images/custom (مسیر نسبی در state)
           کپی اضافی ساخته نمی‌شود (Dedup با sha) و فایل نامعتبر فقط از همان خانه حذف می‌شود. */
        bgsOut := map[string]map[string]string{}
        for tid, slot := range st.Settings.Backgrounds {
                clean := map[string]string{}
                for fk, val := range slot {
                        if val == "" {
                                continue
                        }
                        if f, ok, ferr := imageFor(tx, root, "custom", val); ferr != nil {
                                return res, ferr
                        } else if ok && f != nil {
                                clean[fk] = "/files/" + f.RelPath
                        } /* نامعتبر/خالی → خانهٔ آن قالب‌بندی حذف می‌ماند */
                }
                if len(clean) > 0 {
                        bgsOut[tid] = clean
                }
        }
        bgJSON, jerr := json.Marshal(bgsOut)
        if jerr != nil {
                return res, jerr
        }
        settings["backgrounds"] = string(bgJSON)
        prevJSON, perr := json.Marshal(st.Settings.Preview)
        if perr != nil {
                return res, perr
        }
        settings["preview"] = string(prevJSON)
        /* v3 (v1.3.0): پیکربندی مستقل هر تم × هر قالب‌بندی — JSON کامل در یک خانه */
        /* (2.1.3 §۵) دفاع در عمق در مرز ذخیره: هر نوشتن themeConfig در SQLite،
           صرف‌نظر از مسیر فراخوانی، از همان whitelist استثناهای per-theme
           (bg.zoom/fit/x/y) عبور می‌کند — مسیرهای اشتراکی جایی جز
           shared_theme_settings نمی‌نشینند. */
        if st.Settings.ThemeConfig != nil {
                if b, jerr := json.Marshal(st.Settings.ThemeConfig); jerr == nil {
                        var m interface{}
                        if json.Unmarshal(b, &m) == nil {
                                st.Settings.ThemeConfig = validThemeConfig(m)
                        }
                }
        }
        if st.Settings.ThemeConfig != nil {
                tcJSON, terr := json.Marshal(st.Settings.ThemeConfig)
                if terr != nil {
                        return res, terr
                }
                settings["themeConfig"] = string(tcJSON)
        }
        for k, v := range settings {
                if _, err = tx.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
                        ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
                        return res, err
                }
        }

        /* ---- شمارش مرجع فایل‌ها + پرچم orphan ---- */
        if err = recomputeRefs(tx); err != nil {
                return res, fmt.Errorf("محاسبهٔ مرجع فایل‌ها: %w", err)
        }
        if _, err = tx.Exec(`INSERT INTO meta(key,value) VALUES('app_version_last',?)
                ON CONFLICT(key) DO UPDATE SET value=excluded.value`, AppVersion); err != nil {
                return res, err
        }
        /* «این Data حداقل یک بار state ذخیره کرده» — الا GET /api/state
           روی دیتابیس تازه، state خالیِ معتبر برمی‌گرداند و UI هرگز
           جریان اولین اجرا (مهاجرت/seed) را طی نمی‌کند. */
        if _, err = tx.Exec(`INSERT INTO meta(key,value) VALUES('state_initialized','1')
                ON CONFLICT(key) DO UPDATE SET value='1'`); err != nil {
                return res, err
        }

        return res, nil
}

/* LoadState — بازسازی state از جداول؛ عکس‌ها = آدرس نسبی /files/<rel> */
func (s *Store) LoadState() (*State, error) {
        st := &State{V: 1, Categories: []Category{}, Products: []Product{}}

        /* شرکت */
        var c Company
        var logoID sql.NullString
        err := s.db.QueryRow(`SELECT name,tagline,phone,mobile,email,website,instagram,telegram,address,logo_image_id
                FROM company WHERE id=1`).Scan(&c.Name, &c.Tagline, &c.Phone, &c.Mobile, &c.Email, &c.Website,
                &c.Instagram, &c.Telegram, &c.Address, &logoID)
        if err != nil && err != sql.ErrNoRows {
                return nil, err
        }
        if logoID.Valid {
                c.Logo = "/files/" + s.fileRel(logoID.String)
        }
        st.Company = c

        /* تنظیمات */
        set := Settings{Currency: "toman", Layout: "table",
                DocTitle: "لیست قیمت محصولات", Mobile: false,
                Template: "nowruz", Format: "a4p"}
        var seeded string
        var demo string
        s.db.QueryRow("SELECT value FROM settings WHERE key='currency'").Scan(&set.Currency)
        s.db.QueryRow("SELECT value FROM settings WHERE key='layout'").Scan(&set.Layout)
        s.db.QueryRow("SELECT value FROM settings WHERE key='docTitle'").Scan(&set.DocTitle)
        var mob string
        _ = s.db.QueryRow("SELECT value FROM settings WHERE key='mobile'").Scan(&mob)
        set.Mobile = mob == "1" || mob == "true"
        /* v2 — موتور پیش‌نمایش حرفه‌ای */
        _ = s.db.QueryRow("SELECT value FROM settings WHERE key='template'").Scan(&set.Template)
        _ = s.db.QueryRow("SELECT value FROM settings WHERE key='format'").Scan(&set.Format)
        if set.Template == "" {
                set.Template = "nowruz"   /* v3: تم پیش‌فرض نوروز */
        }
        if set.Format == "" {
                set.Format = "a4p"
        }
        var bgRaw, prevRaw string
        _ = s.db.QueryRow("SELECT value FROM settings WHERE key='backgrounds'").Scan(&bgRaw)
        if bgRaw != "" {
                _ = json.Unmarshal([]byte(bgRaw), &set.Backgrounds)
        }
        _ = s.db.QueryRow("SELECT value FROM settings WHERE key='preview'").Scan(&prevRaw)
        if prevRaw != "" {
                _ = json.Unmarshal([]byte(prevRaw), &set.Preview)
        }
        /* v3 (v1.3.0): پیکربندی تم‌ها */
        var tcRaw string
        _ = s.db.QueryRow("SELECT value FROM settings WHERE key='themeConfig'").Scan(&tcRaw)
        if tcRaw != "" {
                _ = json.Unmarshal([]byte(tcRaw), &set.ThemeConfig)
        }
        _ = s.db.QueryRow("SELECT value FROM settings WHERE key='meta.seeded'").Scan(&seeded)
        s.db.QueryRow("SELECT value FROM settings WHERE key='meta.demoDismissed'").Scan(&demo)
        st.Settings = set
        /* غایب‌بودن سطر یعنی «هیچ‌وقت تعیین تکلیف نشده» → false (نه true)؛
           والا هر بار که دیتابیس تازه شود seed دمو پنهان می‌شد. */
        st.Meta = StateMeta{Seeded: seeded, DemoDismissed: demo == "1" || demo == "true"}

        /* دسته‌ها */
        rows, err := s.db.Query("SELECT id,name FROM categories ORDER BY sort_order")
        if err != nil {
                return nil, err
        }
        for rows.Next() {
                var cat Category
                if err := rows.Scan(&cat.ID, &cat.Name); err != nil {
                        rows.Close()
                        return nil, err
                }
                st.Categories = append(st.Categories, cat)
        }
        rows.Close()

        /* محصولات */
        rows, err = s.db.Query(`SELECT id,category_id,name,price,old_price,unit,brand,warranty,available,description,image_id,code
                FROM products ORDER BY sort_order`)
        if err != nil {
                return nil, err
        }
        defer rows.Close()
        for rows.Next() {
                var p Product
                var catID sql.NullString
                var price, oldPrice sql.NullFloat64
                var avail int
                var imgID sql.NullString
                if err := rows.Scan(&p.ID, &catID, &p.Name, &price, &oldPrice, &p.Unit, &p.Brand,
                        &p.Warranty, &avail, &p.Desc, &imgID, &p.Code); err != nil {
                        return nil, err
                }
                if catID.Valid {
                        v := catID.String
                        p.CatID = &v
                }
                if price.Valid {
                        f := price.Float64
                        p.Price = &f
                }
                if oldPrice.Valid {
                        f := oldPrice.Float64
                        p.OldPrice = &f
                }
                p.Available = avail == 1
                if imgID.Valid {
                        p.Photo = "/files/" + s.fileRel(imgID.String)
                }
                st.Products = append(st.Products, p)
        }
        return st, rows.Err()
}

/* fileRel: id → rel_path (برای ساخت آدرس سرو) */
func (s *Store) fileRel(id string) string {
        var rel string
        _ = s.db.QueryRow("SELECT rel_path FROM files WHERE id=?", id).Scan(&rel)
        return rel
}

/* HasData: آیا state معتبری در دیتابیس هست؟ (برای جریان مهاجرت) */
func (s *Store) HasData() (bool, error) {
        var nP, nC int
        var name string
        if err := s.db.QueryRow("SELECT COUNT(*) FROM products").Scan(&nP); err != nil {
                return false, err
        }
        if err := s.db.QueryRow("SELECT COUNT(*) FROM categories").Scan(&nC); err != nil {
                return false, err
        }
        if err := s.db.QueryRow("SELECT name FROM company WHERE id=1").Scan(&name); err != nil && err != sql.ErrNoRows {
                return false, err
        }
        return nP > 0 || nC > 0 || name != "", nil
}
