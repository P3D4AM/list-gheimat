// auth.go — احراز هویت و مدیریت نشست (بخش ۴ مأموریت)
//
// مرجع: OWASP Password Storage / Session Management Cheat Sheet
//   - رمز: Argon2id با Salt تصادفی (۱۹MiB/2iter/P1 به‌عنوان نقطهٔ شروع)
//   - نشست: توکن تصادفی در Cookie با HttpOnly/Secure/SameSite؛ در DB فقط Hash توکن
//   - بعد از تغییر رمز: نشست‌های دیگر کاربر باطل می‌شوند
//   - Rate Limit بر اساس IP و حساب؛ پیام خطا بدون افشای وجود/نبود حساب (User Enumeration)
package main

import (
        "crypto/rand"
        "crypto/sha256"
        "crypto/subtle"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "net"
        "net/http"
        "strings"
        "sync"
        "time"

        "golang.org/x/crypto/argon2"
)

const (
        sessionCookie = "lg_session"
        pwMinLen      = 12
)

/* ---------- Argon2id (OWASP: حداقل ۱۹MiB، ۲ تکرار، ۱ درجه موازی) ---------- */

type argonParams struct {
        Memory  uint32
        Time    uint32
        Threads uint8
        SaltLen int
        KeyLen  int
}

var defaultArgon = argonParams{Memory: 19 * 1024, Time: 2, Threads: 1, SaltLen: 16, KeyLen: 32}

func hashPasswordArgon2id(password string) (string, error) {
        p := defaultArgon
        salt := make([]byte, p.SaltLen)
        if _, err := rand.Read(salt); err != nil {
                return "", fmt.Errorf("تولید Salt ناموفق: %w", err)
        }
        key := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, uint32(p.KeyLen))
        return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
                argon2.Version, p.Memory, p.Time, p.Threads,
                hex.EncodeToString(salt), hex.EncodeToString(key)), nil
}

/*
(مأموریت ۵ — Argon2id) دامنهٔ مجاز پارامترهای Hash هنگام Verify:
Hash خراب/دستکاری‌شده نباید باعث مصرف بی‌حد حافظه یا CPU شود
(DoS از طریق hash با m=بزرگ). خارج از دامنه = خطا، بدون اجرای Argon2.
مقایسهٔ Hash همچنان Constant-Time است.
*/
const (
        argonMemMaxKiB = 64 * 1024 /* حداکثر 64 MiB */
        argonMemMinKiB = 8 * 1024  /* حداقل 8 MiB */
        argonTimeMax   = 10
        argonThreadsMax = 8
        argonSaltMax    = 64
        argonKeyMax     = 128
)

func verifyPasswordArgon2id(password, encoded string) (bool, error) {
        /* قالب: $argon2id$v=19$m=19456,t=2,p=1$<salt-hex>$<key-hex>
           (تجزیهٔ دستی — Sscanf با %s حریص است و «$» را می‌بلعد) */
        if !strings.HasPrefix(encoded, "$argon2id$") {
                return false, fmt.Errorf("قالب Hash پشتیبانی نمی‌شود")
        }
        parts := strings.Split(encoded, "$")
        if len(parts) != 6 || !strings.HasPrefix(parts[2], "v=") {
                return false, fmt.Errorf("Hash ناقص")
        }
        memPart := strings.SplitN(parts[3], ",", 3)
        if len(memPart) != 3 || !strings.HasPrefix(memPart[0], "m=") ||
                !strings.HasPrefix(memPart[1], "t=") || !strings.HasPrefix(memPart[2], "p=") {
                return false, fmt.Errorf("Hash نامعتبر")
        }
        var p argonParams
        var ok1, ok2, ok3 bool
        p.Memory, ok1 = parseUint32(strings.TrimPrefix(memPart[0], "m="))
        p.Time, ok2 = parseUint32(strings.TrimPrefix(memPart[1], "t="))
        p.Threads, ok3 = parseUint8(strings.TrimPrefix(memPart[2], "p="))
        if !ok1 || !ok2 || !ok3 {
                return false, fmt.Errorf("Hash نامعتبر")
        }
        /* (مأموریت ۵) دامنهٔ امن — بدون این، hash با پارامتر غیرعادی = DoS */
        if p.Memory < argonMemMinKiB || p.Memory > argonMemMaxKiB ||
                p.Time < 1 || p.Time > argonTimeMax || p.Threads < 1 || p.Threads > argonThreadsMax {
                return false, fmt.Errorf("پارامترهای Hash خارج از دامنهٔ امن")
        }
        salt, err1 := hex.DecodeString(parts[4])
        keyWant, err2 := hex.DecodeString(parts[5])
        if err1 != nil || err2 != nil || len(keyWant) == 0 || len(salt) == 0 ||
                len(salt) > argonSaltMax || len(keyWant) > argonKeyMax {
                return false, fmt.Errorf("Hash نامعتبر")
        }
        keyGot := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, uint32(len(keyWant)))
        return subtle.ConstantTimeCompare(keyGot, keyWant) == 1, nil
}

