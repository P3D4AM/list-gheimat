// elevop.go — ماشین حالت عملیات‌های نیازمند Elevation (مأموریت 2.1.0 فاز ۱)
//
// چرخهٔ کامل هر عملیات (نصب سرویس، شروع/توقف، قاعدهٔ فایروال و…):
//
//      pending → uac-requested → running → success
//                                  ├→ failed
//              └→ cancelled (پنجرهٔ UAC رد شد)
//              └→ timeout    (مهلت تمام شد)
//
// اصول:
//  ۱. هر عملیات یک شناسهٔ یکتا دارد (id)؛ نتیجهٔ کهنه هرگز به درخواست جدید
//     نسبت داده نمی‌شود (رفع نقص F1/F2 ممیزی خط پایه).
//  ۲. فرایند Elevated نتیجه را در فایل مستقل per-request
//     (<Data>/settings/elevops/<id>.result.json) می‌نویسد؛ رشتهٔ والد (موتور)
//     وضعیت را در <Data>/settings/elevops/<id>.json نگه می‌دارد. دو نوشتنِ
//     هم‌زمان روی یک فایل هرگز رخ نمی‌دهد (والد + helper فایل‌های جدا دارند).
//  ۳. همهٔ نوشتن‌ها اتمیک‌اند (tmp + rename) — خواننده هرگز JSON نیم‌کاره نمی‌بیند.
//  ۴. «موفق» فقط پس از راستی‌آزمایی واقعی (وجود قاعده با پورت درست /
//     وضعیت SCM) اعلام می‌شود — نه فقط exit code صفر (رفع F6).
//  ۵. این فایل کاملاً مستقل از سیستم‌عامل است تا روی لینوکس هم
//     واحد-تست شود؛ بخش ویندوزی (UAC/Wait) در svc_mgmt_windows.go است.
package main

import (
        "encoding/json"
        "fmt"
        "os"
        "path/filepath"
        "sort"
        "strings"
        "sync"
        "time"
)

/* ---------- حالت‌ها ---------- */

type elevOpState string

const (
        elevPending      elevOpState = "pending"       // درخواست ثبت شد؛ هنوز UAC نرفته
        elevUACRequested elevOpState = "uac-requested" // پنجرهٔ تأیید مدیر (UAC) نمایش داده می‌شود
        elevRunning      elevOpState = "running"       // فرایند Elevated در حال کار است
        elevSuccess      elevOpState = "success"       // انجام و راستی‌آزمایی شد
        elevFailed       elevOpState = "failed"        // خطا (با پیام)
        elevCancelled    elevOpState = "cancelled"    // کاربر پنجرهٔ UAC را رد کرد
        elevTimeout      elevOpState = "timeout"       // مهلت تمام شد بدون نتیجهٔ نهایی
)

func (s elevOpState) terminal() bool {
        switch s {
        case elevSuccess, elevFailed, elevCancelled, elevTimeout:
                return true
        }
        return false
}

/* legalElevTransition — گذارهای مجاز ماشین حالت (تست واحد دارد) */
func legalElevTransition(from, to elevOpState) bool {
        if from == to {
                return false /* هیچ خودگذاری معنا ندارد */
        }
        if from.terminal() {
                return false /* حالت نهایی تغییر نمی‌کند */
        }
        switch to {
        case elevUACRequested:
                return from == elevPending
        case elevRunning:
                return from == elevPending || from == elevUACRequested
        case elevFailed, elevCancelled:
                return from == elevPending || from == elevUACRequested || from == elevRunning
        case elevSuccess:
                return from == elevRunning /* موفق فقط پس از اجرا و راستی‌آزمایی */
        case elevTimeout:
                return from == elevPending || from == elevUACRequested || from == elevRunning
        }
        return false
}

/* ---------- رکورد عملیات ---------- */

type elevOpRecord struct {
        ID        string                 `json:"id"`
        Kind      string                 `json:"kind"` /* "service" | "firewall" */
        Action    string                 `json:"action"`
        State     elevOpState            `json:"state"`
        CreatedAt string                 `json:"createdAt"`
        UpdatedAt string                 `json:"updatedAt"`
        Deadline  int                    `json:"deadlineSec"`
        Error     string                 `json:"error,omitempty"`
        Detail    string                 `json:"detail,omitempty"`
        Verify    map[string]interface{} `json:"verify,omitempty"`
        Result    *elevOpResult          `json:"result,omitempty"`
}

