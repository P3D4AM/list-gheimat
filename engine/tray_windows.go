//go:build windows

// tray_windows.go — آیکون کنار ساعت (System Tray) — بخش ۴ مأموریت
//
// بدون کتابخانهٔ خارجی و بدون CGO: فراخوانی مستقیم user32/shell32.
//   کلیک چپ / دوبارکلیک → باز کردن برنامه (مرورگر روی آدرس پایدار موتور)
//   کلیک راست         → منو: «باز کردن برنامه» / «خروج کامل»
//
// اصل طراحی: ترِی «امکان» است نه «قید بقای» ناظر — اگر هر مرحله‌ای خطا کند،
// فقط لاگ می‌شود و برنامهٔ سرپا می‌ماند (recover کامل حلقه).
package main

import (
        "log"
        "os"
        "sync/atomic"
        "syscall"
        "unsafe"

        "golang.org/x/sys/windows"
)

var (
        dllUser32  = windows.NewLazySystemDLL("user32.dll")
        dllShell32 = windows.NewLazySystemDLL("shell32.dll")
        dllKernel  = windows.NewLazySystemDLL("kernel32.dll")

        procRegisterClassEx   = dllUser32.NewProc("RegisterClassExW")
        procCreateWindowEx    = dllUser32.NewProc("CreateWindowExW")
        procDefWindowProc    = dllUser32.NewProc("DefWindowProcW")
        procGetMessage       = dllUser32.NewProc("GetMessageW")
        procTranslateMessage = dllUser32.NewProc("TranslateMessage")
        procDispatchMessage  = dllUser32.NewProc("DispatchMessageW")
        procPostQuitMessage  = dllUser32.NewProc("PostQuitMessage")
        procShellNotifyIcon  = dllShell32.NewProc("Shell_NotifyIconW")
        procCreateIcon       = dllUser32.NewProc("CreateIcon")
        procLoadImage        = dllUser32.NewProc("LoadImageW")
        procGetSystemMetrics  = dllUser32.NewProc("GetSystemMetrics")
        procCreatePopupMenu  = dllUser32.NewProc("CreatePopupMenu")
        procAppendMenu       = dllUser32.NewProc("AppendMenuW")
        procTrackPopupMenu   = dllUser32.NewProc("TrackPopupMenu")
        procDestroyMenu      = dllUser32.NewProc("DestroyMenu")
        procSetForegroundWnd = dllUser32.NewProc("SetForegroundWindow")
        procGetCursorPos     = dllUser32.NewProc("GetCursorPos")
        procGetModuleHandle  = dllKernel.NewProc("GetModuleHandleW")
)

/* چیدمان x64 — user32 در ساختارهای خودش این‌گونه است (POINT/MSG در x/sys نیستند) */
type winPoint struct{ X, Y int32 }
type winMsg struct {
        Hwnd    windows.Handle
        Message uint32
        _       uint32 /* پرش تراز به wParam */
        WParam  uintptr
        LParam  uintptr
        Time    uint32
        Pt      winPoint
        _       uint32 /* تا مجموع ۴۸ بایت مثل MSG ویندوز */
}

const (
        nimAdd    = 0
        nimDelete = 2
        nifMessage = 0x1
        nifIcon   = 0x2
        nifTip    = 0x4

        wmDestroy        = 0x0002
        wmUser           = 0x0400
        wmTrayCallback   = wmUser + 1
        wmLButtonUp      = 0x0202
        wmRButtonUp      = 0x0205
        wmLButtonDblClk  = 0x0203

        mfString    = 0x0
        mfSeparator = 0x800
        tpmRightButton = 0x2
        tpmReturnCmd   = 0x100
)

/* NOTIFYICONDATA (چیدمان x64 — ترتیب فیلدها همان MSVC است) */
type notifyIconData struct {
        CbSize           uint32
        HWnd             windows.Handle
        UID              uint32
        UFlags           uint32
        UCallbackMessage uint32
        HIcon            windows.Handle
        SzTip            [128]uint16
        DwState          uint32
        DwStateMask      uint32
        SzInfo           [256]uint16
        UVersion         uint32
        SzInfoTitle      [64]uint16
        DwInfoFlags      uint32
        GuidItem         windows.GUID
        HBalloonIcon     windows.Handle
}

