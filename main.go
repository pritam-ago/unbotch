// unbotch runs your program and, when it fails, works out why: it matches the
// error against known patterns, checks the guess against the real machine,
// offers a fix, and runs the program again. No network calls, no LLM.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/doctor"
	"github.com/pritam-ago/unbotch/internal/explain"
	"github.com/pritam-ago/unbotch/internal/learn"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/run"
	"github.com/pritam-ago/unbotch/internal/services"
	"github.com/pritam-ago/unbotch/internal/setup"
	"github.com/pritam-ago/unbotch/internal/term"
	"github.com/pritam-ago/unbotch/internal/up"
)

const version = "0.11.0"

const usage = `unbotch - run it, find out why it failed, fix the setup, run it again

  unbotch                     detect the project in this folder and run it
  unbotch app.py              run one file (.py .js .ts .go .java .c .cpp .rs)
  unbotch npm run dev         run any command
  unbotch PORT=3000 go run .  bash-style variables work on Windows too
  unbotch port 8080           explain what is blocking a port
  unbotch doctor              check this machine, no project needed: runtimes, PATH,
                              Docker and busy ports (--json for scripts)
  unbotch explain "error..."  say what an error means, with no program to run;
                              or pipe a log in: npm start 2>&1 | unbotch explain
  unbotch setup [folder]      (experimental) install what this project needs and this machine lacks,
                              through winget, scoop, brew, apt or dnf, after asking
                              (a folder of repos works too; --dry-run only shows)
  unbotch services            list the containers unbotch up made; logs, stop, start
  unbotch plan [folder]       show how to run this project, worked out from its files
  unbotch init [folder]       write that as RUN.md (never over an existing one)
  unbotch report app.py       run it once, fix nothing, and write unbotch-report.md
                              to share (secrets removed, never sent anywhere)
  unbotch report --github bash -c "npm ci && npm test"
                              in GitHub Actions: write why it failed to the job
                              summary and mark the line that broke

Options (put them first):
  -y    apply fixes that change only this run (installs and others still ask)
  -n    only diagnose, never change anything
  --json  only diagnose, and print it as JSON instead of the output: for scripts and
        coding agents (also: explain --json, doctor --json). It stops a server once it
        is up, and anything after 100s: --timeout 10m gives it longer
  --learn  beginner mode: a plain line for each new word, like PATH,
        port or lockfile (or set UNBOTCH_LEARN=1)
  -h    help        -v  version
`

func main() {
	var o checks.Options
	asJSON := false
	var limit time.Duration
	args := os.Args[1:]
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "-y", "--yes":
			o.Yes = true
		case "-n", "--dry-run":
			o.Dry = true
		case "--json":
			asJSON = true
		case "--timeout":
			var err error
			if len(args) > 1 {
				limit, err = time.ParseDuration(args[1])
				args = args[1:]
			}
			if err != nil || limit <= 0 {
				fmt.Fprintln(os.Stderr, "usage: unbotch --json --timeout 10m <command>")
				os.Exit(2)
			}
		case "--learn":
			learn.On = true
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
	if limit > 0 && !asJSON {
		fmt.Fprintln(os.Stderr, "--timeout goes with --json: without it, stop the program with Ctrl+C")
		os.Exit(2)
	}
	if asJSON && len(args) > 0 {
		switch args[0] {
		case "doctor", "explain":
			args = append([]string{args[0], "--json"}, args[1:]...)
		case "port", "setup", "services", "up", "plan", "init", "report":
			fmt.Fprintf(os.Stderr, "unbotch %s has no --json. It works with a command to run, explain and doctor.\n", args[0])
			os.Exit(2)
		}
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
	if len(args) > 0 && args[0] == "doctor" {
		os.Exit(doctor.Command(args[1:]))
	}
	if len(args) > 0 && args[0] == "explain" {
		os.Exit(explain.Command(args[1:]))
	}
	if len(args) > 0 && args[0] == "setup" {
		os.Exit(setup.Command(args[1:], setup.Options{Yes: o.Yes, Dry: o.Dry}))
	}
	if len(args) > 0 && args[0] == "services" {
		os.Exit(services.ServicesCommand(args[1:]))
	}
	if len(args) > 0 && args[0] == "up" {
		os.Exit(up.UpCommand(args[1:], o))
	}
	if len(args) > 0 && (args[0] == "plan" || args[0] == "init") {
		os.Exit(plan.PlanCommand(args[0], args[1:]))
	}
	if len(args) > 0 && args[0] == "report" {
		var ro run.ReportOptions
		args = args[1:]
		for len(args) > 0 && strings.HasPrefix(args[0], "--") {
			switch {
			case args[0] == "--github":
				ro.GitHub = true
			case args[0] == "--out" && len(args) > 1:
				ro.Out = args[1]
				args = args[1:]
			case strings.HasPrefix(args[0], "--out="):
				ro.Out = strings.TrimPrefix(args[0], "--out=")
			default:
				fmt.Fprintf(os.Stderr, "unknown report option %s\n\n%s", args[0], usage)
				os.Exit(2)
			}
			args = args[1:]
		}
		t, err := run.Resolve(args)
		if err != nil {
			fmt.Fprintln(os.Stderr, term.Red("unbotch: ")+err.Error())
			os.Exit(2)
		}
		code := run.Report(t, version, ro)
		t.Cleanup()
		os.Exit(code)
	}
	t, err := run.Resolve(args)
	if errors.Is(err, run.ErrNothingToRun) && len(os.Args) == 1 {
		// A bare unbotch in a folder with nothing to run is asking what unbotch is, not a
		// mistake: show the help and exit 0. A wrong command or option still exits 2.
		fmt.Print("There's nothing in this folder I know how to run, so here's how to use me.\n\n" + usage)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, term.Red("unbotch: ")+err.Error())
		os.Exit(2)
	}
	var code int
	if asJSON {
		t.Limit = limit
		code = run.JSON(t, args, version)
	} else {
		code = run.Loop(t, o)
	}
	t.Cleanup()
	os.Exit(code)
}
