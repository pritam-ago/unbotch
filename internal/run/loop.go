package run

import (
	"fmt"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

// Loop is run -> diagnose -> fix -> run again, until it works or we are stuck.
func Loop(t *rules.Target, o checks.Options) int {
	tried := map[string]bool{}
	var applied []checks.Fix
	last := ""
	t.Yes, t.Tried = o.Yes && !o.Dry, tried
	for round := 0; ; round++ {
		term.Say(term.Dim("> " + t.String()))
		r := runOnce(t)
		if r.Ok() && quietCrash(t, r) {
			r.Exit = 1
		}
		var d *checks.Diagnosis
		if r.Live != nil && (r.Restart || r.Interrupted) {
			d = r.Live // found while it ran, and already shown. It has stopped now: offer the fix
		} else if busy := endedWithoutPort(t, r); busy != nil {
			d = busy
			d.Print(0)
		} else if r.Ok() || r.Interrupted {
			if r.Ok() || len(t.SeenPorts) > 0 { // it ran fine: remember the project as it is now
				recordGood(t, toolVersions(t.Lang))
			}
			if len(applied) > 0 {
				term.Say(term.Green("\nWorking. What fixed it:"))
				for _, f := range applied {
					term.Say("  - " + f.Desc)
					if f.Keep != "" {
						term.Say(term.Dim("    to make it permanent: " + f.Keep))
					}
				}
			}
			return r.Exit
		}
		if d == nil {
			start := time.Now()
			d = diagnoseWithChanges(t, r, toolVersions(t.Lang))
			if d.Cause == last {
				term.Say(term.Yellow("\nThat fix didn't solve it."))
			}
			last = d.Cause
			d.Print(time.Since(start))
		}
		if o.Dry {
			for _, f := range d.Fixes {
				term.Say("  " + term.Bold(term.Accent("fix")) + "      " + term.Accent(f.Desc) + term.Dim(" (not done: -n only diagnoses)"))
			}
			return r.Exit
		}
		if round >= 8 {
			return r.Exit
		}
		fix := checks.ChooseFix(d, tried, o)
		if fix == nil {
			return r.Exit
		}
		tried[fix.Desc] = true
		term.Say(term.Bold("\nFixing: ") + fix.Desc)
		if err := fix.Apply(); err != nil {
			term.Say(term.Red("That fix failed: ") + err.Error())
			return r.Exit
		}
		applied = append(applied, *fix)
		term.Say("")
	}
}

// quietCrash: Spring Boot said the app failed to start, and Maven still ended with exit 0, as it
// does when devtools restarts the app in a thread of its own.
func quietCrash(t *rules.Target, r *rules.Result) bool {
	return len(t.SeenPorts) == 0 && !r.Interrupted && strings.Contains(r.Out, ": Application run failed\n")
}

// endedWithoutPort explains a server that ended with exit 0 and never listened, because the
// port its code uses is held by another program. Express 5's app.listen passes the error to
// its callback, so its hello world prints "listening on port 3000" and quietly ends.
func endedWithoutPort(t *rules.Target, r *rules.Result) *checks.Diagnosis {
	if !r.Ok() || r.Interrupted || len(t.SeenPorts) > 0 {
		return nil
	}
	port := expectedPort(t)
	if port == 0 {
		return nil
	}
	d := rules.BusyPort(t, port)
	if d != nil {
		d.Cause = fmt.Sprintf("it ended without listening: port %d, which it uses, is held by another program", port)
	}
	return d
}
