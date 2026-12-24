package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/term"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// counting answers through a real terminal reading input, and counts the questions.
type counting struct {
	term   *term.Terminal
	asked  []string
	waited []string
}

func (c *counting) Confirm(q string) term.Answer {
	c.asked = append(c.asked, q)
	return c.term.Confirm(q)
}

func (c *counting) Wait(msg string) bool {
	c.waited = append(c.waited, msg)
	return c.term.Wait(msg)
}

// withInput answers this test's questions from input, as typed at a terminal.
// "" is the end of input: nobody is there to answer.
func withInput(t *testing.T, input string) *counting {
	c := &counting{term: &term.Terminal{In: strings.NewReader(input), Tty: true}}
	old := term.Questions
	term.Questions = c
	t.Cleanup(func() { term.Questions = old })
	return c
}

// typed is someone at a terminal, one action per read.
func typed(t *testing.T, steps ...func() string) *counting {
	in := typing(steps)
	q := &counting{term: &term.Terminal{In: &in, Tty: true}}
	old := term.Questions
	term.Questions = q
	t.Cleanup(func() { term.Questions = old })
	return q
}

func key(s string) func() string { return func() string { return s } }

// shopParts is a project with one part whose .env names services at free ports.
func shopParts(t *testing.T, env string, files map[string]string) []*plan.UpPart {
	all := map[string]string{"api/package.json": `{"name":"api"}`, "api/.env": env}
	for k, v := range files {
		all[k] = v
	}
	root := testkit.Setup(t, all)
	p := &plan.UpPart{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js"}, Kind: "node", Dir: filepath.Join(root, "api"), Root: root}
	return []*plan.UpPart{p}
}

// typing is someone at a terminal: each Read is the next thing they do.
type typing []func() string

func (t *typing) Read(b []byte) (int, error) {
	if len(*t) == 0 {
		return 0, io.EOF
	}
	s := (*t)[0]()
	*t = (*t)[1:]
	return copy(b, s), nil
}

func diagText(d *checks.Diagnosis) string {
	if d == nil {
		return ""
	}
	var fixes []string
	for _, f := range d.Fixes {
		fixes = append(fixes, f.Desc)
	}
	return d.Cause + "\n" + strings.Join(append(append(d.Checks, d.Advice...), fixes...), "\n")
}
