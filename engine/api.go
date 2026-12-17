// api.go — هندلرهای API حالت، مهاجرت، خروجی JSON و مدیریت فایل‌ها
package main

import (
        "crypto/sha256"
        "encoding/base64"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "os"
        "path/filepath"
        "sort"
        "strconv"
        "strings"
        "time"
)

const maxBodyBytes = 64 * 1024 * 1024 // سقف بدنهٔ state (عکس‌های Data URL بزرگ)

const metaStateRevision = "state_revision"

func (a *App) stateRevision() int64 {
        v, _, _ := a.Store.GetMeta(metaStateRevision)
        return parseRevision(v)
}

/* ---------- /api/state ---------- */

/* (مأموریت 2.1.1 فاز ۲) فیلتر بخش‌های بدون مجوز دید — «افشای متقابل
   بخش‌ها» بسته می‌شود: کاربری که company.view ندارد، اطلاعات شرکت را از
   هیچ APIای نمی‌گیرد؛ همین‌طور برای محصولات/دسته‌ها/تنظیمات قالب.
   بخش فیلترشده با مقدار خالی/پیش‌فرض جایش می‌ماند تا اعتبارسنجی سمت
   کلاینت ساختار کامل ببیند. */
func (a *App) filterStatePerms(u *SessionUser, st *State) *State {
        if u == nil {
                return st
        }
        if !u.Can("company.view") {
                st.Company = Company{}
        }
        if !u.Can("categories.view") {
                st.Categories = []Category{}
        }
        if !u.Can("products.view") {
                st.Products = []Product{}
        }
        /* تنظیمات = دو زیرمجموعهٔ مستقل: واحد پول/عنوان سند (settings.output.view)
           و قالب/تم/چیدمان (pricelists.view) */
        if !u.Can("settings.output.view") {
                st.Settings.Currency = ""
                st.Settings.DocTitle = ""
        }
        if !u.Can("pricelists.view") {
                st.Settings.Layout = ""
                st.Settings.Mobile = false
                st.Settings.Template = ""
                st.Settings.Format = ""
                st.Settings.Backgrounds = nil
                st.Settings.Preview = nil
                st.Settings.ThemeConfig = nil
        }
        return st
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
        switch r.Method {
        case http.MethodGet:
                /* در حالت سرور: مشاهدٔ داده حداقل یک مجوز دید لازم دارد (بخش ۵.۲) */
                if a.ServerMode {
                        /* (2.1.2 PHASE 4) گیت ورودی هم‌راستا با filterStatePerms:
                           هر بخش مجوز دید مستقل خودش را دارد — دارندهٔ «فقط»
                           categories.view یا «فقط» settings.output.view هم باید
                           پاسخِ فیلترشدهٔ درست بگیرد، نه ۴۰۳ کامل */
                        u := userFrom(r)
                        if u == nil || !(u.Can("products.view") || u.Can("categories.view") ||
                                u.Can("company.view") || u.Can("settings.output.view") || u.Can("pricelists.view")) {
                                writeErr(w, http.StatusForbidden, "شما مجوز مشاهدهٔ داده‌ها را ندارید.")
                                return
                        }
                }
                /* Data واقعاً تازه (هیچ state ذخیره‌نشده) → مثل localStorage خالی:
                   state=null تا UI جریان اولین اجرا (پیشنهاد مهاجرت → seed) را طی کند. */
                if init, _, _ := a.Store.GetMeta("state_initialized"); init != "1" {
                        writeJSON(w, 200, map[string]interface{}{"state": nil, "revision": a.stateRevision()})
                        return
                }
                st, err := a.Store.LoadState()
                if err != nil {
                        a.Logf("LoadState: %v", err)
                        writeErr(w, 500, "خواندن داده ناموفق")
                        return
                }
                /* (2.1.1) بخش‌های بدون مجوز دید هرگز ارسال نمی‌شوند */
                if a.ServerMode {
                        st = a.filterStatePerms(userFrom(r), st)
                }
                writeJSON(w, 200, map[string]interface{}{"state": st, "revision": a.stateRevision()})

        case http.MethodPut:
                body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
                if err != nil {
                        writeErr(w, 400, "خواندن بدنه ناموفق")
                        return
                }
                /* (مأموریت ۷.۵) ذخیرهٔ State در حالت سرور زیر Maintenance Lock؛
                   در زمان بازیابی، پاسخ 503 روشن */
                if a.ServerMode {
                        rel, ok := a.tryMaintenanceRLock(w)
                        if !ok {
                                return
                        }
                        defer rel()
                }
                var payload struct {
                        State    map[string]interface{} `json:"state"`
                        Revision *int64                 `json:"revision"`
                }
                if err := json.Unmarshal(body, &payload); err != nil {
                        writeErr(w, 400, "JSON نامعتبر")
                        return
                }
                /* در حالت سرور: کنترل هم‌زمانی (بخش ۷.۲) — Revision بی‌همتا = 409 Conflict
                   (ETag/If-Match سبک: Revision از بدنه یا هدر X-LG-Revision).
                   «بررسی ← ذخیره ← افزایش نسخه» زیر قفل اتمی است تا دو ذخیرهٔ هم‌زمان
                   با یک نسخه نتوانند هر دو موفق شوند (Lost Update). */
                if a.ServerMode {
                        a.stateSaveMu.Lock()
                        u := userFrom(r)
                        if u == nil {
                                a.stateSaveMu.Unlock()
                                writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                                return
                        }
                        cur := a.stateRevision()
                        sent := int64(-1)
                        if payload.Revision != nil {
                                sent = *payload.Revision
                        } else if h := r.Header.Get("X-LG-Revision"); h != "" {
                                sent, _ = strconv.ParseInt(h, 10, 64)
                        }
                        if sent < 0 && a.Store.hasInitializedState() {
                                a.stateSaveMu.Unlock()
                                writeErr(w, 400, "در حالت چندکاربره ذخیره بدون شمارهٔ نسخه مجاز نیست.")
                                return
                        }
                        if sent != cur && a.Store.hasInitializedState() {
                                a.Logf("Conflict: revision=%d sent=%d by %s", cur, sent, u.Username)
                                a.stateSaveMu.Unlock()
                                writeJSON(w, http.StatusConflict, map[string]interface{}{
                                        "error": "داده‌ها توسط کاربر دیگری تغییر کرده است. آخرین نسخه را بارگذاری کنید و تغییرات خود را دوباره اعمال کنید.",
                                        "code":  "revision_conflict", "revision": cur,
                                })
                                return
                        }
                        /* مجوز بر پایهٔ بخش‌های واقعاً تغییر‌یافته (بخش ۵.۲ — اعمال سمت سرور)
                           (2.1.1 فاز ۲) پیش از مقایسه، بخش‌هایی که کاربر «نمی‌بیند» به مقدار
                           جاری بازگردانده می‌شوند؛ یعنی نه دادهٔ دیده‌نشده افشا می‌شود و نه
                           ذخیرهٔ State کامل توسط کاربر بی‌مجوز می‌تواند آن را بازنویسی کند. */
                        fail := func(status int, msg string) {
                                a.stateSaveMu.Unlock()
                                writeErr(w, status, msg)
                        }
                        incoming, rep, ok := ValidateState(payload.State)
                        if !ok {
                                fail(400, "ساختار داده با این برنامه سازگار نیست")
                                return
                        }
                        current, err := a.Store.LoadState()
                        if err != nil {
                                a.Logf("LoadState: %v", err)
                                fail(500, "خواندن داده ناموفق")
                                return
                        }
                        /* (مأموریت ۲.۱) اولین ذخیرهٔ State = راه‌اندازی فضای کاری مشترک */
                        if !a.Store.hasInitializedState() && !u.IsSuperAdmin && !u.Can("workspace.initialize") {
                                ip, _ := clientMeta(r)
                                a.Store.audit(u.ID, u.Username, "perm.denied", "api", "/api/state", ip, "denied", "مجوز: workspace.initialize")
                                fail(403, "ایجاد اولین فضای کاری مشترک فقط برای مدیر کل یا دارندهٔ مجوز «workspace.initialize» ممکن است.")
                                return
                        }
                        if !u.Can("company.view") {
                                incoming.Company = current.Company
                        }
                        if !u.Can("categories.view") {
                                incoming.Categories = current.Categories
                        }
                        if !u.Can("products.view") {
                                incoming.Products = current.Products
                        }
                        /* Settings = دو زیرمجموعهٔ مستقل؛ هر زیرمجموعه‌ای که
                           کاربر نمی‌بیند به مقدار جاری برمی‌گردد */
                        if !u.Can("settings.output.view") {
                                incoming.Settings.Currency = current.Settings.Currency
                                incoming.Settings.DocTitle = current.Settings.DocTitle
                        }
                        if !u.Can("pricelists.view") {
                                incoming.Settings.Layout = current.Settings.Layout
                                incoming.Settings.Mobile = current.Settings.Mobile
                                incoming.Settings.Template = current.Settings.Template
                                incoming.Settings.Format = current.Settings.Format
                                incoming.Settings.Backgrounds = current.Settings.Backgrounds
                                incoming.Settings.Preview = current.Settings.Preview
                                incoming.Settings.ThemeConfig = current.Settings.ThemeConfig
                        }
                        if missing := a.diffPermMissing(u, current, &incoming); missing != "" {
                                ip, _ := clientMeta(r)
                                a.Store.audit(u.ID, u.Username, "perm.denied", "api", "/api/state", ip, "denied", "مجوز: "+missing)
                                fail(403, "برای این ذخیره مجوز «"+missing+"» لازم است.")
                                return
                        }
                        a.saveValidatedState(w, &incoming, rep, r)
                        a.stateSaveMu.Unlock()
                        return
        }
        /* حالت موتور محلی (تک‌کاربره): بدون revision/مجوز — مثل قبل */
        a.saveStateCommon(w, payload.State, r)

        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}

/* saveStateCommon: اعتبارسنجی → ذخیرهٔ تراکنشی + Revision اتمیک → پاسخ شمارشی

(مأموریت ۳.۳) ذخیرهٔ State و افزایش Revision در «یک تراکنش دیتابیس» انجام
می‌شود؛ خطای هر بخش → Rollback کامل؛ Revision بدون ذخیرهٔ واقعی افزایش
نمی‌یابد و ذخیرهٔ موفق بدون Revision پایدار رخ نمی‌دهد. */
func (a *App) saveStateCommon(w http.ResponseWriter, raw map[string]interface{}, r *http.Request) {
        st, rep, ok := ValidateState(raw)
        if !ok {
                writeErr(w, 400, "ساختار داده با این برنامه سازگار نیست")
                return
        }
        a.saveValidatedState(w, &st, rep, r)
}

/* saveValidatedState: ذخیرهٔ تراکنشی State ازقبل‌اعتبارسنجی‌شده (2.1.1: مسیر
   PUT حالت سرور خودش ValidateState + پالایش مجوزها را انجام داده است). */
func (a *App) saveValidatedState(w http.ResponseWriter, st *State, rep ValidateReport, r *http.Request) {
        res, rev, err := a.Store.SaveStateAtomic(st, rep, nil)
        if err != nil {
                a.Logf("SaveState: %v", err)
                writeErr(w, 500, "ذخیره در پایگاه داده ناموفق: "+err.Error())
                return
        }
        a.stateRevMu.Lock()
        a.stateRev = rev
        a.stateRevMu.Unlock()
        if a.ServerMode {
                if u := userFrom(r); u != nil {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "state.save", "state", "", ip, "ok",
                                fmt.Sprintf("محصولات=%d دسته‌ها=%d", res.Products, res.Categories))
                }
        }
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "savedAt": time.Now().UTC().Format(time.RFC3339),
                "counts": res, "revision": rev,
        })
}

