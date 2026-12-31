// validate.go — اعتبارسنجی سمت موتور (آینهٔ whitelist سمت UI؛ دفاع در عمق)
//
// اصل: دادهٔ ورودی هرگز «مطمئن» فرض نمی‌شود — حتی اگر از UI خودمان آمده باشد.
// ساختار خروجی دقیقاً همان شکل canonical سمت UI است تا رفت‌وبرگشت یکسان باشد.
package main

import (
        "encoding/base64"
        "encoding/json"
        "fmt"
        "math"
        "regexp"
        "strings"
        "time"
)

const (
        maxCompanyField = 200
        maxDocTitle     = 200
        maxCatName      = 80
        maxName         = 160
        maxBrand        = 120
        maxUnit         = 60
        maxWarranty     = 120
        maxDesc         = 2000
        maxAddress      = 500
        maxID           = 64
        maxCats         = 200
        maxProds        = 5000
        maxImgB64       = 5 * 1024 * 1024 // ~۵MB پایهٔ۶۴ (مطابق سمت UI)
)

var (
        dataImgRe  = regexp.MustCompile(`^data:image/(png|jpe?g|webp|gif);base64,[A-Za-z0-9+/=\s]+$`)
        dataSvgRe  = regexp.MustCompile(`^data:image/svg\+xml;base64,[A-Za-z0-9+/=\s]+$`)
        dataSvgUtf = regexp.MustCompile(`^data:image/svg\+xml;charset=utf-8,[!-~]+$`)
        engineFile = regexp.MustCompile(`^/files/(images|documents)/[a-z0-9][a-z0-9_\-]*(\.[a-z0-9]{1,8})?(/[a-z0-9][a-z0-9_\-]*(\.[a-z0-9]{1,8})?)*$`)
)

func cleanText(s string, max int) string {
        var b strings.Builder
        for _, r := range s {
                if r == '\n' || r == '\r' || r == '\t' || (r >= 0x20 && r != 0x7F) {
                        b.WriteRune(r)
                }
        }
        out := strings.TrimSpace(b.String())
        if max > 0 && len([]rune(out)) > max {
                out = string([]rune(out)[:max])
        }
        return out
}

/* isImageValid: Data URL تصویری سالم یا آدرس فایل موتور (موجودیتش در PUT چک می‌شود) */
func isImageValid(v string) bool {
        if v == "" {
                return false
        }
        if len(v) > maxImgB64 {
                return false
        }
        if dataImgRe.MatchString(v) || dataSvgRe.MatchString(v) || dataSvgUtf.MatchString(v) {
                return true
        }
        if len(v) <= 300 && engineFile.MatchString(v) {
                return true
        }
        return false
}

/* imgKindOf: نوع فایل متناسب از روی مسیر /files/ (برای نگاشت مرجع) */
func imgPathOf(v string) string {
        if strings.HasPrefix(v, "/files/") {
                return strings.TrimPrefix(v, "/files/")
        }
        return ""
}

func numClamp(v float64) float64 {
        if math.IsNaN(v) || math.IsInf(v, 0) {
                return 0
        }
        if v < 0 {
                v = 0
        }
        if v > 1e15 {
                v = 1e15
        }
        return v
}

/* ---------- ساختارهای state (canonical — همان UI) ---------- */

type Company struct {
        Name      string `json:"name"`
        Logo      string `json:"logo"`
        Tagline   string `json:"tagline"`
        Phone     string `json:"phone"`
        Mobile    string `json:"mobile"`
        Email     string `json:"email"`
        Website   string `json:"website"`
        Instagram string `json:"instagram"`
        Telegram  string `json:"telegram"`
        Address   string `json:"address"`
}

type Settings struct {
        Currency string `json:"currency"`
        Layout   string `json:"layout"`
        DocTitle string `json:"docTitle"`
        Mobile   bool   `json:"mobile"`

        /* v2 — موتور پیش‌نمایش حرفه‌ای */
        Template    string                 `json:"template"`    /* شناسهٔ تم تصویری */
        Format      string                 `json:"format"`      /* a4p | a4l | mobile */
        Backgrounds map[string]map[string]string `json:"backgrounds"` /* tplId → format → /files/… */
        Preview     map[string]interface{} `json:"preview"`     /* گزینه‌های ظاهری پیش‌نمایش */

        /* v3 — پیکربندی مستقل هر تم × هر قالب‌بندی (v1.3.0) */
        ThemeConfig map[string]map[string]map[string]interface{} `json:"themeConfig"`
}

type Category struct {
        ID   string `json:"id"`
        Name string `json:"name"`
}

