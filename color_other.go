//go:build !windows

package main

import "os"

// coloursWork: terminals on Linux and macOS understand colour codes.
func coloursWork(f *os.File) bool { return true }

// consoleUTF8 only matters on Windows.
func consoleUTF8() bool { return true }
