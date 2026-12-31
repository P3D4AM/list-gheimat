// VISTORA Engine — هستهٔ سرویس‌دهی سرور (Server-Only، نسخهٔ ۳.۰)
//
// VISTORA از ۳.۰.0 یک محصول Server-Only است:
//   - یک باینری روی «رایانهٔ مرکزی» اجرا می‌شود (ترجیحاً به‌صورت Windows Service)
//   - رابط کاربری را برای همهٔ کاربران — از جمله کاربرِ خودِ سرور — روی
//     http://<IP-سرور>:<پورت> سرو می‌کند
//   - داده‌ها (SQLite + فایل‌ها) فقط روی همین سرور نگه داشته می‌شوند
//
// حالت‌های اجرا:
//   بدون پرچم / --server   → سرور کنسولی (چسبیده به کنسول؛ مناسب عیب‌یابی)
//   سرویس ویندوز (SCM)     → همان هسته؛ چرخهٔ عمر را SCM هدایت می‌کند
//   --open-ui              → بازکردن مرورگر روی نشانی سرور و خروج
//   سایر پرچم‌ها             → عملیات یک‌بارهٔ نصب/بازیابی/صحت‌سنجی
//
// تاریخچهٔ معماری (۳.۰): حالت Local/Portable تک‌کاربره (ناظر + موتور محلی +
// ترِی + فعال‌سازی سرور از UI) به‌طور کامل حذف شد. جزئیات و مستندات:
// docs/VISTORA-3.0.0-SERVER-ONLY-AUDIT.md و ...-DESIGN.md
package main

import (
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
        "path/filepath"
        "runtime"
        "strconv"
        "strings"
        "sync"
        "sync/atomic"
        "time"
)

const (
        EngineVersion = "3.2.1"
        AppVersion    = "3.2.1"
        APIVersion    = 1
        LockName      = "engine.lock"
        // نام برنامه در کلید Run قدیمی (۲.x) — در ۳.۰ سرویس ویندوز جایگزین آن است؛
        // کلید کهنه در اولین اجرا پاک‌سازی می‌شود.
        AutostartName = "VISTORA"
        // نام قدیمی v1.x — فقط برای پاک‌سازی سازگار (کلید Run و سرویس قدیمی)
        LegacyName = "ListGheimat"
)

// (۲.x) فرزند بازاجرای سرور: صبر بر آزادشدن قفل Data والد به‌جای شکست فوری.
// در ۳.۰ تنها مصرف‌کنندهٔ آن چرخهٔ Restart خودِ سرور است (reexec + --wait-parent).
var restartChildMode = false

// App نگه‌دارندهٔ اشیای به‌اشتراک‌گذاشته‌شدهٔ هندلرهاست.
type App struct {
        Store   *Store
        Root    string // ریشهٔ Data (مطلق)
        Port    int
        LogFile *os.File
        logg    *log.Logger

        ServerMode    bool          /* در ۳.۰ همیشه true — برای سازگاری هندلرها نگه داشته می‌شود */
        Server        *ServerConfig /* پیکربندی سرور (settings/server.json) */

        /* پیکربندی «زمان راه‌اندازی» که Listener با آن بسته شد —
           برای تشخیص صادقانهٔ «تنظیم ذخیره شده اما هنوز اعمال نشده» (restartNeeded) */
        boundEnabled bool
        boundListen  string
        boundPort    int
        boundTLSCert string
        boundTLSKey  string
        loginLimiter *loginLimiter /* محدودسازی تلاش ورود */
        apiLimiter   *apiLimiter   /* (۳.۰) محدودسازی عمومی نرخ درخواست per-IP */

        startedAt time.Time

        token string // توکن درخواست خاموشی (فایل قفل) — فقط فرایندهای محلی معتبر

        /* (مأموریت 2.1.0 فاز ۱) ماشین حالت عملیات‌های Elevated */
        elevInitMu   sync.Mutex
        elevStore    *elevOpsStore
        elevWatchdog *ElevWatchdog

        /* (مأموریت 2.1.0 فاز ۴) زمان‌بند WhatsApp */
        waSchedMu      sync.Mutex
        waSchedStarted bool

        /* کش کوتاه گروه‌های WAHA برای تأیید مقصد Job (بدون درخواست تکراری در هر ذخیره) */
        waGroupMu     sync.Mutex
        waGroupCfg    WhatsAppConfig
        waGroups      []wahaGroup
        waGroupsAt    time.Time
        waGroupsReady bool

        stateRevMu sync.Mutex
        stateRev   int64 // نسخهٔ فعلی State (کنترل هم‌زمانی)

        /* سریال‌سازی ذخیرهٔ لایهٔ اشتراکی تنظیمات تم */
        themeMu sync.Mutex

        /* throttle به‌روزرسانی last_seen نشست‌ها */
        touchMu   sync.Mutex
        lastTouch map[string]time.Time

        // سریال‌سازی «بررسی Revision ← ذخیره ← افزایش»
        stateSaveMu sync.Mutex

        shutdown        chan struct{}
        shutdownReqFlag int32     // 1 = درخواست خاموشی صریح (API/--exit)
        exitOnce        sync.Once // بستن امن shutdown فقط یک‌بار

        /* Maintenance Lock: بازیابی پشتیبان قفل انحصاری می‌گیرد */
        maintMu           sync.RWMutex
	restoreSubmitMu   sync.Mutex
	restoreInProgress int32
}

