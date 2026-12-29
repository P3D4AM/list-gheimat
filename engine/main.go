// VISTORA Local Engine (VISTORA — استودیوی محصول و کاتالوگ) — موتور محلی
//
// یک باینری مستقل که:
//   - رابط کاربری (HTML تک‌فایل، حالت engine) را روی 127.0.0.1 سرو می‌کند
//   - داده‌ها را در SQLite (Data/database/list-gheimat.db) نگه می‌دارد
//   - عکس‌ها/پیوست‌ها را به‌صورت فایل واقعی در پوشهٔ Data ذخیره می‌کند
//   - فقط روی Loopback گوش می‌دهد و هیچ درخواست خروجی انجام نمی‌دهد
//
// v1.5.0 (مأموریت بخش ۲ و ۴) — بازطراحی چرخهٔ حیات:
//
//      ❌ قدیم: نبض UI «قید بقای» موتور بود → مرورگر تب را در پس‌زمینه می‌بست/کند می‌کرد،
//         فاصلهٔ نبض از ۴۵ ثانیه می‌گذشت و موتور خودش را می‌بست؛ پورت بعدی هم تصادفی
//         بود و کاربر ناچار بود EXE را دوباره باز کند. (ریشهٔ اصلی «خاموشی بی‌کاری»)
//      ✅ جدید:
//         1) نبض فقط «پایش» است — موتور با بی‌کاری/پس‌زمینه‌شدن تب هرگز بسته نمی‌شود.
//         2) اجرای عادی = ناظر (Supervisor) + موتور؛ کرش موتور → راه‌اندازی مجدد خودکار
//            با backoff؛ مرگ ناظر → مرگ موتور (بدون فرایند یتیم: Pdeathsig / Job Object).
//         3) پورت پایدار (پیش‌فرض 47699) تا جایی که آزاد باشد → آدرس برنامه بین دو اجرا
//            ثابت می‌ماند و تب‌های باز خودکار وصل می‌شوند.
//         4) خروج کامل فقط با تصمیم صریح کاربر: منوی ترِی ویندوز یا پرچم «--exit».
//         5) همهٔ رویدادهای چرخهٔ حیات (اتصال/قطع UI، راه‌اندازی مجدد، جای‌به‌جایی پورت)
//            در logs/engine.log ثبت می‌شوند.
//
// فقط با جابه‌جایی کل پوشهٔ برنامه، همهٔ اطلاعات هم همراه آن منتقل می‌شود.
package main

import (
        "context"
        "crypto/rand"
        "encoding/hex"
        "encoding/json"
        "flag"
        "fmt"
        "log"
        "net"
        "net/http"
        "os"
        "os/exec"
        "os/signal"
        "path/filepath"
        "runtime"
        "strconv"
        "strings"
        "sync"
        "sync/atomic"
        "syscall"
        "time"
)

const (
        EngineVersion = "2.1.4"
        AppVersion    = "2.1.4"
        APIVersion    = 1
        LockName      = "engine.lock"
        // v1.5.0: پیش‌فرض «بدون خروج خودکار» — موتور تا خروج صریح کاربر روشن می‌ماند.
        // (پرچم --idle-timeout فقط برای تست معنا دارد: N>0 → خروج بعد از N ثانیه بی‌نبضی)
        DefaultIdleTimeout = 0 * time.Second
        // در صورت باز نشدن مرورگر (حالت --no-browser تست)، موتور حداکثر این مدت سرپا می‌ماند
        NoBrowserLifetime = 15 * time.Minute
        // v1.5.0: پورت پیشنهادی پایدار — اگر آزاد باشد آدرس برنامه ثابت می‌ماند؛
        // در صورت اشغال (توسط برنامهٔ دیگری) به پورت موقت عقب‌نشینی و در لاگ ثبت می‌شود.
        PreferredPort = 47699
        // پس از این مدت بی‌نبضی، وضعیت UI در health «قطع» گزارش و رخداد در لاگ ثبت می‌شود
        // (هیچ خروجی رخ نمی‌دهد — فقط پایش).
        UIGrace = 15 * time.Second
        // کد خروج «درخواست خاموشی از سمت کاربر» (ترِی یا --exit)؛
        // ناظر با دیدن آن بدون راه‌اندازی مجدد، خودش هم تمام می‌شود.
        ExitCodeRequested = 86
        // نام برنامه در کلید Run (اجرای خودکار با ورود به ویندوز)
        AutostartName = "VISTORA"
        // نام قدیمی v1.x — فقط برای پاک‌سازی سازگار (کلید Run و سرویس قدیمی)
        LegacyName = "ListGheimat"
)

// (مأموریت GUI) آیا این اجرا با ورود به ویندوز (کلید Run) شروع شده است؟
// در آن حالت مرورگر خودکار باز نمی‌شود تا ورود کاربر به دسکتاپ تمام شود.
var autostartBootFlag = false

// (مأموریت GUI) فرزند بازاجرای سرور: صبر بر آزادشدن قفل Data والد به‌جای شکست فوری
var restartChildMode = false