/*
diffPermMissing: مقایسهٔ State ورودی (پس از بازگرداندن بخش‌های دیده‌نشده)
با نسخهٔ جاری → نخستین مجوزِ لازم برای بخش تغییر‌یافته که این کاربر ندارد.

فلسفه (بخش ۵.۲): کاربری که فقط محصول تغییر داده، نباید بتواند اطلاعات شرکت
را بازنویسی کند و برعکس.
(2.1.1 فاز ۲) ریزتر شد: واحد پول/عنوان سند → settings.output.update؛
دادهٔ نمونه (meta.seeded) → data.demo.manage؛
بقیهٔ تنظیمات ظاهری/قالب همچنان pricelists.format.
*/
func (a *App) diffPermMissing(u *SessionUser, current, incoming *State) string {
        check := func(changed bool, perm string) string {
                if changed && !u.Can(perm) {
                        return perm
                }
                return ""
        }
        for _, s := range []struct {
                changed bool
                perm    string
        }{
                {sectionsDifferProducts(current, incoming), "products.update"},
                {sectionsDifferCategories(current, incoming), "categories.update"},
                {sectionsDifferCompany(current, incoming), "company.update"},
                {sectionsDifferOutputSettings(current, incoming), "settings.output.update"},
                {sectionsDifferSettingsRest(current, incoming), "pricelists.format"},
                {sectionsDifferDemoSeed(current, incoming), "data.demo.manage"},
        } {
                if m := check(s.changed, s.perm); m != "" {
                        return m
                }
        }
        return ""
}

