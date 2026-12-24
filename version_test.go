package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Piped, unbotch -v prints what it always has: no Caddy, no colour codes.
func TestVersionPiped(t *testing.T) {
	out, err := exec.Command(testkit.Bin(), "-v").Output()
	if err != nil || strings.TrimSpace(string(out)) != "unbotch "+version {
		t.Errorf("%q %v", out, err)
	}
	help, _ := exec.Command(testkit.Bin(), "-h").Output()
	if string(help) != usage {
		t.Errorf("piped help changed:\n%s", help)
	}
}
