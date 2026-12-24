package term

import (
	"fmt"
	"os"
)

// The colours come from the theme (theme.go): none in a pipe, a file or CI.
func Red(s string) string    { return Theme.wrap("1;"+Theme.code(roleBad), s) }
func Green(s string) string  { return Theme.wrap("1;"+Theme.code(roleOK), s) }
func Yellow(s string) string { return Theme.paint(roleWarn, s) }
func Bold(s string) string   { return Theme.wrap("1", s) }
func Dim(s string) string    { return Theme.paint(roleDim, s) }
func Accent(s string) string { return Theme.paint(roleAccent, s) }
func Mint(s string) string   { return Theme.paint(roleOK, s) }

// Everything unbotch says goes to stderr, so piping the program's stdout still works.
func Say(s string) { fmt.Fprintln(os.Stderr, s) }