/* ---------- /api/migration/status ---------- */

func (a *App) handleMigrationStatus(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        c, _ := a.Store.Counts()
        doneVal, _, _ := a.Store.GetMeta("migration_done")
        var fp string
        if v, ok, _ := a.Store.GetMeta("migration_fingerprint"); ok {
                fp = v
        }
        /* آخرین فایل پشتیبان ساخته‌شدهٔ خودکار/دستی */
        last := "—"
        if entries, err := os.ReadDir(filepath.Join(a.Root, "backups")); err == nil {
                names := []string{}
                for _, e := range entries {
                        if !e.IsDir() && strings.HasSuffix(e.Name(), ".zip") {
                                names = append(names, e.Name())
                        }
                }
                if len(names) > 0 {
                        sort.Strings(names)
                        last = names[len(names)-1]
                }
        }
        writeJSON(w, 200, map[string]interface{}{
                "done": doneVal == "1", "fingerprint": fp, "counts": c, "lastBackup": last,
                "schemaVersion": a.Store.SchemaVersion(),
        })
}

/* ---------- /api/migrate — مهاجرت LocalStorage (Idempotent) ---------- */

func (a *App) handleMigrate(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
        if err != nil {
                writeErr(w, 400, "خواندن بدنه ناموفق")
                return
        }
        var payload struct {
                State json.RawMessage `json:"state"`
        }
        if err := json.Unmarshal(body, &payload); err != nil {
                writeErr(w, 400, "JSON نامعتبر")
                return
        }
        raw := map[string]interface{}{}
        if err := json.Unmarshal(payload.State, &raw); err != nil {
                writeErr(w, 400, "ساختار state نامعتبر")
                return
        }
        fingerprint := hashBytes(body)

        /* مهاجرت هم مانند ذخیرهٔ State سریال می‌شود (اتمی با revision).
           (مأموریت ۷.۵) + Maintenance Lock در حالت سرور. */
        if a.ServerMode {
                rel, ok := a.tryMaintenanceRLock(w)
                if !ok {
                        return
                }
                defer rel()
                a.stateSaveMu.Lock()
                defer a.stateSaveMu.Unlock()
                /* (مأموریت ۲.۱) مهاجرت روی Data تازه = ایجاد اولین State مشترک؛
                   نباید راه دورزدن مجوز workspace.initialize باشد. */
                u := userFrom(r)
                if u == nil {
                        writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                        return
                }
                if !a.Store.hasInitializedState() && !u.IsSuperAdmin && !u.Can("workspace.initialize") {
                        ip, _ := clientMeta(r)
                        a.Store.audit(u.ID, u.Username, "perm.denied", "api", "/api/migrate", ip, "denied", "مجوز: workspace.initialize")
                        writeErr(w, http.StatusForbidden, "ایجاد اولین فضای کاری مشترک فقط برای مدیر کل یا دارندهٔ مجوز «workspace.initialize» ممکن است.")
                        return
                }
        }

        /* Idempotency: مهاجرت قبلاً انجام شده؟ */
        doneVal, _, _ := a.Store.GetMeta("migration_done")
        if doneVal == "1" {
                if prev, ok, _ := a.Store.GetMeta("migration_fingerprint"); ok && prev == fingerprint {
                        c, _ := a.Store.Counts()
                        writeJSON(w, 200, map[string]interface{}{
                                "ok": true, "alreadyDone": true, "imported": c, "counts": c,
                        })
                        return
                }
                writeErr(w, 409, "مهاجرت قبلاً با دادهٔ دیگری انجام شده؛ برای جلوگیری از تکثیر/ناسازگاری، ابتدا دادهٔ فعلی را پاک یا از پشتیبان ZIP بازیابی کنید.")
                return
        }
        /* اگر موتور از قبل دادهٔ دیگری دارد، مهاجرتِ ادغامی ممنوع (تکثیر داده) */
        has, err := a.Store.HasData()
        if err != nil {
                writeErr(w, 500, err.Error())
                return
        }
        if has {
                writeErr(w, 409, "پایگاه دادهٔ Data از قبل خالی نیست؛ مهاجرت فقط روی Data تازه انجام می‌شود.")
                return
        }

        st, rep, ok := ValidateState(raw)
        if !ok {
                writeErr(w, 400, "دادهٔ مرورگر ساختار معتبری ندارد")
                return
        }
        /* پشتیبان موقت: snapshot خامِ دقیقاً همان چیزی که مرورگر فرستاد،
           قبل از هر تغییری در Data — برای بازگشت اضطراری. */
        snapName := "pre-migration-" + time.Now().UTC().Format("20060102-150405") + ".json"
        snapPath := filepath.Join(a.Root, "backups", snapName)
        if werr := os.WriteFile(snapPath, body, 0o644); werr != nil {
                a.Logf("هشدار: پشتیبان موقت مهاجرت نوشته نشد: %v", werr)
        } else {
                a.Logf("پشتیبان موقت مهاجرت: %s", snapName)
        }
        res, rev, err := a.Store.SaveStateAtomic(&st, rep, map[string]string{
                "migration_done":       "1",
                "migration_fingerprint": fingerprint,
                "migration_at":         time.Now().UTC().Format(time.RFC3339),
        })
        if err != nil {
                a.Logf("مهاجرت: %v", err)
                writeErr(w, 500, "مهاجرت ناموفق: "+err.Error())
                return
        }
        a.Logf("مهاجرت LocalStorage انجام شد: %+v (revision=%d)", res, rev)
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "imported": res, "dropped": rep.Dropped, "snapshot": snapName, "revision": rev,
        })
}