type Product struct {
        ID        string   `json:"id"`
        CatID     *string  `json:"catId"`
        Name      string   `json:"name"`
        Price     *float64 `json:"price"`
        OldPrice  *float64 `json:"oldPrice"`
        Unit      string   `json:"unit"`
        Brand     string   `json:"brand"`
        Warranty  string   `json:"warranty"`
        Available bool     `json:"available"`
        Desc      string   `json:"desc"`
        Photo     string   `json:"photo"`
        Code      string   `json:"code"` /* v2: کد کالا (اختیاری) */
}

type StateMeta struct {
        Seeded        string `json:"seeded"`
        DemoDismissed bool   `json:"demoDismissed"`
}

type State struct {
        V          int        `json:"v"`
        Company    Company    `json:"company"`
        Settings   Settings   `json:"settings"`
        Categories []Category `json:"categories"`
        Products   []Product  `json:"products"`
        Meta       StateMeta  `json:"meta"`
}

type ValidateReport struct {
        Dropped   int `json:"dropped"`
        Sanitized int `json:"sanitized"`
}

var companyFields = []string{"name", "tagline", "phone", "mobile", "email", "website", "instagram", "telegram", "address"}

func validateCompany(raw map[string]interface{}) (Company, int) {
        c := Company{}
        sanitized := 0
        if raw == nil {
                return c, sanitized
        }
        texts := map[string]*string{
                "name": &c.Name, "tagline": &c.Tagline, "phone": &c.Phone, "mobile": &c.Mobile,
                "email": &c.Email, "website": &c.Website, "instagram": &c.Instagram,
                "telegram": &c.Telegram, "address": &c.Address,
        }
        for f, dst := range texts {
                if v, ok := raw[f].(string); ok {
                        limit := maxCompanyField
                        if f == "address" {
                                limit = maxAddress
                        }
                        *dst = cleanText(v, limit)
                } else if _, exists := raw[f]; exists {
                        sanitized++
                }
        }
        if v, ok := raw["logo"].(string); ok {
                if isImageValid(v) {
                        c.Logo = v
                } else if v != "" {
                        sanitized++
                }
        }
        return c, sanitized
}

func validateSettings(raw map[string]interface{}) (Settings, int) {
        /* v3: فیلدهای مردهٔ قدیمی (season/style) حذف؛ v1.4.0: تم پیش‌فرض = فصل جاری
         * (تقویم شمسی) و فرمت پیش‌فرض لیست جدید = موبایل 9:19.5 — هم‌ارز JS */
        s := Settings{Currency: "toman", Layout: "table",
                DocTitle: "لیست قیمت محصولات", Mobile: false,
                Template: seasonalTemplateNow(), Format: "mobile95"}
        san := 0
        if raw == nil {
                return s, san
        }
        if v, ok := raw["currency"].(string); ok {
                if contains([]string{"toman", "rial", "usd", "eur"}, v) {
                        s.Currency = v
                } else if v != "" {
                        san++
                }
        }
        if v, ok := raw["layout"].(string); ok {
                /* v2: موتور سوم (مجله‌ای) */
                if contains([]string{"table", "cards", "editorial"}, v) {
                        s.Layout = v
                } else if v != "" {
                        san++
                }
        }
        if v, ok := raw["docTitle"].(string); ok {
                if t := cleanText(v, maxDocTitle); t != "" {
                        s.DocTitle = t
                }
        }
        mobileSet := false
        if b, ok := raw["mobile"].(bool); ok {
                s.Mobile = b
                mobileSet = true
        }
        /* ---------- v2: موتور پیش‌نمایش حرفه‌ای ---------- */
        tplRe := regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
        if v, ok := raw["template"].(string); ok && tplRe.MatchString(v) && len(v) <= maxID {
                s.Template = v
        } else if v, ok := raw["template"].(string); ok && v != "" {
                san++
        }
        /* تم اختصاصی نبود → فصل جاری (هم‌ارز seasonalFallback در JS) */
        /* ---------- v1.4.0: چهار قالب‌بندی مستقل (شامل mobile95) ---------- */
        fmtOK := false
        if v, ok := raw["format"].(string); ok && contains([]string{"a4p", "a4l", "mobile95", "mobile"}, v) {
                s.Format = v
                fmtOK = true
        } else if v, ok := raw["format"].(string); ok && v != "" {
                san++
        }
        if !fmtOK {
                /* سازگاری قدیمی: پرچم mobile موجب تعیین فرمت می‌شود؛ بدون هیچ‌کدام = لیست جدید → 9:19.5 */
                if mobileSet {
                        if s.Mobile {
                                s.Format = "mobile"
                        } else {
                                s.Format = "a4p"
                        }
                } else {
                        s.Format = "mobile95"
                }
        }
        /* mirror: هر دو فرمت موبایل پرچم را روشن می‌کنند (سازگاری برنامه‌های قدیمی) */
        s.Mobile = s.Format == "mobile" || s.Format == "mobile95"
        s.Backgrounds = validBackgrounds(raw["backgrounds"])
        s.Preview = validPreviewOpts(raw["preview"])
        s.ThemeConfig = validThemeConfig(raw["themeConfig"]) /* v3 (v1.3.0) */
        return s, san
}

