// themesettings.go — (مأموریت 2.1.3) لایهٔ اشتراکی تنظیمات تم بر اساس اندازهٔ خروجی
//
// اصل (§۲ مأموریت): تنظیمات قابل‌ویرایش استودیوی تم بین «تم‌های هم‌اندازه» به‌اشتراک
// گذاشته می‌شود — کلید = رزولوشن رندر خروجی (width×height)، نه شناسهٔ تم.
// فقط مسیرهای وابسته به ترکیب پیکسلی تصویرِ همان تم (bg.zoom/fit/x/y) به‌عنوان
// «استثنای مستند» per-theme در settings.themeConfig باقی می‌مانند.
//
// هر لایه Version مستقل دارد (Optimistic Concurrency لایه‌ای — §۵): ویرایش دو
// اندازهٔ متفاوت هرگز با هم تضاد نمی‌گیرد. نوشتن + تاریخچه + افزایش نسخهٔ کلی،
// همه در یک تراکنش است.
package main

import (
        "database/sql"
        "encoding/json"
        "fmt"
        "io"
        "log"
        "net/http"
        "regexp"
        "sort"
        "strconv"
        "strings"
        "time"
)

/* ---------- نگاشت قالب‌بندی → اندازهٔ خروجی (آینهٔ FORMATS در templates.js) ---------- */

var formatSizes = map[string][2]int{
        "a4p":      {2480, 3508},
        "a4l":      {3508, 2480},
        "mobile95": {1440, 3120},
        "mobile":   {1440, 2560},
}

func sizeOfFormat(fk string) (w, h int, ok bool) {
        s, o := formatSizes[fk]
        return s[0], s[1], o
}

func sizeKey(w, h int) string { return strconv.Itoa(w) + "x" + strconv.Itoa(h) }

/* ---------- اعتبارسنجی مسیر-به-مسیر (هم‌ارز setVal در JS — §۵) ---------- */

var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func clampF(v, lo, hi, fb float64) float64 {
        if v != v || v > 1.7976931348623157e308 || v < -1.7976931348623157e308 {
                return fb
        }
        if v < lo {
                return lo
        }
        if v > hi {
                return hi
        }
        return v
}

func round2(v float64) float64 {
        if v < 0 {
                return -round2(-v)
        }
        return float64(int64(v*100+0.5)) / 100
}

func asFloat(v interface{}) (float64, bool) {
        f, ok := v.(float64)
        return f, ok
}
func asBool(v interface{}) (bool, bool) {
        b, ok := v.(bool)
        return b, ok
}
func cleanHex(v interface{}) (string, bool) {
        s, ok := v.(string)
        if !ok || !hexColorRe.MatchString(s) {
                return "", false
        }
        return strings.ToLower(s), true
}

var sharedFonts = []string{"vazirmatn", "shabnam", "sahel", "iransans", "tahoma", "segoe", "arial"}
var sharedAligns = []string{"auto", "right", "center", "left"}
var sharedValigns = []string{"top", "middle", "bottom"}
var sharedWraps = []string{"wrap", "truncate"}
var tableColIDs = []string{"idx", "code", "img", "name", "desc", "unit", "war", "av", "price"}

func containsStr(list []string, s string) bool {
        for _, x := range list {
                if x == s {
                        return true
                }
        }
        return false
}

/* cleanSharedLayer — پاک‌سازی لایهٔ اشتراکی: فقط مسیرهای whitelist پذیرفته
   می‌شوند؛ مقدار خارج از محدوده گیرانده می‌شود (هم‌ارز JS)؛ مسیر نامعتبر/ناشناخته
   حذف و شمارده می‌شود. ساختار خروجی = گروه‌های شناخته‌شده (bg/surface/table/fonts/region). */
