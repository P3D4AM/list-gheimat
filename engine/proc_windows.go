//go:build windows

// proc_windows.go — کنترل فرایند فرزند در ویندوز (بخش ۲)
//
// Job Object با JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE: اگر ناظر به هر دلیلی
// از بین برود (حتی Task Manager روی ناظر)، هسته موتور را هم جمع می‌کند —
// هیچ فرایند یتیمی روی پورت/داده باقی نمی‌ماند.
package main

import (
        "os"
        "syscall"
        "time"
        "unsafe"

        "golang.org/x/sys/windows"
)

type deathJobHandle windows.Handle

func childSysProcAttr() *syscall.SysProcAttr {
        return &syscall.SysProcAttr{HideWindow: true} /* بدون فلش پنجرهٔ کنسول اضافه */
}

func assignChildToDeathJob(p *os.Process) (deathJobHandle, error) {
        job, err := windows.CreateJobObject(nil, nil)
        if err != nil {
                return 0, err
        }
        var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
        info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
        if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
                uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
                windows.CloseHandle(job)
                return 0, err
        }
        /* پروسهٔ فرزند باید قبل از هر کد دیگر داخل Job باشد */
        const access = windows.PROCESS_SET_QUOTA | windows.PROCESS_TERMINATE
        h, err := windows.OpenProcess(access, false, uint32(p.Pid))
        if err != nil {
                windows.CloseHandle(job)
                return 0, err
        }
        if err := windows.AssignProcessToJobObject(job, h); err != nil {
                windows.CloseHandle(h)
                windows.CloseHandle(job)
                return 0, err
        }
        windows.CloseHandle(h) /* فرزند خودش مرجع Job را نگه می‌دارد */
        return deathJobHandle(job), nil
}

func releaseDeathJob(h deathJobHandle) {
        if h != 0 {
                windows.CloseHandle(windows.Handle(h)) /* بستن = جمع‌کردن موتور باقی‌مانده */
        }
}

/* waitProcessGone — تا پایان فرایند والد صبر کن (بازاجرای سرور) */
func waitProcessGone(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		if err != nil || h == 0 {
			return true
		}
		windows.CloseHandle(h)
		time.Sleep(150 * time.Millisecond)
	}
	return false
}