func parseUint32(s string) (uint32, bool) {
        var v uint64
        for _, c := range s {
                if c < '0' || c > '9' {
                        return 0, false
                }
                v = v*10 + uint64(c-'0')
                if v > 0xFFFFFFFF {
                        return 0, false
                }
        }
        return uint32(v), true
}

func parseUint8(s string) (uint8, bool) {
        v, ok := parseUint32(s)
        if !ok || v > 255 {
                return 0, false
        }
        return uint8(v), true
}

/* ---------- نشست‌ها ---------- */

type sessionRecord struct {
        ID        string
        UserID    string
        TokenHash string
}

func newSessionToken() (raw string, hash string) {
        b := make([]byte, 32)
        _, _ = rand.Read(b)
        raw = hex.EncodeToString(b)
        sum := sha256.Sum256([]byte(raw))
        return raw, hex.EncodeToString(sum[:])
}

func tokenHashOf(raw string) string {
        sum := sha256.Sum256([]byte(raw))
        return hex.EncodeToString(sum[:])
}

func newID() string {
        b := make([]byte, 16)
        _, _ = rand.Read(b)
        return hex.EncodeToString(b)
}

/* createSession: نشست سمت سرور؛ فقط Hash توکن ذخیره می‌شود */
func (a *App) createSession(w http.ResponseWriter, r *http.Request, userID string) (*sessionRecord, error) {
        raw, hash := newSessionToken()
        id := newID()
        now := time.Now().UTC()
        expires := now.Add(time.Duration(a.Server.sessionMaxHours()) * time.Hour)
        ip, ua := clientMeta(r)
        if _, err := a.Store.db.Exec(`INSERT INTO sessions(id,user_id,token_hash,created_at,last_seen_at,expires_at,ip,user_agent)
                VALUES(?,?,?,?,?,?,?,?)`,
                id, userID, hash, now.Format(time.RFC3339), now.Format(time.RFC3339),
                expires.Format(time.RFC3339), ip, ua); err != nil {
                return nil, err
        }
        http.SetCookie(w, &http.Cookie{
                Name:     sessionCookie,
                Value:    raw,
                Path:     "/",
                HttpOnly: true,
                Secure:   a.Server.TLSEnabled(),
                SameSite: http.SameSiteLaxMode,
                Expires:  expires,
        })
        return &sessionRecord{ID: id, UserID: userID, TokenHash: hash}, nil
}

/*
sessionUser: خواندن نشست از Cookie + بازیابی کاربر (بدون هیچ دادهٔ کلاینتی)

(مأموریت ۵) به‌روزرسانی last_seen با فاصلهٔ حداقل یک دقیقه انجام می‌شود تا
هر درخواست بی‌جهت SQLite را درگیر نکند؛ یک Map کوچکِ داخل حافظه آخرین
زمان نوشتن هر نشست را نگه می‌دارد.
*/
var sessionTouchThrottle = 60 * time.Second

func (a *App) sessionUser(r *http.Request) (*SessionUser, error) {
        c, err := r.Cookie(sessionCookie)
        if err != nil || c.Value == "" {
                return nil, fmt.Errorf("نشست نیست")
        }
        hash := tokenHashOf(c.Value)
        var sid, uid, expires, revoked string
        if err := a.Store.db.QueryRow(
                `SELECT id, user_id, expires_at, COALESCE(revoked_at,'') FROM sessions WHERE token_hash=?`, hash,
        ).Scan(&sid, &uid, &expires, &revoked); err != nil {
                return nil, fmt.Errorf("نشست نامعتبر")
        }
        if revoked != "" || expiredRFC3339(expires) {
                return nil, fmt.Errorf("نشست باطل شده")
        }
        /* last_seen حداکثر یک‌بار در دقیقه — نه در هر درخواست (مأموریت ۵) */
        a.touchMu.Lock()
        if a.lastTouch == nil {
                a.lastTouch = make(map[string]time.Time)
        }
        last, seen := a.lastTouch[sid]
        if !seen || time.Since(last) >= sessionTouchThrottle {
                a.lastTouch[sid] = time.Now()
                a.touchMu.Unlock()
                _ = a.Store.touchSession(sid)
                /* سقف حافظهٔ throttle Map — پاک‌سازی دوره‌ای (مأموریت ۵) */
                if len(a.lastTouch) > 4096 {
                        a.touchMu.Lock()
                        for k, t := range a.lastTouch {
                                if time.Since(t) > time.Hour {
                                        delete(a.lastTouch, k)
                                }
                        }
                        a.touchMu.Unlock()
                }
        } else {
                a.touchMu.Unlock()
        }
        u, err := a.Store.loadSessionUser(uid)
        if err != nil {
                return nil, err
        }
        u.SessionID = sid
        return u, nil
}