/* WNDCLASSEX (چیدمان x64) */
type wndClassEx struct {
        CbSize        uint32
        Style         uint32
        LpfnWndProc   uintptr
        CbClsExtra    int32
        CbWndExtra    int32
        HInstance     windows.Handle
        HIcon         windows.Handle
        HCursor       windows.Handle
        HbrBackground windows.Handle
        LpszMenuName  *uint16
        LpszClassName *uint16
        HIconSm       windows.Handle
}

var trayState struct {
        inited int32
        hwnd   windows.Handle
        onOpen func()
        onExit func()
}

func utf16Ptr(s string) *uint16 {
        p, err := windows.UTF16PtrFromString(s)
        if err != nil {
                return nil
        }
        return p
}

func trayWndProc(hwnd uintptr, msg uintptr, wp uintptr, lp uintptr) uintptr {
        switch msg {
        case uintptr(wmDestroy):
                nidDelete()
                procPostQuitMessage.Call(0)
                return 0
        case uintptr(wmTrayCallback):
                switch lp {
                case uintptr(wmLButtonUp), uintptr(wmLButtonDblClk):
                        safeCall(trayState.onOpen)
                        return 0
                case uintptr(wmRButtonUp):
                        showTrayMenu(windows.Handle(hwnd))
                        return 0
                }
        }
        r, _, _ := procDefWindowProc.Call(hwnd, msg, wp, lp)
        return r
}

func safeCall(f func()) {
        defer func() {
                if r := recover(); r != nil {
                        log.Printf("ترِی: خطای داخلی (نادیده گرفته شد): %v", r)
                }
        }()
        if f != nil {
                f()
        }
}

func showTrayMenu(hwnd windows.Handle) {
        hMenu, _, _ := procCreatePopupMenu.Call()
        if hMenu == 0 {
                return
        }
        defer procDestroyMenu.Call(hMenu)
        procAppendMenu.Call(hMenu, uintptr(mfString), 1, uintptr(unsafe.Pointer(utf16Ptr("باز کردن برنامه"))))
        procAppendMenu.Call(hMenu, uintptr(mfSeparator), 0, 0)
        procAppendMenu.Call(hMenu, uintptr(mfString), 2, uintptr(unsafe.Pointer(utf16Ptr("خروج کامل"))))
        var pt winPoint
        procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
        procSetForegroundWnd.Call(uintptr(hwnd))
        cmd, _, _ := procTrackPopupMenu.Call(hMenu,
                uintptr(tpmRightButton|tpmReturnCmd),
                uintptr(int32(pt.X)), uintptr(int32(pt.Y)), 0, uintptr(hwnd), 0)
        switch cmd {
        case 1:
                safeCall(trayState.onOpen)
        case 2:
                safeCall(trayState.onExit)
        }
}

func nidDelete() {
        nid := notifyIconData{}
        nid.CbSize = uint32(unsafe.Sizeof(nid))
        nid.HWnd = trayState.hwnd
        procShellNotifyIcon.Call(uintptr(nimDelete), uintptr(unsafe.Pointer(&nid)))
}

/* آیکون ترِی VISTORA — از منبع تعبیه‌شدهٔ خود EXE (RT_GROUP_ICON "APP" از
 * tools/make_syso.sh) با اندازهٔ کوچک سیستم بارگذاری می‌شود؛ اگر منبع نبود
 * (بیلد توسعه‌ای بدون syso) به آیکون تک‌رنگ ۳۲×۳۲ قدیمی برمی‌گردیم. */
func makeTrayIcon(hInst windows.Handle) windows.Handle {
        const imageIcon = 1
        const smCxSmIcon, smCySmIcon = 49, 50
        cx, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
        cy, _, _ := procGetSystemMetrics.Call(smCySmIcon)
        name, err := windows.UTF16PtrFromString("APP")
        if err == nil {
            if h, _, _ := procLoadImage.Call(
                uintptr(hInst), uintptr(unsafe.Pointer(name)), imageIcon,
                cx, cy, 0); h != 0 {
                return windows.Handle(h)
            }
        }
        return makeListIconFallback(hInst)
}

