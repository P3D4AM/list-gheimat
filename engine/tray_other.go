//go:build !windows

// tray_other.go — ترِی فقط ویندوز است (بخش ۴)؛ در لینوکس/تست‌ها no-op
package main

import "log"

func startTray(getURL func() string, onOpen func(), onExit func(), lg *log.Logger) {
	/* عمداً خالی — ناظر بدون ترِی همان رفتار را دارد */
}