func (a *App) revokeSession(r *http.Request) {
        if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
                _, _ = a.Store.db.Exec("UPDATE sessions SET revoked_at=? WHERE token_hash=?",
                        time.Now().UTC().Format(time.RFC3339), tokenHashOf(c.Value))
        }
}

func (a *App) revokeUserSessions(userID, exceptSessionID string) error {
        if exceptSessionID != "" {
                _, err := a.Store.db.Exec("UPDATE sessions SET revoked_at=? WHERE user_id=? AND id<>?",
                        time.Now().UTC().Format(time.RFC3339), userID, exceptSessionID)
                return err
        }
        _, err := a.Store.db.Exec("UPDATE sessions SET revoked_at=? WHERE user_id=?",
                time.Now().UTC().Format(time.RFC3339), userID)
        return err
}

/* ---------- Rate Limiting (بخش ۴.۵ + مأموریت ۵) ---------- */

type loginAttempt struct {
        Fails    int
        LockedTo time.Time
        LastFail time.Time
}

/*
loginLimiter — دو بعد مستقل:
  - byIP:     حمله از یک IP به هر حسابی (بروت‌فورس توزیع‌شده)
  - byAccount: حملهٔ چند IP به یک حساب مشخص (مأموریت ۵)

قفل حساب، مستقل از قفل IP است تا یک مهاجمِ پشت NAT نتواند همهٔ همکاران
را قفل کند و برعکس؛ هر دو سقف حافظه (maxLimiterKeys) و پاک‌سازی دوره‌ای
دارند تا مهاجم با IPهای بی‌شمار، Map را پر نکند.
*/
type loginLimiter struct {
        mu        sync.Mutex
        byIP      map[string]*loginAttempt
        byAccount map[string]*loginAttempt
}

func newLoginLimiter() *loginLimiter {
        return &loginLimiter{byIP: map[string]*loginAttempt{}, byAccount: map[string]*loginAttempt{}}
}

const (
        maxLoginFails      = 5  /* قفل حساب پس از ۵ شکست روی همان حساب */
        maxLoginFailsPerIP = 20 /* قفل IP بسیار شل‌تر تا قفل یک کاربر، همهٔ پشت NAT را قفل نکند (مأموریت ۵) */
        lockoutDuration    = 15 * time.Minute
        maxIncrDelayMS     = 3000
        maxLimiterKeys     = 10000 /* سقف حافظهٔ هر بُعد (مأموریت ۵) */
)

/* check: آیا این کلید قفل است؟ خروجی = مدت باقی‌ماندهٔ قفل */
func (l *loginLimiter) check(key string) time.Duration {
        l.mu.Lock()
        defer l.mu.Unlock()
        at, ok := l.byIP[key]
        if !ok {
                return 0
        }
        if time.Now().Before(at.LockedTo) {
                return time.Until(at.LockedTo)
        }
        /* پاک‌سازی دوره‌ای رکوردهای سرد */
        if time.Since(at.LastFail) > time.Hour {
                delete(l.byIP, key)
        }
        return 0
}

func (l *loginLimiter) checkAccount(key string) time.Duration {
        l.mu.Lock()
        defer l.mu.Unlock()
        at, ok := l.byAccount[key]
        if !ok {
                return 0
        }
        if time.Now().Before(at.LockedTo) {
                return time.Until(at.LockedTo)
        }
        if time.Since(at.LastFail) > time.Hour {
                delete(l.byAccount, key)
        }
        return 0
}

