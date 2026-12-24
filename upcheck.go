package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/services"
	"github.com/pritam-ago/unbotch/internal/term"
)

// checkSummary is the check line after the checks: ok, or how many warnings.
func checkSummary(warnings int) string {
	switch warnings {
	case 0:
		return "ok"
	case 1:
		return term.Yellow("1 warning")
	}
	return term.Yellow(fmt.Sprintf("%d warnings", warnings))
}

// checkPart checks what a part needs before it starts. It returns why the part can't start,
// or "", and prints warnings for the rest. taken holds the ports earlier parts claimed.
func checkPart(p *plan.UpPart, all []*plan.UpPart, taken map[int]string) string {
	// Tools: the first word of each command.
	seen := map[string]bool{}
	for _, cmd := range append([]string{p.Install, p.Build, p.Test, p.Run}, p.Setup...) {
		f := strings.Fields(cmd)
		if len(f) == 0 || seen[f[0]] || strings.ContainsAny(f[0], `/\`) {
			continue
		}
		seen[f[0]] = true
		if !checks.Has(f[0]) {
			if f[0] == "pnpm" || f[0] == "yarn" {
				root := p.Root
				if root == "" {
					root = filepath.Dir(p.Dir)
				}
				node := nodeVersionNow()
				how := managerInstall(f[0], node, packageManagerField(root, p.Dir))
				if !strings.HasPrefix(how, "npm ") && !strings.HasPrefix(how, "corepack ") {
					return f[0] + " isn't installed, or isn't on your PATH. " + how
				}
				if node != "" {
					how += ", for Node " + node
				}
				return f[0] + " isn't installed, or isn't on your PATH. To install it: " + how
			}
			return f[0] + " isn't installed, or isn't on your PATH"
		}
	}
	if p.Kind == "node" && !checks.Has("node") {
		return "node isn't installed, or isn't on your PATH"
	}

	// Ports: free, and not wanted by another part. A busy one gets the fixes plain unbotch offers.
	for i, port := range append([]int{p.Port}, p.MorePorts...) {
		if port == 0 {
			continue
		}
		if other := taken[port]; other != "" {
			return fmt.Sprintf("%s wants port %d too. Give one of them another port in RUN.md", other, port)
		}
		if checks.BindErr(port) != nil {
			d := checks.ExplainPort(port, nil)
			why := fmt.Sprintf("port %d is busy: %s", port, strings.Join(append([]string{d.Cause}, d.Checks...), "; "))
			plan.UpSay(p, "check", term.Yellow(why))
			if !fixBusyPort(p, all, port, i == 0, d, taken) {
				return fmt.Sprintf("port %d is busy, and nothing was changed", port)
			}
			if i == 0 {
				port = p.Port // it may have moved
			}
		}
		taken[port] = p.Name
	}

	// .env: offered from a sample beside it (.env.example, .env.sample, ...), in the part's
	// folder or a folder it runs, never overwritten.
	for _, s := range rules.EnvSamplesNear(p.Dir) {
		env, example := s.Target, s.Sample
		tgt, smp := rules.RelSlash(p.Dir, env), rules.RelSlash(p.Dir, example)
		if !checks.Exists(env) {
			if term.Questions.Confirm(fmt.Sprintf("%s: there's no %s, only %s. Create %s from it?", p.Name, tgt, smp, tgt)) == term.Yes {
				if err := rules.CopyNew(example, env); err != nil {
					p.Warn(term.Yellow("couldn't create "+tgt+": ") + err.Error())
				} else {
					plan.UpSay(p, "check", "created "+tgt+" from "+smp+". Fill in its values if they're placeholders")
				}
			} else {
				p.Warn(term.Yellow("no "+tgt+": ") + "the app may miss its settings")
			}
		}
		if names := emptyInBoth(env, example); len(names) > 0 {
			list := strings.Join(names, ", ")
			if term.Questions.Wait(p.Name + ": fill in " + list + " in " + tgt + ", then press Enter") {
				if names = emptyInBoth(env, example); len(names) > 0 {
					p.Warn(term.Yellow("still empty in " + tgt + ": " + strings.Join(names, ", ")))
				}
			} else {
				p.Warn(term.Yellow("empty in "+tgt+": "+list) + ". Fill them in if the app needs them")
			}
		}
	}

	// Services: what it needs, where the app and compose disagree, and what isn't answering.
	ns := plan.NeedsOf(p, all)
	var list []string
	for _, n := range ns {
		list = append(list, n.String())
	}
	if len(list) > 0 {
		plan.UpSay(p, "needs", strings.Join(list, ", "))
	}
	root := p.Root
	if root == "" {
		root = filepath.Dir(p.Dir)
	}
	services.CheckRemote(p, ns)
	for _, m := range services.PortMismatches(root, p.Folder, ns) {
		p.Warn(term.Yellow("ports differ: ") + m)
	}
	for _, n := range ns {
		port := strconv.Itoa(n.Port)
		if !n.Remote {
			if msg := checks.DoubleHeld(n.Port); msg != "" {
				p.Warn(term.Yellow(plan.ServiceLabel(n.Service)+": ") + msg)
			}
		}
		if n.Remote || checks.Listening("127.0.0.1:"+port) || checks.Listening("[::1]:"+port) {
			continue
		}
		p.Warn(term.Yellow(notAnswering(n)+". ") + services.HowToStart(p.Dir, n))
	}
	return ""
}

// emptyInBoth lists the names .env leaves empty that .env.example leaves empty too: values
// the user is meant to fill in. Only names: values are never shown.
func emptyInBoth(env, example string) []string {
	if !checks.Exists(env) || !checks.Exists(example) {
		return nil
	}
	have, want := checks.ParseEnvFile(env), checks.ParseEnvFile(example)
	var names []string
	for k, v := range have {
		if w, ok := want[k]; ok && v == "" && w == "" {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	return names
}

// fixBusyPort offers what plain unbotch offers for a busy port: another port, if it's the
// part's main port and its code reads PORT, and stopping the owner, with all of stopOwner's
// checks. Another port comes first, unless another part points at the busy one: then stopping
// the owner comes first, and the move is asked second, with that warning. It always asks, even
// with -y. It returns true once the part can start.
func fixBusyPort(p *plan.UpPart, all []*plan.UpPart, port int, main bool, d *checks.Diagnosis, taken map[int]string) bool {
	type offer struct {
		checks.Fix
		warnings []string // shown just before it's asked
	}
	var offers []offer
	for _, f := range d.Fixes {
		offers = append(offers, offer{Fix: f})
	}
	if main && !strings.Contains(p.Run, "PORT=") {
		if f, n, _ := plan.GrepIn(p.Dir, ".", 3, srcExts, rules.ReadsPort); f != "" {
			if free := freeFor(port, all, taken); free > 0 {
				var warnings []string
				for _, m := range pointsAt(p, all, port) {
					warnings = append(warnings, fmt.Sprintf("%s points at port %d: it would still use the old port", m, port))
				}
				move := offer{Fix: checks.Fix{Desc: fmt.Sprintf("run on port %d instead (your code reads PORT: %s:%d)", free, f, n),
					Apply: func() error {
						p.Port, p.Env = free, setVar(p.Env, "PORT", strconv.Itoa(free))
						p.Warnings += len(warnings) // they still point at the old port
						return nil
					}}, warnings: warnings}
				if len(warnings) == 0 {
					offers = append([]offer{move}, offers...)
				} else {
					offers = append(offers, move)
				}
			}
		}
	}
	for _, o := range offers {
		for _, w := range o.warnings {
			plan.UpSay(p, "check", term.Yellow(w))
		}
		switch term.Questions.Confirm(p.Name + ": " + o.Desc + "?") {
		case term.Yes:
			if err := o.Apply(); err != nil {
				plan.UpSay(p, "check", term.Red("that didn't work: ")+err.Error())
				return false
			}
			plan.UpSay(p, "check", term.Green("done: ")+o.Desc)
			return true
		case term.NoOne:
			plan.UpSay(p, "check", term.Dim("no fix applied: run unbotch up in a terminal to answer"))
			return false
		}
	}
	return false
}

var srcExts = []string{".js", ".mjs", ".cjs", ".ts", ".jsx", ".tsx", ".go", ".py", ".java"}

// freeFor finds a free port after port that no part has claimed or plans to use.
func freeFor(port int, all []*plan.UpPart, taken map[int]string) int {
	used := func(n int) bool {
		if taken[n] != "" {
			return true
		}
		for _, q := range all {
			if q.Port == n || checks.ContainsInt(q.MorePorts, n) {
				return true
			}
		}
		return false
	}
	for f := checks.FreePort(port); f > 0; f = checks.FreePort(f) {
		if !used(f) {
			return f
		}
	}
	return 0
}

// pointsAt lists where the other parts point at port: their config files and their env lines.
func pointsAt(p *plan.UpPart, all []*plan.UpPart, port int) []string {
	var found []string
	inside := func(path, dir string) bool {
		rel, err := filepath.Rel(dir, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	for _, q := range all {
		if q == p || filepath.Clean(q.Dir) == filepath.Clean(p.Dir) {
			continue
		}
		for _, f := range checks.PortMentionsIn(q.Dir, port, func(f string) bool { return inside(f, p.Dir) }) {
			rel, _ := filepath.Rel(q.Dir, f)
			found = append(found, fmt.Sprintf("%s (%s)", q.Name, filepath.ToSlash(filepath.Join(q.Folder, rel))))
		}
		for _, e := range q.Env {
			if checks.PointsAtPort(port).MatchString(e) {
				k, _, _ := strings.Cut(e, "=")
				found = append(found, fmt.Sprintf("%s (its env %s)", q.Name, k))
			}
		}
	}
	return found
}

// setVar sets k=v in env, replacing an earlier k.
func setVar(env []string, k, v string) []string {
	for i, e := range env {
		if strings.HasPrefix(e, k+"=") {
			env[i] = k + "=" + v
			return env
		}
	}
	return append(env, k+"="+v)
}

// notAnswering says a local service isn't answering on its port, and how that port is known.
func notAnswering(n plan.Need) string {
	switch {
	case n.Usual:
		return fmt.Sprintf("%s isn't answering on its usual port, %d (nothing in its settings names a port)", plan.ServiceLabel(n.Service), n.Port)
	case n.From != "package" && n.From != "":
		return fmt.Sprintf("%s isn't answering on port %d (%s)", plan.ServiceLabel(n.Service), n.Port, n.From)
	}
	return fmt.Sprintf("%s isn't answering on port %d", plan.ServiceLabel(n.Service), n.Port)
}
