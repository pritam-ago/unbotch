package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// The colour depth follows the terminal, and the user: NO_COLOR, CI, a pipe or file, and
// UNBOTCH_THEME=none turn colours off; basic keeps the 16 classic ones.
func TestThemeDepth(t *testing.T) {
	for _, c := range []struct {
		name string
		env  map[string]string
		tty  bool
		goos string
		want depth
	}{
		{"a pipe or a file", nil, false, "linux", depthNone},
		{"NO_COLOR", map[string]string{"NO_COLOR": "1", "COLORTERM": "truecolor"}, true, "linux", depthNone},
		{"CI", map[string]string{"CI": "true", "COLORTERM": "truecolor"}, true, "linux", depthNone},
		{"TERM=dumb", map[string]string{"TERM": "dumb"}, true, "linux", depthNone},
		{"UNBOTCH_THEME=none", map[string]string{"UNBOTCH_THEME": "none", "COLORTERM": "truecolor"}, true, "linux", depthNone},
		{"full colour", map[string]string{"COLORTERM": "truecolor"}, true, "linux", depthTrue},
		{"Windows Terminal", map[string]string{"WT_SESSION": "x"}, true, "windows", depthTrue},
		{"a Windows console", nil, true, "windows", depthTrue},
		{"256 colours", map[string]string{"TERM": "xterm-256color"}, true, "linux", depth256},
		{"macOS Terminal", map[string]string{"TERM_PROGRAM": "Apple_Terminal", "TERM": "xterm-256color"}, true, "darwin", depth256},
		{"16 colours", map[string]string{"TERM": "xterm"}, true, "linux", depth16},
		{"basic", map[string]string{"UNBOTCH_THEME": "basic", "COLORTERM": "truecolor"}, true, "linux", depth16},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := themeFor(func(k string) string { return c.env[k] }, c.tty, c.goos).depth; got != c.want {
				t.Errorf("depth %v, want %v", got, c.want)
			}
		})
	}
}

// Each role at each depth: 24-bit, the nearest of 256, a classic colour, or nothing.
func TestThemeCodes(t *testing.T) {
	th := themeT{name: "caddy", depth: depthTrue, bg: "dark"} // the website orange, on a dark background
	if got := th.code(roleAccent); got != "38;2;255;143;63" {
		t.Errorf("accent in full colour: %q", got)
	}
	th.depth = depth256
	if got := th.code(roleAccent); got != "38;5;209" {
		t.Errorf("accent in 256 colours: %q", got)
	}
	th.depth = depth16
	for r, want := range map[role]string{roleAccent: "33", roleOK: "32", roleBad: "31", roleWarn: "33", roleDim: "2"} {
		if got := th.code(r); got != want {
			t.Errorf("role %v in 16 colours: %q, want %q", r, got, want)
		}
	}
	th.depth = depthNone
	if got := th.paint(roleBad, "x"); got != "x" {
		t.Errorf("no colour: %q", got)
	}
}

// A part keeps its label colour, and the first five parts all differ.
func TestPartColourSteady(t *testing.T) {
	names := []string{"theme-a", "theme-b", "theme-c", "theme-d", "theme-e"}
	seen := map[int]string{}
	for _, n := range names {
		c := partColour(n)
		if other, ok := seen[c]; ok {
			t.Errorf("%s and %s share colour %d", n, other, c)
		}
		seen[c] = n
	}
	for _, n := range names {
		if c := partColour(n); seen[c] != n {
			t.Errorf("%s changed colour", n)
		}
	}
}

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

// Caddy is at most 6 lines, plain letters, and colour only where colour is on.
func TestCaddy(t *testing.T) {
	plain := caddy(themeT{depth: depthNone})
	if n := strings.Count(strings.TrimRight(plain, "\n"), "\n") + 1; n > 6 {
		t.Errorf("%d lines:\n%s", n, plain)
	}
	if strings.Contains(plain, "\x1b") {
		t.Errorf("codes without colour:\n%q", plain)
	}
	if !strings.Contains(caddy(themeT{depth: depthTrue}), "\x1b[") {
		t.Errorf("no colour in a colour terminal")
	}
}