/* ---------- /api/export/json — پشتیبان سبک با عکس درون‌سازی‌شده ---------- */

func (a *App) handleExportJSON(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        st, err := a.Store.LoadState()
        if err != nil {
                writeErr(w, 500, "خواندن داده ناموفق")
                return
        }
        /* (2.1.1 فاز ۲) خروجی سبک JSON هم مثل GET state فیلتر می‌شود؛ کاربر
           بدون company.view نباید اطلاعات شرکت را از مسیر خروجی بگیرد. */
        if a.ServerMode {
                st = a.filterStatePerms(userFrom(r), st)
        }
        /* عکس‌ها: فایل → Data URL (تا JSON همه‌جا قابل بازیابی باشد) */
        if st.Company.Logo != "" {
                if d, err := a.readAsDataURL(st.Company.Logo); err == nil {
                        st.Company.Logo = d
                }
        }
        for i := range st.Products {
                if st.Products[i].Photo != "" {
                        if d, err := a.readAsDataURL(st.Products[i].Photo); err == nil {
                                st.Products[i].Photo = d
                        }
                }
        }
        writeJSON(w, 200, map[string]interface{}{
                "app":        "pricelist-fa",
                "v":          1,
                "exportedAt": time.Now().UTC().Format(time.RFC3339),
                "state":      st,
        })
}

