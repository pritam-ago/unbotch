package main

import (
	"time"

	"github.com/pritam-ago/unbotch/internal/term"
)

// loop is run -> diagnose -> fix -> run again, until it works or we are stuck.
func loop(t *Target, o options) int {
	tried := map[string]bool{}
	var applied []Fix
	last := ""
	t.yes, t.tried = o.yes && !o.dry, tried
	for round := 0; ; round++ {
		term.Say(term.Dim("> " + t.String()))
		r := runOnce(t)
		var d *Diagnosis
		if r.live != nil && (r.restart || r.interrupted) {
			d = r.live // found while it ran, and already shown. It has stopped now: offer the fix
		} else if r.ok() || r.interrupted {
			if r.ok() || len(t.seenPorts) > 0 { // it ran fine: remember the project as it is now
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
			return r.exit
		}
		if d == nil {
			start := time.Now()
			d = diagnoseWithChanges(t, r, toolVersions(t.Lang))
			if d.Cause == last {
				term.Say(term.Yellow("\nThat fix didn't solve it."))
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
		term.Say(term.Bold("\nFixing: ") + fix.Desc)
		if err := fix.Apply(); err != nil {
			term.Say(term.Red("That fix failed: ") + err.Error())
			return r.exit
		}
		applied = append(applied, *fix)
		term.Say("")
	}
}