func cleanSharedLayer(raw map[string]interface{}) (map[string]interface{}, int) {
        clean := map[string]interface{}{}
        dropped := 0
        group := func(name string) map[string]interface{} {
                if g, ok := clean[name].(map[string]interface{}); ok {
                        return g
                }
                g := map[string]interface{}{}
                clean[name] = g
                return g
        }
        drop := func() { dropped++ }

        /* --- bg (فقط opacity اشتراکی است؛ zoom/fit/x/y استثنای per-theme است) --- */
        if bg, ok := raw["bg"].(map[string]interface{}); ok {
                if v, ok2 := asFloat(bg["opacity"]); ok2 {
                        group("bg")["opacity"] = round2(clampF(v, 0, 1, 1))
                } else if _, exists := bg["opacity"]; exists {
                        drop()
                }
        }
        /* --- surface (همهٔ مسیرها اشتراکی) --- */
        if su, ok := raw["surface"].(map[string]interface{}); ok {
                g := group("surface")
                for _, k := range []string{"fill", "headFill", "headText", "text", "line", "zebraFill"} {
                        if v, ok2 := su[k]; ok2 {
                                if h, ok3 := cleanHex(v); ok3 {
                                        g[k] = h
                                } else {
                                        drop()
                                }
                        }
                }
                if v, ok2 := asFloat(su["fillAlpha"]); ok2 {
                        g["fillAlpha"] = round2(clampF(v, 0, 1, 0))
                } else if _, exists := su["fillAlpha"]; exists {
                        drop()
                }
                if v, ok2 := asFloat(su["lineW"]); ok2 {
                        g["lineW"] = round2(clampF(v, 0, 4, 1))
                } else if _, exists := su["lineW"]; exists {
                        drop()
                }
                if v, ok2 := asFloat(su["radius"]); ok2 {
                        g["radius"] = round2(clampF(v, 0, 28, 0))
                } else if _, exists := su["radius"]; exists {
                        drop()
                }
                if v, ok2 := asFloat(su["rowGap"]); ok2 {
                        g["rowGap"] = round2(clampF(v, 0, 8, 0))
                } else if _, exists := su["rowGap"]; exists {
                        drop()
                }
                if v, ok2 := asFloat(su["rowH"]); ok2 {
                        g["rowH"] = round2(clampF(v, 0.7, 1.6, 1))
                } else if _, exists := su["rowH"]; exists {
                        drop()
                }
                if v, ok2 := asFloat(su["padX"]); ok2 {
                        g["padX"] = round2(clampF(v, 0.5, 2, 1))
                } else if _, exists := su["padX"]; exists {
                        drop()
                }
                for _, k := range []string{"cardGapH", "cardGapV"} {
                        if v, ok2 := asFloat(su[k]); ok2 {
                                g[k] = round2(clampF(v, 0, 40, 14))
                        } else if _, exists := su[k]; exists {
                                drop()
                        }
                }
                for _, k := range []string{"vlines", "zebra"} {
                        if v, ok2 := asBool(su[k]); ok2 {
                                g[k] = v
                        } else if _, exists := su[k]; exists {
                                drop()
                        }
                }
        }
        /* --- footer (3.2.0: مختصات اختیاری + فاصلهٔ خطوط؛ خالی = پیش‌فرض قالب) --- */
        if ft, ok := raw["footer"].(map[string]interface{}); ok {
                g := group("footer")
                ranges := map[string][2]float64{"x": {0.02, 0.98}, "y": {0.02, 0.98}, "w": {0.3, 0.96}, "h": {0.025, 0.18}, "lh": {1.1, 2.5}, "gap": {0, 1.5}}
                fallback := map[string]float64{"x": 0.02, "y": 0.02, "w": 0.3, "h": 0.025, "lh": 1.55, "gap": 0.35}
                for _, k := range []string{"x", "y", "w", "h", "lh", "gap"} {
                        if v, ok2 := asFloat(ft[k]); ok2 {
                                rg := ranges[k]
                                g[k] = round2(clampF(v, rg[0], rg[1], fallback[k]))
                        } else if _, exists := ft[k]; exists && ft[k] != nil {
                                drop()
                        }
                }
                if len(g) == 0 {
                        delete(clean, "footer")
                }
        }
        /* --- table --- */
        if tb, ok := raw["table"].(map[string]interface{}); ok {
                g := group("table")
                if v, ok2 := tb["alignH"].(string); ok2 {
                        if containsStr(sharedAligns, v) {
                                g["alignH"] = v
                        } else {
                                drop()
                        }
                }
                if v, ok2 := tb["alignV"].(string); ok2 {
                        if containsStr(sharedValigns, v) {
                                g["alignV"] = v
                        } else {
                                drop()
                        }
                }
                if v, ok2 := tb["wrap"].(string); ok2 {
                        if containsStr(sharedWraps, v) {
                                g["wrap"] = v
                        } else {
                                drop()
                        }
                }
                if v, exists := tb["cols"]; exists {
                        if cols, ok2 := v.([]interface{}); ok2 {
                                seen := map[string]bool{}
                                out := []string{}
                                for _, c := range cols {
                                        id, ok3 := c.(string)
                                        if ok3 && containsStr(tableColIDs, id) && !seen[id] {
                                                seen[id] = true
                                                out = append(out, id)
                                        } else {
                                                drop()
                                        }
                                }
                                if !seen["name"] {
                                        out = append([]string{"name"}, out...)
                                }
                                if !seen["price"] {
                                        out = append(out, "price")
                                }
                                g["cols"] = out
                        } else {
                                drop()
                        }
                }
                if v, exists := tb["widths"]; exists {
                        if ws, ok2 := v.(map[string]interface{}); ok2 {
                                out := map[string]interface{}{}
                                for k, wv := range ws {
                                        if !containsStr(tableColIDs, k) {
                                                drop()
                                                continue
                                        }
                                        if f, ok3 := asFloat(wv); ok3 {
                                                out[k] = round2(clampF(f, 0.4, 6, 1))
                                        } else {
                                                drop()
                                        }
                                }
                                if len(out) > 0 {
                                        g["widths"] = out
                                }
                        } else {
                                drop()
                        }
                }
                if pr, ok := tb["price"].(map[string]interface{}); ok {
                        pg := map[string]interface{}{}
                        for _, k := range []string{"highlight", "showOld", "showOff", "separator"} {
                                if v, ok2 := asBool(pr[k]); ok2 {
                                        pg[k] = v
                                } else if _, exists := pr[k]; exists {
                                        drop()
                                }
                        }
                        if v, ok2 := pr["color"]; ok2 {
                                if h, ok3 := cleanHex(v); ok3 {
                                        pg["color"] = h
                                } else {
                                        drop()
                                }
                        }
                        if len(pg) > 0 {
                                g["price"] = pg
                        }
                }
        }
        /* --- fonts --- */
        if fo, ok := raw["fonts"].(map[string]interface{}); ok {
                g := group("fonts")
                if v, ok2 := fo["family"].(string); ok2 {
                        if containsStr(sharedFonts, v) {
                                g["family"] = v
                        } else {
                                drop()
                        }
                }
                /* (3.1.2) فونت/تراز مستقل سرصفحه و پاصفحه — مقدار خالی = تبعیت از فونت کلی */
                for _, k := range []string{"familyTitle", "familyCo", "familyFoot"} {
                        if v, ok2 := fo[k].(string); ok2 {
                                if v == "" || containsStr(sharedFonts, v) {
                                        g[k] = v
                                } else {
                                        drop()
                                }
                        }
                }
                for _, k := range []string{"alignTitle", "alignCo", "alignFoot"} {
                        if v, ok2 := fo[k].(string); ok2 {
                                if containsStr(sharedAligns, v) {
                                        g[k] = v
                                } else {
                                        drop()
                                }
                        }
                }
                if v, ok2 := asFloat(fo["lh"]); ok2 {
                        g["lh"] = round2(clampF(v, 1.1, 2.2, 1.55))
                } else if _, exists := fo["lh"]; exists {
                        drop()
                }
                for _, k := range []string{"title", "head", "product", "price", "desc", "foot"} {
                        if v, ok2 := asFloat(fo[k]); ok2 {
                                g[k] = round2(clampF(v, 0.7, 1.5, 1))
                        } else if _, exists := fo[k]; exists {
                                drop()
                        }
                }
                for _, k := range []string{"colorTitle", "colorText", "colorPrice"} {
                        if v, ok2 := fo[k]; ok2 {
                                if h, ok3 := cleanHex(v); ok3 {
                                        g[k] = h
                                } else {
                                        drop()
                                }
                        }
                }
                if v, ok2 := fo["align"].(string); ok2 {
                        if containsStr(sharedAligns, v) {
                                g["align"] = v
                        } else {
                                drop()
                        }
                }
        }
        /* --- region (موقعیت بلوک محتوا — اشتراکی §۲) --- */
        if rg, ok := raw["region"].(map[string]interface{}); ok {
                g := map[string]interface{}{}
                if v, ok2 := asFloat(rg["x"]); ok2 {
                        g["x"] = round2(clampF(v, 0.02, 0.98, 0.058))
                }
                if v, ok2 := asFloat(rg["y"]); ok2 {
                        g["y"] = round2(clampF(v, 0.02, 0.98, 0.235))
                }
                if v, ok2 := asFloat(rg["w"]); ok2 {
                        g["w"] = round2(clampF(v, 0.3, 0.96, 0.884))
                }
                if v, ok2 := asFloat(rg["h"]); ok2 {
                        g["h"] = round2(clampF(v, 0.2, 0.92, 0.675))
                }
                if len(g) == 4 {
                        x, _ := g["x"].(float64)
                        wd, _ := g["w"].(float64)
                        if x+wd > 0.99 {
                                g["w"] = round2(0.99 - x)
                        }
                        y, _ := g["y"].(float64)
                        ht, _ := g["h"].(float64)
                        if y+ht > 0.985 {
                                g["h"] = round2(0.985 - y)
                        }
                        clean["region"] = g
                } else {
                        drop()
                }
        }
        /* گروه‌های ناشناخته */
        for k := range raw {
                if !containsStr([]string{"bg", "surface", "table", "fonts", "region"}, k) {
                        drop()
                }
        }
        /* پاک‌سازی گروه‌های خالی */
        for k, v := range clean {
                if g, ok := v.(map[string]interface{}); ok && len(g) == 0 {
                        delete(clean, k)
                }
        }
        if len(clean) == 0 {
                return nil, dropped
        }
        return clean, dropped
}