func (a *App) readAsDataURL(filesURL string) (string, error) {
        rel := strings.TrimPrefix(filesURL, "/files/")
        full, ok := safeJoin(a.Root, rel)
        if !ok {
                return "", fmt.Errorf("مسیر نامعتبر")
        }
        data, err := os.ReadFile(full)
        if err != nil {
                return "", err
        }
        mime := mimeByExt(filepath.Ext(full))
        if mime == "application/octet-stream" {
                return "", fmt.Errorf("نامعلوم")
        }
        sum := sha256.Sum256(data)
        _ = sum
        return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

/* ---------- /api/shutdown — خاموشی درخواستی کاربر (بخش ۴: ترِی / --exit) ----------
 * فقط با توکن فایل قفل (X-LG-Token) معتبر است؛ توکن هرگز به UI سرو نمی‌شود
 * تا صفحهٔ وب نتواند ناخواسته موتور را خاموش کند. */
func (a *App) handleShutdown(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        tok := r.Header.Get("X-LG-Token")
        if tok == "" || tok != a.token {
                a.Logf("درخواست خاموشی با توکن نامعتبر رد شد (%s)", r.RemoteAddr)
                writeErr(w, http.StatusForbidden, "توکن نامعتبر")
                return
        }
        a.markShutdownRequested()
        writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "message": "خاموشی تمیز آغاز شد"})
        go func() {
                time.Sleep(300 * time.Millisecond) /* تا پاسخ کامل ارسال شود */
                a.requestExit()
        }()
}