func failInto(m map[string]*loginAttempt, key string, cap, maxFails int) {
        if len(m) >= cap {
                /* سقف حافظه: سردترین رکوردها را بریز */
                now := time.Now()
                for k, v := range m {
                        if now.Sub(v.LastFail) > 10*time.Minute {
                                delete(m, k)
                        }
                }
                if len(m) >= cap {
                        return /* خیلی داغ؛ نرخ را همان‌جا نگه می‌داریم */
                }
        }
        at, ok := m[key]
        if !ok {
                at = &loginAttempt{}
                m[key] = at
        }
        at.Fails++
        at.LastFail = time.Now()
        if at.Fails >= maxFails {
                at.LockedTo = time.Now().Add(lockoutDuration)
                at.Fails = 0
        }
}

func (l *loginLimiter) fail(ip, account string) {
        l.mu.Lock()
        defer l.mu.Unlock()
        failInto(l.byIP, ip, maxLimiterKeys, maxLoginFailsPerIP)
        if account != "" {
                failInto(l.byAccount, strings.ToLower(account), maxLimiterKeys, maxLoginFails)
        }
}

func (l *loginLimiter) success(ip, account string) {
        l.mu.Lock()
        defer l.mu.Unlock()
        delete(l.byIP, ip)
        if account != "" {
                delete(l.byAccount, strings.ToLower(account))
        }
}

/* تأخیر افزایشی: تلاش ناموفق n → تأخیر n×300ms تا سقف ۳ ثانیه (قبل از پاسخ خطا) */
func failDelayMS(n int) int {
        d := n * 300
        if d > maxIncrDelayMS {
                d = maxIncrDelayMS
        }
        return d
}


/* ---------- هندلرهای ورود/خروج ---------- */

func (a *App) publicUserPayload(u *SessionUser) map[string]interface{} {
        perms := []string{}
        for _, p := range permissionCatalog {
                if u.Can(p.Key) {
                        perms = append(perms, p.Key)
                }
        }
        return map[string]interface{}{
                "id": u.ID, "username": u.Username, "displayName": u.DisplayName,
                "roleName": u.RoleName, "isSuperAdmin": u.IsSuperAdmin,
                "mustChangePassword": u.MustChangePass, "permissions": perms,
        }
}

func (a *App) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        ip, _ := clientMeta(r)
        if rem := a.loginLimiter.check(ip); rem > 0 {
                a.Store.audit("", "", "auth.login", "user", "", ip, "locked",
                        fmt.Sprintf("قفل موقت IP %s", rem.Round(time.Second)))
                writeErr(w, http.StatusTooManyRequests,
                        "تلاش‌های ناموفق زیاد بوده؛ چند دقیقه دیگر دوباره امتحان کنید.")
                return
        }
        body, err := readJSONBody(r, 4096)
        if err != nil {
                writeErr(w, 400, "درخواست نامعتبر")
                return
        }
        var p struct {
                Username string `json:"username"`
                Password string `json:"password"`
        }
        if json.Unmarshal(body, &p) != nil || p.Username == "" || p.Password == "" {
                writeErr(w, 400, "نام کاربری و رمز عبور لازم است")
                return
        }
        p.Username = strings.TrimSpace(p.Username)

        /* (مأموریت ۵) قفل حسابِ مستقل از IP: حملهٔ چند-IP به یک حساب */
        if rem := a.loginLimiter.checkAccount(p.Username); rem > 0 {
                a.Store.audit("", p.Username, "auth.login", "user", "", ip, "locked",
                        fmt.Sprintf("قفل موقت حساب %s", rem.Round(time.Second)))
                writeErr(w, http.StatusTooManyRequests,
                        "برای این حساب کاربری تلاش‌های ناموفق زیاد بوده؛ چند دقیقه دیگر دوباره امتحان کنید.")
                return
        }

        var (
                id, hash string
                active   bool
        )
        attempts := 0
        err = a.Store.db.QueryRow(
                `SELECT id, password_hash, is_active FROM users WHERE username=?`, p.Username,
        ).Scan(&id, &hash, &active)

        ok := false
        if err == nil {
                ok, _ = verifyPasswordArgon2id(p.Password, hash)
        } else {
                /* (مأموریت ۵) کاربر ناموجود هم همان هزینهٔ رمزنگاری را می‌کند تا
                   زمان پاسخ، وجود/نبود حساب را افشا نکند (Timing Enumeration) */
                _, _ = verifyPasswordArgon2id(p.Password, dummyArgon2Hash)
        }
        if err != nil || !ok || !active {
                /* پیام یکسان برای همهٔ حالت‌ها → جلوگیری از User Enumeration */
                a.loginLimiter.fail(ip, p.Username)
                attempts = a.loginLimiter.failsOf(ip)
                a.Store.audit("", p.Username, "auth.login", "user", idOrDash(id), ip, "failed", "")
                time.Sleep(time.Duration(failDelayMS(attempts)) * time.Millisecond)
                writeErr(w, http.StatusUnauthorized, "نام کاربری یا رمز عبور نادرست است.")
                return
        }
        a.loginLimiter.success(ip, p.Username)

        u, err := a.Store.loadSessionUser(id)
        if err != nil {
                writeErr(w, http.StatusForbidden, "حساب کاربری غیرفعال است.")
                return
        }
        if _, err := a.createSession(w, r, id); err != nil {
                a.Logf("ایجاد نشست: %v", err)
                writeErr(w, 500, "ایجاد نشست ناموفق")
                return
        }
        _, _ = a.Store.db.Exec("UPDATE users SET last_login_at=? WHERE id=?",
                time.Now().UTC().Format(time.RFC3339), id)
        a.Store.audit(u.ID, u.Username, "auth.login", "user", u.ID, ip, "ok", "")
        writeJSON(w, 200, map[string]interface{}{"user": a.publicUserPayload(u)})
}

