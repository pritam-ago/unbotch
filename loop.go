package main

import (
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

// loop is run -> diagnose -> fix -> run again, until it works or we are stuck.
func loop(t *rules.Target, o checks.Options) int {
	tried := map[string]bool{}
	var applied []checks.Fix
	last := ""
	t.Yes, t.Tried = o.Yes && !o.Dry, tried
	for round := 0; ; round++ {
		term.Say(term.Dim("> " + t.String()))
		r := runOnce(t)
		var d *checks.Diagnosis
		if r.Live != nil && (r.Restart || r.Interrupted) {
			d = r.Live // found while it ran, and already shown. It has stopped now: offer the fix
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
		if o.Dry || round >= 8 {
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