func (a *App) shutdownRequested() bool { return atomic.LoadInt32(&a.shutdownReqFlag) == 1 }
func (a *App) markShutdownRequested()  { atomic.StoreInt32(&a.shutdownReqFlag, 1) }

/*
tryMaintenanceRLock — قفل خواندنیِ Maintenance با timeout.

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
                go func() {
                        <-done
                        a.maintMu.RUnlock()
                }()
                writeErr(w, http.StatusServiceUnavailable,
                        "بازیابی پشتیبان در جریان است؛ چند لحظه دیگر دوباره تلاش کنید.")
                return nil, false
        }
}

func (a *App) Logf(format string, args ...interface{}) {
        a.logg.Printf(format, args...)
}

func main() {
        attachParentConsole() /* ویندوز: اگر از cmd اجرا شده، خروجی متن قابل دیدن باشد */
        var (
                dataFlag     = flag.String("data", "", "پوشهٔ Data (پیش‌فرض: بر اساس install.marker یا کنار فایل اجرایی)")
                showVer      = flag.Bool("version", false, "نمایش نسخه و خروج")
                openUiFlg    = flag.Bool("open-ui", false, "بازکردن مرورگر روی نشانی سرور و خروج")
                restoreFlg   = flag.String("restore", "", "بازیابی فایل ZIP به پوشهٔ Data و خروج (بدون UI)")
			restoreWorkerFlg = flag.String("restore-worker", "", "درونی: اجرای/ازسرگیری Restore Worker با شناسهٔ Journal")
                importFlg    = flag.String("import-data", "", "درون‌ریزی امنِ پوشهٔ Data از نصب قبلی به Data خالی همین برنامه و خروج")
                purgeFlg     = flag.Bool("purge-data", false, "همراه --exit: حذف کامل پوشهٔ Data پس از خاموشی (خطرناک — همراه با هشدار در لاگ)")
                exitFlg      = flag.Bool("exit", false, "خاموشی تمیز نمونهٔ در حال اجرا (سرور کنسولی)")
                yesFlg       = flag.Bool("yes", false, "تأیید صریح برای عمل‌های مخرب (مثل --purge-data)")
                verifyFlg    = flag.Bool("verify-data", false, "صحت‌سنجی دیتابیس Data با PRAGMA integrity_check و خروج (بدون UI)")
                serverFlg    = flag.Bool("server", false, "اجرای سرور (پیش‌فرض؛ برای سازگاری ImagePath سرویس‌های نصب‌شده باقی است)")
                setupFlg     = flag.Bool("setup-server", false, "تولید توکن یک‌بارمصرف ساخت اولین مدیر کل (فقط تا وقتی مدیر کلی وجود ندارد)")
                servePortFlg = flag.Int("server-port", 0, "بازنویسی پورت سرور (درونی/تست)")
                serviceOpFlg = flag.String("service-op", "", "درونی/Elevated: عملیات سرویس ویندوز (install|remove|start|stop|restart|repair|set-startup|stop-setup|start-setup — دو فعل آخر مخصوص Helper نصاب)")
                fwOpFlg      = flag.String("firewall-op", "", "درونی/Elevated: عملیات قاعدهٔ فایروال ویندوز (add|remove)")
                opIDFlg      = flag.String("op-id", "", "درونی/Elevated: شناسهٔ درخواست برای نوشتن فایل نتیجه (settings/elevops/<id>.result.json)")
                svcStartFlg  = flag.String("start-type", "", "درونی/Elevated: نوع شروع سرویس برای --service-op set-startup (auto|manual|disabled)")
                fwPortFlg    = flag.Int("fw-port", 0, "درونی/Elevated: پورت سرور برای قاعدهٔ فایروال (صفر = از پیکربندی دیسک)")
                fwCidrsFlg   = flag.String("fw-cidrs", "", "درونی/Elevated: CIDRهای مجاز برای قاعدهٔ فایروال (جدا با کاما)")
                serviceExeFlg = flag.String("service-exe", "", "درونی/Elevated: مسیر EXE نصب‌شده برای ImagePath سرویس و اعتبارسنجی مالکیت (نصب Program Files که Data بیرون از ریشهٔ نصب است)")
                waitParentFlg = flag.Int("wait-parent", 0, "درونی: پیش از اجرا، پایان فرایند والد (بازاجرای سرور) را صبر کن")

                /* پرچم‌های منسوخ‌شدهٔ ۲.x — فقط برای سازگاری خطوط اجرای کهنه
                   (کلید Run، میان‌برها، اسکریپت‌ها) پذیرفته می‌شوند؛ بی‌اثرند. */
                _ = flag.Bool("serve", false, "منسوخ (۲.x): در ۳.۰ همان سرور اجرا می‌شود")
                _ = flag.Bool("server-gui", false, "منسوخ (۲.x): در ۳.۰ همان سرورِ کنسولی اجرا می‌شود")
                _ = flag.Bool("no-browser", false, "منسوخ (۲.x): بی‌اثر")
                _ = flag.Bool("autostarted", false, "منسوخ (۲.x): بی‌اثر")
                _ = flag.Int("idle-timeout", 0, "منسوخ (۲.x): بی‌اثر")
                _ = flag.Int("restarts", 0, "منسوخ (۲.x): بی‌اثر")
                _ = flag.Int("port", 0, "منسوخ (۲.x): از --server-port استفاده کنید")
        )
        flag.Parse()

        if *showVer {
                fmt.Printf("VISTORA Engine %s (app %s, api %d, go %s)\n", EngineVersion, AppVersion, APIVersion, runtime.Version())
                return
        }

        // ریشهٔ Data: پرچم --data → install.marker → پیش‌فرض کنار فایل اجرایی
        root, err := resolveDataRoot(*dataFlag)
        if err != nil {
                fatalStartup(err)
        }
		if *restoreWorkerFlg != "" {
		if !validRestoreID(strings.TrimSpace(*restoreWorkerFlg)) {
			fmt.Fprintln(os.Stderr, "شناسهٔ Restore Worker نامعتبر است")
			os.Exit(2)
		}
		workerApp := &App{Root: root}
		if err := os.MkdirAll(filepath.Join(root, "logs"), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "ساخت پوشهٔ لاگ Worker ناموفق:", err)
			os.Exit(1)
		}
		if err := workerApp.setupLog(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(runRestoreWorker(root, strings.TrimSpace(*restoreWorkerFlg), workerApp.logg))
	}
	/* (3.2.1) گیت ژورنال بازیابی فقط «شروع موتور» را می‌بندد؛ یک‌باراجراها
	   (--version، --verify-data، --restore، --service-op، …) از آن عبور می‌کنند.
	   ریشهٔ باگ ارتقا: این گیت پیش از --verify-data اجرا می‌شد و با هر ژورنالِ
	   Restoreِ ناتمام، خروجِ ساکت ۳ می‌داد → نصاب هر ارتقا را Rollback می‌کرد و
	   مسیر نجات --restore هم بسته بود. اکنون در دو نقطهٔ شروع موتور اعمال
	   می‌شود: شاخهٔ --open-ui و مسیر اصلی سرور (پیش از runServer). */