func (a *App) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        ip, _ := clientMeta(r)
        if u, err := a.sessionUser(r); err == nil {
                a.Store.audit(u.ID, u.Username, "auth.logout", "user", u.ID, ip, "ok", "")
        }
        a.revokeSession(r)
        clearSessionCookie(w, a.Server.TLSEnabled())
        writeJSON(w, 200, map[string]interface{}{"ok": true})
}

/* (مأموریت ۵) پاک‌کردن Cookie با همان ویژگی‌های اولیهٔ Path/HttpOnly/Secure/SameSite */
func clearSessionCookie(w http.ResponseWriter, secure bool) {
        http.SetCookie(w, &http.Cookie{
                Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
                HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
        })
}

func (a *App) handleAuthMe(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        u, err := a.sessionUser(r)
        if err != nil {
                writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                return
        }
        writeJSON(w, 200, map[string]interface{}{"user": a.publicUserPayload(u)})
}

/* تغییر رمز عبور خود کاربر (بخش ۴.۱) */
func (a *App) handleAuthPassword(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        u, err := a.sessionUser(r)
        if err != nil {
                writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                return
        }
        body, _ := readJSONBody(r, 8192)
        var p struct {
                Current string `json:"current"`
                Next    string `json:"next"`
        }
        if json.Unmarshal(body, &p) != nil {
                writeErr(w, 400, "درخواست نامعتبر")
                return
        }
        if len(p.Next) < pwMinLen {
                writeErr(w, 400, fmt.Sprintf("رمز عبور باید حداقل %d کاراکتر باشد.", pwMinLen))
                return
        }
        var hash string
        if err := a.Store.db.QueryRow("SELECT password_hash FROM users WHERE id=?", u.ID).Scan(&hash); err != nil {
                writeErr(w, 500, "خطای دیتابیس")
                return
        }
        ok, _ := verifyPasswordArgon2id(p.Current, hash)
        if !ok {
                writeErr(w, http.StatusUnauthorized, "رمز عبور فعلی نادرست است.")
                return
        }
        newHash, err := hashPasswordArgon2id(p.Next)
        if err != nil {
                writeErr(w, 500, "خطا در پردازش رمز")
                return
        }
        ip, _ := clientMeta(r)
        if _, err := a.Store.db.Exec(
                "UPDATE users SET password_hash=?, must_change_password=0, updated_at=? WHERE id=?",
                newHash, time.Now().UTC().Format(time.RFC3339), u.ID); err != nil {
                writeErr(w, 500, "ذخیرهٔ رمز ناموفق")
                return
        }
        /* نشست‌های دیگر باطل؛ نشست جاری می‌ماند (بخش ۴.۴) */
        _ = a.revokeUserSessions(u.ID, u.SessionID)
        a.Store.audit(u.ID, u.Username, "auth.password_change", "user", u.ID, ip, "ok", "")
        writeJSON(w, 200, map[string]interface{}{"ok": true})
}

