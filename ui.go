package main

import (
	"fmt"
	"os"
	"strings"
	"time"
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

// Fix is one change unbotch can make. Safe ones may run under -y.
type Fix struct {
	Desc  string
	Keep  string // how to make a this-run-only fix permanent
	Safe  bool
	Apply func() error
}

type Diagnosis struct {
	Cause  string
	File   string
	Line   int
	Checks []string // facts verified on this machine
	Advice []string // things only the programmer can do
	Fixes  []Fix
	ok     bool
	live   bool // found while the program still runs
	echo   bool // no rule knew it: the cause only repeats the program's own error
}

func (d *Diagnosis) check(f string, a ...any) { d.Checks = append(d.Checks, fmt.Sprintf(f, a...)) }
func (d *Diagnosis) advise(f string, a ...any) {
	d.Advice = append(d.Advice, fmt.Sprintf(f, a...))
}

func (d *Diagnosis) print(took time.Duration) {
	head := red("\nWhy it failed: ")
	if d.ok {
		head = green("\nOK: ")
	} else if d.live {
		head = yellow("\nWhile it runs: ")
	}
	say(head + d.Cause)
	if d.File != "" {
		say(snippet(d.File, d.Line))
	}
	// What was checked in mint, what to do in orange, details dim: the cause stands out first.
	for _, c := range d.Checks {
		say("  " + bold(mint("checked")) + "  " + mint(c))
	}
	for _, a := range d.Advice {
		say("  " + bold(accent("try")) + "      " + accent(a))
	}
	if !d.ok && len(d.Fixes) == 0 && !d.echo && !strings.HasPrefix(d.Cause, "I don't recognise") {
		say(dim("  I can only explain this one: the change is yours to make"))
	}
	if took > 0 {
		if took < time.Millisecond {
			say(dim("  diagnosed in under 1ms"))
		} else {
			say(dim(fmt.Sprintf("  diagnosed in %s", took.Round(time.Millisecond))))
		}
	}
}

func snippet(file string, line int) string {
	name := file
	if r := relPath(file); r != "" {
		name = r
	}
	var b strings.Builder
	fmt.Fprintf(&b, "  %s:%d", name, line)
	lines := readLines(file)
	for i := line - 2; i <= line+1; i++ {
		if i < 1 || i > len(lines) {
			continue
		}
		s := fmt.Sprintf("%5d | %s", i, strings.ReplaceAll(lines[i-1], "\t", "    "))
		if i == line {
			b.WriteString("\n" + yellow("  >"+s))
		} else {
			b.WriteString("\n   " + dim(s))
		}
	}
	return b.String()
}

func readLines(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
}
