// unbotch runs your program and, when it fails, works out why: it matches the
// error against known patterns, checks the guess against the real machine,
// offers a fix, and runs the program again. No network calls, no LLM.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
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

type options struct{ yes, dry bool }

func main() {
	var o options
	args := os.Args[1:]
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "-y", "--yes":
			o.yes = true
		case "-n", "--dry-run":
			o.dry = true
		case "-v", "--version":
			if styledOut() {
				fmt.Print(caddy(theme))
			}
			fmt.Println("unbotch", version)
			return
		case "-h", "--help":
			if styledOut() {
				fmt.Print(caddy(theme) + "\n")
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
		d := explainPort(p, nil)
		d.print(0)
		if d.ok {
			return
		}
		if o.dry { // -n only diagnoses: it never offers a fix
			os.Exit(1)
		}
		if f := chooseFix(d, map[string]bool{}, options{}); f != nil {
			if err := f.Apply(); err != nil {
				say(red("That fix failed: ") + err.Error())
				os.Exit(1)
			}
			say(green("\nOK: ") + fmt.Sprintf("port %d is free now", p))
			return
		}
		os.Exit(1)
	}
	if len(args) > 0 && args[0] == "up" {
		os.Exit(upCommand(args[1:], o))
	}
	if len(args) > 0 && (args[0] == "plan" || args[0] == "init") {
		os.Exit(planCommand(args[0], args[1:]))
	}
	if len(args) > 0 && args[0] == "report" {
		t, err := resolve(args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, red("unbotch: ")+err.Error())
			os.Exit(2)
		}
		code := t.report()
		t.cleanup()
		os.Exit(code)
	}
	t, err := resolve(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, red("unbotch: ")+err.Error())
		os.Exit(2)
	}
	code := loop(t, o)
	t.cleanup()
	os.Exit(code)
}

// loop is run -> diagnose -> fix -> run again, until it works or we are stuck.
func loop(t *Target, o options) int {
	tried := map[string]bool{}
	var applied []Fix
	last := ""
	t.yes, t.tried = o.yes && !o.dry, tried
	for round := 0; ; round++ {
		say(dim("> " + t.String()))
		r := t.runOnce()
		var d *Diagnosis
		if r.live != nil && (r.restart || r.interrupted) {
			d = r.live // found while it ran, and already shown. It has stopped now: offer the fix
		} else if r.ok() || r.interrupted {
			if r.ok() || len(t.seenPorts) > 0 { // it ran fine: remember the project as it is now
				recordGood(t, toolVersions(t.Lang))
			}
			if len(applied) > 0 {
				say(green("\nWorking. What fixed it:"))
				for _, f := range applied {
					say("  - " + f.Desc)
					if f.Keep != "" {
						say(dim("    to make it permanent: " + f.Keep))
					}
				}
			}
			return r.exit
		}
		if d == nil {
			start := time.Now()
			d = diagnoseWithChanges(t, r, toolVersions(t.Lang))
			if d.Cause == last {
				say(yellow("\nThat fix didn't solve it."))
			}
			last = d.Cause
			d.print(time.Since(start))
		}
		if o.dry || round >= 8 {
			return r.exit
		}
		fix := chooseFix(d, tried, o)
		if fix == nil {
			return r.exit
		}
		tried[fix.Desc] = true
		say(bold("\nFixing: ") + fix.Desc)
		if err := fix.Apply(); err != nil {
			say(red("That fix failed: ") + err.Error())
			return r.exit
		}
		applied = append(applied, *fix)
		say("")
	}
}