/* elevOpResult — آنچه فرایند Elevated (یا اجرای مستقیم Elevated) می‌نویسد */
type elevOpResult struct {
        ID     string `json:"id"`
        OK     bool   `json:"ok"`
        Error  string `json:"error,omitempty"`
        Detail string `json:"detail,omitempty"`
        At     string `json:"at"`
}

/* elevOpsStore — نگه‌دارندهٔ درون‌برنامه‌ای + استمرار روی دیسک */
type elevOpsStore struct {
        mu      sync.Mutex
        dir     string /* <Data>/settings/elevops */
        ops     map[string]*elevOpRecord
        order   []string /* ترتیب ایجاد */
        history int      /* تعداد فایل‌های گذشته که نگه می‌داریم */
        loaded  bool
}

const elevOpsDirName = "elevops"

func newElevOpsStore(root string) *elevOpsStore {
        return &elevOpsStore{
                dir:     filepath.Join(root, "settings", elevOpsDirName),
                ops:     map[string]*elevOpRecord{},
                order:   []string{},
                history: 30,
        }
}

/* opPath / resultPath — فایل‌های مستقل والد و helper (اصل ۲) */
func (s *elevOpsStore) opPath(id string) string {
        return filepath.Join(s.dir, id+".json")
}

func (s *elevOpsStore) resultPath(id string) string {
        return filepath.Join(s.dir, id+".result.json")
}

/* Create — ثبت عملیات جدید با شناسهٔ یکتا */
func (s *elevOpsStore) Create(kind, action string, deadline time.Duration) *elevOpRecord {
        id := newID()
        now := time.Now().UTC().Format(time.RFC3339)
        rec := &elevOpRecord{
                ID: id, Kind: kind, Action: action, State: elevPending,
                CreatedAt: now, UpdatedAt: now, Deadline: int(deadline.Seconds()),
        }
        s.mu.Lock()
        defer s.mu.Unlock()
        _ = os.MkdirAll(s.dir, 0o755)
        s.ops[id] = rec
        s.order = append(s.order, id)
        s.persistLocked(rec)
        s.pruneLocked()
        return cloneElevOp(rec)
}

/* Transition — گذار اعتبارسنجی‌شده؛ پیام/جزئیات اختیاری.
   برگرداندن false یعنی گذار مجاز نبود (مثلاً از قبل نهایی شده). */
func (s *elevOpsStore) Transition(id string, to elevOpState, errMsg, detail string) bool {
        s.mu.Lock()
        defer s.mu.Unlock()
        rec, ok := s.ops[id]
        if !ok {
                return false
        }
        if !legalElevTransition(rec.State, to) {
                return false
        }
        rec.State = to
        rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
        if errMsg != "" {
                rec.Error = errMsg
        }
        if detail != "" {
                rec.Detail = detail
        }
        if to == elevSuccess {
                rec.Error = ""
        }
        s.persistLocked(rec)
        return true
}

/* AttachVerify — پیوست خروجی راستی‌آزمایی (وضعیت SCM/قاعدهٔ فایروال) */
func (s *elevOpsStore) AttachVerify(id string, verify map[string]interface{}, detail string) {
        s.mu.Lock()
        defer s.mu.Unlock()
        rec, ok := s.ops[id]
        if !ok || rec.State.terminal() {
                return
        }
        rec.Verify = verify
        if detail != "" {
                rec.Detail = detail
        }
        rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
        s.persistLocked(rec)
}

/* AttachResult — ادغام نتیجهٔ helper (فایل یا اجرای مستقیم) در رکورد والد.
   رکورد در حالت غیرنهایی باید باشد؛ helper هرگز رکورد والد را بازنویسی نمی‌کند. */
func (s *elevOpsStore) AttachResult(id string, res *elevOpResult) {
        if res == nil {
                return
        }
        s.mu.Lock()
        defer s.mu.Unlock()
        rec, ok := s.ops[id]
        if !ok {
                return
        }
        rec.Result = res
        rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
        s.persistLocked(rec)
}

/* Get — کپی از رکورد؛ اگر در حافظه نیست، از دیسک بار می‌شود (بازیابی والد) */
func (s *elevOpsStore) Get(id string) (*elevOpRecord, bool) {
        s.mu.Lock()
        defer s.mu.Unlock()
        s.loadLocked()
        rec, ok := s.ops[id]
        if !ok {
                return nil, false
        }
        return cloneElevOp(rec), true
}

