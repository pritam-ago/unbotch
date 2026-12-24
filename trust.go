package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
)

// unbotch up runs a project's own commands, so a new or changed plan is shown and asked about
// before anything runs. The answer is kept in the user's config folder, with a hash of the
// plan, never in the project: a project can't mark itself as trusted.

// configDir is unbotch's folder in the user's config folder. UNBOTCH_CONFIG_DIR replaces it, for tests.
func configDir() string {
	if d := os.Getenv("UNBOTCH_CONFIG_DIR"); d != "" {
		return d
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "unbotch")
}

func planHash(text string) string {
	h := sha256.Sum256([]byte(strings.ReplaceAll(text, "\r\n", "\n")))
	return hex.EncodeToString(h[:])
}

func trustKey(folder string) string {
	abs, _ := filepath.Abs(folder)
	if runtime.GOOS == "windows" {
		abs = strings.ToLower(abs)
	}
	return abs
}

func trustFile() string { return filepath.Join(configDir(), "trusted.txt") }

// trusted says whether this folder's plan, with this hash, was trusted before.
func trusted(folder, hash string) bool {
	for _, l := range checks.ReadLines(trustFile()) {
		if h, f, ok := strings.Cut(l, " "); ok && h == hash && f == trustKey(folder) {
			return true
		}
	}
	return false
}

// trust records the plan's hash for the folder, replacing what was trusted there before.
func trust(folder, hash string) error {
	key := trustKey(folder)
	var keep []string
	for _, l := range checks.ReadLines(trustFile()) {
		if _, f, ok := strings.Cut(l, " "); ok && f != key {
			keep = append(keep, l)
		}
	}
	keep = append(keep, hash+" "+key)
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(trustFile(), []byte(strings.Join(keep, "\n")+"\n"), 0o600)
}

// askTrust shows every command of a new or changed plan and asks before running any.
// -y doesn't skip it, and without anyone to answer the plan isn't trusted.
func askTrust(pl *Plan, folder, text, source string) bool {
	hash := planHash(text)
	if trusted(folder, hash) {
		return true
	}
	term.Say(term.Bold("\nunbotch up will run these commands") + " (from " + source + ", new or changed since you last said yes):")
	for _, p := range pl.Parts {
		for _, f := range p.fields() {
			switch f[0] {
			case "install", "setup", "build", "test", "run":
				term.Say(fmt.Sprintf("  %-10s %-8s %s", p.Name, f[0], f[1]))
			}
		}
	}
	switch term.Questions.Confirm("Run them?") {
	case term.Yes:
		if err := trust(folder, hash); err != nil {
			term.Say(term.Yellow("couldn't save that answer: ") + err.Error())
		}
		return true
	case term.NoOne:
		term.Say(term.Dim("Not run: answer this once in a terminal. -y doesn't answer it."))
	}
	return false
}
