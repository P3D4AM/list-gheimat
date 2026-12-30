//go:build !windows

// guard_unix.go — قفل «یک موتور روی هر Data» (بخش ۲)
//
// flock پیشنهادی: با مرگ فرایند به‌طور خودکار آزاد می‌شود — نه کهنه می‌ماند
// نه موانع راه‌اندازی بعدی می‌سازد (برخلاف فایل قفل O_EXCL).
package main

import (
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func dataGuardPath(root string) string {
	/* بیرون از درخت‌های قابل‌تعویض؛ فایل کهنهٔ database/engine.guard
	صرفاً نادیده گرفته می‌شود و هرگونه قفل/بن‌بست ایجاد نمی‌کند. */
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
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func releaseDataGuard(f *os.File) {
	if f != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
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