// App نگه‌دارندهٔ اشیای به‌اشتراک‌گذاشته‌شدهٔ هندلرهاست.
type App struct {
        Store   *Store
        Root    string // ریشهٔ Data (مطلق)
        Port    int
        LogFile *os.File
        logg    *log.Logger

        ServerMode    bool          /* حالت Server / Client (بخش ۳) */
        Server        *ServerConfig /* پیکربندی سرور — فقط در ServerMode */
        ServerGUI     bool          /* (مأموریت GUI) حالت سرور همراه ترِی/مرورگر */
        noBrowserFlag bool          /* --no-browser پاس‌شده به این نمونه */

        /* (مأموریت GUI ۲.۱) پیکربندی «زمان راه‌اندازی» که Listener با آن بسته شد —
           برای تشخیص صادقانهٔ «تنظیم ذخیره شده اما هنوز اعمال نشده» (restartNeeded) */
        boundEnabled bool
        boundListen  string
        boundPort    int
        boundTLSCert string
        boundTLSKey  string
        loginLimiter *loginLimiter /* محدودسازی تلاش ورود (بخش ۴.۵) */

        beatMu      sync.Mutex
        lastBeat    time.Time
        beatStarted bool
        uiLost      bool // رخداد قطع/برگشت UI فقط یک‌بار بین دو گذار ثبت شود
        startedAt   time.Time

        token    string // توکن درخواست خاموشی (فایل قفل) — فقط فرایندهای محلی معتبر
        restarts int    // شمار راه‌اندازی‌های مجدد ناظر (سلامت در health)

        /* (مأموریت 2.1.0 فاز ۱) ماشین حالت عملیات‌های Elevated */
        elevInitMu   sync.Mutex
        elevStore    *elevOpsStore
        elevWatchdog *ElevWatchdog

        /* (مأموریت 2.1.0 فاز ۴) زمان‌بند WhatsApp */
        waSchedMu      sync.Mutex
        waSchedStarted bool

        stateRevMu sync.Mutex
        stateRev   int64 // نسخهٔ فعلی State (کنترل هم‌زمانی — بخش ۷.۲)

        /* (مأموریت 2.1.3 §۵) سریال‌سازی ذخیرهٔ لایهٔ اشتراکی تنظیمات تم —
           کنترل هم‌زمانی لایه‌ای بر پایهٔ Version انجام می‌شود؛ این قفل فقط
           ترتیب Check→Save اتمیک می‌ماند (هم‌ارز stateSaveMu). */
        themeMu sync.Mutex

        /* (مأموریت ۵) throttle به‌روزرسانی last_seen نشست‌ها — حداکثر یک‌بار در دقیقه */
        touchMu   sync.Mutex
        lastTouch map[string]time.Time

        // سریال‌سازی «بررسی Revision ← ذخیره ← افزایش» تا دو ذخیرهٔ هم‌زمان
        // با یک نسخه نتوانند هر دو موفق شوند (Lost Update — بخش ۷.۲)
        stateSaveMu sync.Mutex

        shutdown        chan struct{}
        shutdownReqFlag int32     // 1 = درخواست خاموشی صریح (API/ترِی) → کد خروج ExitCodeRequested
        exitOnce        sync.Once // (مأموریت ۸.۱) بستن امن shutdown فقط یک‌بار

        /* (2.1.4 §۱.۴) عملیات تغییر حالت Local↔Server فقط یک‌بار در هر عمر فرایند
           پذیرفته می‌شود؛ درخواست تکراری → 409 (بدون spawn دوم) */
        modeSwitchRequested int32

        /* (مأموریت ۷.۵) Maintenance Lock: بازیابی پشتیبان قفل انحصاری می‌گیرد؛
           درخواست‌های تغییردهندهٔ دیگر قفل خواندنی با timeout — در زمان
           بازیابی پاسخ 503 روشن می‌گیرند. */
        maintMu sync.RWMutex
}

/* ثبت نبض — از چند goroutine فراخوانی می‌شود (هندلر HTTP) */
func (a *App) beat() {
        a.beatMu.Lock()
        wasLost := a.uiLost
        a.lastBeat = time.Now()
        a.beatStarted = true
        a.uiLost = false
        a.beatMu.Unlock()
        if wasLost {
                a.Logf("ارتباط UI برگشت")
        }
}

/* وضعیت نبض — خواندن امن */
func (a *App) beatStatus() (time.Time, bool) {
        a.beatMu.Lock()
        defer a.beatMu.Unlock()
        return a.lastBeat, a.beatStarted
}

/* وضعیت اتصال UI برای health */
func (a *App) uiConnected() bool {
        last, started := a.beatStatus()
        return started && time.Since(last) < UIGrace
}

func (a *App) shutdownRequested() bool { return atomic.LoadInt32(&a.shutdownReqFlag) == 1 }
func (a *App) markShutdownRequested()  { atomic.StoreInt32(&a.shutdownReqFlag, 1) }

/*
tryMaintenanceRLock — (مأموریت ۷.۵) قفل خواندنیِ Maintenance با timeout.

در حالت بازیابی (نوشتن قفل انحصاری در handleRestore) درخواست‌های تغییردهنده
به‌جای قفل‌شدن بی‌پایان، پاسخ 503 روشن می‌گیرند.
*/
func (a *App) tryMaintenanceRLock(w http.ResponseWriter) (func(), bool) {
        done := make(chan struct{})
        go func() {
                a.maintMu.RLock()
                close(done)
        }()
        select {
        case <-done:
                return func() { a.maintMu.RUnlock() }, true
        case <-time.After(3 * time.Second):
                /* اگر گوروتین دیر به قفل رسید، بلافاصله آزاد می‌کند */
                go func() {
                        <-done
                        a.maintMu.RUnlock()
                }()
                writeErr(w, http.StatusServiceUnavailable,
                        "بازیابی پشتیبان در جریان است؛ چند لحظه دیگر دوباره تلاش کنید.")
                return nil, false
        }
}

