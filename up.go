package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// unbotch up starts a project: it reads RUN.md (or scans the folder), checks, installs,
// builds, tests and runs each part, in the order "after" asks for. Node and Go parts only.

// upPart is a part of the plan as unbotch up sees it.
type upPart struct {
	*Part
	kind     string   // "node" or "go"
	dir      string   // the part's folder, absolute
	root     string   // the project's folder, where RUN.md is
	warnings int      // what its check warned about
	found    []string // causes its steps already found, like a pinned Node version
}

// loadPlan reads RUN.md, or scans the folder when there's none. text is what trust is about.
func loadPlan(root string) (pl *Plan, text, source string, errs []error) {
	if b, err := os.ReadFile(filepath.Join(root, "RUN.md")); err == nil {
		pl, errs = parseRunMD(string(b))
		return pl, string(b), "RUN.md", errs
	}
	pl = scanProject(root)
	return pl, pl.RunMD(), "a scan of this folder (there's no RUN.md)", nil
}

// partKind says whether unbotch up can run a part: by its run command.
func partKind(p *Part) string {
	switch strings.ToLower(strings.Fields(p.Run + " x")[0]) {
	case "npm", "npx", "yarn", "pnpm", "bun", "node":
		return "node"
	case "go":
		return "go"
	}
	return ""
}

// upOrder puts each part after the parts it waits for. A loop in "after" is an error.
func upOrder(parts []*upPart) ([]*upPart, error) {
	byName := map[string]*upPart{}
	for _, p := range parts {
		byName[p.Name] = p
	}
	var out []*upPart
	state := map[string]int{} // 1: being placed, 2: placed
	var place func(p *upPart, path []string) error
	place = func(p *upPart, path []string) error {
		switch state[p.Name] {
		case 2:
			return nil
		case 1:
			return fmt.Errorf("the parts wait for each other in a loop: %s", strings.Join(append(path, p.Name), " -> "))
		}
		state[p.Name] = 1
		for _, a := range p.After {
			if dep := byName[a]; dep != nil {
				if err := place(dep, append(path, p.Name)); err != nil {
					return err
				}
			}
		}
		state[p.Name] = 2
		out = append(out, p)
		return nil
	}
	for _, p := range parts {
		if err := place(p, nil); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// upCommand: unbotch up [part], with -n to only print the steps.
func upCommand(args []string, o options) int {
	var only []string
	for _, a := range args {
		switch a {
		case "-n", "--dry-run":
			o.dry = true
		case "-y", "--yes":
			o.yes = true
		default:
			only = append(only, a)
		}
	}
	root, _ := os.Getwd()
	pl, text, source, errs := loadPlan(root)
	if len(errs) > 0 {
		say(red("unbotch up: ") + "RUN.md has mistakes, so nothing runs:")
		for _, e := range errs {
			say("  RUN.md " + e.Error())
		}
		return 2
	}
	var parts []*upPart
	var names []string
	for _, p := range pl.Parts {
		names = append(names, p.Name)
		if len(only) > 0 && !contains(only, p.Name) {
			continue
		}
		if k := partKind(p); k != "" {
			parts = append(parts, &upPart{Part: p, kind: k, dir: filepath.Join(root, p.Folder), root: root})
		} else {
			say(dim(p.Name + ": skipped, unbotch up runs Node and Go parts only"))
		}
	}
	for _, n := range only {
		if !contains(names, n) {
			msg := fmt.Sprintf("no part called %q", n)
			if c := closestWithin(n, names, 2); c != "" { // part names are short: "wbe" is two slips from web
				msg += ". Did you mean " + c + "?"
			}
			say(red("unbotch up: ") + msg)
			return 2
		}
	}
	if len(parts) == 0 {
		say(red("unbotch up: ") + "nothing to run here. unbotch plan shows what I found")
		return 2
	}
	parts, err := upOrder(parts)
	if err != nil {
		say(red("unbotch up: ") + err.Error())
		return 2
	}
	if o.dry {
		printSteps(parts, source)
		return 0
	}
	if !askTrust(pl, root, text, source) {
		return 1
	}
	return startParts(parts, o)
}

// printSteps is unbotch up -n: what would happen, in order. Nothing runs.
func printSteps(parts []*upPart, source string) {
	say(bold("unbotch up -n") + ": the steps from " + source + ". Nothing will run.")
	for _, p := range parts {
		say("\n" + bold(p.Name) + dim("  ("+p.Folder+")"))
		n := 0
		step := func(f string, a ...any) {
			n++
			say(fmt.Sprintf("  %d. %s", n, fmt.Sprintf(f, a...)))
		}
		step("check the tools, ports, .env and databases it needs")
		if p.Install != "" {
			step("install, if the lock file is newer than what's installed: %s", p.Install)
		}
		for _, s := range p.Setup {
			step("setup, once, and I'll ask first: %s", s)
		}
		if p.Build != "" {
			step("build (an error stops this part): %s", p.Build)
		}
		if p.Test != "" {
			step("test (a failure only warns): %s", p.Test)
		}
		for _, a := range p.After {
			step("waits for %s to be ready (up to 60s)", a)
		}
		step("run: %s", p.Run)
		if p.Port > 0 {
			step("ready when port %d answers", p.Port)
		}
	}
}
