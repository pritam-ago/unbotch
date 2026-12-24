package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// counting answers through a real terminal reading input, and counts the questions.
type counting struct {
	term   *terminal
	asked  []string
	waited []string
}

func (c *counting) confirm(q string) answer {
	c.asked = append(c.asked, q)
	return c.term.confirm(q)
}

func (c *counting) wait(msg string) bool {
	c.waited = append(c.waited, msg)
	return c.term.wait(msg)
}

// withInput answers this test's questions from input, as typed at a terminal.
// "" is the end of input: nobody is there to answer.
func withInput(t *testing.T, input string) *counting {
	c := &counting{term: &terminal{in: strings.NewReader(input), tty: true}}
	old := questions
	questions = c
	t.Cleanup(func() { questions = old })
	return c
}

// typed is someone at a terminal, one action per read.
func typed(t *testing.T, steps ...func() string) *counting {
	in := typing(steps)
	q := &counting{term: &terminal{in: &in, tty: true}}
	old := questions
	questions = q
	t.Cleanup(func() { questions = old })
	return q
}

func key(s string) func() string { return func() string { return s } }

// shopParts is a project with one part whose .env names services at free ports.
func shopParts(t *testing.T, env string, files map[string]string) []*upPart {
	all := map[string]string{"api/package.json": `{"name":"api"}`, "api/.env": env}
	for k, v := range files {
		all[k] = v
	}
	root := testkit.Setup(t, all)
	p := &upPart{Part: &Part{Name: "api", Folder: "api", Run: "node a.js"}, kind: "node", dir: filepath.Join(root, "api"), root: root}
	return []*upPart{p}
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

func diagText(d *Diagnosis) string {
	if d == nil {
		return ""
	}
	var fixes []string
	for _, f := range d.Fixes {
		fixes = append(fixes, f.Desc)
	}
	return d.Cause + "\n" + strings.Join(append(append(d.Checks, d.Advice...), fixes...), "\n")
}