/* رخداد قطع UI — فقط گزارش؛ موتور روشن می‌ماند (بخش ۲) */
func (a *App) noteUILost() {
        a.beatMu.Lock()
        a.uiLost = true
        a.beatMu.Unlock()
        a.Logf("نبض UI بیش از %s قطع است — موتور روشن می‌ماند (خروج فقط با «خروج کامل»)", UIGrace)
}

func (a *App) uiLostFlag() bool {
        a.beatMu.Lock()
        defer a.beatMu.Unlock()
        return a.uiLost
}

func (a *App) Logf(format string, args ...interface{}) {
        a.logg.Printf(format, args...)
}

func main() {
        attachParentConsole() /* ویندوز: اگر از cmd اجرا شده، خروجی متن قابل دیدن باشد */
        var (
                portFlag      = flag.Int("port", 0, "پورت شنود (۰ = پورت پایدار پیشنهادی، در صورت اشغال: خودکار)")
                dataFlag      = flag.String("data", "", "پوشهٔ Data (پیش‌فرض: کنار فایل اجرایی)")
                noBrowser     = flag.Bool("no-browser", false, "مرورگر را خودکار باز نکن (تست)")
                idleFlag      = flag.Int("idle-timeout", 0, "خروج بعد از N ثانیه بی‌نبضی؛ 0/منفی = بدون خروج خودکار (پیش‌فرض). پرچم قدیمی؛ فقط برای تست")
                serveFlg      = flag.Bool("serve", false, "اجرای خودِ موتور (فرایند فرزند ناظر — معمولاً خودکار)")
                exitFlg       = flag.Bool("exit", false, "خاموشی تمیز موتورِ در حال اجرا (منوی ترِی هم همین کار را می‌کند)")
                autostarted   = flag.Bool("autostarted", false, "شروع با ورود به ویندوز: مرورگر باز نشود تا کاربر خودش میان‌بر را بزند")
                restartsFlg   = flag.Int("restarts", 0, "درونی: شمار راه‌اندازی‌های مجدد (ناظر پاس می‌دهد)")
                showVer       = flag.Bool("version", false, "نمایش نسخه و خروج")
                restoreFlg    = flag.String("restore", "", "بازیابی فایل ZIP به پوشهٔ Data و خروج (بدون UI)")
                importFlg     = flag.String("import-data", "", "کپی پوشهٔ Data از نسخهٔ Portable به Data خالی همین برنامه (نصب‌شده) و خروج")
                purgeFlg      = flag.Bool("purge-data", false, "همراه --exit: حذف کامل پوشهٔ Data پس از خاموشی (خطرناک — همراه با هشدار در لاگ)")
                yesFlg        = flag.Bool("yes", false, "تأیید صریح برای عمل‌های مخرب (مثل --purge-data)")
                verifyFlg     = flag.Bool("verify-data", false, "صحت‌سنجی دیتابیس Data با PRAGMA integrity_check و خروج (بدون UI)")
                serverFlg     = flag.Bool("server", false, "اجرای سرور چندکاربره: Headless، بدون ترِی/مرورگر، با ورود اجباری")
                serverGuiFlg  = flag.Bool("server-gui", false, "اجرای سرور همراه با ترِی و بازکردن مرورگر (مسیر اصلی کاربر — مأموریت GUI)")
                setupFlg      = flag.Bool("setup-server", false, "تولید توکن یک‌بارمصرف ساخت اولین مدیر کل (فقط تا وقتی مدیر کلی وجود ندارد)")
                servePortFlg  = flag.Int("server-port", 0, "بازنویسی پورت سرور (درونی/تست)")
                serviceOpFlg  = flag.String("service-op", "", "درونی/Elevated: عملیات سرویس ویندوز (install|remove|start|stop|restart|repair|set-startup|stop-setup|start-setup — دو فعل آخر مخصوص Helper نصاب)")
                fwOpFlg       = flag.String("firewall-op", "", "درونی/Elevated: عملیات قاعدهٔ فایروال ویندوز (add|remove)")
                opIDFlg       = flag.String("op-id", "", "درونی/Elevated: شناسهٔ درخواست برای نوشتن فایل نتیجه (settings/elevops/<id>.result.json)")
                svcStartFlg   = flag.String("start-type", "", "درونی/Elevated: نوع شروع سرویس برای --service-op set-startup (auto|manual|disabled)")
                fwPortFlg     = flag.Int("fw-port", 0, "درونی/Elevated: پورت سرور برای قاعدهٔ فایروال (صفر = از پیکربندی دیسک)")
                fwCidrsFlg    = flag.String("fw-cidrs", "", "درونی/Elevated: CIDRهای مجاز برای قاعدهٔ فایروال (جدا با کاما)")
                waitParentFlg = flag.Int("wait-parent", 0, "درونی: پیش از اجرا، پایان فرایند والد (بازاجرای سرور) را صبر کن")
        )
        flag.Parse()
        autostartBootFlag = *autostarted

        if *showVer {
                fmt.Printf("VISTORA Engine %s (app %s, api %d, go %s)\n", EngineVersion, AppVersion, APIVersion, runtime.Version())
                return
        }

        // ریشهٔ Data: کنار فایل اجرایی (قابل‌حمل — مستقل از cwd و پروفایل کاربر)
        root, err := resolveDataRoot(*dataFlag)
        if err != nil {
                fatalStartup(err)
        }
        if err := ensureDataDirs(root); err != nil {
                fatalStartup(fmt.Errorf("ساخت پوشه‌های Data ناموفق: %w\n(پوشهٔ برنامه باید قابل‌نوشتن باشد؛ از Program Files استفاده نکنید)", err))
        }

        app := &App{Root: root, shutdown: make(chan struct{}), startedAt: time.Now(), restarts: *restartsFlg,
                noBrowserFlag: *noBrowser}
        if err := app.setupLog(); err != nil {
                fatalStartup(err)
        }
        app.Logf("== VISTORA Engine %s | data=%s | pid=%d", EngineVersion, root, os.Getpid())

        /* سازگاری نصب قدیم: کلید Run قدیمی ListGheimat اگر به EXE حذف‌شده اشاره کند */
        autostartLegacyCleanup()

        /* (مأموریت GUI ۲.۲) عملیات Elevated فایروال — پیش از هر حالت اجرا.
           (2.1.0) پورت/CIDR صریح از سرور زنده پاس می‌شود؛ فقط در نبودش از
           پیکربندی دیسک (سازگاری فراخوانی دستی از خط فرمان) استفاده می‌شود. */
        if *fwOpFlg != "" {
                port := *fwPortFlg
                var cidrs []string
                if c := strings.TrimSpace(*fwCidrsFlg); c != "" {
                        for _, part := range strings.Split(c, ",") {
                                if p := strings.TrimSpace(part); p != "" {
                                        cidrs = append(cidrs, p)
                                }
                        }
                }
                if port <= 0 {
                        cfg, err := loadServerConfig(root)
                        if err != nil {
                                fmt.Fprintln(os.Stderr, "خواندن تنظیمات سرور ناموفق:", err)
                                os.Exit(3)
                        }
                        port = cfg.Port
                        if len(cidrs) == 0 {
                                cidrs = cfg.parseAllowedCIDRStrings()
                        }
                }
                err := performFirewallOp(*fwOpFlg, port, cidrs)
                if *opIDFlg != "" {
                        detail := fmt.Sprintf("%s port=%d", *fwOpFlg, port)
                        _ = newElevOpsStore(root).WriteHelperResult(root, *opIDFlg, err == nil, errText(err), detail)
                } else {
                        writeServiceOpResult(root, "firewall-"+*fwOpFlg, err)
                }
                if err != nil {
                        fmt.Fprintln(os.Stderr, "عملیات فایروال ناموفق:", err)
                        os.Exit(1)
                }
                fmt.Println("عملیات فایروال انجام شد:", *fwOpFlg)
                return
        }

        /* (مأموریت GUI ۲.۳) بازاجرای سرور: فرزند نشانهٔ «صبر بر قفل» می‌گیرد؛
           در runServerCore به‌جای شکستِ فوری روی قفل Data، تا آزادشدنش صبر می‌کند.
           (انتظار بر PID به‌سبب بازیافت PID ناپایدار است — قفل flock مرجع واقعی است) */
        if *waitParentFlg > 0 {
                restartChildMode = true
        }

        /* (مأموریت GUI ۲.۳) عملیات Elevated سرویس ویندوز از UI — نتیجه
           با شناسهٔ درخواست (2.1.0) در فایل مستقل per-request نوشته می‌شود */
        if *serviceOpFlg != "" {
                if *serviceOpFlg == "set-startup" && !validStartType(*svcStartFlg) {
                        fmt.Fprintln(os.Stderr, "برای set-startup مقدار --start-type لازم است (auto|manual|disabled)")
                        os.Exit(2)
                }
                err := performServiceOp(*serviceOpFlg, *svcStartFlg, root)
                if *opIDFlg != "" {
                        _ = newElevOpsStore(root).WriteHelperResult(root, *opIDFlg, err == nil, errText(err), *serviceOpFlg)
                } else {
                        writeServiceOpResult(root, *serviceOpFlg, err)
                }
                if err != nil {
                        fmt.Fprintln(os.Stderr, "عملیات سرویس ناموفق:", err)
                        os.Exit(1)
                }
                fmt.Println("عملیات سرویس انجام شد:", *serviceOpFlg)
                return
        }

        /* حالت تولید توکن راه‌اندازی سرور (بخش ۴.۲) */
        if *setupFlg {
                os.Exit(cliSetupServer(root, app.logg))
        }

        /* حالت اجرای سرور چندکاربره (بخش ۳ مأموریت) — GUI (ترِی+مرورگر) یا Headless */
        if *serverGuiFlg || *serverFlg {
                /* (2.1.2 PHASE 2) دروازهٔ ارتقا: سرویس/سرور عادی در میانهٔ ارتقا
                   شروع نمی‌شود (قفل ارتقا؛ یک‌بار‌اجراها این‌جا نمی‌رسند) */
                gateUpgradeInProgress(app)
                app.ServerGUI = *serverGuiFlg
                os.Exit(runServer(app, root, *servePortFlg))
        }

        /* حالت صحت‌سنجی (نصاب قبل از تعویض فایل‌ها/پس از مهاجرت مسیر صدا می‌زند) */
        if *verifyFlg {
                ok, detail := verifyDataIntegrity(root, app.logg)
                if !ok {
                        fmt.Fprintln(os.Stderr, "VERIFY-FAIL", detail)
                        os.Exit(1)
                }
                fmt.Println("VERIFY-OK", root)
                return
        }

        /* حالت بازیابی خط فرمان (دادهٔ خراب → بدون UI بازیابی کنید) */
        if *restoreFlg != "" {
                res, rerr := CLIRestore(root, *restoreFlg, app.logg)
                resultPath := filepath.Join(root, "RESTORE-RESULT.txt")
                if rerr != nil {
                        _ = os.WriteFile(resultPath, []byte("VISTORA Engine "+EngineVersion+"\n\nبازیابی ناموفق:\n"+rerr.Error()+"\n"), 0o644)
                        fmt.Fprintln(os.Stderr, "بازیابی ناموفق:", rerr)
                        fmt.Fprintln(os.Stderr, "(نتیجه در فایل RESTORE-RESULT.txt هم نوشته شد)")
                        os.Exit(1)
                }
                _ = os.WriteFile(resultPath, []byte(fmt.Sprintf(
                        "VISTORA Engine %s\n\nبازیابی موفق.\nمحصولات: %d — دسته‌ها: %d — فایل‌های عکس: %d\nپشتیبان پیش از بازیابی: %s\n",
                        EngineVersion, res.Products, res.Categories, res.Files, res.PreRestore)), 0o644)
                fmt.Println("بازیابی موفق:", res)
                return
        }

        /* وارد‌کردن دادهٔ نسخهٔ Portable به نسخهٔ نصب‌شده (بخش ۳ مأموریت) */
        if *importFlg != "" {
                if err := importDataFolder(root, *importFlg, app.logg); err != nil {
                        fmt.Fprintln(os.Stderr, "وارد‌کردن داده ناموفق:", err)
                        os.Exit(1)
                }
                return
        }

        /* خروج صریح کاربر: موتورِ در حال اجرا را تمیز خاموش کن (بخش ۴) */
        if *exitFlg {
                requestEngineExit(root, app.logg)
                if *purgeFlg {
                        if !*yesFlg {
                                fmt.Fprintln(os.Stderr, "حذف کامل داده‌ها نیازمند تأیید است: --exit --purge-data --yes")
                                os.Exit(1)
                        }
                        /* ویندوز: فایلِ باز توسط خود این فرایند (engine.log) حذف نمی‌شود —
                           اول ثبت می‌کنیم، بعد لاگ می‌بندیم و Data پاک می‌شود (کشف E2E ویندوز واقعی) */
                        app.Logf("حذف کامل پوشهٔ Data (درخواست صریح کاربر): %s", root)
                        if app.LogFile != nil {
                                _ = app.LogFile.Close()
                                app.LogFile = nil
                        }
                        if err := os.RemoveAll(root); err != nil {
                                fmt.Fprintln(os.Stderr, "حذف Data ناموفق:", err)
                                os.Exit(1)
                        }
                        fmt.Println("پوشهٔ Data کامل حذف شد.")
                }
                return
        }

        /* انتخاب مسیر: موتور مستقیم (فرزند ناظر) یا خودِ ناظر (اجرای عادی) */
        gateUpgradeInProgress(app) /* (2.1.2 PHASE 2) قفل ارتقا — شروع عادی موتور */
        if *serveFlg {
                os.Exit(runEngine(app, root, *portFlag, *noBrowser, *autostarted, *idleFlag))
        }
        os.Exit(runSupervisor(app, root, supervisorFlags{
                Port:        *portFlag,
                NoBrowser:   *noBrowser,
                Autostarted: *autostarted,
                IdleTimeout: *idleFlag,
                /* (2.1.4) بازاجرای سرور→Local: ناظرِ جدید باید اول مرگ موتورِ والد
                   (سرورِ در حال خاموشی) را صبر کند — بدون این، reuseRunningEngine همان
                   سرورِ زنده را «در اختیار» می‌گیرد و هیچ موتور Local بالا نمی‌آید. */
                WaitParent: *waitParentFlg,
        }))
}

