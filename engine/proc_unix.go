//go:build !windows

// proc_unix.go — کنترل فرایند فرزند در لینوکس/مک (بخش ۲)
package main

import (
	"os"
	"syscall"
)

/* مرگ ناظر → هسته خودش SIGTERM را به فرزند می‌فرستد (بدون فرایند یتیم) */
func childSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}

/* Job Object مخصوص ویندوز است؛ در یونیکس جایگزین ندارد (Pdeathsig کافی است) */
type deathJobHandle int

func assignChildToDeathJob(p *os.Process) (deathJobHandle, error) { return 0, nil }
func releaseDeathJob(h deathJobHandle)                           {}