/* validThemeConfig — (مأموریت 2.1.3 §۲/§۵) themeConfig فقط میزبان «استثناهای
   مستند per-theme» است: bg.zoom/fit/x/y — وابسته به ترکیب پیکسلی تصویر همان تم.
   مسیرهای اشتراکی (surface/table/fonts/region و bg.opacity) از 2.1.3 در لایهٔ
   shared_theme_settings ذخیره می‌شوند (themesettings.go) و اینجا به‌عنوان
   دادهٔ متعلق به جای اشتباه کنار گذاشته می‌شوند (دفاع در عمق). */
var themeIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)

func validThemeConfig(raw interface{}) map[string]map[string]map[string]interface{} {
        m, ok := raw.(map[string]interface{})
        if !ok {
                return nil
        }
        out := map[string]map[string]map[string]interface{}{}
        nThemes := 0
        for tid, slotRaw := range m {
                if nThemes >= 40 {
                        break
                }
                if !themeIDRe.MatchString(tid) {
                        continue
                }
                slot, ok := slotRaw.(map[string]interface{})
                if !ok {
                        continue
                }
                fslot := map[string]map[string]interface{}{}
                for fk, cfgRaw := range slot {
                        /* v1.4.0: چهار قالب‌بندی مستقل (شامل mobile95) */
                        if !contains([]string{"a4p", "a4l", "mobile95", "mobile"}, fk) {
                                continue
                        }
                        cfg, ok := cfgRaw.(map[string]interface{})
                        if !ok {
                                continue
                        }
                        clean := map[string]interface{}{}
                        /* فقط گروه bg و فقط کلیدهای zoom/fit/x/y (استثنای مستند) */
                        if bg, ok := cfg["bg"].(map[string]interface{}); ok {
                                ex := map[string]interface{}{}
                                for _, k := range []string{"zoom", "fit", "x", "y"} {
                                        if v, ok2 := bg[k]; ok2 {
                                                ex[k] = v
                                        }
                                }
                                if len(ex) > 0 {
                                        clean["bg"] = ex
                                }
                        }
                        if len(clean) > 0 {
                                fslot[fk] = clean
                        }
                }
                if len(fslot) > 0 {
                        out[tid] = fslot
                        nThemes++
                }
        }
        if len(out) == 0 {
                return nil
        }
        /* سقف حجم: پیکربندی غول‌پیکر ذخیره نمی‌شود (حالت عادی < ۲KB) */
        if b, err := json.Marshal(out); err == nil && len(b) > 64*1024 {
                return nil
        }
        return out
}

/* validBackgrounds — فقط تصویر امن و شناسهٔ قالب سالم (۴ قالب‌بندی × قالب‌ها — v1.4.0) */
func validBackgrounds(raw interface{}) map[string]map[string]string {
        out := map[string]map[string]string{}
        m, ok := raw.(map[string]interface{})
        if !ok {
                return out
        }
        tplRe := regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
        for tid, slotRaw := range m {
                if len(tid) > maxID || !tplRe.MatchString(tid) {
                        continue
                }
                slot, ok := slotRaw.(map[string]interface{})
                if !ok {
                        continue
                }
                clean := map[string]string{}
                for _, fk := range []string{"a4p", "a4l", "mobile95", "mobile"} {
                        if v, ok := slot[fk].(string); ok && v != "" && isImageValid(v) {
                                clean[fk] = v
                        }
                }
                if len(clean) > 0 {
                        out[tid] = clean
                }
        }
        return out
}

