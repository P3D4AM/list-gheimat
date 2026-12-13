// supervisor.go — ناظر چرخهٔ حیات موتور (بخش ۲ و ۴ مأموریت)
//
// اجرای عادی EXE = این ناظر؛ کارهایش:
//   1) تک‌نمونه: اگر موتور زنده‌ای روی همین Data هست، فقط مرورگر باز می‌شود و خارج.
//   2) موتور را به‌صورت فرزند اجرا می‌کند (--serve) و خروجی‌اش را عیناً فوروارد
//      می‌کند (تست‌ها همان READY قدیمی را می‌بینند).
//   3) کرش موتور → راه‌اندازی مجدد خودکار با backoff فزاینده؛ پایداری طولانی →
//      صفرشدن backoff؛ شکست‌های پی‌درپی سریع → تسلیم با گزارش خطا.
//   4) خروج عمدی موتور (کد 0 یا 86) → ناظر هم تمیز تمام می‌شود.
//   5) مرگ ناظر = مرگ موتور (Pdeathsig در لینوکس / Job Object در ویندوز) — بدون یتیم.
//   6) ترِی ویندوز در همین فرایند می‌نشیند: «باز کردن برنامه» / «خروج کامل».
package main

import (
        "bufio"
        "encoding/json"
        "fmt"
        "log"
        "net/http"
        "os"
        "os/exec"
        "os/signal"
        "runtime"
        "strconv"
        "strings"
        "sync/atomic"
        "syscall"
        "time"
)

/* فوروارد پرچم‌های CLI به موتور فرزند */
type supervisorFlags struct {
        Port        int
        NoBrowser   bool
        Autostarted bool
        IdleTimeout int
}

/* backoff راه‌اندازی مجدد (بخش ۲ — «Supervisor ریکاوری») */
var supervisorBackoffs = []time.Duration{
        1 * time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second,
}

const supervisorStableWindow = 2 * time.Minute

