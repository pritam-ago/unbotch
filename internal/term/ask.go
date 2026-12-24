package term

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// Answer is what came back from a yes/no question.
type Answer int

const (
	No    Answer = iota
	Yes          // "y" or "yes"
	NoOne        // nobody can answer: no terminal, or the input ended
)

// asker asks yes/no questions. A terminal answers in real use; tests answer for it.
type asker interface {
	Confirm(question string) Answer
	Wait(msg string) bool
}

// AskParent: run by unbotch up, which asks for us, one part at a time. Read once and cleared,
// so the program doesn't inherit it.
var AskParent = func() bool {
	v := os.Getenv("UNBOTCH_ASK")
	os.Unsetenv("UNBOTCH_ASK")
	return v == "parent"
}()

var Questions asker = func() asker {
	if AskParent {
		return &parentAsker{r: bufio.NewReader(os.Stdin), w: os.Stderr}
	}
	return &Terminal{In: os.Stdin, Tty: IsTTY(os.Stdin)}
}()

// AskMark starts a line that carries a question to unbotch up.
const AskMark = "\x1fASK "

// parentAsker sends questions to unbotch up, which asks the user and writes back y, n, or - for
// nobody there.
type parentAsker struct {
	r *bufio.Reader
	w io.Writer
}

func (a *parentAsker) Confirm(q string) Answer {
	fmt.Fprintf(a.w, "%s%s\n", AskMark, q)
	s, err := a.r.ReadString('\n')
	switch {
	case err != nil:
		return NoOne
	case strings.TrimSpace(s) == "y":
		return Yes
	case strings.TrimSpace(s) == "n":
		return No
	}
	return NoOne
}

// Terminal reads answers typed at a terminal. One reader for every question, so a line
// typed ahead isn't lost between them.
type Terminal struct {
	In  io.Reader
	Tty bool
	r   *bufio.Reader
}

func (t *Terminal) Confirm(q string) Answer {
	if !t.Tty {
		return NoOne
	}
	if t.r == nil {
		t.r = bufio.NewReader(t.In)
	}
	fmt.Fprintf(os.Stderr, "%s [y/N] ", q)
	s, err := t.r.ReadString('\n')
	if err != nil && s == "" {
		return NoOne
	}
	if s = strings.ToLower(strings.TrimSpace(s)); s == "y" || s == "yes" {
		return Yes
	}
	return No // anything else, an empty line included
}

// Wait: unbotch up doesn't wait for a part's program, so nobody presses Enter here.
func (a *parentAsker) Wait(msg string) bool { return false }

// Wait shows msg and waits for Enter. It returns false when nobody can press it.
func (t *Terminal) Wait(msg string) bool {
	if !t.Tty {
		return false
	}
	if t.r == nil {
		t.r = bufio.NewReader(t.In)
	}
	fmt.Fprintf(os.Stderr, "%s ", msg)
	s, err := t.r.ReadString('\n')
	return err == nil || s != ""
}
