// log.go — لاگ نصاب در %TEMP% (قابل‌خواندن پس از حذف هم)
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

var logger *log.Logger
var logFile *os.File

func logInit() {
	p := filepath.Join(os.TempDir(), "ListGheimat-setup.log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	logFile = f
	logger = log.New(f, "", log.LstdFlags)
	logger.Printf("== ListGheimat Setup %s — %s", AppVersion, time.Now().Format(time.RFC3339))
}

func logf(format string, args ...interface{}) {
	if logger != nil {
		logger.Printf(format, args...)
	} else {
		fmt.Printf(format+"\n", args...)
	}
}

func logClose() {
	if logFile != nil {
		logFile.Close()
	}
}