/* ---------- مدل لایه ---------- */

type ThemeLayer struct {
        Width         int                    `json:"-"`
        Height        int                    `json:"-"`
        SizeKey       string                 `json:"-"`
        Settings      map[string]interface{} `json:"settings"`
        Version       int64                  `json:"version"`
        UpdatedAt     string                 `json:"updatedAt"`
        UpdatedBy     string                 `json:"updatedBy"`
        UpdatedByName string                 `json:"updatedByName"`
}

/* themeSettingsVersion — نسخهٔ کلی لایه‌ها (برای نبض §۶) */
func (s *Store) themeSettingsVersion() int64 {
        v, ok, _ := s.GetMeta("theme_settings_global_version")
        if !ok {
                return 0
        }
        return parseRevision(v)
}

/* LoadThemeLayers — همهٔ لایه‌ها با نام کاربر تغییردهنده */
func (s *Store) LoadThemeLayers() (map[string]ThemeLayer, error) {
        rows, err := s.db.Query(`SELECT width, height, settings, version, updated_at, updated_by FROM shared_theme_settings`)
        if err != nil {
                return nil, err
        }
        defer rows.Close()
        out := map[string]ThemeLayer{}
        for rows.Next() {
                var l ThemeLayer
                var stJSON string
                if err := rows.Scan(&l.Width, &l.Height, &stJSON, &l.Version, &l.UpdatedAt, &l.UpdatedBy); err != nil {
                        return nil, err
                }
                l.SizeKey = sizeKey(l.Width, l.Height)
                _ = json.Unmarshal([]byte(stJSON), &l.Settings)
                l.UpdatedByName = s.userName(l.UpdatedBy)
                out[l.SizeKey] = l
        }
        return out, rows.Err()
}

func (s *Store) userName(id string) string {
        if id == "" || id == "system-migration" || id == "local" {
                return id
        }
        var name string
        _ = s.db.QueryRow("SELECT display_name FROM users WHERE id=?", id).Scan(&name)
        if name == "" {
                _ = s.db.QueryRow("SELECT username FROM users WHERE id=?", id).Scan(&name)
        }
        return name
}

