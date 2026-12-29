//go:build !windows

// dialog_other.go — جایگزین غیرویندوزیِ پیام راه‌اندازی (چاپ در stderr)
package main

import (
        "fmt"
        "os"
)

func showStartupMessage(title, text string) {
        fmt.Fprintln(os.Stderr, title)
        fmt.Fprintln(os.Stderr, text)
}