/* Latest — آخرین رکورد (برای سازگاری GET بدون id) */
func (s *elevOpsStore) Latest() (*elevOpRecord, bool) {
        s.mu.Lock()
        defer s.mu.Unlock()
        s.loadLocked()
        if len(s.order) == 0 {
                return nil, false
        }
        rec, ok := s.ops[s.order[len(s.order)-1]]
        if !ok {
                return nil, false
        }
        return cloneElevOp(rec), true
}

/* ReadHelperResult — خواندن فایل نتیجهٔ helper (اگر نوشته باشد) */
func (s *elevOpsStore) ReadHelperResult(id string) *elevOpResult {
        b, err := readElevFileAtomic(s.resultPath(id))
        if err != nil {
                return nil
        }
        var res elevOpResult
        if json.Unmarshal(b, &res) != nil || res.ID != id {
                return nil
        }
        return &res
}

/* WriteHelperResult — نوشتن فایل نتیجه توسط فرایند helper (اتمیک) */
func (s *elevOpsStore) WriteHelperResult(root, id string, ok bool, errMsg, detail string) error {
        dir := filepath.Join(root, "settings", elevOpsDirName)
        if err := os.MkdirAll(dir, 0o755); err != nil {
                return err
        }
        res := elevOpResult{ID: id, OK: ok, At: time.Now().UTC().Format(time.RFC3339)}
        if errMsg != "" {
                res.Error = errMsg
        }
        if detail != "" {
                res.Detail = detail
        }
        return writeElevFileAtomic(filepath.Join(dir, id+".result.json"), res)
}

/* loadLocked — بارگذاری تنبل رکوردهای دیسک (پس از ری‌استارت والد) */
func (s *elevOpsStore) loadLocked() {
        if s.loaded {
                return
        }
        s.loaded = true
        entries, err := os.ReadDir(s.dir)
        if err != nil {
                return
        }
        type aged struct {
                rec  *elevOpRecord
                at   time.Time
                path string
        }
        var found []aged
        for _, e := range entries {
                name := e.Name()
                if !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".result.json") {
                        continue
                }
                b, err := os.ReadFile(filepath.Join(s.dir, name))
                if err != nil {
                        continue
                }
                var rec elevOpRecord
                if json.Unmarshal(b, &rec) != nil || rec.ID == "" {
                        continue
                }
                at, _ := time.Parse(time.RFC3339, rec.CreatedAt)
                found = append(found, aged{&rec, at, strings.TrimSuffix(name, ".json")})
        }
        sort.Slice(found, func(i, j int) bool { return found[i].at.Before(found[j].at) })
        for _, f := range found {
                if _, dup := s.ops[f.rec.ID]; !dup {
                        s.ops[f.rec.ID] = f.rec
                        s.order = append(s.order, f.rec.ID)
                }
                /* رکوردهای ناتمامِ بازمانده از ری‌استارت والد صادقانه timeout می‌شوند */
                if !f.rec.State.terminal() {
                        f.rec.State = elevTimeout
                        f.rec.Detail = strings.TrimSpace("والد در میانهٔ عملیات ری‌استارت شد؛ " + f.rec.Detail)
                        f.rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
                        s.persistLocked(f.rec)
                }
        }
}

/* persistLocked — نوشتن اتمیک رکورد والد (نیاز به mu) */
func (s *elevOpsStore) persistLocked(rec *elevOpRecord) {
        _ = writeElevFileAtomic(s.opPath(rec.ID), rec)
}

/* pruneLocked — نگه‌داشتن فقط history رکورد آخر روی دیسک (نیاز به mu) */
func (s *elevOpsStore) pruneLocked() {
        if len(s.order) <= s.history {
                return
        }
        for _, id := range s.order[:len(s.order)-s.history] {
                if rec, ok := s.ops[id]; ok && !rec.State.terminal() {
                        continue /* عملیات جاری هرگز حذف نمی‌شود */
                }
                _ = os.Remove(s.opPath(id))
                _ = os.Remove(s.resultPath(id))
                delete(s.ops, id)
        }
        s.order = append([]string{}, s.order[len(s.order)-s.history:]...)
}