/* ---------- اجرای موتور (فرایند فرزند) ---------- */

func runEngine(app *App, root string, portFlag int, noBrowser, autostarted bool, idleFlag int) int {
        /* هماهنگی چندنمونه: اگر موتور زنده‌ای روی همین Data در حال کار است، خارج شو.
           (ناظر همین را قبل از ساخت فرزند چک می‌کند — این لایهٔ دوم است.) */
        if url, ok := reuseRunningEngine(root, app.logg); ok {
                fmt.Println("READY reuse " + url)
                return 0
        }

        /* قفل موازی‌سازی: فقط یک موتور روی هر Data (دفاع در برابر دو ناظر هم‌زمان).
           flock با مرگ فرایند آزاد می‌شود — یتیم/کهنه نمی‌ماند. */
        guard, err := acquireDataGuard(root)
        if err != nil {
                writeStartupError(root, "یک نمونهٔ دیگر از موتور روی همین پوشهٔ Data فعال است.\n"+
                        "اگر فکر می‌کنید خطاست، چند ثانیه بعد دوباره امتحان کنید.")
                fmt.Fprintln(os.Stderr, "قفل Data گرفته نشد:", err)
                return 3
        }
        defer releaseDataGuard(guard)

        // دیتابیس
        store, err := openStore(root, app.logg)
        if err != nil {
                /* خرابی دیتابیس: هرگز بازنویسی بی‌سروصدا نمی‌کنیم */
                app.Logf("خطای دیتابیس: %v", err)
                writeStartupError(root, "پایگاه دادهٔ SQLite قابل بازکردن نیست (خرابی یا عدم دسترسی).\n"+
                        "داده‌های شما حذف نشده‌اند. بازیابی از پشتیبان:\n"+
                        "  VISTORA.exe --restore <فایل-پشتیبان.zip>\n"+
                        "جزئیات: "+err.Error())
                fmt.Fprintln(os.Stderr, "پایگاه داده باز نمی‌شود؛ فایل STARTUP-ERROR.txt را ببینید.")
                return 2
        }
        app.Store = store

        /* درگاه شبکه — فقط Loopback.
           پورت پایدار (بخش ۲): اول پورت پیشنهادی (preferences.json یا 47699)؛
           اگر مشغول بود (برنامهٔ دیگر)، پورت موقت + ثبت در لاگ. */
        ln, stable, err := listenStable(portFlag, root, app.logg)
        if err != nil {
                store.Close()
                fatalStartup(fmt.Errorf("گرفتن پورت ناموفق: %w", err))
                return 3
        }
        app.Port = ln.Addr().(*net.TCPAddr).Port
        app.token = newToken()

        /* قفل/نشانی: نشانی موتور زنده برای همهٔ فرایندهای محلی (خاموشی/بازکردن دوباره) */
        lock := LockInfo{
                Port:          app.Port,
                PID:           os.Getpid(),
                Started:       time.Now().Format(time.RFC3339),
                Token:         app.token,
                SupervisorPID: supervisorPIDFromEnv(),
        }
        if err := writeLock(root, lock); err != nil {
                store.Close()
                fatalStartup(fmt.Errorf("نوشتن قفل ناموفق: %w", err))
                return 3
        }

        srv := &http.Server{Handler: app.buildHandler()}

        go func() {
                if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
                        app.Logf("خطای سرور: %v", err)
                        app.requestExit()
                }
        }()

        url := fmt.Sprintf("http://127.0.0.1:%d/", app.Port)
        if stable {
                app.Logf("سرور آماده روی %s (پورت پایدار)", url)
        } else {
                app.Logf("سرور آماده روی %s (پورت موقت — پورت پیشنهادی مشغول بود)", url)
        }
        fmt.Printf("READY {\"port\":%d}\n", app.Port) // قابل‌خواندن برای تست‌ها و ناظر

        if !noBrowser && !autostarted {
                openBrowser(url, app.logg)
        }

        /* حالت تست (--no-browser بدون نبض): بعد از مهلت طولانی خودکار بسته شو.
           حالت --autostarted (شروع با ویندوز): مرورگر باز نمی‌شود اما موتور روشن می‌ماند
           تا کاربر روی میان‌بر کلیک کند. */
        if noBrowser {
                go func() {
                        time.Sleep(NoBrowserLifetime)
                        select {
                        case <-app.shutdown:
                        default:
                                app.Logf("خروج خودکار (حالت بدون مرورگر و بدون نبض — فقط حالت تست)")
                                app.requestExit()
                        }
                }()
        }

        // خروج تمیز: سیگنال، درخواست خاموشی یا (فقط با پرچم تست) بی‌نبضی
        sigCh := make(chan os.Signal, 1)
        signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
        idleTimeout := DefaultIdleTimeout
        if idleFlag > 0 {
                idleTimeout = time.Duration(idleFlag) * time.Second
        }

        tick := time.NewTicker(2 * time.Second)
        defer tick.Stop()
        for {
                select {
                case <-sigCh:
                        app.Logf("سیگنال خروج دریافت شد")
                        return app.gracefulExit(srv, store, root, 0)
                case <-app.shutdown:
                        if app.shutdownRequested() {
                                app.Logf("خاموشی درخواست‌شده (ترِی/--exit) — خروج تمیز")
                                return app.gracefulExit(srv, store, root, ExitCodeRequested)
                        }
                        app.Logf("خطای سرور — خروج")
                        return app.gracefulExit(srv, store, root, 1)
                case <-tick.C:
                        lastBeat, started := app.beatStatus()
                        if idleTimeout > 0 && started && time.Since(lastBeat) > idleTimeout {
                                app.Logf("نبض UI قطع شد --idle-timeout=%s — خروج تمیز (حالت تست)", idleTimeout)
                                return app.gracefulExit(srv, store, root, 0)
                        }
                        if started && time.Since(lastBeat) > UIGrace && !app.uiLostFlag() {
                                app.noteUILost()
                        }
                }
        }
}

