// unbotch runs your program and, when it fails, works out why: it matches the
// error against known patterns, checks the guess against the real machine,
// offers a fix, and runs the program again. No network calls, no LLM.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/run"
	"github.com/pritam-ago/unbotch/internal/term"
	"github.com/pritam-ago/unbotch/internal/up"
)

const version = "0.6.0-beta.1"

const usage = `unbotch - run it, find out why it failed, fix the setup, run it again

  unbotch                     detect the project in this folder and run it
  unbotch app.py              run one file (.py .js .ts .go .java .c .cpp .rs)
  unbotch npm run dev         run any command
  unbotch PORT=3000 go run .  bash-style variables work on Windows too
  unbotch port 8080           explain what is blocking a port
  unbotch plan [folder]       show how to run this project, worked out from its files
  unbotch init [folder]       write that as RUN.md (never over an existing one)
  unbotch report app.py       run it once, fix nothing, and write unbotch-report.md
                              to share (secrets removed, never sent anywhere)

Options (put them first):
  -y    apply safe fixes without asking (riskier ones still ask)
  -n    only diagnose, never change anything
  -h    help        -v  version
`

func main() {
	var o checks.Options
	args := os.Args[1:]
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "-y", "--yes":
			o.Yes = true
		case "-n", "--dry-run":
			o.Dry = true
		case "-v", "--version":
			if term.StyledOut() {
				fmt.Print(term.Caddy(term.Theme))
			}
			fmt.Println("unbotch", version)
			return
		case "-h", "--help":
			if term.StyledOut() {
				fmt.Print(term.Caddy(term.Theme) + "\n")
			}
			fmt.Print(usage)
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown option %s\n\n%s", args[0], usage)
			os.Exit(2)
		}
		args = args[1:]
	}
	if len(args) == 2 && args[0] == "port" {
		p, err := strconv.Atoi(args[1])
		if err != nil || p < 1 || p > 65535 {
			fmt.Fprintln(os.Stderr, "usage: unbotch port 8080")
			os.Exit(2)
		}
		d := checks.ExplainPort(p, nil)
		d.Print(0)
		if d.Ok {
			return
		}
		if o.Dry { // -n only diagnoses: it never offers a fix
			os.Exit(1)
		}
		if f := checks.ChooseFix(d, map[string]bool{}, checks.Options{}); f != nil {
			if err := f.Apply(); err != nil {
				term.Say(term.Red("That fix failed: ") + err.Error())
				os.Exit(1)
			}
			term.Say(term.Green("\nOK: ") + fmt.Sprintf("port %d is free now", p))
			return
		}
		os.Exit(1)
	}
	if len(args) > 0 && args[0] == "up" {
		os.Exit(up.UpCommand(args[1:], o))
	}
	if len(args) > 0 && (args[0] == "plan" || args[0] == "init") {
		os.Exit(plan.PlanCommand(args[0], args[1:]))
	}
	if len(args) > 0 && args[0] == "report" {
		t, err := run.Resolve(args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, term.Red("unbotch: ")+err.Error())
			os.Exit(2)
		}
		code := run.Report(t, version)
		t.Cleanup()
		os.Exit(code)
	}
	t, err := run.Resolve(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, term.Red("unbotch: ")+err.Error())
		os.Exit(2)
	}
	code := run.Loop(t, o)
	t.Cleanup()
	os.Exit(code)
}
