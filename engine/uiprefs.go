// uiprefs.go — (مأموریت 2.1.3 §۳) ترجیحات ظاهر UI روی سرور — جایگزین localStorage
//
// سه تنظیم ظاهری UI که تا 2.1.2 در localStorage مرورگر بود (C2/C3/C4 ممیزی):
//   ui.dark (تم روشن/تیرهٔ برنامه) · ui.studioPanel (پنل استودیو) · ui.onboarding
// حالت سرور: برای کاربر نشست. حالت محلی: کاربر نمادین «local» (یک کاربر واقعی
// برای هر Data). Build مستقل: خارج از انتشار — همان رفتار قبلی (استثنای مستند).
package main

import (
        "encoding/json"
        "io"
        "net/http"
)

var uiPrefsKeys = []string{"ui.dark", "ui.studioPanel", "ui.onboarding"}

func (a *App) handleUiPrefs(w http.ResponseWriter, r *http.Request) {
        uid, uname := "", ""
        if a.ServerMode {
                u := userFrom(r)
                if u == nil {
                        writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                        return
                }
                uid, uname = u.ID, u.Username
        } else {
                uid, uname = "local", "local"
        }
        switch r.Method {
        case http.MethodGet:
                rows, err := a.Store.db.Query(`SELECT key, value FROM user_prefs WHERE user_id=?`, uid)
                if err != nil {
                        writeErr(w, 500, "خواندن ترجیحات ناموفق")
                        return
                }
                defer rows.Close()
                out := map[string]interface{}{}
                for rows.Next() {
                        var k, v string
                        if err := rows.Scan(&k, &v); err != nil {
                                continue
                        }
                        switch v {
                        case "1":
                                out[k] = true
                        case "0":
                                out[k] = false
                        default:
                                out[k] = v
                        }
                }
                writeJSON(w, 200, map[string]interface{}{"prefs": out})
        case http.MethodPut:
                body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
                if err != nil {
                        writeErr(w, 400, "خواندن بدنه ناموفق")
                        return
                }
                var payload struct {
                        Dark       *bool `json:"dark"`
                        StudioPanel *bool `json:"studioPanel"`
                        Onboarding *bool `json:"onboarding"`
                }
                if err := json.Unmarshal(body, &payload); err != nil {
                        writeErr(w, 400, "JSON نامعتبر")
                        return
                }
                set := func(key string, v *bool) error {
                        if v == nil {
                                return nil
                        }
                        s := "0"
                        if *v {
                                s = "1"
                        }
                        _, err := a.Store.db.Exec(`INSERT INTO user_prefs(user_id,key,value) VALUES(?,?,?)
                                ON CONFLICT(user_id,key) DO UPDATE SET value=excluded.value`, uid, key, s)
                        return err
                }
                if err := set("ui.dark", payload.Dark); err != nil {
                        writeErr(w, 500, "ذخیرهٔ ترجیح ناموفق")
                        return
                }
                if err := set("ui.studioPanel", payload.StudioPanel); err != nil {
                        writeErr(w, 500, "ذخیرهٔ ترجیح ناموفق")
                        return
                }
                if err := set("ui.onboarding", payload.Onboarding); err != nil {
                        writeErr(w, 500, "ذخیرهٔ ترجیح ناموفق")
                        return
                }
                if a.ServerMode {
                        ip, _ := clientMeta(r)
                        a.Store.audit(uid, uname, "ui.prefs.update", "ui-prefs", "", ip, "ok", "")
                }
                writeJSON(w, 200, map[string]interface{}{"ok": true})
        default:
                http.Error(w, "method", http.StatusMethodNotAllowed)
        }
}