/* خاموشی تمیز: همهٔ منابع آزاد و قفل برداشته می‌شود (بخش ۲ — «بستن = خاموشی درست») */
func (a *App) gracefulExit(srv *http.Server, store *Store, root string, code int) int {
        ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
        defer cancel()
        _ = srv.Shutdown(ctx)
        store.Close()
        _ = os.Remove(filepath.Join(root, LockName))
        a.Logf("موتور بسته شد (کد %d).", code)
        return code
}

/* ---------- شنود با پورت پایدار ---------- */

func listenStable(portFlag int, root string, lg *log.Logger) (net.Listener, bool, error) {
        if portFlag > 0 {
                ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(portFlag))
                return ln, false, err
        }
        pref := preferredPortFromPrefs(root)
        ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(pref))
        if err == nil {
                return ln, true, nil
        }
        if lg != nil {
                lg.Printf("پورت پایدار %d مشغول است (%v) — عقب‌نشینی به پورت موقت", pref, err)
        }
        ln, err = net.Listen("tcp", "127.0.0.1:0")
        return ln, false, err
}

/* preferences.json: preferredPort قابل ویرایش توسط کاربر است */
func preferredPortFromPrefs(root string) int {
        b, err := os.ReadFile(filepath.Join(root, "settings", "preferences.json"))
        if err != nil {
                return PreferredPort
        }
        var m map[string]interface{}
        if json.Unmarshal(b, &m) != nil {
                return PreferredPort
        }
        if v, ok := m["preferredPort"].(float64); ok && v >= 1024 && v <= 65535 {
                return int(v)
        }
        return PreferredPort
}

