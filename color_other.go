//go:build !windows

package main

import "os"

// coloursWork: terminals on Linux and macOS understand colour codes.
func coloursWork(f *os.File) bool { return true }