/* ---------- /api/prefs — تنظیمات موتور: اجرای خودکار با ویندوز (بخش ۴) ---------- */
func (a *App) handlePrefs(w http.ResponseWriter, r *http.Request) {
        switch r.Method {
        case http.MethodGet:
                en, err := getAutostart()
                writeJSON(w, http.StatusOK, map[string]interface{}{
                        "autostart":          en && err == nil,
                        "autostartSupported": autostartSupported(),
                        "engineVersion":      EngineVersion,
                        "appVersion":         AppVersion,
                        "port":               a.Port,
                        "restarts":           a.restarts,
                        "uptimeSec":          int(time.Since(a.startedAt).Seconds()),
                        "uiConnected":        a.uiConnected(),
                })
        case http.MethodPut:
                if a.ServerMode {
                        /* اجرای خودکار با ویندوز فقط برای نسخهٔ محلی معنا دارد (بخش ۱۳.۴) */
                        writeErr(w, http.StatusForbidden, "اجرای خودکار ویندوز در حالت سرور کاربرد ندارد.")
                        return
                }
                body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
                if err != nil {
                        writeErr(w, 400, "خواندن بدنه ناموفق")
                        return
                }
                var payload struct {
                        Autostart *bool `json:"autostart"`
                }
                if err := json.Unmarshal(body, &payload); err != nil || payload.Autostart == nil {
                        writeErr(w, 400, "فیلد autostart لازم است")
                        return
                }
                /* مسیر مرجع همین نمونه صریحاً در کلید Run ثبت می‌شود (بخش ۲ مأموریت) */
                if err := setAutostart(*payload.Autostart, a.Root); err != nil {
                        a.Logf("اجرای خودکار: خطا %v", err)
                        writeErr(w, 400, err.Error())
                        return
                }
                a.Logf("اجرای خودکار با ویندوز: %v", *payload.Autostart)
                writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "autostart": *payload.Autostart})
        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}

/* ---------- /api/files/orphans و /api/files/prune ---------- */

func (a *App) handleOrphans(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        list, err := a.Store.Orphans()
        if err != nil {
                writeErr(w, 500, err.Error())
                return
        }
        writeJSON(w, 200, map[string]interface{}{"orphans": list})
}

func (a *App) handlePrune(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        /* (مأموریت ۷.۵) حذف فایل‌های بی‌مرجع زیر Maintenance Lock */
        rel, ok := a.tryMaintenanceRLock(w)
        if !ok {
                return
        }
        defer rel()
        removed, err := a.Store.PruneOrphans(30)
        if err != nil {
                writeErr(w, 500, err.Error())
                return
        }
        writeJSON(w, 200, map[string]interface{}{"ok": true, "removed": removed})
}