/* SaveThemeLayer — نوشتن اتمیک یک لایه: تاریخچهٔ نسخهٔ قبلی + upsert نسخهٔ جدید +
   افزایش نسخهٔ کلی، همه در یک تراکنش (§۵/§۷).
   sentVersion: نسخه‌ای که کلاینت بر اساس آن نوشته (لایهٔ جدید = 0). تضاد → errThemeConflict
   همراه آخرین لایه در خروجی. */
type ThemeSaveResult struct {
        Layer         ThemeLayer `json:"-"`
        Version       int64      `json:"version"`
        GlobalVersion int64      `json:"globalVersion"`
        Dropped       int        `json:"dropped"`
}

var errThemeConflict = fmt.Errorf("theme settings conflict")

func (s *Store) SaveThemeLayer(w, h int, raw map[string]interface{}, sentVersion int64, userID, source string) (ThemeSaveResult, ThemeLayer, error) {
        clean, dropped := cleanSharedLayer(raw)
        res := ThemeSaveResult{Dropped: dropped}
        tx, err := s.db.Begin()
        if err != nil {
                return res, ThemeLayer{}, err
        }
        defer func() {
                if err != nil {
                        _ = tx.Rollback()
                }
        }()
        var cur sql.NullInt64
        var curJSON sql.NullString
        var curAt, curBy sql.NullString
        qerr := tx.QueryRow(`SELECT version, settings, updated_at, updated_by
                FROM shared_theme_settings WHERE width=? AND height=?`, w, h).
                Scan(&cur, &curJSON, &curAt, &curBy)
        if qerr != nil && qerr != sql.ErrNoRows {
                return res, ThemeLayer{}, qerr
        }
        exists := qerr == nil
        curVersion := int64(0)
        if exists {
                curVersion = cur.Int64
        }
        /* کنترل هم‌زمانی لایه‌ای (§۵): نسخهٔ ارسالی باید با نسخهٔ فعلی بخواند.
           (کشف CI ویندوز — همان درس ۲.۱.۲ در SaveState) مسیر تعارض هم «همیشه»
           Rollback می‌شود؛ تراکنش باز‌مانده روی ویندوز فایل دیتابیس را قفل می‌کند. */
        if exists && sentVersion != curVersion {
                latest := ThemeLayer{Width: w, Height: h, SizeKey: sizeKey(w, h), Version: curVersion,
                        UpdatedAt: curAt.String, UpdatedBy: curBy.String, UpdatedByName: s.userName(curBy.String)}
                _ = json.Unmarshal([]byte(curJSON.String), &latest.Settings)
                _ = tx.Rollback()
                return res, latest, errThemeConflict
        }
        if !exists && sentVersion > 0 {
                _ = tx.Rollback()
                return res, ThemeLayer{}, errThemeConflict
        }
        now := time.Now().UTC().Format(time.RFC3339)
        nextVersion := curVersion + 1
        stJSON := "{}"
        if clean != nil {
                b, jerr := json.Marshal(clean)
                if jerr != nil {
                        return res, ThemeLayer{}, jerr
                }
                stJSON = string(b)
        }
        /* تاریخچه: نسخهٔ قبلی پیش از بازنویسی (§۷) */
        if exists {
                if _, err = tx.Exec(`INSERT INTO shared_theme_settings_history(width,height,settings,version,user_id,username,at,source)
                        VALUES(?,?,?,?,?,?,?,'save')`, w, h, curJSON.String, curVersion, curBy.String, s.userName(curBy.String), curAt.String); err != nil {
                        return res, ThemeLayer{}, err
                }
        }
        if _, err = tx.Exec(`INSERT INTO shared_theme_settings(width,height,settings,version,updated_at,updated_by)
                VALUES(?,?,?,?,?,?)
                ON CONFLICT(width,height) DO UPDATE SET settings=excluded.settings, version=excluded.version,
                updated_at=excluded.updated_at, updated_by=excluded.updated_by`,
                w, h, stJSON, nextVersion, now, userID); err != nil {
                return res, ThemeLayer{}, err
        }
        /* نسخهٔ کلی — همیشه در همان تراکنشِ نوشتن لایه (اتمی) */
        if _, err = tx.Exec(`INSERT INTO meta(key,value) VALUES('theme_settings_global_version','1')
                ON CONFLICT(key) DO UPDATE SET value=CAST(CAST(value AS INTEGER)+1 AS TEXT)`); err != nil {
                return res, ThemeLayer{}, fmt.Errorf("ثبت نسخهٔ کلی تنظیمات تم: %w", err)
        }
        if _, err = tx.Exec(`INSERT INTO shared_theme_settings_history(width,height,settings,version,user_id,username,at,source)
                VALUES(?,?,?,?,?,?,?,?)`, w, h, stJSON, nextVersion, userID, s.userName(userID), now, source); err != nil {
                return res, ThemeLayer{}, err
        }
        if err = tx.Commit(); err != nil {
                return res, ThemeLayer{}, err
        }
        res.Version = nextVersion
        res.GlobalVersion = s.themeSettingsVersion()
        res.Layer = ThemeLayer{Width: w, Height: h, SizeKey: sizeKey(w, h), Settings: clean,
                Version: nextVersion, UpdatedAt: now, UpdatedBy: userID, UpdatedByName: s.userName(userID)}
        return res, ThemeLayer{}, nil
}

