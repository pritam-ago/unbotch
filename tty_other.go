//go:build !windows

package main

import "os"

// isTTY says whether f is a terminal.
func isTTY(f *os.File) bool {
	st, err := f.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull) // the null device looks like a terminal but isn't one
	return err != nil || !os.SameFile(st, null)
}
