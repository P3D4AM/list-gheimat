// ListGheimat Local Engine — موتور محلی نسخهٔ Portable (فاز ۲ مأموریت)
//
// یک باینری مستقل که:
//   - رابط کاربری (HTML تک‌فایل، حالت engine) را روی 127.0.0.1 سرو می‌کند
//   - داده‌ها را در SQLite (Data/database/list-gheimat.db) نگه می‌دارد
//   - عکس‌ها/پیوست‌ها را به‌صورت فایل واقعی در پوشهٔ Data ذخیره می‌کند
//   - فقط روی Loopback گوش می‌دهد و هیچ درخواست خروجی انجام نمی‌دهد
//   - با بسته‌شدن تب برنامه (قطع نبض) به‌صورت تمیز متوقف می‌شود
//
// فقط با جابه‌جایی کل پوشهٔ برنامه، همهٔ اطلاعات هم همراه آن منتقل می‌شود.
package main

import (
	"context"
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
	"sync"
	"syscall"
	"time"
)

const (
	EngineVersion = "1.2.0-rc.2"
	AppVersion    = "1.2.0-rc.2"
	APIVersion    = 1
	LockName      = "engine.lock"
	// پس از آخرین نبض UI، حداکثر این مدت صبر و سپس خروج تمیز
	DefaultIdleTimeout = 45 * time.Second
	// در صورت باز نشدن مرورگر، موتور حداکثر این مدت سرپا می‌ماند
	NoBrowserLifetime = 15 * time.Minute
)

// App نگه‌دارندهٔ اشیای به‌اشتراک‌گذاشته‌شدهٔ هندلرهاست.
type App struct {
	Store   *Store
	Root    string // ریشهٔ Data (مطلق)
	Port    int
	LogFile *os.File
	logg    *log.Logger

	beatMu      sync.Mutex
	lastBeat    time.Time
	beatStarted bool
	shutdown    chan struct{}
}

/* ثبت نبض — از چند goroutine فراخوانی می‌شود (هندلر HTTP) */
func (a *App) beat() {
	a.beatMu.Lock()
	a.lastBeat = time.Now()
	a.beatStarted = true
	a.beatMu.Unlock()
}

/* وضعیت نبض — خواندن امن از حلقهٔ اصلی */
func (a *App) beatStatus() (time.Time, bool) {
	a.beatMu.Lock()
	defer a.beatMu.Unlock()
	return a.lastBeat, a.beatStarted
}

func (a *App) Logf(format string, args ...interface{}) {
	a.logg.Printf(format, args...)
}