/* ThemeLayerHistory — فهرست نسخه‌های یک لایه (§۷: بازیابی) */
func (s *Store) ThemeLayerHistory(w, h int, limit int) ([]map[string]interface{}, error) {
        rows, err := s.db.Query(`SELECT settings, version, user_id, username, at, source
                FROM shared_theme_settings_history WHERE width=? AND height=? ORDER BY version DESC LIMIT ?`, w, h, limit)
        if err != nil {
                return nil, err
        }
        defer rows.Close()
        out := []map[string]interface{}{}
        for rows.Next() {
                var stJSON, uid, uname, at, source string
                var version int64
                if err := rows.Scan(&stJSON, &version, &uid, &uname, &at, &source); err != nil {
                        return nil, err
                }
                item := map[string]interface{}{"version": version, "updatedBy": uid, "updatedByName": uname, "updatedAt": at, "source": source}
                m := map[string]interface{}{}
                _ = json.Unmarshal([]byte(stJSON), &m)
                item["settings"] = m
                out = append(out, item)
        }
        return out, rows.Err()
}

/* ---------- تفکیک مسیرهای themeConfig قدیمی (برای مهاجرت §۹) ---------- */

type themeValEntry struct {
        theme string
        value interface{}
}

type ThemeMigrationReport struct {
        ThemesSeen   int                      `json:"themesSeen"`
        FormatsSeen  int                      `json:"formatsSeen"`
        LayersCreated int                     `json:"layersCreated"`
        PathsMoved   int                      `json:"pathsMoved"`
        PathsKept    int                      `json:"pathsKept"`
        Conflicts    []map[string]interface{} `json:"conflicts"`
}

/* مسیرهای استثنای per-theme — وابسته به ترکیب پیکسلی تصویر همان تم (مستند §۲) */
func isExceptionPath(group, key string) bool {
        return group == "bg" && containsStr([]string{"zoom", "fit", "x", "y"}, key)
}

/* splitLegacyThemeConfig: جداکردن مسیرهای اشتراکی (برچسب تم حذف می‌شود و بر اساس
   اندازه تجمیع می‌شود) از مسیرهای استثنا (در themeConfig می‌مانند).
   قاعدهٔ قطعی تعارض (§۹): مقدارِ تمِ فعال (settings.template)؛ اگر نداشت، اولین تم
   به ترتیب مرتب‌شدهٔ id. تمام مقادیر متعارض در گزارش ثبت می‌شوند. */
func splitLegacyThemeConfig(raw map[string]map[string]map[string]interface{}, activeTheme string) (
        layers map[string]map[string]interface{},
        exceptions map[string]map[string]map[string]interface{},
        report ThemeMigrationReport) {
        layers = map[string]map[string]interface{}{}
        exceptions = map[string]map[string]map[string]interface{}{}
        perSizePath := map[string]map[string][]themeValEntry{}
        for tid, slot := range raw {
                report.ThemesSeen++
                for fk, cfg := range slot {
                        w, h, ok := sizeOfFormat(fk)
                        if !ok {
                                continue
                        }
                        report.FormatsSeen++
                        sk := sizeKey(w, h)
                        for group, gv := range cfg {
                                gm, ok := gv.(map[string]interface{})
                                if !ok {
                                        continue
                                }
                                for key, val := range gm {
                                        if isExceptionPath(group, key) {
                                                if exceptions[tid] == nil {
                                                        exceptions[tid] = map[string]map[string]interface{}{}
                                                }
                                                if exceptions[tid][fk] == nil {
                                                        exceptions[tid][fk] = map[string]interface{}{}
                                                }
                                                ex := exceptions[tid][fk]
                                                if ex[group] == nil {
                                                        ex[group] = map[string]interface{}{}
                                                }
                                                ex[group].(map[string]interface{})[key] = val
                                                report.PathsKept++
                                                continue
                                        }
                                        if perSizePath[sk] == nil {
                                                perSizePath[sk] = map[string][]themeValEntry{}
                                        }
                                        p := group + "." + key
                                        perSizePath[sk][p] = append(perSizePath[sk][p], themeValEntry{tid, val})
                                        report.PathsMoved++
                                }
                        }
                }
        }
        for sk, paths := range perSizePath {
                layer := map[string]interface{}{}
                for path, entries := range paths {
                        winner := entries[0]
                        conflicted := false
                        for _, e := range entries[1:] {
                                if fmt.Sprintf("%v", e.value) != fmt.Sprintf("%v", winner.value) {
                                        conflicted = true
                                }
                        }
                        if conflicted {
                                picked := false
                                for _, e := range entries {
                                        if e.theme == activeTheme {
                                                winner = e
                                                picked = true
                                                break
                                        }
                                }
                                if !picked {
                                        sorted := append([]themeValEntry{}, entries...)
                                        sort.Slice(sorted, func(i, j int) bool { return sorted[i].theme < sorted[j].theme })
                                        winner = sorted[0]
                                }
                                conflictDetail := []map[string]interface{}{}
                                for _, e := range entries {
                                        conflictDetail = append(conflictDetail, map[string]interface{}{"theme": e.theme, "value": e.value})
                                }
                                report.Conflicts = append(report.Conflicts, map[string]interface{}{
                                        "size": sk, "path": path, "themes": conflictDetail, "winner": winner.theme,
                                })
                        }
                        parts := strings.SplitN(path, ".", 2)
                        gm, ok := layer[parts[0]].(map[string]interface{})
                        if !ok {
                                gm = map[string]interface{}{}
                                layer[parts[0]] = gm
                        }
                        gm[parts[1]] = winner.value
                }
                if len(layer) > 0 {
                        layers[sk] = layer
                }
        }
        return layers, exceptions, report
}

