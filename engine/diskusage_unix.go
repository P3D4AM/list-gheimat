//go:build !windows

// diskusage_unix.go — statfs برای فضای دیسک
package main

import (
	"syscall"
	"unsafe"
)

type statfsT struct {
	Bsize  int64
	Blocks uint64
	Bfree  uint64
}

func diskUsageSys(path string) (free, total int64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	bsize := int64(st.Bsize)
	if bsize <= 0 {
		bsize = 1
	}
	free = int64(st.Bfree) * bsize
	total = int64(st.Blocks) * bsize
	_ = unsafe.Pointer(nil)
	return free, total, nil
}