/* validPreviewOpts — همان مقادیر پیش‌فرض امن سمت UI، با محدوده */
func validPreviewOpts(raw interface{}) map[string]interface{} {
        d := map[string]interface{}{
                "fontScale": 1.0, "density": 1.0, "contentPad": 1.0,
                "showBrand": true, "showWarranty": true, "showUnit": true, "showCode": false,
                "showImages": true, "showDate": true, "showDatePages": false, "currencyWord": true, "promo": "",
                "showCover": false, "coverTitle": "", "coverSubtitle": "", "coverImage": "", "coverLayout": "center",
                "coverShowLogo": true, "coverShowDate": true, "showPageNumbers": true,
        }
        m, ok := raw.(map[string]interface{})
        if !ok {
                return d
        }
        for _, k := range []string{"showBrand", "showWarranty", "showUnit", "showCode", "showImages", "showDate", "showDatePages", "currencyWord", "showCover", "coverShowLogo", "coverShowDate", "showPageNumbers"} {
                if v, ok := m[k].(bool); ok {
                        d[k] = v
                }
        }
        ranges := map[string][2]float64{"fontScale": {0.8, 1.25}, "density": {0.75, 1.3}, "contentPad": {0.5, 1.6}}
        for k, rg := range ranges {
                if v, ok := toFloat(m[k]); ok {
                        if v < rg[0] {
                                v = rg[0]
                        }
                        if v > rg[1] {
                                v = rg[1]
                        }
                        d[k] = math.Round(v*100) / 100
                }
        }
        if v, ok := m["promo"].(string); ok {
                d["promo"] = cleanText(v, 200)
        }
        if v, ok := m["coverTitle"].(string); ok {
                d["coverTitle"] = cleanText(v, 120)
        }
        if v, ok := m["coverSubtitle"].(string); ok {
                d["coverSubtitle"] = cleanText(v, 200)
        }
        if v, ok := m["coverImage"].(string); ok && isImageValid(v) {
                d["coverImage"] = v
        }
        if v, ok := m["coverLayout"].(string); ok && (v == "center" || v == "split" || v == "minimal") {
                d["coverLayout"] = v
        }
        return d
}

func validateCategories(raw interface{}) ([]Category, int) {
        out := []Category{}
        list, ok := raw.([]interface{})
        if !ok {
                return out, 0
        }
        dropped := 0
        seen := map[string]bool{}
        for i, it := range list {
                if len(out) >= maxCats {
                        dropped += len(list) - i
                        break
                }
                m, ok := it.(map[string]interface{})
                if !ok {
                        dropped++
                        continue
                }
                name := ""
                if v, ok := m["name"].(string); ok {
                        name = cleanText(v, maxCatName)
                }
                if name == "" {
                        dropped++
                        continue
                }
                id := ""
                if v, ok := m["id"].(string); ok && len(v) <= maxID && !seen[v] {
                        id = v
                }
                if id == "" {
                        id = fmt.Sprintf("cg%d-%d", time.Now().UnixMilli(), len(out)+dropped)
                }
                if seen[id] {
                        dropped++
                        continue
                }
                seen[id] = true
                out = append(out, Category{ID: id, Name: name})
        }
        return out, dropped
}

func validateProducts(raw interface{}, catIDs map[string]bool) ([]Product, int) {
        out := []Product{}
        list, ok := raw.([]interface{})
        if !ok {
                return out, 0
        }
        dropped := 0
        seen := map[string]bool{}
        for i, it := range list {
                if len(out) >= maxProds {
                        dropped += len(list) - i
                        break
                }
                m, ok := it.(map[string]interface{})
                if !ok {
                        dropped++
                        continue
                }
                name := ""
                if v, ok := m["name"].(string); ok {
                        name = cleanText(v, maxName)
                }
                if name == "" {
                        dropped++
                        continue
                }
                p := Product{Name: name, Available: true}
                if v, ok := m["id"].(string); ok && len(v) <= maxID && !seen[v] {
                        p.ID = v
                }
                if p.ID == "" {
                        p.ID = fmt.Sprintf("pg%d-%d", time.Now().UnixMilli(), len(out)+dropped)
                }
                if seen[p.ID] {
                        dropped++
                        continue
                }
                seen[p.ID] = true
                if v, ok := m["catId"].(string); ok && catIDs[v] {
                        p.CatID = &v
                }
                if v, ok := toFloat(m["price"]); ok {
                        f := numClamp(v)
                        p.Price = &f
                }
                if v, ok := toFloat(m["oldPrice"]); ok {
                        f := numClamp(v)
                        p.OldPrice = &f
                }
                if v, ok := m["unit"].(string); ok {
                        p.Unit = cleanText(v, maxUnit)
                }
                if v, ok := m["brand"].(string); ok {
                        p.Brand = cleanText(v, maxBrand)
                }
                if v, ok := m["warranty"].(string); ok {
                        p.Warranty = cleanText(v, maxWarranty)
                }
                if v, ok := m["available"].(bool); ok {
                        p.Available = v
                }
                if v, ok := m["desc"].(string); ok {
                        p.Desc = cleanText(v, maxDesc)
                }
                if v, ok := m["photo"].(string); ok {
                        if isImageValid(v) {
                                p.Photo = v
                        } else if v != "" {
                                dropped++ // عکس نامعتبر = از دست رفتن آن مقدار، نه کل محصول
                        }
                }
                if v, ok := m["code"].(string); ok { /* v2: کد کالا */
                        p.Code = cleanText(v, 40)
                }
                out = append(out, p)
        }
        return out, dropped
}