/* نشست‌های خود کاربر */
func (a *App) handleAuthSessions(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        u, err := a.sessionUser(r)
        if err != nil {
                writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                return
        }
        rows, err := a.Store.db.Query(`SELECT id, created_at, last_seen_at, expires_at, ip, user_agent
                FROM sessions WHERE user_id=? AND revoked_at IS NULL ORDER BY last_seen_at DESC`, u.ID)
        if err != nil {
                writeErr(w, 500, "خطای دیتابیس")
                return
        }
        defer rows.Close()
        list := []map[string]interface{}{}
        for rows.Next() {
                var id, created, last, expires, ip, ua string
                if rows.Scan(&id, &created, &last, &expires, &ip, &ua) == nil {
                        list = append(list, map[string]interface{}{
                                "id": id, "createdAt": created, "lastSeenAt": last, "expiresAt": expires,
                                "ip": ip, "userAgent": shortUA(ua), "current": id == u.SessionID,
                        })
                }
        }
        writeJSON(w, 200, map[string]interface{}{"sessions": list})
}

/* خروج از همهٔ نشست‌های خودم */
func (a *App) handleAuthLogoutAll(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
                http.Error(w, "method", http.StatusMethodNotAllowed)
                return
        }
        u, err := a.sessionUser(r)
        if err != nil {
                writeErr(w, http.StatusUnauthorized, "ورود لازم است")
                return
        }
        ip, _ := clientMeta(r)
        _ = a.revokeUserSessions(u.ID, "")
        a.Store.audit(u.ID, u.Username, "auth.logout_all", "user", u.ID, ip, "ok", "")
        clearSessionCookie(w, a.Server.TLSEnabled())
        writeJSON(w, 200, map[string]interface{}{"ok": true})
}

/* dummyArgon2Hash — هزینهٔ رمزنگاری یکسان برای کاربر ناموجود (مأموریت ۵) */
var dummyArgon2Hash = func() string {
        h, err := hashPasswordArgon2id("dummy-password-for-timing")
        if err != nil {
                return ""
        }
        return h
}()

/* ---------- ابزارها ---------- */

func expiredRFC3339(s string) bool {
        t, err := time.Parse(time.RFC3339, s)
        return err != nil || time.Now().UTC().After(t)
}

func idOrDash(s string) string {
        if s == "" {
                return "-"
        }
        return s
}

func shortUA(ua string) string {
        if len(ua) > 120 {
                return ua[:120] + "…"
        }
        return ua
}

func clientMeta(r *http.Request) (string, string) {
        ip := r.RemoteAddr
        if h, _, err := net.SplitHostPort(ip); err == nil {
                ip = h
        }
        /* پشت Reverse Proxy معتبر (بخش ۸.۳) — فقط از پروکسی‌های مورد اعتماد پذیرفته می‌شود */
        if f := r.Header.Get("X-Forwarded-For"); f != "" && r.TLS == nil {
                /* TLS در پروکسی خاتمه یافته؛ خود IP اتصال = پروکسی — فقط وقتی پروکسی شناخته‌شده است */
                if trustedProxy(r.RemoteAddr) {
                        if first := strings.TrimSpace(strings.Split(f, ",")[0]); first != "" {
                                ip = first
                        }
                }
        }
        return ip, r.UserAgent()
}

func trustedProxy(remote string) bool {
        /* فهرست پروکسی‌های مورد اعتماد از تنظیمات سرور — پیش‌فرض: هیچ */
        return len(serverTrustedProxies) > 0 && containsHost(serverTrustedProxies, remote)
}

var serverTrustedProxies []string /* از ServerConfig پر می‌شود */

func containsHost(list []string, remote string) bool {
        h, _, err := net.SplitHostPort(remote)
        if err != nil {
                h = remote
        }
        for _, item := range list {
                t, _, err2 := net.SplitHostPort(item)
                if err2 != nil {
                        t = item
                }
                if t == h {
                        return true
                }
        }
        return false
}

func readJSONBody(r *http.Request, limit int64) ([]byte, error) {
        var buf [4096]byte
        _ = buf
        return readBody(r, limit)
}

/* رشتهٔ nullable اسکن‌شونده (JOINهای تاریخ آخرین ورود) */
type sqlN string

func (n *sqlN) Scan(v interface{}) error {
        if v == nil {
                *n = ""
                return nil
        }
        s, ok := v.(string)
        if !ok {
                return fmt.Errorf("نوع غیرمنتظره در Scan")
        }
        *n = sqlN(s)
        return nil
}

func (n sqlN) s() string { return string(n) }

/* readRand: نقطهٔ تعویض تست برای رمزهای موقت */
var readRand = rand.Read
