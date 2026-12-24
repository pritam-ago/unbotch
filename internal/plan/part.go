package plan

import (
	"fmt"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
)

// UpSay prints one short line for a part's step.
func UpSay(p *UpPart, step, msg string) {
	mark := ""
	if term.Theme.Depth != term.DepthNone { // marks come with colour, so a verdict never rests on colour alone
		mark = stepMark(step, msg)
	}
	term.Say(term.PartLabel(p.Name, 10) + " " + term.Dim(fmt.Sprintf("%-8s", step)) + " " + mark + msg)
}

// stepMark is a check mark or a cross, and a space, for the steps that end well or badly.
func stepMark(step, msg string) string {
	plain := checks.Ansi.ReplaceAllString(msg, "")
	switch {
	case step == "ready" && !strings.Contains(plain, "isn't connected"), step == "check" && plain == "ok",
		strings.HasPrefix(plain, "passed"):
		return term.MarkOK() + " "
	case step == "skipped", step == "stopped" && !strings.HasPrefix(plain, "exit 0"),
		strings.Contains(plain, "failed"), strings.Contains(plain, "isn't connected"):
		return term.MarkBad() + " "
	}
	return ""
}

// Warn prints a warning from a part's check, and counts it.
func (p *UpPart) Warn(msg string) {
	UpSay(p, "check", msg)
	p.Warnings++
}

// UpPart is a part of the plan as unbotch up sees it.
type UpPart struct {
	*Part
	Kind     string   // "node" or "go"
	Dir      string   // the part's folder, absolute
	Root     string   // the project's folder, where RUN.md is
	Warnings int      // what its check warned about
	Found    []string // causes its steps already found, like a pinned Node version
}
