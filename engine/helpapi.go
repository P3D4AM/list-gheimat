// helpapi.go — (مأموریت 2.1.1 فاز ۳) مرکز راهنما هماهنگ با مجوزها
//
// معماری:
//   - مرجع محتوا: engine/help_topics.json (embed در باینری؛ منبع واحد که
//     Build استندالون هم از همان می‌خواند — بدون نگهداری موازی).
//   - حالت Local (تک‌کاربره): کاتالوگ کامل بدون احراز هویت سرو می‌شود؛
//     مالک دستگاه همهٔ مجوزها را دارد.
//   - حالت Server: فهرست و محتوای راهنما فقط از مسیر احراز هویت‌شده و
//     «فیلترشده بر اساس مجوزهای مؤثر کاربر» می‌آید؛ موضوع/عنوان/کلیدواژه/
//     متن محتوای غیرمجاز هرگز برای کاربر ارسال نمی‌شود — پنهان‌سازی
//     صرفاً سمت JavaScript کافی نیست (الزام امنیتی مأموریت).
//
// قواعد مجوز هر موضوع:
//   perm.all = همهٔ این مجوزها لازم است
//   perm.any = دست‌کم یکی از این‌ها لازم است
//   خالی/نبود = عمومی برای همهٔ کاربران واردشده
package main

import (
	"embed"
	"encoding/json"
	"net/http"
)

//go:embed help_topics.json
var helpCatalogFS embed.FS

type helpPermRule struct {
	All []string `json:"all"`
	Any []string `json:"any"`
}

type helpTopic struct {
	ID    string       `json:"id"`
	G     string       `json:"g"`
	Title string       `json:"title"`
	KW    string       `json:"kw"`
	Shot  string       `json:"shot"`
	Perm  helpPermRule `json:"perm"`
	Body  string       `json:"body"`
}

type helpCatalog struct {
	V      int               `json:"v"`
	Groups []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"groups"`
	Topics []helpTopic `json:"topics"`
}

var (
	helpCatalogData *helpCatalog
	helpCatalogErr  error
)

func loadHelpCatalog() (*helpCatalog, error) {
	if helpCatalogData != nil || helpCatalogErr != nil {
		return helpCatalogData, helpCatalogErr
	}
	raw, err := helpCatalogFS.ReadFile("help_topics.json")
	if err != nil {
		helpCatalogErr = err
		return nil, err
	}
	var c helpCatalog
	if err := json.Unmarshal(raw, &c); err != nil {
		helpCatalogErr = err
		return nil, err
	}
	helpCatalogData = &c
	return helpCatalogData, nil
}

/* topicAllowedFor: مجوز مؤثر کاربر ↔ قاعدهٔ موضوع */
func topicAllowedFor(u *SessionUser, t helpTopic) bool {
	/* مدیر کل و حالت Local: همه‌چیز آزاد */
	if u == nil || u.IsSuperAdmin {
		return true
	}
	for _, p := range t.Perm.All {
		if !u.Can(p) {
			return false
		}
	}
	if len(t.Perm.Any) > 0 {
		for _, p := range t.Perm.Any {
			if u.Can(p) {
				return true
			}
		}
		return false
	}
	return true
}

/* filterHelpCatalog: کاتالوگ فقط با موضوع‌های مجازِ این کاربر */
func filterHelpCatalog(u *SessionUser) (*helpCatalog, error) {
	c, err := loadHelpCatalog()
	if err != nil {
		return nil, err
	}
	out := &helpCatalog{V: c.V, Groups: c.Groups, Topics: []helpTopic{}}
	for _, t := range c.Topics {
		if topicAllowedFor(u, t) {
			out.Topics = append(out.Topics, t)
		}
	}
	return out, nil
}

/* handleHelpCatalogLocal — حالت Local/پرتابل: مالک دستگاه همه را می‌بیند */
func (a *App) handleHelpCatalogLocal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	c, err := loadHelpCatalog()
	if err != nil {
		writeErr(w, 500, "کاتالوگ راهنما بارگذاری نشد")
		return
	}
	writeJSON(w, 200, c)
}

/* handleHelpCatalogServer — حالت Server: احراز هویت + فیلتر مجوز */
func (a *App) handleHelpCatalogServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	u := userFrom(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "ورود لازم است")
		return
	}
	c, err := filterHelpCatalog(u)
	if err != nil {
		writeErr(w, 500, "کاتالوگ راهنما بارگذاری نشد")
		return
	}
	writeJSON(w, 200, c)
}
