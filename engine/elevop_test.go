// elevop_test.go — تست واحد ماشین حالت عملیات‌های Elevated (مأموریت 2.1.0 فاز ۱)
//
// این تست‌ها کاملاً مستقل از ویندوزند: منطق گذارها، استمرار روی دیسک،
// فایل نتیجهٔ helper، نگهبان مهلت و منطق پایان عملیات. مسیر UAC واقعی
// (ShellExecuteEx روی ویندوز تعاملی) در اینجا قابل تست نیست و در
// CI ویندوز (elevop_windows_test.go) از مسیر Elevated مستقیم آزموده می‌شود.
package main

import (
        "errors"
        "os"
        "path/filepath"
        "testing"
        "time"
)

func TestLegalElevTransitions(t *testing.T) {
        legal := [][2]elevOpState{
                {elevPending, elevUACRequested},
                {elevPending, elevRunning},      /* مسیر A/B: والد خودش Elevated است */
                {elevPending, elevFailed},       /* پلتفرم پشتیبانی نمی‌کند */
                {elevPending, elevTimeout},       /* deadlock/parent death */
                {elevUACRequested, elevRunning}, /* کاربر UAC را تأیید کرد */
                {elevUACRequested, elevCancelled},
                {elevUACRequested, elevFailed},
                {elevUACRequested, elevTimeout},
                {elevRunning, elevSuccess},
                {elevRunning, elevFailed},
                {elevRunning, elevTimeout},
        }
        for _, p := range legal {
                if !legalElevTransition(p[0], p[1]) {
                        t.Errorf("گذار %s → %s باید مجاز باشد", p[0], p[1])
                }
        }
        illegal := [][2]elevOpState{
                {elevPending, elevSuccess},      /* موفق بدون اجرا ممنوع */
                {elevUACRequested, elevSuccess},  /* موفق بدون اجرا ممنوع */
                {elevSuccess, elevFailed},       /* حالت نایی تغییر نمی‌کند */
                {elevFailed, elevRunning},
                {elevCancelled, elevRunning},
                {elevTimeout, elevSuccess},
                {elevRunning, elevUACRequested},/* برگشت به عقب ممنوع */
                {elevRunning, elevPending},
        }
        for _, p := range illegal {
                if legalElevTransition(p[0], p[1]) {
                        t.Errorf("گذار %s → %s نباید مجاز باشد", p[0], p[1])
                }
        }
}

func newTestElevStore(t *testing.T) (*elevOpsStore, string) {
        t.Helper()
        root := t.TempDir()
        return newElevOpsStore(root), root
}

func TestElevOpsStoreLifecycle(t *testing.T) {
        store, _ := newTestElevStore(t)
        rec := store.Create("firewall", "add", 150*time.Second)
        if rec.State != elevPending {
                t.Fatalf("حالت اولیه: %s", rec.State)
        }
        if rec.ID == "" {
                t.Fatal("شناسهٔ درخواست باید یکتا و غیرخالی باشد")
        }
        if !store.Transition(rec.ID, elevUACRequested, "", "") {
                t.Fatal("گذار pending → uac-requested باید موفق باشد")
        }
        if !store.Transition(rec.ID, elevRunning, "", "") {
                t.Fatal("گذار uac-requested → running باید موفق باشد")
        }
        if !store.Transition(rec.ID, elevSuccess, "", "قاعده ساخته شد") {
                t.Fatal("گذار running → success باید موفق باشد")
        }
        got, ok := store.Get(rec.ID)
        if !ok {
                t.Fatal("رکورد باید موجود باشد")
        }
        if got.State != elevSuccess || got.Detail != "قاعده ساخته شد" {
                t.Fatalf("وضعیت نهایی: %s / %q", got.State, got.Detail)
        }
        /* پس از success هیچ گذاری مجاز نیست */
        if store.Transition(rec.ID, elevFailed, "دیرهنگام", "") {
                t.Fatal("تغییر حالت نهایی ممنوع است")
        }
        /* فایل رکورد والد روی دیسک هست */
        if _, err := os.Stat(store.opPath(rec.ID)); err != nil {
                t.Fatalf("فایل رکورد نوشته نشد: %v", err)
        }
}

func TestElevOpsStoreSecondRequestIsolation(t *testing.T) {
        /* رفع نقص F1/F2: دو درخواست، دو شناسه؛ نتیجهٔ قدیمی به جدید نسبت داده نمی‌شود */
        store, _ := newTestElevStore(t)
        first := store.Create("service", "restart", 150*time.Second)
        second := store.Create("service", "start", 150*time.Second)
        if first.ID == second.ID {
                t.Fatal("شناسهٔ دو درخواست نباید برابر باشد")
        }
        store.Transition(first.ID, elevRunning, "", "")
        store.Transition(second.ID, elevRunning, "", "")
        got, _ := store.Get(first.ID)
        if got.State != elevRunning {
                t.Fatal("وضعیت اولین نباید با دومی قاطی شود")
        }
        lat, ok := store.Latest()
        if !ok || lat.ID != second.ID {
                t.Fatal("آخرین درخواست باید دومی باشد")
        }
}