func newToken() string {
        b := make([]byte, 16)
        _, _ = rand.Read(b)
        return hex.EncodeToString(b)
}

func supervisorPIDFromEnv() int {
        if v := os.Getenv("LG_SUPERVISOR_PID"); v != "" {
                if n, err := strconv.Atoi(v); err == nil && n > 0 {
                        return n
                }
        }
        return 0
}

/* ---------- ابزارهای راه‌اندازی ---------- */

func resolveDataRoot(flagVal string) (string, error) {
        if flagVal != "" {
                return filepath.Abs(flagVal)
        }
        exe, err := os.Executable()
        if err != nil {
                return "", err
        }
        exe, err = filepath.EvalSymlinks(exe)
        if err != nil {
                exe, _ = filepath.Abs(exe)
        }
        exeDir := filepath.Dir(exe)
        /* نسخهٔ نصب‌شده (Installer): فایل نشانهٔ کنار EXE مسیر مرجع Data را تعیین می‌کند.
           این تضمین می‌کند مسیر Data در همهٔ راه‌های اجرا (دوبار کلیک مستقیم، میان‌بر،
                   اجرای خودکار، ترِی، ناظر) یکسان باشد — حتی وقتی کسی آرگومان --data نمی‌دهد.
                   نسخهٔ پرتابل فایل نشانه ندارد و رفتار پیشین (Data کنار EXE) حفظ می‌شود. */
        if root, ok := dataRootFromMarker(exeDir); ok {
                return root, nil
        }
        return filepath.Join(exeDir, "Data"), nil
}

