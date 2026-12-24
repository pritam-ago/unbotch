package main

import (
	"time"
)

// loop is run -> diagnose -> fix -> run again, until it works or we are stuck.
func loop(t *Target, o options) int {
	tried := map[string]bool{}
	var applied []Fix
	last := ""
	t.yes, t.tried = o.yes && !o.dry, tried
	for round := 0; ; round++ {
		say(dim("> " + t.String()))
		r := runOnce(t)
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
