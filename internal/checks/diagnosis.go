// Package checks looks at the machine before unbotch says anything: ports, processes, files and tools,
// and "couldn't check" when it can't tell. A Diagnosis, with its Fixes, is how the answer is given.
package checks

import (
	"fmt"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/term"
)

type Options struct{ Yes, Dry bool }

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
	Ok     bool
	Live   bool // found while the program still runs
	Echo   bool // no rule knew it: the cause only repeats the program's own error
}

func (d *Diagnosis) Check(f string, a ...any) { d.Checks = append(d.Checks, fmt.Sprintf(f, a...)) }

func (d *Diagnosis) Advise(f string, a ...any) {
	d.Advice = append(d.Advice, fmt.Sprintf(f, a...))
}

func (d *Diagnosis) Print(took time.Duration) {
	head := term.Red("\nWhy it failed: ")
	if d.Ok {
		head = term.Green("\nOK: ")
	} else if d.Live {
		head = term.Yellow("\nWhile it runs: ")
	}
	term.Say(head + d.Cause)
	if d.File != "" {
		term.Say(snippet(d.File, d.Line))
	}
	// What was checked in mint, what to do in orange, details dim: the cause stands out first.
	for _, c := range d.Checks {
		term.Say("  " + term.Bold(term.Mint("checked")) + "  " + term.Mint(c))
	}
	for _, a := range d.Advice {
		term.Say("  " + term.Bold(term.Accent("try")) + "      " + term.Accent(a))
	}
	if !d.Ok && len(d.Fixes) == 0 && !d.Echo && !strings.HasPrefix(d.Cause, "I don't recognise") {
		term.Say(term.Dim("  I can only explain this one: the change is yours to make"))
	}
	if took > 0 {
		if took < time.Millisecond {
			term.Say(term.Dim("  diagnosed in under 1ms"))
		} else {
			term.Say(term.Dim(fmt.Sprintf("  diagnosed in %s", took.Round(time.Millisecond))))
		}
	}
}

func snippet(file string, line int) string {
	name := file
	if r := RelPath(file); r != "" {
		name = r
	}
	var b strings.Builder
	fmt.Fprintf(&b, "  %s:%d", name, line)
	lines := ReadLines(file)
	for i := line - 2; i <= line+1; i++ {
		if i < 1 || i > len(lines) {
			continue
		}
		s := fmt.Sprintf("%5d | %s", i, strings.ReplaceAll(lines[i-1], "\t", "    "))
		if i == line {
			b.WriteString("\n" + term.Yellow("  >"+s))
		} else {
			b.WriteString("\n   " + term.Dim(s))
		}
	}
	return b.String()
}

// askFix offers one fix. Without anyone to answer, it says how to get it applied.
func askFix(f Fix) term.Answer {
	note := ""
	if !f.Safe {
		note = term.Yellow(" (check this one first)")
	}
	term.Say("\n" + term.Bold("Fix: ") + f.Desc + note)
	a := term.Questions.Confirm("Apply it and run again?")
	if a == term.NoOne {
		how := ", or use -y for safe fixes"
		if !f.Safe {
			how = ": this one always asks first"
		}
		term.Say(term.Dim("Not applied. Run it in a terminal" + how + "."))
	}
	return a
}

// ChooseFix picks the fix to apply: the first safe one under -y, or the first the user
// accepts. A refused fix isn't offered again. It returns nil when every fix was refused,
// or nobody is there to answer.
func ChooseFix(d *Diagnosis, tried map[string]bool, o Options) *Fix {
	for i := range d.Fixes {
		f := &d.Fixes[i]
		if tried[f.Desc] {
			continue
		}
		if o.Yes && f.Safe {
			return f
		}
		switch askFix(*f) {
		case term.Yes:
			return f
		case term.NoOne:
			return nil
		}
		tried[f.Desc] = true
	}
	return nil
}
