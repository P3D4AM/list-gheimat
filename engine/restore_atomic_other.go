//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

func retryableRestoreRenameError(err error) bool {
	return errors.Is(err, syscall.EBUSY)
}

func restoreProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func restoreProcessMatchesExecutable(pid int) bool {
	actual, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return false
	}
	expected, err := os.Executable()
	if err != nil {
		return false
	}
	actual, err = filepath.EvalSymlinks(actual)
	if err != nil {
		return false
	}
	expected, err = filepath.EvalSymlinks(expected)
	if err == nil && actual == expected {
		return true
	}
	return false
}