func toFloat(v interface{}) (float64, bool) {
        switch t := v.(type) {
        case float64:
                return t, true
        case int:
                return float64(t), true
        default:
                return 0, false
        }
}

/*
ValidateState: ورودی خام → state پاک + گزارش.

        ok=false یعنی ورودی اصلاً state نیست.
*/
func ValidateState(raw map[string]interface{}) (State, ValidateReport, bool) {
        var rep ValidateReport
        st := State{V: 1}
        if raw == nil {
                return st, rep, false
        }
        if inner, ok := raw["state"].(map[string]interface{}); ok && raw["products"] == nil {
                raw = inner // پشتیبان کامل {app,v,state}
        }
        comp, s1 := validateCompany(asMap(raw["company"]))
        st.Company = comp
        rep.Sanitized += s1
        set, s2 := validateSettings(asMap(raw["settings"]))
        st.Settings = set
        rep.Sanitized += s2
        var catDropped int
        st.Categories, catDropped = validateCategories(raw["categories"])
        rep.Dropped += catDropped
        catIDs := map[string]bool{}
        for _, c := range st.Categories {
                catIDs[c.ID] = true
        }
        var pd int
        st.Products, pd = validateProducts(raw["products"], catIDs)
        rep.Dropped += pd
        if meta, ok := raw["meta"].(map[string]interface{}); ok {
                if v, ok := meta["seeded"].(string); ok {
                        st.Meta.Seeded = cleanText(v, 20)
                }
                if v, ok := meta["demoDismissed"].(bool); ok {
                        st.Meta.DemoDismissed = v
                }
        }
        /* حداقل محتوا برای معتبر بودن (همان منطق UI) */
        empty := len(st.Products) == 0 && len(st.Categories) == 0 && st.Company.Name == ""
        if empty {
                if _, hasProds := raw["products"].([]interface{}); !hasProds {
                        return st, rep, false
                }
                if _, hasComp := raw["company"].(map[string]interface{}); !hasComp {
                        return st, rep, false
                }
        }
        return st, rep, true
}

func asMap(v interface{}) map[string]interface{} {
        if m, ok := v.(map[string]interface{}); ok {
                return m
        }
        return nil
}

func contains(list []string, v string) bool {
        for _, x := range list {
                if x == v {
                        return true
                }
        }
        return false
}

/* decodeDataImage: data URL → بایت + mime؛ فقط برای مقادیری که از isImageValid گذشته‌اند */
func decodeDataImage(dataURL string) (data []byte, mime string, ext string, err error) {
        i := strings.Index(dataURL, ",")
        if i < 0 {
                return nil, "", "", fmt.Errorf("قالب Data URL نامعتبر")
        }
        head := dataURL[:i]
        payload := dataURL[i+1:]
        mime = strings.TrimPrefix(strings.Split(head, ";")[0], "data:")
        switch {
        case strings.HasPrefix(head, "data:image/svg+xml;charset=utf-8,"):
                /* URI-encoded SVG — همان‌طور که UI تولید می‌کند */
                return []byte(payload), "image/svg+xml", ".svg", nil
        case mime == "image/jpeg" || mime == "image/jpg":
                mime = "image/jpeg"
                ext = ".jpg"
        case mime == "image/png":
                ext = ".png"
        case mime == "image/webp":
                ext = ".webp"
        case mime == "image/gif":
                ext = ".gif"
        case mime == "image/svg+xml":
                ext = ".svg"
        default:
                return nil, "", "", fmt.Errorf("MIME غیرمجاز: %s", mime)
        }
        b, err := base64.StdEncoding.DecodeString(payload)
        if err != nil {
                b2, err2 := base64.RawStdEncoding.DecodeString(payload)
                if err2 != nil {
                        return nil, "", "", fmt.Errorf("پایهٔ۶۴ نامعتبر: %w", err)
                }
                b = b2
        }
        if len(b) == 0 {
                return nil, "", "", fmt.Errorf("محتوای خالی")
        }
        return b, mime, ext, nil
}