/*
install.marker — قرارداد مشترک موتور/نصاب (بخش ۲ مأموریت اصلاح Installer):

        {"schema":1, "dataDir": "..\\Data"}  ← نسبی به پوشهٔ EXE، یا مطلق.
        فایل را فقط نصاب می‌نویسد؛ موتور فقط می‌خواند و هرگز بازنویسی نمی‌کند.
*/
const markerName = "install.marker"

type installMarker struct {
        Schema  int    `json:"schema"`
        DataDir string `json:"dataDir"`
}

func dataRootFromMarker(exeDir string) (string, bool) {
        b, err := os.ReadFile(filepath.Join(exeDir, markerName))
        if err != nil || len(b) > 4096 {
                return "", false
        }
        var m installMarker
        if json.Unmarshal(b, &m) != nil || m.Schema != 1 || m.DataDir == "" {
                return "", false
        }
        root := m.DataDir
        if !filepath.IsAbs(root) {
                root = filepath.Join(exeDir, root)
        }
        root = filepath.Clean(root)
        /* دفاع: مسیر نشانه نباید به پوشهٔ خود برنامه یا مسیرهای سیستم اشاره کند */
        if root == "" || root == exeDir || root == filepath.Dir(exeDir) {
                return "", false
        }
        return root, true
}

func ensureDataDirs(root string) error {
        dirs := []string{
                ".",
                "database", "settings", "backups", "exports", "logs",
                filepath.Join("images", "products"), filepath.Join("images", "categories"),
                filepath.Join("images", "company"), filepath.Join("images", "custom"),
                filepath.Join("documents", "descriptions"), filepath.Join("documents", "attachments"),
                filepath.Join("templates", "reports"), filepath.Join("templates", "custom"),
        }
        for _, d := range dirs {
                if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
                        return err
                }
        }
        /* تنظیمات اولیهٔ موتور (settings/preferences.json) —
           v1.5.0: preferredPort همیشه موجود تا کاربر بتواند پورت پایدار را تغییر دهد */
        pref := filepath.Join(root, "settings", "preferences.json")
        write := true
        if b, err := os.ReadFile(pref); err == nil {
                var m map[string]interface{}
                if json.Unmarshal(b, &m) == nil {
                        if _, has := m["preferredPort"]; !has {
                                m["preferredPort"] = PreferredPort
                                if nb, err := json.MarshalIndent(m, "", "  "); err == nil {
                                        _ = os.WriteFile(pref, append(nb, '\n'), 0o644)
                                }
                        }
                        write = false
                }
        }
        if write {
                content := fmt.Sprintf("{\n  \"engineVersion\": %q,\n  \"appVersion\": %q,\n  \"preferredPort\": %d,\n  \"createdAt\": %q\n}\n",
                        EngineVersion, AppVersion, PreferredPort, time.Now().UTC().Format(time.RFC3339))
                if err := os.WriteFile(pref, []byte(content), 0o644); err != nil {
                        return err
                }
        }
        return nil
}

