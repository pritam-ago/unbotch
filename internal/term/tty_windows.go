package term

import (
	"os"
	"syscall"
)

// IsTTY says whether f is a console. GetConsoleMode only works on a real console: NUL, pipes and
// files fail it. (Go's stat of NUL and of a console both have no file ID, so comparing them
// with os.SameFile, as on other systems, says every console is NUL.)
func IsTTY(f *os.File) bool {
	var mode uint32
	return syscall.GetConsoleMode(syscall.Handle(f.Fd()), &mode) == nil
}
