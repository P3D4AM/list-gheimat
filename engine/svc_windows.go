//go:build windows

// svc_windows.go — پشتیبانی واقعی Windows Service (مأموریت ۸)
//
// پیش از این، فایل BAT نصب با «sc create» فقط EXE را ثبت می‌کرد؛ ثبتِ صرف
// به معنی سرویس واقعی نیست: فرایند باید پروتکل Service Control Manager را
// پاسخ دهد (Start/Stop/Shutdown) وگرنه SCM پس از ~30 ثانیه آن را Timed-Out
// می‌زند و Restart Policy هم کار نمی‌کند.
//
// اینجا با golang.org/x/sys/windows/svc:
//   - IsWindowsService: تشخیص اجرای سرویس از اجرای عادی (تعاملی)
//   - svc.Run: ثبت Handler و پاسخ به Stop/Shutdown (خاموشی تمیز سرور)
//   - Stop/Shutdown → همان مسیر خروج مشترک (runServerCore + extraStop)؛
//     پس سیگنال، API Shutdown و SCM هر سه یک رفتار تمیز دارند (مأموریت ۸.۱)
//   - گزارش‌های سرویس در Windows Event Log (Application) + logs/engine.log
package main

import (
        "fmt"
        "time"

        "golang.org/x/sys/windows/svc"
        "golang.org/x/sys/windows/svc/eventlog"
)

const svcName = "VISTORA"

func isWindowsService() bool {
        is, err := svc.IsWindowsService()
        if err != nil {
                return false
        }
        return is
}

/* runAsWindowsService — اجرای هستهٔ سرور زیر چرخهٔ عمر SCM */
func runAsWindowsService(app *App, root string, portFlag int) int {
        /* ثبت منبع رویداد (idempotent) تا گزارش‌ها در Event Viewer دیده شوند */
        _ = eventlog.InstallAsEventCreate(svcName, eventlog.Error|eventlog.Warning|eventlog.Info)
        elog, err := eventlog.Open(svcName)
        if err != nil {
                elog = nil /* Event Log در دسترس نیست — لاگ فایل کافی است */
        }
        if elog != nil {
                defer elog.Close()
                _ = elog.Info(1, fmt.Sprintf("سرویس VISTORA (%s) شروع شد", EngineVersion))
        }
        h := &lgService{app: app, root: root, portFlag: portFlag, elog: elog}
        if err := svc.Run(svcName, h); err != nil {
                if elog != nil {
                        _ = elog.Error(3, "خطای اجرای سرویس: "+err.Error())
                }
                app.Logf("خطای سرویس ویندوز: %v", err)
                return 1
        }
        if elog != nil {
                _ = elog.Info(1, "سرویس VISTORA متوقف شد")
        }
        return 0
}

type lgService struct {
        app      *App
        root     string
        portFlag int
        elog     *eventlog.Log
}

/*
Execute — قرارداد SCM.

        AcceptStop و AcceptShutdown: درخواست‌های SCM را می‌پذیریم.
        Stop → بستن extraStop → خاموشی تمیز هستهٔ سرور (همان مسیر سیگنال/API).
        خروج غیرصفر هسته → گزارش در Event Log؛ Restart Policy خود SCM
        (sc failure ... actions= restart/…) سرور را دوباره بالا می‌آورد (مأموریت ۸:
        بازیابی پس از Crash).
*/
func (s *lgService) Execute(args []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
        const accepts = svc.AcceptStop | svc.AcceptShutdown
        status <- svc.Status{State: svc.StartPending, WaitHint: 30000}

        stopCh := make(chan struct{})
        exitCh := make(chan int, 1)
        go func() { exitCh <- runServerCore(s.app, s.root, s.portFlag, stopCh) }()

        /* (۳.۰.۱) RUNNING را فقط پس از «واقعاً آماده‌شدن» Listener اعلام کن.
           پیش‌تر یک خواب ثابت ۱٫۵ ثانیه‌ای داشتیم؛ در فاصلهٔ میان بالا آمدن
           شنود و اعلام RUNNING، سرویس در SCM «START_PENDING / NOT_STOPPABLE»
           می‌ماند و توقف/حذف فوری (تست، حذف‌کننده، ادمین) با خطای
           «سرویس اکنون دستور توقف را نمی‌پذیرد» رد می‌شد. اکنون تا ۳۰ ثانیه
           روی healthAlive می‌پاییم؛ اگر هسته پیش از آماده‌شدن خارج شود، همان
           کد را گزارش می‌کنیم. */
        readyDeadline := time.Now().Add(30 * time.Second)
        for time.Now().Before(readyDeadline) {
                select {
                case code := <-exitCh:
                        status <- svc.Status{State: svc.Stopped}
                        if s.elog != nil {
                                _ = s.elog.Error(4, fmt.Sprintf("سرور پیش از آماده‌شدن با کد %d خارج شد", code))
                        }
                        return false, uint32(code)
                default:
                }
                if healthAlive(s.root) {
                        break
                }
                time.Sleep(100 * time.Millisecond)
        }
        status <- svc.Status{State: svc.Running, Accepts: accepts}

        for {
                select {
                case c := <-req:
                        switch c.Cmd {
                        case svc.Interrogate:
                                status <- c.CurrentStatus
                        case svc.Stop, svc.Shutdown:
                                if s.elog != nil {
                                        _ = s.elog.Info(1, "درخواست توقف سرویس از SCM")
                                }
                                status <- svc.Status{State: svc.StopPending, WaitHint: 30000}
                                close(stopCh) /* خاموشی تمیز هستهٔ سرور */
                                code := <-exitCh
                                status <- svc.Status{State: svc.Stopped}
                                return false, uint32(code)
                        default:
                                /* Pause/Continue و غیره پشتیبانی نمی‌شود */
                        }
                case code := <-exitCh:
                        /* هستهٔ سرور خودش خارج شد (خطا/خاموشی API) */
                        status <- svc.Status{State: svc.Stopped}
                        if code != 0 && s.elog != nil {
                                _ = s.elog.Error(4, fmt.Sprintf("سرور با کد %d خارج شد", code))
                        }
                        return false, uint32(code)
                }
        }
}
