package term

import (
	"bufio"
	"strings"
	"testing"
)

func TestTerminalAnswers(t *testing.T) {
	term := &Terminal{In: strings.NewReader("y\nyes\nn\n\nnope\nY"), Tty: true}
	for i, want := range []Answer{Yes, Yes, No, No, No, Yes, NoOne} {
		if got := term.Confirm("go?"); got != want {
			t.Errorf("answer %d: got %v, want %v", i+1, got, want)
		}
	}
	if got := (&Terminal{In: strings.NewReader("y\n"), Tty: false}).Confirm("go?"); got != NoOne {
		t.Errorf("without a terminal nobody answers, got %v", got)
	}
}

// A child unbotch run by unbotch up asks through it: a marked line on stderr, the answer on stdin.
func TestParentAsker(t *testing.T) {
	var sent strings.Builder
	a := &parentAsker{r: bufio.NewReader(strings.NewReader("y\nn\n-\n")), w: &sent}
	for i, want := range []Answer{Yes, No, NoOne, NoOne} {
		if got := a.Confirm("Apply it?"); got != want {
			t.Errorf("answer %d: got %v, want %v", i+1, got, want)
		}
	}
	if !strings.HasPrefix(sent.String(), AskMark+"Apply it?\n") {
		t.Errorf("sent %q", sent.String())
	}
}