func (a *App) setupLog() error {
        f, err := os.OpenFile(filepath.Join(a.Root, "logs", "engine.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
        if err != nil {
                return fmt.Errorf("ساخت فایل لاگ ناموفق: %w", err)
        }
        a.LogFile = f
        a.logg = log.New(f, "", log.LstdFlags|log.Lmicroseconds)
        return nil
}

/* قفل موتور + نشانی نمونهٔ زنده روی همان Data */
type LockInfo struct {
        Port          int    `json:"port"`
        PID           int    `json:"pid"`
        Started       string `json:"started"`
        Token         string `json:"token,omitempty"`
        SupervisorPID int    `json:"supervisorPid,omitempty"`
}

func lockPath(root string) string { return filepath.Join(root, LockName) }

func writeLock(root string, l LockInfo) error {
        b, _ := json.Marshal(l)
        return os.WriteFile(lockPath(root), b, 0o644)
}

func reuseRunningEngine(root string, lg *log.Logger) (string, bool) {
        b, err := os.ReadFile(lockPath(root))
        if err != nil {
                return "", false
        }
        var l LockInfo
        if json.Unmarshal(b, &l) != nil || l.Port <= 0 {
                return "", false
        }
        url := fmt.Sprintf("http://127.0.0.1:%d/api/health", l.Port)
        client := &http.Client{Timeout: 2 * time.Second}
        resp, err := client.Get(url)
        if err == nil {
                resp.Body.Close()
                if resp.StatusCode == http.StatusOK {
                        return fmt.Sprintf("http://127.0.0.1:%d/", l.Port), true
                }
        }
        /* قفل کهنه: نمونهٔ قبلی مرده */
        _ = os.Remove(lockPath(root))
        return "", false
}

/* درخواست خاموشی تمیز موتورِ در حال اجرا (--exit و منوی ترِی) */
func requestEngineExit(root string, lg *log.Logger) {
        b, err := os.ReadFile(lockPath(root))
        if err != nil {
                fmt.Println("موتوری در حال اجرا نیست (فایل قفل یافت نشد).")
                return
        }
        var l LockInfo
        if json.Unmarshal(b, &l) != nil || l.Port <= 0 || l.Token == "" {
                fmt.Println("موتوری در حال اجرا نیست (قفل معتبر نیست).")
                return
        }
        req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/shutdown", l.Port), nil)
        req.Header.Set("X-LG-Token", l.Token)
        resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
        if err != nil || resp.StatusCode != http.StatusOK {
                /* قفل کهنه (موتور کرش/کشته‌شده): اگر پورت هم مرده است، موتور در حال اجرا
                   نیست — خروج موفق ادامه می‌دهد تا عملیات پس از --exit (مثل --purge-data)
                   انجام شود؛ خروج 1 فقط برای موتورِ زندهٔ پاسخ‌نگو. */
                portAlive := false
                if c, derr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", l.Port), 700*time.Millisecond); derr == nil {
                        c.Close()
                        portAlive = true
                }
                if !portAlive {
                        fmt.Println("موتوری در حال اجرا نیست (فایل قفل قدیمی است) — ادامهٔ عملیات.")
                        if lg != nil {
                                lg.Printf("--exit: قفل کهنه (pid=%d, port=%d مرده) — نادیده گرفته شد", l.PID, l.Port)
                        }
                        return
                }
                if lg != nil {
                        lg.Printf("درخواست خاموشی ناموفق: %v", err)
                }
                fmt.Fprintln(os.Stderr, "درخواست خاموشی ناموفق بود — موتور در حال اجراست و پاسخ نمی‌دهد.")
                if resp != nil {
                        resp.Body.Close()
                }
                os.Exit(1)
        }
        resp.Body.Close()
        if lg != nil {
                lg.Printf("خاموشی درخواست شد (--exit)")
        }
        fmt.Println("موتور در حال خاموشی تمیز است…")
        /* چند لحظه صبر تا ظاهر کاربر هم آرام بماند و ناظر جمع شود */
        deadline := time.Now().Add(10 * time.Second)
        for time.Now().Before(deadline) {
                if _, ok := reuseRunningEngineOnlyHealth(root); !ok {
                        break
                }
                time.Sleep(300 * time.Millisecond)
        }
}

func reuseRunningEngineOnlyHealth(root string) (string, bool) {
        return reuseRunningEngine(root, nil)
}

func openBrowser(url string, lg *log.Logger) {
        var cmd *exec.Cmd
        switch runtime.GOOS {
        case "windows":
                /* بدون پنجرهٔ کنسول اضافه */
                cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
        case "darwin":
                cmd = exec.Command("open", url)
        default:
                cmd = exec.Command("xdg-open", url)
        }
        if err := cmd.Start(); err != nil {
                if lg != nil {
                        lg.Printf("بازکردن مرورگر ناموفق (%v) — نشانی را دستی باز کنید: %s", err, url)
                }
                fmt.Fprintln(os.Stderr, "نشانی را در مرورگر باز کنید:", url)
        }
}

/* خطای راه‌اندازی: هم در لاگ/کنسول و هم به‌صورت فایل قابل‌خواندن کنار فایل اجرایی */
func fatalStartup(err error) {
        fmt.Fprintln(os.Stderr, "خطای راه‌اندازی:", err)
        if exe, e := os.Executable(); e == nil {
                _ = os.WriteFile(filepath.Join(filepath.Dir(exe), "STARTUP-ERROR.txt"),
                        []byte("VISTORA Engine "+EngineVersion+"\n\n"+err.Error()+"\n"), 0o644)
        }
        os.Exit(3)
}

func writeStartupError(root, msg string) {
        path := filepath.Join(root, "STARTUP-ERROR.txt")
        _ = os.WriteFile(path, []byte("VISTORA Engine "+EngineVersion+"\n\n"+msg+"\n"), 0o644)
}
