//go:build windows

package main

import "os"

func osExecutable() (string, error) { return os.Executable() }
