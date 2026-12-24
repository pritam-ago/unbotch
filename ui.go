package main

import (
	"fmt"
	"os"
)

// The colours come from the theme (theme.go): none in a pipe, a file or CI.
func red(s string) string    { return theme.wrap("1;"+theme.code(roleBad), s) }
func green(s string) string  { return theme.wrap("1;"+theme.code(roleOK), s) }
func yellow(s string) string { return theme.paint(roleWarn, s) }
func bold(s string) string   { return theme.wrap("1", s) }
func dim(s string) string    { return theme.paint(roleDim, s) }
func accent(s string) string { return theme.paint(roleAccent, s) }
func mint(s string) string   { return theme.paint(roleOK, s) }

// Everything unbotch says goes to stderr, so piping the program's stdout still works.
func say(s string) { fmt.Fprintln(os.Stderr, s) }