func cloneElevOp(r *elevOpRecord) *elevOpRecord {
        if r == nil {
                return nil
        }
        cp := *r
        return &cp
}

/* ---------- نوشتن/خواندن اتمیک (بدون وابستگی به پلتفرم) ---------- */

func writeElevFileAtomic(path string, v interface{}) error {
        b, err := json.MarshalIndent(v, "", "  ")
        if err != nil {
                return err
        }
        tmp := path + ".tmp"
        if err := os.WriteFile(tmp, b, 0o600); err != nil {
                return err
        }
        return os.Rename(tmp, path)
}

func readElevFileAtomic(path string) ([]byte, error) {
        b, err := os.ReadFile(path)
        if err != nil {
                return nil, err
        }
        if len(b) == 0 {
                return nil, fmt.Errorf("empty")
        }
        return b, nil
}

/* validStartType — مقادیر مجاز نوع شروع سرویس ویندوز (auto|manual|disabled)
   (مشترک بین API و پرچم خط فرمان helper — مستقل از پلتفرم) */
func validStartType(s string) bool {
        return s == "auto" || s == "manual" || s == "disabled"
}

/* errText — متن خطا یا رشتهٔ خالی */
func errText(err error) string {
        if err == nil {
                return ""
        }
        return err.Error()
}

/* ---------- نگهبان مهلت (Watchdog) ---------- */

/* ElevWatchdog — اگر تا deadline عملیات نهایی نشد → timeout صادقانه */
type ElevWatchdog struct {
        store  *elevOpsStore
        mu     sync.Mutex
        timers map[string]*time.Timer
}

func newElevWatchdog(store *elevOpsStore) *ElevWatchdog {
        return &ElevWatchdog{store: store, timers: map[string]*time.Timer{}}
}

func (w *ElevWatchdog) Arm(id string, deadline time.Duration) {
        w.mu.Lock()
        defer w.mu.Unlock()
        if t, ok := w.timers[id]; ok {
                t.Stop()
        }
        w.timers[id] = time.AfterFunc(deadline, func() {
                w.store.Transition(id, elevTimeout, "مهلت عملیات تمام شد", "")
                w.mu.Lock()
                delete(w.timers, id)
                w.mu.Unlock()
        })
}

func (w *ElevWatchdog) Disarm(id string) {
        w.mu.Lock()
        defer w.mu.Unlock()
        if t, ok := w.timers[id]; ok {
                t.Stop()
                delete(w.timers, id)
        }
}

/* ---------- الحاق به App (مقداردهی تنبل) ---------- */

func (a *App) elevOpsEnsure() (*elevOpsStore, *ElevWatchdog) {
        a.elevInitMu.Lock()
        defer a.elevInitMu.Unlock()
        if a.elevStore == nil {
                a.elevStore = newElevOpsStore(a.Root)
                a.elevWatchdog = newElevWatchdog(a.elevStore)
        }
        return a.elevStore, a.elevWatchdog
}

/* finishElevHelperOp — پایان فرایند helper (مسیرهای B و C):
   ادغام نتیجهٔ helper + راستی‌آزمایی مستقل والد + گذار نهایی.
   «موفق» فقط با exit code صفر + نتیجهٔ helper + راستی‌آزمایی والد اعلام می‌شود. */
func (a *App) finishElevHelperOp(store *elevOpsStore, id string, code uint32, timedOut bool, verify func() error) {
        if timedOut {
                store.Transition(id, elevTimeout, "مهلت عملیات تمام شد", "")
                return
        }
        res := store.ReadHelperResult(id)
        store.AttachResult(id, res)
        if code != 0 {
                msg := fmt.Sprintf("فرایند Elevated با کد خروج %d پایان یافت", code)
                if res != nil && res.Error != "" {
                        msg = res.Error
                }
                store.Transition(id, elevFailed, msg, "")
                return
        }
        if res == nil {
                store.Transition(id, elevFailed, "فرایند Elevated تمام شد اما نتیجه‌ای ننوشت", "")
                return
        }
        if !res.OK {
                store.Transition(id, elevFailed, res.Error, "")
                return
        }
        if verify != nil {
                if err := verify(); err != nil {
                        store.Transition(id, elevFailed, "راستی‌آزمایی پس از عملیات: "+err.Error(), "")
                        return
                }
        }
        store.Transition(id, elevSuccess, "", res.Detail)
}
