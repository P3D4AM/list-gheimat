//go:build !windows

// console_other.go — روی غیر ویندوز کنسول همیشه هست؛ نیازی به اتصال نیست.
package main

func attachParentConsole() {}