func main() {
	attachParentConsole() /* ویندوز: اگر از cmd اجرا شده، خروجی متن قابل دیدن باشد */
	var (
		portFlag   = flag.Int("port", 0, "پورت شنود (۰ = انتخاب خودکار)")
		dataFlag   = flag.String("data", "", "پوشهٔ Data (پیش‌فرض: کنار فایل اجرایی)")
		noBrowser  = flag.Bool("no-browser", false, "مرورگر را خودکار باز نکن (تست)")
		idleFlag   = flag.Int("idle-timeout", 0, "خروج بعد از N ثانیه بی‌نبضی؛ 0 = بدون خروج خودکار (تست)")
		showVer    = flag.Bool("version", false, "نمایش نسخه و خروج")
		restoreFlg = flag.String("restore", "", "بازیابی فایل ZIP به پوشهٔ Data و خروج (بدون UI)")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("ListGheimat Engine %s (app %s, api %d, go %s)\n", EngineVersion, AppVersion, APIVersion, runtime.Version())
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

	app := &App{Root: root, shutdown: make(chan struct{})}
	if err := app.setupLog(); err != nil {
		fatalStartup(err)
	}
	app.Logf("== ListGheimat Engine %s | data=%s", EngineVersion, root)

	// حالت بازیابی خط فرمان (دادهٔ خراب → بدون UI بازیابی کنید)
	if *restoreFlg != "" {
		res, rerr := CLIRestore(root, *restoreFlg, app.logg)
		/* نتیجه همیشه در فایل هم نوشته می‌شود (حالت GUI ویندوز کنسول ندارد) */
		resultPath := filepath.Join(root, "RESTORE-RESULT.txt")
		if rerr != nil {
			_ = os.WriteFile(resultPath, []byte("ListGheimat Engine "+EngineVersion+"\n\nبازیابی ناموفق:\n"+rerr.Error()+"\n"), 0o644)
			fmt.Fprintln(os.Stderr, "بازیابی ناموفق:", rerr)
			fmt.Fprintln(os.Stderr, "(نتیجه در فایل RESTORE-RESULT.txt هم نوشته شد)")
			os.Exit(1)
		}
		_ = os.WriteFile(resultPath, []byte(fmt.Sprintf(
			"ListGheimat Engine %s\n\nبازیابی موفق.\nمحصولات: %d — دسته‌ها: %d — فایل‌های عکس: %d\nپشتیبان پیش از بازیابی: %s\n",
			EngineVersion, res.Products, res.Categories, res.Files, res.PreRestore)), 0o644)
		fmt.Println("بازیابی موفق:", res)
		return
	}

	// هماهنگی چند‌نمونه: اگر موتور زنده‌ای روی همین Data در حال کار است، فقط مرورگر را باز کن
	if url, ok := reuseRunningEngine(root, app.logg); ok {
		fmt.Println("READY reuse " + url)
		openBrowser(url, app.logg)
		return
	}

	// دیتابیس
	store, err := openStore(root, app.logg)
	if err != nil {
		/* خرابی دیتابیس: هرگز بازنویسی بی‌سروصدا نمی‌کنیم */
		app.Logf("خطای دیتابیس: %v", err)
		writeStartupError(root, "پایگاه دادهٔ SQLite قابل بازکردن نیست (خرابی یا عدم دسترسی).\n"+
			"داده‌های شما حذف نشده‌اند. بازیابی از پشتیبان:\n"+
			"  ListGheimat.exe --restore <فایل-پشتیبان.zip>\n"+
			"جزئیات: "+err.Error())
		fmt.Fprintln(os.Stderr, "پایگاه داده باز نمی‌شود؛ فایل STARTUP-ERROR.txt را ببینید.")
		os.Exit(2)
	}
	app.Store = store

	// درگاه شبکه — فقط Loopback
	addr := "127.0.0.1:" + strconv.Itoa(*portFlag)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		store.Close()
		fatalStartup(fmt.Errorf("گرفتن پورت ناموفق: %w", err))
	}
	app.Port = ln.Addr().(*net.TCPAddr).Port

	// قفل/نشانی
	lock := LockInfo{Port: app.Port, PID: os.Getpid(), Started: time.Now().Format(time.RFC3339)}
	if err := writeLock(root, lock); err != nil {
		store.Close()
		fatalStartup(fmt.Errorf("نوشتن قفل ناموفق: %w", err))
	}

	srv := &http.Server{Handler: app.buildHandler()}

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			app.Logf("خطای سرور: %v", err)
			close(app.shutdown)
		}
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", app.Port)
	app.Logf("سرور آماده روی %s", url)
	fmt.Printf("READY {\"port\":%d}\n", app.Port) // قابل‌خواندن برای تست‌ها

	if !*noBrowser {
		openBrowser(url, app.logg)
	} else {
		/* در حالت بدون مرورگر، بعد از مهلت طولانی خودکار بسته شو */
		go func() {
			time.Sleep(NoBrowserLifetime)
			select {
			case <-app.shutdown:
			default:
				app.Logf("خروج خودکار (بدون مرورگر و بدون نبض)")
				close(app.shutdown)
			}
		}()
	}

	// خروج تمیز: سیگنال یا قطع نبض
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	idleTimeout := DefaultIdleTimeout
	if *idleFlag > 0 {
		idleTimeout = time.Duration(*idleFlag) * time.Second
	} else if *idleFlag < 0 {
		idleTimeout = 0 // بدون خروج خودکار
	}

	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-sigCh:
			app.Logf("سیگنال خروج دریافت شد")
			goto done
		case <-app.shutdown:
			goto done
		case <-tick.C:
			lastBeat, started := app.beatStatus()
			if idleTimeout > 0 && started && time.Since(lastBeat) > idleTimeout {
				app.Logf("نبض UI قطع شد — خروج تمیز")
				goto done
			}
		}
	}
done:
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	store.Close()
	_ = os.Remove(filepath.Join(root, LockName))
	app.Logf("موتور بسته شد.")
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
	return filepath.Join(filepath.Dir(exe), "Data"), nil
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
	// تنظیمات اولیهٔ موتور (settings/preferences.json)
	pref := filepath.Join(root, "settings", "preferences.json")
	if _, err := os.Stat(pref); os.IsNotExist(err) {
		content := fmt.Sprintf("{\n  \"engineVersion\": %q,\n  \"appVersion\": %q,\n  \"createdAt\": %q\n}\n",
			EngineVersion, AppVersion, time.Now().UTC().Format(time.RFC3339))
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

/* قفل موتور + تشخیص نمونهٔ زندهٔ قبلی روی همان Data */
type LockInfo struct {
	Port    int    `json:"port"`
	PID     int    `json:"pid"`
	Started string `json:"started"`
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
			[]byte("ListGheimat Engine "+EngineVersion+"\n\n"+err.Error()+"\n"), 0o644)
	}
	os.Exit(3)
}

func writeStartupError(root, msg string) {
	path := filepath.Join(root, "STARTUP-ERROR.txt")
	_ = os.WriteFile(path, []byte("ListGheimat Engine "+EngineVersion+"\n\n"+msg+"\n"), 0o644)
}