func TestElevOpsStoreReloadAfterParentRestart(t *testing.T) {
        /* والد وسط عملیات ری‌استارت شود → بازخوانی از دیسک + timeout صادقانه */
        store, root := newTestElevStore(t)
        rec := store.Create("service", "install", 150*time.Second)
        store.Transition(rec.ID, elevUACRequested, "", "")
        store.Transition(rec.ID, elevRunning, "", "")

        reborn := newElevOpsStore(root)
        got, ok := reborn.Get(rec.ID)
        if !ok {
                t.Fatal("رکورد باید از دیسک بازخوانی شود")
        }
        if got.State != elevTimeout {
                t.Fatalf("عملیات ناتمام باید پس از ری‌استارت والد timeout شود؛ شد: %s", got.State)
        }
}

func TestElevHelperResultFileRoundTrip(t *testing.T) {
        store, root := newTestElevStore(t)
        rec := store.Create("firewall", "remove", 150*time.Second)
        if res := store.ReadHelperResult(rec.ID); res != nil {
                t.Fatal("پیش از نوشتن، نتیجه‌ای نباید باشد")
        }
        if err := store.WriteHelperResult(root, rec.ID, false, "netsh delete ناموفق", ""); err != nil {
                t.Fatalf("نوشتن نتیجهٔ helper: %v", err)
        }
        res := store.ReadHelperResult(rec.ID)
        if res == nil || res.ID != rec.ID || res.OK || res.Error != "netsh delete ناموفق" {
                t.Fatalf("نتیجهٔ helper نادرست: %+v", res)
        }
        /* شناسهٔ ناهماهنگ رد می‌شود (دقت در نسبت‌دهی نتیجه) */
        if err := store.WriteHelperResult(root, "another-id", true, "", ""); err != nil {
                t.Fatalf("نوشتن: %v", err)
        }
        if res := store.ReadHelperResult(rec.ID); res == nil || res.ID != rec.ID {
                t.Fatal("نتیجهٔ شناسهٔ دیگر نباید به این درخواست نسبت یابد")
        }
}

func TestElevWatchdogTimeout(t *testing.T) {
        store, _ := newTestElevStore(t)
        rec := store.Create("firewall", "add", 150*time.Second)
        wd := newElevWatchdog(store)
        wd.Arm(rec.ID, 120*time.Millisecond)
        time.Sleep(300 * time.Millisecond)
        got, _ := store.Get(rec.ID)
        if got.State != elevTimeout {
                t.Fatalf("نگهبان باید timeout کند؛ شد: %s", got.State)
        }
        /* Disarm جلوی timeout می‌گیرد */
        rec2 := store.Create("firewall", "remove", 150*time.Second)
        wd.Arm(rec2.ID, 120*time.Millisecond)
        wd.Disarm(rec2.ID)
        time.Sleep(250 * time.Millisecond)
        got2, _ := store.Get(rec2.ID)
        if got2.State == elevTimeout {
                t.Fatal("پس از Disarm نباید timeout رخ دهد")
        }
}

func TestFinishElevHelperOp(t *testing.T) {
        mk := func(t *testing.T) (*elevOpsStore, string, string) {
                store, root := newTestElevStore(t)
                rec := store.Create("service", "start", 150*time.Second)
                store.Transition(rec.ID, elevRunning, "", "")
                return store, root, rec.ID
        }
        a := &App{}
        /* مهلت تمام شده */
        store, _, id := mk(t)
        a.finishElevHelperOp(store, id, 0, true, nil)
        if r, _ := store.Get(id); r.State != elevTimeout {
                t.Fatalf("timedOut → timeout؛ شد: %s", r.State)
        }
        /* کد خروج غیرصفر با پیام helper */
        store, root, id := mk(t)
        store.WriteHelperResult(root, id, false, "SCM اجازه نداد", "")
        a.finishElevHelperOp(store, id, 7, false, nil)
        r, _ := store.Get(id)
        if r.State != elevFailed || r.Error != "SCM اجازه نداد" {
                t.Fatalf("کد ۷ → failed با پیام helper؛ شد: %s/%q", r.State, r.Error)
        }
        /* کد صفر اما بدون فایل نتیجه → صادقانه failed */
        store, _, id = mk(t)
        a.finishElevHelperOp(store, id, 0, false, nil)
        if r, _ := store.Get(id); r.State != elevFailed {
                t.Fatalf("بدون نتیجه → failed؛ شد: %s", r.State)
        }
        /* helper موفق ولی راستی‌آزمایی والد ناموفق → failed */
        store, root, id = mk(t)
        store.WriteHelperResult(root, id, true, "", "انجام شد")
        a.finishElevHelperOp(store, id, 0, false, func() error { return errors.New("قاعده یافت نشد") })
        r, _ = store.Get(id)
        if r.State != elevFailed {
                t.Fatalf("شکست راستی‌آزمایی → failed؛ شد: %s", r.State)
        }
        /* مسیر کامل سالم */
        store, root, id = mk(t)
        store.WriteHelperResult(root, id, true, "", "انجام شد")
        a.finishElevHelperOp(store, id, 0, false, func() error { return nil })
        r, _ = store.Get(id)
        if r.State != elevSuccess || r.Detail != "انجام شد" {
                t.Fatalf("مسیر سالم → success؛ شد: %s/%q", r.State, r.Detail)
        }
}

func newTempRoot(t *testing.T) string {
        t.Helper()
        d := filepath.Join(t.TempDir(), "data-root")
        if err := os.MkdirAll(d, 0o755); err != nil {
                t.Fatal(err)
        }
        return d
}