func runSupervisor(app *App, root string, fl supervisorFlags) int {
        lg := app.logg
        app.Logf("ناظر شروع شد (pid=%d) — نسخهٔ %s", os.Getpid(), EngineVersion)

        /* تک‌نمونه: موتور زنده → فقط مرورگر و خارج (بخش ۲ — بازکردن دوباره EXE دوتایی نمی‌سازد) */
        if url, ok := reuseRunningEngine(root, lg); ok {
                app.Logf("موتور زنده موجود است — فقط مرورگر باز می‌شود")
                fmt.Println("READY reuse " + url)
                if !fl.NoBrowser && !fl.Autostarted {
                        openBrowser(url, lg)
                }
                return 0
        }

        exe, err := os.Executable()
        if err != nil {
                lg.Printf("یافتن مسیر فایل اجرایی ناموفق: %v", err)
                return 3
        }

        sigCh := make(chan os.Signal, 1)
        signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

        /* کانال‌های ترِی (در غیر ویندوز no-op و هرگز سیگنال نمی‌آیند) */
        trayExit := make(chan struct{}, 1)
        trayOpen := make(chan struct{}, 1)
        var engineURL atomic.Value // string — نشانی موتور برای ترِی
        startTray(func() string {
                if v, ok := engineURL.Load().(string); ok && v != "" {
                        return v
                }
                if u, ok := reuseRunningEngine(root, nil); ok {
                        return u
                }
                return ""
        }, func() { trayOpen <- struct{}{} }, func() { trayExit <- struct{}{} }, lg)

        restarts := 0
        bi := 0 // اندیس backoff
        first := true
        job := deathJobHandle(0)

        defer releaseDeathJob(job)

        for {
                args := []string{"--serve", "--data", root, "--restarts", strconv.Itoa(restarts)}
                if fl.Port > 0 {
                        args = append(args, "--port", strconv.Itoa(fl.Port))
                }
                if fl.NoBrowser {
                        args = append(args, "--no-browser")
                }
                if fl.Autostarted {
                        args = append(args, "--autostarted")
                }
                if fl.IdleTimeout != 0 {
                        args = append(args, "--idle-timeout", strconv.Itoa(fl.IdleTimeout))
                }

                cmd := exec.Command(exe, args...)
                cmd.SysProcAttr = childSysProcAttr()
                cmd.Env = append(os.Environ(), "LG_SUPERVISOR_PID="+strconv.Itoa(os.Getpid()))

                /* stdout/stderr موتور → یک لوله → فوروارد به stdout ناظر + لاگ + کشف READY */
                pr, pw, err := os.Pipe()
                if err != nil {
                        lg.Printf("ساخت لوله ناموفق: %v", err)
                        return 3
                }
                cmd.Stdout = pw
                cmd.Stderr = pw
                started := time.Now()
                if err := cmd.Start(); err != nil {
                        pr.Close()
                        pw.Close()
                        lg.Printf("اجرای موتور ناموفق: %v", err)
                        writeStartupError(root, "اجرای موتور ناموفق:\n"+err.Error())
                        return 3
                }
                pw.Close() /* نسخهٔ ناظر — فرزند dup خودش را دارد */
                app.Logf("موتور راه‌اندازی شد (pid=%d)", cmd.Process.Pid)

                /* مرگ ناظر → مرگ موتور (بدون فرایند یتیم) */
                if h, jerr := assignChildToDeathJob(cmd.Process); jerr == nil {
                        job = h
                } else {
                        lg.Printf("هشدار: انتقال موتور به Job Object ناموفق (%v)", jerr)
                }

                readyCh := make(chan int, 1)
                go func() {
                        defer pr.Close()
                        sc := bufio.NewScanner(pr)
                        for sc.Scan() {
                                line := sc.Text()
                                fmt.Println(line) /* فوروارد شفاف — تست‌ها و کنسول همان را می‌بینند */
                                lg.Printf("[موتور] %s", line)
                                if strings.HasPrefix(line, "READY {") {
                                        var p struct {
                                                Port int `json:"port"`
                                        }
                                        if jerr := json.Unmarshal([]byte(line[6:]), &p); jerr == nil && p.Port > 0 {
                                                engineURL.Store(fmt.Sprintf("http://127.0.0.1:%d/", p.Port))
                                                select {
                                                case readyCh <- p.Port:
                                                default:
                                                }
                                        }
                                }
                        }
                }()

                /* مرورگر فقط بار اول باز می‌شود؛ بعد از کرش/ریکاوری تب‌ها خودشان وصل می‌شوند */
                if first && !fl.NoBrowser && !fl.Autostarted {
                        go func() {
                                select {
                                case port := <-readyCh:
                                        openBrowser(fmt.Sprintf("http://127.0.0.1:%d/", port), lg)
                                case <-time.After(30 * time.Second):
                                        lg.Printf("هشدار: موتور در ۳۰ ثانیه READY نشد")
                                }
                        }()
                }

                waitCh := make(chan error, 1)
                go func() { waitCh <- cmd.Wait() }()

                /* حلقهٔ داخلی: تا وقتی موتور زنده است، فقط به ترِی/سیگنال/مرگ فرزند گوش می‌دهیم */
                respawn := false
        childSelect:
                for {
                        select {
                        case err := <-waitCh:
                                rc := exitCodeFromWait(err)
                                if rc == 0 || rc == ExitCodeRequested {
                                        app.Logf("موتور عمدی تمام شد (کد %d) — ناظر بسته می‌شود", rc)
                                        drainBriefly(readyCh)
                                        /* فاز ۳ VISTORA: قصد تغییر حالت از UI (مثلاً فعال‌سازی سرور).
                                           ناظر — خارج از Job Object — نمونهٔ جدید را اجرا می‌کند؛
                                           فرایندِ spawn از خود موتور، عضو Job کشته می‌شد. */
                                        if mode, ok := takeLocalRestartIntent(root); ok && mode == "server-gui" {
                                                args := []string{"--server-gui", "--data", root}
                                                if err := spawnDetachedProcess(exe, args...); err != nil {
                                                        app.Logf("== اجرای نمونهٔ جدید با حالت سرور ناموفق: %v", err)
                                                        writeStartupError(root,
                                                                "اجرای دوبارهٔ برنامه با حالت سرور ناموفق بود:\n"+err.Error()+
                                                                        "\nبرنامه را دوباره باز کنید.")
                                                } else {
                                                        app.Logf("نمونهٔ جدید با حالت سرور اجرا شد")
                                                }
                                        }
                                        return 0
                                }
                                /* خطاهای راه‌اندازیِ قطعی (۲=دیتابیس، ۳=مسیر/پورت): تلاش مجدد
                                   بی‌فایده است — همان کد بدون حلقهٔ ری‌استارت بازگشت داده می‌شود؛
                                   پیام STARTUP-ERROR.txt موتور برای کاربر موجود است. */
                                if rc == 2 || rc == 3 {
                                        app.Logf("موتور با خطای راه‌اندازی (کد %d) تمام شد — بدون راه‌اندازی مجدد", rc)
                                        drainBriefly(readyCh)
                                        return rc
                                }
                                /* کرش واقعی (سیگنال/پنیک/خطای سرور) — ریکاوری خودکار (بخش ۲) */
                                restarts++
                                if time.Since(started) >= supervisorStableWindow {
                                        bi = 0
                                } else {
                                        bi++
                                }
                                if bi > len(supervisorBackoffs) {
                                        msg := fmt.Sprintf(
                                                "موتور پس از %d راه‌اندازی مجدد متوالی روشن نشد (آخرین کد: %d).\n"+
                                                        "جزئیات در logs/engine.log — داده‌ها سالم هستند؛ از پشتیبان بازیابی کنید.",
                                                restarts, rc)
                                        app.Logf("تسلیم: %s", msg)
                                        writeStartupError(root, msg)
                                        return 4
                                }
                                backoff := supervisorBackoffs[bi-1]
                                app.Logf("موتور غیرعمدی تمام شد (کد %d، پایداری %v) — راه‌اندازی مجدد شمارهٔ %d پس از %v",
                                        rc, time.Since(started).Round(time.Second), restarts, backoff)
                                select {
                                case <-time.After(backoff):
                                case <-sigCh:
                                        app.Logf("سیگنال خروج در انتظار راه‌اندازی مجدد — ناظر بسته می‌شود")
                                        return 0
                                case <-trayExit:
                                        return 0
                                }
                                respawn = true
                                break childSelect

                        case <-sigCh:
                                app.Logf("سیگنال خروج ناظر — خاموشی تمیز موتور")
                                stopChildGracefully(cmd, root, lg, waitCh)
                                return 0

                        case <-trayExit:
                                app.Logf("«خروج کامل» از منوی ترِی — خاموشی تمیز موتور")
                                stopChildGracefully(cmd, root, lg, waitCh)
                                return 0

                        case <-trayOpen:
                                if u, ok := engineURL.Load().(string); ok && u != "" {
                                        openBrowser(u, lg)
                                }
                                continue childSelect
                        }
                }
                if !respawn {
                        return 0
                }
                first = false
        }
}