/* migrateThemeSettings — مهاجرت v6 (§۹): themeConfig قدیمی → لایه‌های اشتراکی.
   تراکنشی + idempotent + پشتیبان خام + گزارش. tx توسط migrate() باز شده است. */
func migrateThemeSettings(tx *sql.Tx, lg *log.Logger) error {
        var done string
        if err := tx.QueryRow("SELECT value FROM meta WHERE key='theme_settings_migrated'").Scan(&done); err == nil && done == "1" {
                return nil
        }
        var tcRaw sql.NullString
        if err := tx.QueryRow("SELECT value FROM settings WHERE key='themeConfig'").Scan(&tcRaw); err != nil && err != sql.ErrNoRows {
                return fmt.Errorf("خواندن themeConfig: %w", err)
        }
        var active string
        _ = tx.QueryRow("SELECT value FROM settings WHERE key='template'").Scan(&active)
        var report ThemeMigrationReport
        if tcRaw.Valid && tcRaw.String != "" && tcRaw.String != "{}" {
                legacy := map[string]map[string]map[string]interface{}{}
                if err := json.Unmarshal([]byte(tcRaw.String), &legacy); err != nil {
                        return fmt.Errorf("themeConfig قدیمی قابل تجزیه نیست: %w", err)
                }
                /* پشتیبان خام — فقط یک‌بار، هرگز بازنویسی نمی‌شود (بازیابی‌پذیر §۹) */
                if _, err := tx.Exec(`INSERT INTO meta(key,value) VALUES('themeconfig_v2.1.2_backup',?)
                        ON CONFLICT(key) DO NOTHING`, tcRaw.String); err != nil {
                        return err
                }
                layers, exceptions, rep := splitLegacyThemeConfig(legacy, active)
                report = rep
                now := time.Now().UTC().Format(time.RFC3339)
                for sk, layer := range layers {
                        var w, h int
                        if _, err := fmt.Sscanf(sk, "%dx%d", &w, &h); err != nil {
                                continue
                        }
                        b, jerr := json.Marshal(layer)
                        if jerr != nil {
                                return jerr
                        }
                        if _, err := tx.Exec(`INSERT INTO shared_theme_settings(width,height,settings,version,updated_at,updated_by)
                                VALUES(?,?,?,1,?,'system-migration')
                                ON CONFLICT(width,height) DO UPDATE SET settings=excluded.settings, version=1,
                                updated_at=excluded.updated_at, updated_by=excluded.updated_by`, w, h, string(b), now); err != nil {
                                return err
                        }
                        if _, err := tx.Exec(`INSERT INTO shared_theme_settings_history(width,height,settings,version,user_id,username,at,source)
                                VALUES(?,?,?,1,'system-migration','system-migration',?,'migrate')`, w, h, string(b), now); err != nil {
                                return err
                        }
                        report.LayersCreated++
                }
                /* بازنویسی themeConfig = فقط استثناهای مستند */
                exJSON := "{}"
                if len(exceptions) > 0 {
                        b, jerr := json.Marshal(exceptions)
                        if jerr != nil {
                                return jerr
                        }
                        exJSON = string(b)
                }
                if _, err := tx.Exec(`INSERT INTO settings(key,value) VALUES('themeConfig',?)
                        ON CONFLICT(key) DO UPDATE SET value=excluded.value`, exJSON); err != nil {
                        return err
                }
        }
        repJSON, _ := json.Marshal(report)
        if _, err := tx.Exec(`INSERT INTO meta(key,value) VALUES('theme_settings_migration_report',?)
                ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(repJSON)); err != nil {
                return err
        }
        if _, err := tx.Exec(`INSERT INTO meta(key,value) VALUES('theme_settings_global_version',?)
                ON CONFLICT(key) DO UPDATE SET value=excluded.value`, strconv.FormatInt(int64(report.LayersCreated), 10)); err != nil {
                return err
        }
        if _, err := tx.Exec(`INSERT INTO meta(key,value) VALUES('theme_settings_migrated','1')
                ON CONFLICT(key) DO UPDATE SET value='1'`); err != nil {
                return err
        }
        if lg != nil {
                lg.Printf("مهاجرت تنظیمات تم: %d لایه ساخته شد، %d مسیر منتقل، %d تعارض",
                        report.LayersCreated, report.PathsMoved, len(report.Conflicts))
        }
        return nil
}

/* ---------- handlerهای API (§۲ طراحی) ---------- */

func parseSizePath(rest string) (int, int, bool) {
        parts := strings.Split(strings.Trim(rest, "/"), "/")
        if len(parts) != 2 {
                return 0, 0, false
        }
        w, err1 := strconv.Atoi(parts[0])
        h, err2 := strconv.Atoi(parts[1])
        if err1 != nil || err2 != nil || w <= 0 || h <= 0 || w > 100000 || h > 100000 {
                return 0, 0, false
        }
        return w, h, true
}

func (a *App) handleThemeSettingsIndex(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        if a.ServerMode {
                u := userFrom(r)
                if u == nil {
                        writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                        return
                }
                if !u.Can("pricelists.view") {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "perm.denied", "api", "/api/theme-settings", ip, "denied", "مجوز: pricelists.view")
                        writeErr(w, http.StatusForbidden, "شما مجوز مشاهدهٔ تنظیمات تم را ندارید.")
                        return
                }
        }
        layers, err := a.Store.LoadThemeLayers()
        if err != nil {
                a.Logf("LoadThemeLayers: %v", err)
                writeErr(w, 500, "خواندن تنظیمات تم ناموفق")
                return
        }
        out := map[string]interface{}{}
        for k, l := range layers {
                out[k] = map[string]interface{}{
                        "settings": l.Settings, "version": l.Version,
                        "updatedAt": l.UpdatedAt, "updatedBy": l.UpdatedBy, "updatedByName": l.UpdatedByName,
                }
        }
        writeJSON(w, 200, map[string]interface{}{"layers": out, "globalVersion": a.Store.themeSettingsVersion()})
}

func (a *App) handleThemeSettingsItem(w http.ResponseWriter, r *http.Request) {
        rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/theme-settings/"), "/")
        parts := strings.Split(rest, "/")
        /* /migration-report */
        if len(parts) == 1 && parts[0] == "migration-report" {
                if r.Method != http.MethodGet {
                        http.Error(w, "method", http.StatusMethodNotAllowed)
                        return
                }
                if a.ServerMode {
                        u := userFrom(r)
                        if u == nil {
                                writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                                return
                        }
                        if !u.Can("pricelists.format") {
                                writeErr(w, http.StatusForbidden, "شما مجوز مشاهدهٔ گزارش مهاجرت را ندارید.")
                                return
                        }
                }
                rep, _, _ := a.Store.GetMeta("theme_settings_migration_report")
                if rep == "" {
                        rep = "{}"
                }
                writeJSON(w, 200, map[string]interface{}{"report": json.RawMessage(rep)})
                return
        }
        /* /{w}/{h}[/history|/restore] */
        if len(parts) < 2 {
                writeErr(w, 404, "مسیر نامعتبر")
                return
        }
        sw, sh, ok := parseSizePath(parts[0] + "/" + parts[1])
        if !ok {
                writeErr(w, 404, "اندازهٔ خروجی نامعتبر")
                return
        }
        if len(parts) == 3 && parts[2] == "history" && r.Method == http.MethodGet {
                a.serveThemeHistory(w, r, sw, sh)
                return
        }
        if len(parts) == 3 && parts[2] == "restore" && r.Method == http.MethodPost {
                a.handleThemeRestore(w, r, sw, sh)
                return
        }
        if len(parts) != 2 {
                writeErr(w, 404, "مسیر نامعتبر")
                return
        }
        switch r.Method {
        case http.MethodGet:
                layers, err := a.Store.LoadThemeLayers()
                if err != nil {
                        a.Logf("LoadThemeLayers: %v", err)
                        writeErr(w, 500, "خواندن ناموفق")
                        return
                }
                layer, exists := layers[sizeKey(sw, sh)]
                if !exists {
                        writeJSON(w, 200, map[string]interface{}{"settings": nil, "version": 0})
                        return
                }
                writeJSON(w, 200, map[string]interface{}{
                        "settings": layer.Settings, "version": layer.Version,
                        "updatedAt": layer.UpdatedAt, "updatedBy": layer.UpdatedBy, "updatedByName": layer.UpdatedByName,
                })
        case http.MethodPut:
                a.handleThemePut(w, r, sw, sh)
        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}

func (a *App) handleThemePut(w http.ResponseWriter, r *http.Request, width, height int) {
        var userID, username string
        if a.ServerMode {
                u := userFrom(r)
                if u == nil {
                        writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                        return
                }
                if !u.Can("pricelists.format") {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "perm.denied", "api",
                                fmt.Sprintf("/api/theme-settings/%s", sizeKey(width, height)), ip, "denied", "مجوز: pricelists.format")
                        writeErr(w, http.StatusForbidden, "تغییر تنظیمات اشتراکی تم نیاز به مجوز «مدیریت تم و قالب‌بندی» دارد.")
                        return
                }
                userID, username = u.ID, u.Username
        } else {
                userID = "local"
        }
        body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
        if err != nil {
                writeErr(w, 400, "خواندن بدنه ناموفق")
                return
        }
        var payload struct {
                Settings map[string]interface{} `json:"settings"`
                Version  *int64                 `json:"version"`
        }
        if err := json.Unmarshal(body, &payload); err != nil {
                writeErr(w, 400, "JSON نامعتبر")
                return
        }
        if payload.Version == nil || *payload.Version < 0 {
                writeErr(w, 400, "شمارهٔ نسخهٔ لایه لازم است (Optimistic Concurrency).")
                return
        }
        if a.ServerMode {
                rel, ok := a.tryMaintenanceRLock(w)
                if !ok {
                        return
                }
                defer rel()
        }
        a.themeMu.Lock()
        defer a.themeMu.Unlock()
        res, latest, err := a.Store.SaveThemeLayer(width, height, payload.Settings, *payload.Version, userID, "save")
        if err == errThemeConflict {
                writeJSON(w, http.StatusConflict, map[string]interface{}{
                        "error": "تنظیمات این اندازه توسط کاربر دیگری تغییر کرده است. آخرین نسخه بارگذاری شد؛ تغییر خود را دوباره اعمال کنید.",
                        "code":  "theme_settings_conflict",
                        "latest": map[string]interface{}{"settings": latest.Settings, "version": latest.Version},
                })
                return
        }
        if err != nil {
                a.Logf("SaveThemeLayer: %v", err)
                writeErr(w, 500, "ذخیرهٔ تنظیمات تم ناموفق")
                return
        }
        /* موفقیت = فقط پس از commit دیتابیس (§۵) */
        if a.ServerMode {
                ip, _ := clientMeta(r)
                a.Store.audit(userID, username, "theme_settings.update", "theme-settings",
                        sizeKey(width, height), ip, "ok", diffSummaryOf(payload.Settings, res.Layer.Settings, res.Version))
        }
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "version": res.Version, "globalVersion": res.GlobalVersion,
                "dropped": res.Dropped, "updatedAt": res.Layer.UpdatedAt,
                "updatedBy": res.Layer.UpdatedBy, "updatedByName": res.Layer.UpdatedByName,
        })
}

/* serveThemeHistory — GET history (مجوز: pricelists.format — §۷) */
func (a *App) serveThemeHistory(w http.ResponseWriter, r *http.Request, width, height int) {
        if a.ServerMode {
                u := userFrom(r)
                if u == nil {
                        writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                        return
                }
                if !u.Can("pricelists.format") {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "perm.denied", "api",
                                fmt.Sprintf("/api/theme-settings/%s/history", sizeKey(width, height)), ip, "denied", "مجوز: pricelists.format")
                        writeErr(w, http.StatusForbidden, "شما مجوز مشاهدهٔ تاریخچهٔ تنظیمات تم را ندارید.")
                        return
                }
        }
        items, err := a.Store.ThemeLayerHistory(width, height, 50)
        if err != nil {
                writeErr(w, 500, "خواندن تاریخچه ناموفق")
                return
        }
        writeJSON(w, 200, map[string]interface{}{"items": items})
}

/* handleThemeRestore — بازگردانی نسخهٔ قدیمی (§۷: بازیابی مجوزدار، بدون دورزدن مجوزها) */
func (a *App) handleThemeRestore(w http.ResponseWriter, r *http.Request, width, height int) {
        var userID, username string
        if a.ServerMode {
                u := userFrom(r)
                if u == nil {
                        writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                        return
                }
                if !u.Can("pricelists.format") {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "perm.denied", "api",
                                fmt.Sprintf("/api/theme-settings/%s/restore", sizeKey(width, height)), ip, "denied", "مجوز: pricelists.format")
                        writeErr(w, http.StatusForbidden, "شما مجوز بازیابی تنظیمات تم را ندارید.")
                        return
                }
                userID, username = u.ID, u.Username
        } else {
                userID = "local"
        }
        body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
        if err != nil {
                writeErr(w, 400, "خواندن بدنه ناموفق")
                return
        }
        var payload struct {
                Version *int64 `json:"version"`
        }
        if err := json.Unmarshal(body, &payload); err != nil || payload.Version == nil {
                writeErr(w, 400, "فیلد version لازم است")
                return
        }
        if a.ServerMode {
                rel, ok := a.tryMaintenanceRLock(w)
                if !ok {
                        return
                }
                defer rel()
        }
        a.themeMu.Lock()
        defer a.themeMu.Unlock()
        var stJSON string
        if err := a.Store.db.QueryRow(`SELECT settings FROM shared_theme_settings_history
                WHERE width=? AND height=? AND version=?`, width, height, *payload.Version).Scan(&stJSON); err != nil {
                writeErr(w, 404, "نسخه‌ای با این شماره یافت نشد")
                return
        }
        old := map[string]interface{}{}
        if err := json.Unmarshal([]byte(stJSON), &old); err != nil {
                writeErr(w, 500, "نسخهٔ تاریخی قابل خواندن نیست")
                return
        }
        cur := a.Store.themeLayerVersion(width, height)
        res, latest, err := a.Store.SaveThemeLayer(width, height, old, cur, userID, "restore")
        if err == errThemeConflict {
                writeJSON(w, http.StatusConflict, map[string]interface{}{
                        "error": "تعارض نسخه؛ دوباره تلاش کنید.",
                        "code":  "theme_settings_conflict",
                        "latest": map[string]interface{}{"settings": latest.Settings, "version": latest.Version},
                })
                return
        }
        if err != nil {
                writeErr(w, 500, "بازگردانی ناموفق")
                return
        }
        if a.ServerMode {
                ip, _ := clientMeta(r)
                a.Store.audit(userID, username, "theme_settings.restore", "theme-settings",
                        sizeKey(width, height), ip, "ok", fmt.Sprintf("بازگردانی به نسخهٔ %d → نسخهٔ %d", *payload.Version, res.Version))
        }
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "version": res.Version, "globalVersion": res.GlobalVersion,
                "restoredFrom": *payload.Version,
        })
}

func (s *Store) themeLayerVersion(w, h int) int64 {
        var v sql.NullInt64
        _ = s.db.QueryRow("SELECT version FROM shared_theme_settings WHERE width=? AND height=?", w, h).Scan(&v)
        return v.Int64
}

/* diffSummaryOf — خلاصهٔ تغییرات برای audit (فقط مسیر/مقدار نمایشی؛ بدون دادهٔ حساس) */
func diffSummaryOf(sent, saved map[string]interface{}, version int64) string {
        changes := []map[string]interface{}{}
        var walk func(pre string, m map[string]interface{})
        walk = func(pre string, m map[string]interface{}) {
                keys := []string{}
                for k := range m {
                        keys = append(keys, k)
                }
                sort.Strings(keys)
                for _, k := range keys {
                        p := k
                        if pre != "" {
                                p = pre + "." + k
                        }
                        if sub, ok := m[k].(map[string]interface{}); ok {
                                walk(p, sub)
                        } else {
                                changes = append(changes, map[string]interface{}{"path": p, "new": m[k]})
                        }
                }
        }
        walk("", sent)
        b, _ := json.Marshal(map[string]interface{}{"version": version, "changed": changes})
        if len(b) > 4096 {
                return string(b[:4096]) + "…"
        }
        return string(b)
}