/* آیکون تک‌رنگ ۳۲×۳۲ «لیست» (سه نوار افقی) — جایگزین وقتی منبع آیکون EXE نباشد */
func makeListIconFallback(hInst windows.Handle) windows.Handle {
        var andMask, xorMask [32]uint16
        for row := 0; row < 32; row++ {
                var bits uint16 = 0xFFFF /* همه سفید */
                if (row >= 8 && row <= 11) || (row >= 16 && row <= 19) || (row >= 24 && row <= 27) {
                        bits = 0xFF00 /* بیت‌های ۸..۱۵ صفر → نوار مشکی در ستون‌های میانی */
                }
                xorMask[row] = bits
                andMask[row] = 0 /* همه‌جا مات */
        }
        h, _, _ := procCreateIcon.Call(
                uintptr(hInst), 32, 32, 1, 1,
                uintptr(unsafe.Pointer(&andMask[0])), uintptr(unsafe.Pointer(&xorMask[0])))
        return windows.Handle(h)
}

func startTray(getURL func() string, onOpen func(), onExit func(), lg *log.Logger) {
        if lg == nil {
                lg = log.Default()
        }
        if !atomic.CompareAndSwapInt32(&trayState.inited, 0, 1) {
                return
        }
        trayState.onOpen = onOpen
        trayState.onExit = onExit

        go func() {
                defer func() {
                        if r := recover(); r != nil {
                                lg.Printf("ترِی غیرفعال شد (خطای داخلی): %v", r)
                        }
                }()

                hInst, _, _ := procGetModuleHandle.Call(0)
                className := utf16Ptr("VISTORATrayWnd")
                wc := wndClassEx{}
                wc.CbSize = uint32(unsafe.Sizeof(wc))
                wc.LpfnWndProc = syscall.NewCallback(trayWndProc)
                wc.HInstance = windows.Handle(hInst)
                wc.LpszClassName = className
                if r, _, _ := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
                        lg.Printf("ترِی: RegisterClassEx ناموفق")
                        return
                }
                /* پنجرهٔ سطح‌بالا و هرگز نمایان‌نشده — فقط برای پیام‌های آیکون */
                hwnd, _, _ := procCreateWindowEx.Call(0,
                        uintptr(unsafe.Pointer(className)),
                        uintptr(unsafe.Pointer(utf16Ptr("VISTORA"))),
                        0 /* WS_OVERLAPPED — بدون WS_VISIBLE */,
                        0, 0, 0, 0, 0, 0, uintptr(hInst), 0)
                if hwnd == 0 {
                        lg.Printf("ترِی: CreateWindow ناموفق")
                        return
                }
                trayState.hwnd = windows.Handle(hwnd)

                icon := makeTrayIcon(windows.Handle(hInst))
                nid := notifyIconData{}
                nid.CbSize = uint32(unsafe.Sizeof(nid))
                nid.HWnd = windows.Handle(hwnd)
                nid.UFlags = nifMessage | nifTip
                if icon != 0 {
                        nid.UFlags |= nifIcon
                        nid.HIcon = icon
                } else {
                        lg.Printf("ترِی: CreateIcon ناموفق — آیکون بدون تصویر")
                }
                nid.UCallbackMessage = wmTrayCallback
                if tip, err := windows.UTF16FromString("ویستورا — موتور محلی فعال"); err == nil {
                        copy(nid.SzTip[:], tip)
                }
                if r, _, _ := procShellNotifyIcon.Call(uintptr(nimAdd), uintptr(unsafe.Pointer(&nid))); r == 0 {
                        lg.Printf("ترِی: افزودن آیکون ناموفق (شاید سشن بدون ترِی باشد) — برنامه بدون آیکون ادامه می‌دهد")
                } else {
                        lg.Printf("ترِی فعال شد (pid=%d)", os.Getpid())
                }

                /* حلقهٔ پیام مخصوص این goroutine */
                var msg winMsg
                for {
                        r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
                        if r == 0 || r == ^uintptr(0) { /* WM_QUIT یا خطا */
                                break
                        }
                        procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
                        procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
                }
        }()
}
