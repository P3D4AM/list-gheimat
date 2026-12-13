//go:build !windows

// proc_unix.go — کنترل فرایند فرزند در لینوکس/مک (بخش ۲)
package main

import (
	"os"
	"syscall"
	"time"
)

/* مرگ ناظر → هسته خودش SIGTERM را به فرزند می‌فرستد (بدون فرایند یتیم) */
func childSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}

/* Job Object مخصوص ویندوز است؛ در یونیکس جایگزین ندارد (Pdeathsig کافی است) */
type deathJobHandle int

func assignChildToDeathJob(p *os.Process) (deathJobHandle, error) { return 0, nil }
func releaseDeathJob(h deathJobHandle)                           {}

/* waitProcessGone — تا پایان فرایند والد (بازاجرای سرور) صبر کن؛
قفل Data والد پیش از شروع فرزند آزاد می‌شود. */
func waitProcessGone(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	sig := syscall.Signal(0)
	for time.Now().Before(deadline) {
		p, err := os.FindProcess(pid)
		if err != nil || p.Signal(sig) != nil {
			return true /* والد تمام شده است */
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}
