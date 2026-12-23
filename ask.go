package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// answer is what came back from a yes/no question.
type answer int

const (
	no    answer = iota
	yes          // "y" or "yes"
	noOne        // nobody can answer: no terminal, or the input ended
)

// asker asks yes/no questions. A terminal answers in real use; tests answer for it.
type asker interface {
	confirm(question string) answer
	wait(msg string) bool
}

// askParent: run by unbotch up, which asks for us, one part at a time. Read once and cleared,
// so the program doesn't inherit it.
var askParent = func() bool {
	v := os.Getenv("UNBOTCH_ASK")
	os.Unsetenv("UNBOTCH_ASK")
	return v == "parent"
}()

var questions asker = func() asker {
	if askParent {
		return &parentAsker{r: bufio.NewReader(os.Stdin), w: os.Stderr}
	}
	return &terminal{in: os.Stdin, tty: isTTY(os.Stdin)}
}()

// askMark starts a line that carries a question to unbotch up.
const askMark = "\x1fASK "

// parentAsker sends questions to unbotch up, which asks the user and writes back y, n, or - for
// nobody there.
type parentAsker struct {
	r *bufio.Reader
	w io.Writer
}

func (a *parentAsker) confirm(q string) answer {
	fmt.Fprintf(a.w, "%s%s\n", askMark, q)
	s, err := a.r.ReadString('\n')
	switch {
	case err != nil:
		return noOne
	case strings.TrimSpace(s) == "y":
		return yes
	case strings.TrimSpace(s) == "n":
		return no
	}
	return noOne
}

// terminal reads answers typed at a terminal. One reader for every question, so a line
// typed ahead isn't lost between them.
type terminal struct {
	in  io.Reader
	tty bool
	r   *bufio.Reader
}

func (t *terminal) confirm(q string) answer {
	if !t.tty {
		return noOne
	}
	if t.r == nil {
		t.r = bufio.NewReader(t.in)
	}
	fmt.Fprintf(os.Stderr, "%s [y/N] ", q)
	s, err := t.r.ReadString('\n')
	if err != nil && s == "" {
		return noOne
	}
	if s = strings.ToLower(strings.TrimSpace(s)); s == "y" || s == "yes" {
		return yes
	}
	return no // anything else, an empty line included
}

// wait: unbotch up doesn't wait for a part's program, so nobody presses Enter here.
func (a *parentAsker) wait(msg string) bool { return false }

// wait shows msg and waits for Enter. It returns false when nobody can press it.
func (t *terminal) wait(msg string) bool {
	if !t.tty {
		return false
	}
	if t.r == nil {
		t.r = bufio.NewReader(t.in)
	}
	fmt.Fprintf(os.Stderr, "%s ", msg)
	s, err := t.r.ReadString('\n')
	return err == nil || s != ""
}

// askFix offers one fix. Without anyone to answer, it says how to get it applied.
func askFix(f Fix) answer {
	note := ""
	if !f.Safe {
		note = yellow(" (check this one first)")
	}
	say("\n" + bold("Fix: ") + f.Desc + note)
	a := questions.confirm("Apply it and run again?")
	if a == noOne {
		how := ", or use -y for safe fixes"
		if !f.Safe {
			how = ": this one always asks first"
		}
		say(dim("Not applied. Run it in a terminal" + how + "."))
	}
	return a
}

// chooseFix picks the fix to apply: the first safe one under -y, or the first the user
// accepts. A refused fix isn't offered again. It returns nil when every fix was refused,
// or nobody is there to answer.
func chooseFix(d *Diagnosis, tried map[string]bool, o options) *Fix {
	for i := range d.Fixes {
		f := &d.Fixes[i]
		if tried[f.Desc] {
			continue
		}
		if o.yes && f.Safe {
			return f
		}
		switch askFix(*f) {
		case yes:
			return f
		case noOne:
			return nil
		}
		tried[f.Desc] = true
	}
	return nil
}
