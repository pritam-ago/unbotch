package main

import (
	"fmt"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
)

// upSay prints one short line for a part's step.
func upSay(p *upPart, step, msg string) {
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

// warn prints a warning from a part's check, and counts it.
func (p *upPart) warn(msg string) {
	upSay(p, "check", msg)
	p.warnings++
}

// upPart is a part of the plan as unbotch up sees it.
type upPart struct {
	*Part
	kind     string   // "node" or "go"
	dir      string   // the part's folder, absolute
	root     string   // the project's folder, where RUN.md is
	warnings int      // what its check warned about
	found    []string // causes its steps already found, like a pinned Node version
}