if err := ensureDataDirs(root); err != nil {
                fatalStartup(fmt.Errorf("ساخت پوشه‌های Data ناموفق: %w\n(پوشهٔ داده‌ها باید قابل‌نوشتن باشد)", err))
        }

        app := &App{Root: root, shutdown: make(chan struct{}), startedAt: time.Now()}
        if err := app.setupLog(); err != nil {
                fatalStartup(err)
        }
        app.Logf("== VISTORA Engine %s | data=%s | pid=%d", EngineVersion, root, os.Getpid())

        /* پاک‌سازی سازگار: کلید Run کهنه (v1.x و ۲.x) — در ۳.۰ اجرای خودکار
           از طریق Windows Service انجام می‌شود، نه کلید Run. */
        autostartLegacyCleanup()

        /* عملیات Elevated فایروال — پیش از هر حالت اجرا.
           پورت/CIDR صریح از سرور زنده پاس می‌شود؛ فقط در نبودش از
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

        /* بازاجرای سرور: فرزند نشانهٔ «صبر بر قفل» می‌گیرد؛ در runServerCore
           به‌جای شکستِ فوری روی قفل Data، تا آزادشدنش صبر می‌کند. */
        if *waitParentFlg > 0 {
                restartChildMode = true
        }

        /* عملیات Elevated سرویس ویندوز از UI/نصاب — نتیجه
           با شناسهٔ درخواست در فایل مستقل per-request نوشته می‌شود */
        if *serviceOpFlg != "" {
                if *serviceOpFlg == "set-startup" && !validStartType(*svcStartFlg) {
                        fmt.Fprintln(os.Stderr, "برای set-startup مقدار --start-type لازم است (auto|manual|disabled)")
                        os.Exit(2)
                }
                /* (۳.۱) مسیر EXE نصب‌شده از نصاب — برای ImagePath پایدار و
                   اعتبارسنجی مالکیت در نصب‌هایی که Data بیرون از ریشهٔ نصب است
                   (Program Files + ProgramData) */
                serviceExeOverride = strings.TrimSpace(*serviceExeFlg)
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

        /* حالت تولید توکن راه‌اندازی سرور */
        if *setupFlg {
                os.Exit(cliSetupServer(root, app.logg))
        }

        /* بازکردن مرورگر روی نشانی سرور (میان‌بر دسکتاپ/Start Menu و [Run] نصاب) */
        if *openUiFlg {
                /* (3.2.1) --open-ui ممکن است سرور را در همین فرایند بالا بیاورد →
                   همان گیت ژورنال Restore شروع موتور اینجا هم اعمال می‌شود. */
                if guardInterruptedRestoreAtStartup(root) {
                        os.Exit(3)
                }
                url, err := serverUIURL(root)
                if err != nil {
                        fatalStartup(fmt.Errorf("تعیین نشانی سرور: %w", err))
                }
                /* (۳.۱.۱) ابتدا برای سلامت سرویس/نمونهٔ موجود صبر کن (۲ ثانیه؛
                   ۲۰ ثانیه اگر سرویس ویندوز نصب شده باشد). اگر پاسخ نیامد،
                   سرور در «همین فرایند» بالا می‌آید — نه به‌صورت فرزند Detached
                   که با خروج --open-ui می‌مُرد (ریشهٔ واقعی «نصب شد ولی مرورگر
                   ERR_CONNECTION_REFUSED می‌داد). */
                wait := 2 * time.Second
                if serviceInstalled() {
                        wait = 20 * time.Second
                }
                var ownedExit <-chan int
                if !waitServerHealthy(url, wait) {
                        app.Logf("--open-ui: سرور پاسخ نداد — راه‌اندازی سرور کاربری در همین فرایند")
                        u, ex, serr := startInProcessServer(app, root)
                        if serr != nil {
                                msg := openUIFailureMessage(root) + "\n\n" + serr.Error()
                                showStartupMessage("VISTORA — اجرا نشد", msg)
                                writeStartupError(root, msg)
                                os.Exit(3)
                        }
                        url, ownedExit = u, ex
                        app.Logf("--open-ui: سرور کاربری آماده شد: %s", url)
                }
                if !serverHealthy(url) {
                        msg := openUIFailureMessage(root)
                        showStartupMessage("VISTORA — اجرا نشد", msg)
                        writeStartupError(root, msg)
                        os.Exit(3)
                }
                openBrowser(url, app.logg)
                fmt.Println(url)
                /* اگر سرور در همین فرایند بالا آمده، تا خاموشی آن زنده بمان.
                   با خروج این فرایند، سرور هم می‌میرد و مرورگر صفحهٔ خطا می‌دهد. */
                if ownedExit != nil {
                        app.Logf("--open-ui: سرور کاربری در همین فرایند فعال ماند (تا خاموشی)")
                        os.Exit(<-ownedExit)
                }
                return
        }

        /* حالت صحت‌سنجی (نصاب قبل از تعویض فایل‌ها/پس از مهاجرت مسیر صدا می‌زند) */
        if *verifyFlg {
                /* (3.2.1) ژورنال Restore ناتمام، صحت‌سنجی را نمی‌بندد (دیتابیسِ
                   فعلی سالم بودن خودش را نشان می‌دهد)؛ اما نصاب باید بداند —
                   نشانهٔ ماشینی در stdout + توضیح فارسی در stderr چاپ می‌شود. */
                if j, jerr := findActiveRestoreJournal(root); jerr != nil {
                        fmt.Fprintf(os.Stderr, "خواندن Journal بازیابی نیمه‌تمام ناموفق: %v\n", jerr)
                        fmt.Println("RESTORE-JOURNAL-ACTIVE unreadable -")
                } else if j != nil {
                        fmt.Printf("RESTORE-JOURNAL-ACTIVE %s %s\n", j.State, j.ID)
                        fmt.Fprintln(os.Stderr, "ژورنال بازیابی نیمه‌تمام فعال است (وضعیت: "+j.State+
                                "). سرویس را یک‌بار اجرا کنید تا بازیابی خودکار کامل شود؛ سپس ارتقا/راه‌اندازی را تکرار کنید.")
                }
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

        /* درون‌ریزی امن دادهٔ نصب قبلی (پوشهٔ Data) */
        if *importFlg != "" {
                /* (3.2.1) درون‌ریزی، Data را تغییر می‌دهد؛ با ژورنال Restore فعال
                   یعنی درخت نیمه‌بازیابی — Worker بعدی دادهٔ تازه‌درون‌ریزی‌شده را
                   بازمی‌نویسد. مانند شروع سرور مسدود می‌شود (یک‌باراجراهای فقط-
                   خواندنی مثل --verify-data و خودِ --restore آزادند). */
                if guardInterruptedRestoreAtStartup(root) {
                        os.Exit(3)
                }
                if err := importDataFolder(root, *importFlg, app.logg); err != nil {
                        fmt.Fprintln(os.Stderr, "درون‌ریزی داده ناموفق:", err)
                        os.Exit(1)
                }
                return
        }

        /* خروج صریح: نمونهٔ در حال اجرا (سرور کنسولی) را تمیز خاموش کن */
        if *exitFlg {
                requestEngineExit(root, app.logg)
                if *purgeFlg {
                        if !*yesFlg {
                                fmt.Fprintln(os.Stderr, "حذف کامل داده‌ها نیازمند تأیید است: --exit --purge-data --yes")
                                os.Exit(1)
                        }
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

        /* مسیر اصلی: سرور (پیش‌فرض). --server برای سازگاری ImagePath سرویس‌هاست؛
           پرچم‌های منسوخ ۲.x نیز به همین‌جا می‌رسند. */
        _ = *serverFlg
        if guardInterruptedRestoreAtStartup(root) {
                os.Exit(3)
        }
        gateUpgradeInProgress(app) /* قفل ارتقا — شروع عادی سرور */
        os.Exit(runServer(app, root, *servePortFlg))
}

/*
serverUIURL — نشانی استاندارد دسترسی به ویستورا برای --open-ui.

اگر شبکه روشن و شنود غیر-Loopback است، اولین IP خصوصی نمایش داده می‌شود؛
در غیر این صورت 127.0.0.1 (حالت راه‌اندازی اولیه/عیب‌یابی).
*/
func serverUIURL(root string) (string, error) {
        cfg, err := loadServerConfig(root)
        if err != nil {
                return "", err
        }
        host := "127.0.0.1"
        if cfg.Enabled && cfg.Listen != "127.0.0.1" && cfg.Listen != "localhost" {
                if ifaces := localInterfaces(); len(ifaces) > 0 {
                        for _, ifc := range ifaces {
                                if ifc.Private {
                                        host = ifc.IP
                                        break
                                }
                        }
                }
        }
        return fmt.Sprintf("http://%s:%d/", host, cfg.Port), nil
}

/* serviceInstalled — آیا سرویس ویندوز VISTORA (هر وضعیتی) نصب شده است؟
   برای تصمیم «چقدر برای سرویس صبر کنیم» در --open-ui. */
func serviceInstalled() bool {
        st := serviceStatusInfo()
        installed, _ := st["installed"].(bool)
        return installed
}

func newToken() string {
        b := make([]byte, 16)
        _, _ = rand.Read(b)
        return hex.EncodeToString(b)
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
           این تضمین می‌کند مسیر Data در همهٔ راه‌های اجرا (سرویس، کنسول، --open-ui)
           یکسان باشد — حتی وقتی کسی آرگومان --data نمی‌دهد. */
        if root, ok := dataRootFromMarker(exeDir); ok {
                return root, nil
        }
        return filepath.Join(exeDir, "Data"), nil
}

/*
install.marker — قرارداد مشترک موتور/نصاب:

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

/* قفل سرور + نشانی نمونهٔ زنده روی همان Data (--exit از همین استفاده می‌کند) */
type LockInfo struct {
        Port    int    `json:"port"`
        PID     int    `json:"pid"`
        Started string `json:"started"`
        Token   string `json:"token,omitempty"`
}

func lockPath(root string) string { return filepath.Join(root, LockName) }

func writeLock(root string, l LockInfo) error {
        b, _ := json.Marshal(l)
        return os.WriteFile(lockPath(root), b, 0o644)
}

/* healthAlive — آیا نمونهٔ زنده‌ای (بر اساس فایل قفل) هنوز پاسخ می‌دهد؟ */
func healthAlive(root string) bool {
        b, err := os.ReadFile(lockPath(root))
        if err != nil {
                return false
        }
        var l LockInfo
        if json.Unmarshal(b, &l) != nil || l.Port <= 0 {
                return false
        }
        client, scheme, clientErr := restoreLocalClient(root, 2*time.Second)
	if clientErr != nil {
		return false
	}
	resp, err := client.Get(fmt.Sprintf("%s://127.0.0.1:%d/api/health", scheme, l.Port))
        if err == nil {
                resp.Body.Close()
                if resp.StatusCode == http.StatusOK {
                        return true
                }
        }
        return false
}

/* درخواست خاموشی تمیز نمونهٔ در حال اجرا (--exit؛ نصاب هم همین را صدا می‌زند) */
func requestEngineExit(root string, lg *log.Logger) {
        b, err := os.ReadFile(lockPath(root))
        if err != nil {
                fmt.Println("سروری در حال اجرا نیست (فایل قفل یافت نشد).")
                return
        }
        var l LockInfo
        if json.Unmarshal(b, &l) != nil || l.Port <= 0 || l.Token == "" {
                fmt.Println("سروری در حال اجرا نیست (قفل معتبر نیست).")
                return
        }
        client, scheme, clientErr := restoreLocalClient(root, 6*time.Second)
	var resp *http.Response
	if clientErr != nil {
		/* خطای TLS/گواهی هم باید مسیر «پورت زنده؟» و خروج ۱ را طی کند؛
		   هرگز به --purge-data اجازهٔ ادامه روی سرور نامعلوم نده. */
		err = clientErr
	} else {
		req, _ := http.NewRequest("POST", fmt.Sprintf("%s://127.0.0.1:%d/api/shutdown", scheme, l.Port), nil)
		req.Header.Set("X-LG-Token", l.Token)
		resp, err = client.Do(req)
	}
        if err != nil || resp.StatusCode != http.StatusOK {
                /* قفل کهنه (سرور کرش/کشته‌شده): اگر پورت هم مرده است، سرور در حال اجرا
                   نیست — خروج موفق ادامه می‌دهد تا عملیات پس از --exit (مثل --purge-data)
                   انجام شود؛ خروج 1 فقط برای سرورِ زندهٔ پاسخ‌نگو. */
                portAlive := false
                if c, derr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", l.Port), 700*time.Millisecond); derr == nil {
                        c.Close()
                        portAlive = true
                }
                if !portAlive {
                        fmt.Println("سروری در حال اجرا نیست (فایل قفل قدیمی است) — ادامهٔ عملیات.")
                        if lg != nil {
                                lg.Printf("--exit: قفل کهنه (pid=%d, port=%d مرده) — نادیده گرفته شد", l.PID, l.Port)
                        }
                        return
                }
                if lg != nil {
                        lg.Printf("درخواست خاموشی ناموفق: %v", err)
                }
                fmt.Fprintln(os.Stderr, "درخواست خاموشی ناموفق بود — سرور در حال اجراست و پاسخ نمی‌دهد.")
                if resp != nil {
                        resp.Body.Close()
                }
                os.Exit(1)
        }
        resp.Body.Close()
        if lg != nil {
                lg.Printf("خاموشی درخواست شد (--exit)")
        }
        fmt.Println("سرور در حال خاموشی تمیز است…")
        /* چند لحظه صبر تا سرور کامل جمع شود (نصاب به همین تکیه می‌کند) */
        deadline := time.Now().Add(10 * time.Second)
        for time.Now().Before(deadline) {
                if !healthAlive(root) {
                        break
                }
                time.Sleep(300 * time.Millisecond)
        }
}

/* stopStandaloneServerForHandoff — توقف تمیز نمونهٔ کاربریِ در حال اجرا روی همین
   Data پیش از شروع سرویس ویندوز. helper سرویس (فرایند جدا) این را صدا می‌زند؛
   خودش خارج نمی‌شود و اگر سروری نبود، بی‌صدا رد می‌شود. */
func stopStandaloneServerForHandoff(root string) {
        b, err := os.ReadFile(lockPath(root))
        if err != nil {
                return
        }
        var l LockInfo
        if json.Unmarshal(b, &l) != nil || l.Port <= 0 || l.Token == "" {
                return
        }
        client, scheme, clientErr := restoreLocalClient(root, 6*time.Second)
	if clientErr != nil {
		return
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s://127.0.0.1:%d/api/shutdown", scheme, l.Port), nil)
	req.Header.Set("X-LG-Token", l.Token)
	resp, err := client.Do(req)
        if err != nil {
                return
        }
        resp.Body.Close()
        /* مهلت Graceful هسته ۱۵ ثانیه است؛ تا آزادشدن کامل شنود/قفل صبر می‌کنیم. */
        deadline := time.Now().Add(20 * time.Second)
        for time.Now().Before(deadline) {
                if !healthAlive(root) {
                        time.Sleep(500 * time.Millisecond)
                        return
                }
                time.Sleep(300 * time.Millisecond)
        }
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

/* ---------- (۳.۰.۱) راه‌اندازی مطمئن برای --open-ui ---------- */

/* serverHealthy — آیا سرور روی این نشانی پاسخ سلامت می‌دهد؟ */
func serverHealthy(url string) bool {
        client := &http.Client{Timeout: 1500 * time.Millisecond}
        resp, err := client.Get(strings.TrimRight(url, "/") + "/api/health")
        if err != nil {
                return false
        }
        defer resp.Body.Close()
        return resp.StatusCode == http.StatusOK
}

/* waitServerHealthy — تا مهلت برای آماده‌شدن Listener صبر می‌کند.
   سرویس ویندوز پس از Start چند لحظه لازم دارد؛ مرورگر باید بعد از آن باز شود. */
func waitServerHealthy(url string, timeout time.Duration) bool {
        deadline := time.Now().Add(timeout)
        for time.Now().Before(deadline) {
                if serverHealthy(url) {
                        return true
                }
                time.Sleep(300 * time.Millisecond)
        }
        return serverHealthy(url)
}

/* startInProcessServer — (۳.۱.۱) وقتی سرویس پاسخ نمی‌دهد، سرور را در همین
   فرایند بالا می‌آورد. برخلاف spawn قبلی، سرور با خروج --open-ui نمی‌میرد.
   اگر پورت تنظیم‌شده اشغال/رزرو شده باشد، اولین پورت آزاد بعدی انتخاب و
   در settings/server.json ثبت می‌شود (سرویس/UI اجرای بعدی همان را می‌گیرند). */
func startInProcessServer(app *App, root string) (string, <-chan int, error) {
        cfg, err := loadServerConfig(root)
        if err != nil {
                return "", nil, err
        }
        host := "127.0.0.1"
        if cfg.Enabled && cfg.Listen != "127.0.0.1" && cfg.Listen != "localhost" {
                host = cfg.Listen
        }
        port := cfg.Port
        if ln, lerr := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port))); lerr != nil {
                app.Logf("--open-ui: پورت %d قابل استفاده نیست (%v) — جست‌وجوی پورت آزاد", port, lerr)
                p, perr := findFreePort(host, port+1, 20)
                if perr != nil {
                        return "", nil, perr
                }
                port = p
        } else {
                _ = ln.Close()
        }
        ready := make(chan struct{})
        exit := make(chan int, 1)
        stop := make(chan struct{})
        go func() { exit <- runServerCoreReady(app, root, port, stop, ready) }()
        select {
        case <-ready:
                if port != cfg.Port {
                        if err := persistServerPort(root, port); err != nil {
                                app.Logf("--open-ui: ثبت پورت جایگزین %d ناموفق: %v", port, err)
                        } else {
                                app.Logf("--open-ui: پورت سرور به %d تغییر کرد (پورت قبلی اشغال بود)", port)
                        }
                }
                u, uerr := serverUIURL(root)
                if uerr != nil {
                        u = fmt.Sprintf("http://127.0.0.1:%d/", port)
                }
                return u, exit, nil
        case code := <-exit:
                /* کد ۳ = نمونهٔ دیگری (مثلاً سرویس در حال راه‌اندازی) قفل Data را دارد؛
                   چند لحظه برای سلامت همان صبر کن و اگر بالا آمد، از آن استفاده کن. */
                if code == 3 {
                        deadline := time.Now().Add(20 * time.Second)
                        for time.Now().Before(deadline) {
                                if u, uerr := serverUIURL(root); uerr == nil && serverHealthy(u) {
                                        return u, nil, nil
                                }
                                time.Sleep(300 * time.Millisecond)
                        }
                }
                return "", nil, fmt.Errorf("سرور روی پورت %d بالا نیامد (کد %d)", port, code)
        case <-time.After(30 * time.Second):
                close(stop)
                return "", nil, fmt.Errorf("مهلت آماده‌شدن سرور روی پورت %d", port)
        }
}

/* readRecentStartupError — آخرین خطای راه‌اندازی (اگر تازه باشد) برای پیام کاربر */
func readRecentStartupError(root string) string {
        paths := []string{filepath.Join(root, "STARTUP-ERROR.txt")}
        if exe, err := os.Executable(); err == nil {
                paths = append(paths, filepath.Join(filepath.Dir(exe), "STARTUP-ERROR.txt"))
        }
        for _, p := range paths {
                st, err := os.Stat(p)
                if err != nil || time.Since(st.ModTime()) > 10*time.Minute {
                        continue
                }
                b, err := os.ReadFile(p)
                if err == nil && len(strings.TrimSpace(string(b))) > 0 {
                        return string(b)
                }
        }
        return ""
}

/*
openUIFailureMessage — پیام فارسی روشن برای حالتی که neither سرویس neither

        نمونهٔ جایگزین پاسخ نداد (بیلد windowsgui کنسول ندارد → MessageBox).
*/
func openUIFailureMessage(root string) string {
        detail := readRecentStartupError(root)
        if detail == "" {
                detail = "سرور روی نشانی مورد انتظار پاسخ نداد (اتصال برقرار نشد)."
        }
        return "ویستورا اجرا نشد.\n\n" +
                "سرور ویستورا در حال اجرا نیست و راه‌اندازی خودکار آن هم ممکن نشد.\n\n" +
                "راه‌حل:\n" +
                "۱) نصاب VISTORA را با راست‌کلیک و «Run as administrator» دوباره اجرا کنید.\n" +
                "۲) در صفحهٔ گزینه‌ها، «نصب Windows Service» را روشن بگذارید.\n\n" +
                "اگر سرویس نصب شده است، از services.msc سرویس «VISTORA Server» را اجرا کنید.\n\n" +
                "جزئیات فنی:\n" + detail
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
