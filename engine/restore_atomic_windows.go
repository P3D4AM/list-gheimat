//go:build windows

package main

import (
	"errors"

	"golang.org/x/sys/windows"
)

func retryableRestoreRenameError(err error) bool {
	/* os.Open در ویندوز FILE_SHARE_DELETE ندارد؛ Reader کوتاه Journal ممکن
	   است MoveFileEx را لحظه‌ای با Sharing Violation رد کند. */
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

func restoreProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}
