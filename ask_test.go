package main

import (
	"bufio"
	"strings"
	"testing"
)

func TestTerminalAnswers(t *testing.T) {
	term := &terminal{in: strings.NewReader("y\nyes\nn\n\nnope\nY"), tty: true}
	for i, want := range []answer{yes, yes, no, no, no, yes, noOne} {
		if got := term.confirm("go?"); got != want {
			t.Errorf("answer %d: got %v, want %v", i+1, got, want)
		}
	}
	if got := (&terminal{in: strings.NewReader("y\n"), tty: false}).confirm("go?"); got != noOne {
		t.Errorf("without a terminal nobody answers, got %v", got)
	}
}

// A child unbotch run by unbotch up asks through it: a marked line on stderr, the answer on stdin.
func TestParentAsker(t *testing.T) {
	var sent strings.Builder
	a := &parentAsker{r: bufio.NewReader(strings.NewReader("y\nn\n-\n")), w: &sent}
	for i, want := range []answer{yes, no, noOne, noOne} {
		if got := a.confirm("Apply it?"); got != want {
			t.Errorf("answer %d: got %v, want %v", i+1, got, want)
		}
	}
	if !strings.HasPrefix(sent.String(), askMark+"Apply it?\n") {
		t.Errorf("sent %q", sent.String())
	}
}
