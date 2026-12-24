// Package upkit has what tests of unbotch up and its services share: answering its questions, starting it,
// and checking nothing is left behind. It is never part of the program.
package upkit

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

// Counting answers through a real terminal reading input, and counts the questions.
type Counting struct {
	Term   *term.Terminal
	Asked  []string
	Waited []string
}

func (c *Counting) Confirm(q string) term.Answer {
	c.Asked = append(c.Asked, q)
	return c.Term.Confirm(q)
}

func (c *Counting) Wait(msg string) bool {
	c.Waited = append(c.Waited, msg)
	return c.Term.Wait(msg)
}

// WithInput answers this test's questions from input, as typed at a terminal.
// "" is the end of input: nobody is there to answer.
func WithInput(t *testing.T, input string) *Counting {
	c := &Counting{Term: &term.Terminal{In: strings.NewReader(input), Tty: true}}
	old := term.Questions
	term.Questions = c
	t.Cleanup(func() { term.Questions = old })
	return c
}

// Typed is someone at a terminal, one action per read.
func Typed(t *testing.T, steps ...func() string) *Counting {
	in := Typing(steps)
	q := &Counting{Term: &term.Terminal{In: &in, Tty: true}}
	old := term.Questions
	term.Questions = q
	t.Cleanup(func() { term.Questions = old })
	return q
}

func Key(s string) func() string { return func() string { return s } }

// ShopParts is a project with one part whose .env names services at free ports.
func ShopParts(t *testing.T, env string, files map[string]string) []*plan.UpPart {
	all := map[string]string{"api/package.json": `{"name":"api"}`, "api/.env": env}
	for k, v := range files {
		all[k] = v
	}
	root := testkit.Setup(t, all)
	p := &plan.UpPart{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js"}, Kind: "node", Dir: filepath.Join(root, "api"), Root: root}
	return []*plan.UpPart{p}
}

// Typing is someone at a terminal: each Read is the next thing they do.
type Typing []func() string

func (t *Typing) Read(b []byte) (int, error) {
	if len(*t) == 0 {
		return 0, io.EOF
	}
	s := (*t)[0]()
	*t = (*t)[1:]
	return copy(b, s), nil
}

func DiagText(d *checks.Diagnosis) string {
	if d == nil {
		return ""
	}
	var fixes []string
	for _, f := range d.Fixes {
		fixes = append(fixes, f.Desc)
	}
	return d.Cause + "\n" + strings.Join(append(append(d.Checks, d.Advice...), fixes...), "\n")
}

// NoSilentRecreate fails for any docker command in out that could replace an existing
// container without a warning beside it: "docker compose ... up" must keep what exists
// (--no-recreate), or carry the warning within the next two lines.
func NoSilentRecreate(t *testing.T, out string) {
	t.Helper()
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if !strings.Contains(l, "docker compose") && !strings.Contains(l, "docker-compose") {
			continue
		}
		if !strings.Contains(l, " up") || strings.Contains(l, "--no-recreate") {
			continue
		}
		near := strings.Join(lines[i:min(i+3, len(lines))], "\n")
		if !strings.Contains(near, "Warning") {
			t.Errorf("a command that can replace an existing container, with no warning beside it:\n%s\n\nin:\n%s", l, out)
		}
	}
}