/* خاموشی تمیز فرزند: سیگنال در لینوکس، درخواست API در ویندوز؛ در نهایت kill */
func stopChildGracefully(cmd *exec.Cmd, root string, lg *log.Logger, waitCh chan error) {
        if runtime.GOOS == "windows" {
                if err := tryEngineShutdown(root, 10*time.Second, lg); err != nil {
                        lg.Printf("درخواست خاموشی API ناموفق (%v) — توقف فرایند", err)
                        _ = cmd.Process.Kill()
                }
        } else {
                _ = cmd.Process.Signal(syscall.SIGTERM)
        }
        select {
        case <-waitCh:
        case <-time.After(10 * time.Second):
                _ = cmd.Process.Kill()
                <-waitCh
        }
}

func exitCodeFromWait(err error) int {
        if err == nil {
                return 0
        }
        if ee, ok := err.(*exec.ExitError); ok {
                if st, ok := ee.Sys().(syscall.WaitStatus); ok && st.Signaled() {
                        return -1
                }
                return ee.ExitCode()
        }
        return -1
}

/* چند لحظه صبر تا فوروارد لاگ موتورِ در حال خروج تمام شود */
func drainBriefly(ch chan int) {
        select {
        case <-ch:
        case <-time.After(500 * time.Millisecond):
        }
}

/* tryEngineShutdown: درخواست خاموشی تمیز از موتور با توکن فایل قفل (بدون os.Exit) */
func tryEngineShutdown(root string, timeout time.Duration, lg *log.Logger) error {
        b, err := os.ReadFile(lockPath(root))
        if err != nil {
                return err
        }
        var l LockInfo
        if err := json.Unmarshal(b, &l); err != nil || l.Port <= 0 {
                return fmt.Errorf("قفل نامعتبر")
        }
        if l.Token == "" {
                return fmt.Errorf("موتور قدیمی بدون توکن")
        }
        req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/shutdown", l.Port), nil)
        req.Header.Set("X-LG-Token", l.Token)
        client := &http.Client{Timeout: timeout}
        resp, err := client.Do(req)
        if err != nil {
                return err
        }
        resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                return fmt.Errorf("HTTP %d", resp.StatusCode)
        }
        return nil
}
