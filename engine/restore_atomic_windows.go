//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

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

func restoreProcessMatchesExecutable(pid int) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return false
	}
	actual, err := filepath.EvalSymlinks(windows.UTF16ToString(buf[:size]))
	if err != nil {
		actual = windows.UTF16ToString(buf[:size])
	}
	expected, err := filepath.EvalSymlinks(exe)
	if err != nil {
		expected = exe
	}
	return strings.EqualFold(actual, expected)
}
