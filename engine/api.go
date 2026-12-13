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
        "strings"
        "time"
)

const maxBodyBytes = 64 * 1024 * 1024 // سقف بدنهٔ state (عکس‌های Data URL بزرگ)

/* ---------- /api/state ---------- */

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
        switch r.Method {
        case http.MethodGet:
                /* Data واقعاً تازه (هیچ state ذخیره‌نشده) → مثل localStorage خالی:
                   state=null تا UI جریان اولین اجرا (پیشنهاد مهاجرت → seed) را طی کند. */
                if init, _, _ := a.Store.GetMeta("state_initialized"); init != "1" {
                        writeJSON(w, 200, map[string]interface{}{"state": nil})
                        return
                }
                st, err := a.Store.LoadState()
                if err != nil {
                        a.Logf("LoadState: %v", err)
                        writeErr(w, 500, "خواندن داده ناموفق")
                        return
                }
                writeJSON(w, 200, map[string]interface{}{"state": st})

        case http.MethodPut:
                body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
                if err != nil {
                        writeErr(w, 400, "خواندن بدنه ناموفق")
                        return
                }
                var payload struct {
                        State map[string]interface{} `json:"state"`
                }
                if err := json.Unmarshal(body, &payload); err != nil {
                        writeErr(w, 400, "JSON نامعتبر")
                        return
                }
                a.saveStateCommon(w, payload.State)

        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}

/* saveStateCommon: اعتبارسنجی → ذخیرهٔ تراکنشی → پاسخ شمارشی */
func (a *App) saveStateCommon(w http.ResponseWriter, raw map[string]interface{}) {
        st, rep, ok := ValidateState(raw)
        if !ok {
                writeErr(w, 400, "ساختار داده با این برنامه سازگار نیست")
                return
        }
        res, err := a.Store.SaveState(&st, rep)
        if err != nil {
                a.Logf("SaveState: %v", err)
                writeErr(w, 500, "ذخیره در پایگاه داده ناموفق: "+err.Error())
                return
        }
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "savedAt": time.Now().UTC().Format(time.RFC3339),
                "counts": res,
        })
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
        res, err := a.Store.SaveState(&st, rep)
        if err != nil {
                a.Logf("مهاجرت: %v", err)
                writeErr(w, 500, "مهاجرت ناموفق: "+err.Error())
                return
        }
        _ = a.Store.SetMeta("migration_done", "1")
        _ = a.Store.SetMeta("migration_fingerprint", fingerprint)
        _ = a.Store.SetMeta("migration_at", time.Now().UTC().Format(time.RFC3339))
        a.Logf("مهاجرت LocalStorage انجام شد: %+v", res)
        writeJSON(w, 200, map[string]interface{}{
                "ok": true, "imported": res, "dropped": rep.Dropped, "snapshot": snapName,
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
                close(a.shutdown)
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
                if err := setAutostart(*payload.Autostart); err != nil {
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
        removed, err := a.Store.PruneOrphans(30)
        if err != nil {
                writeErr(w, 500, err.Error())
                return
        }
        writeJSON(w, 200, map[string]interface{}{"ok": true, "removed": removed})
}
