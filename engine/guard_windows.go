//go:build windows

// guard_windows.go — قفل «یک موتور روی هر Data» در ویندوز (بخش ۲)
//
// LockFileEx انحصاری و بدون انتظار روی کل فایل نگهبان؛ با بسته‌شدن handle
// (شامل مرگ فرایند) به‌طور خودکار آزاد می‌شود.
package main

import (
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procLockFileEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("LockFileEx")

const (
	lockfileFailImmediately = 0x00000001
	lockfileExclusiveLock   = 0x00000002
)

func dataGuardPath(root string) string {
	/* بیرون از database/images/...: Restore می‌تواند درخت‌ها را Rename کند
	در حالی که این handle عمداً تا پایان موتور باز می‌ماند. */
	return filepath.Join(root, "data.guard.lock")
}

func acquireDataGuard(root string) (*os.File, error) {
	return acquireFileLock(dataGuardPath(root))
}

func acquireFileLock(p string) (*os.File, error) {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	ol := &syscall.Overlapped{}
	r1, _, e1 := procLockFileEx.Call(uintptr(f.Fd()),
		uintptr(lockfileExclusiveLock|lockfileFailImmediately), 0,
		0xFFFFFFFF, 0, uintptr(unsafe.Pointer(ol)))
	if r1 == 0 {
		f.Close()
		if e1 != nil && e1 != windows.ERROR_SUCCESS {
			return nil, e1
		}
		return nil, syscall.EINVAL
	}
	return f, nil
}

func releaseDataGuard(f *os.File) {
	if f != nil {
		f.Close() /* بستن handle، قفل را آزاد می‌کند */
	}
}

/*
	acquireDataGuardWait — (مأموریت GUI) تلاش دوره‌ای برای قفل تا آزادشدن آن

(فرزند بازاجرای سرور). شکست = انقضای مهلت با آخرین خطا.
*/
func acquireDataGuardWait(root string, timeout time.Duration) (*os.File, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		f, err := acquireDataGuard(root)
		if err == nil {
			return f, nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return nil, lastErr
		}
		time.Sleep(200 * time.Millisecond)
	}
}
