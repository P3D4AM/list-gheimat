//go:build windows

// diskusage_windows.go — GetDiskFreeSpaceEx برای فضای دیسک
package main

import (
	"golang.org/x/sys/windows"
)

func diskUsageSys(path string) (free, total int64, err error) {
	var freeBytes, totalBytes, availBytes uint64
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	if err := windows.GetDiskFreeSpaceEx(p, &freeBytes, &totalBytes, &availBytes); err != nil {
		return 0, 0, err
	}
	return int64(freeBytes), int64(totalBytes), nil
}
