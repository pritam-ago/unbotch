package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A Plan says how to run a project: its parts, and what to do when they fail.
// unbotch plan prints one; unbotch init writes it as RUN.md.
type Plan struct {
	Name      string
	Text      string // for people; RUN.md keeps it, but reading ignores it
	Parts     []*Part
	Rules     []PlanRule
	Libraries []string // folders with code but nothing to run
}

// Part is one runnable program in the project.
type Part struct {
	Name                      string
	Folder                    string
	Install, Build, Test, Run string
	Port                      int
	Needs, Env, After         []string
	Why                       map[string]string // key -> where the guess came from

	role      string // "frontend" or "backend", to work out after
	talksTo   int    // the port a frontend sends its API calls to
	talksFrom string // where talksTo was found
	script    string // the package.json script that runs a Node part
}

// PlanRule: when the output contains Match, say something or run a command.
type PlanRule struct{ Match, Say, Run string }

func (p *Part) guess(key, why string) {
	if p.Why == nil {
		p.Why = map[string]string{}
	}
	p.Why[key] = why
}

// fields lists a part's keys in RUN.md order, with their values as text.
func (p *Part) fields() [][2]string {
	var f [][2]string
	add := func(k, v string) {
		if v != "" {
			f = append(f, [2]string{k, v})
		}
	}
	add("folder", p.Folder)
	add("install", p.Install)
	add("build", p.Build)
	add("test", p.Test)
	add("run", p.Run)
	if p.Port > 0 {
		add("port", strconv.Itoa(p.Port))
	}
	add("needs", strings.Join(p.Needs, ", "))
	for _, e := range p.Env {
		add("env", e)
	}
	add("after", strings.Join(p.After, ", "))
	return f
}

var planKeys = []string{"folder", "install", "build", "test", "run", "port", "needs", "env", "after"}

// RunMD writes the plan in RUN.md's format.
func (pl *Plan) RunMD() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", pl.Name)
	if pl.Text != "" {
		fmt.Fprintf(&b, "%s\n", strings.TrimSpace(pl.Text))
	}
	for _, p := range pl.Parts {
		fmt.Fprintf(&b, "\n## %s\n", p.Name)
		for _, f := range p.fields() {
			fmt.Fprintf(&b, "- %s: %s\n", f[0], f[1])
		}
	}
	if len(pl.Rules) > 0 {
		b.WriteString("\n## when it fails\n")
		for _, r := range pl.Rules {
			if r.Run != "" {
				fmt.Fprintf(&b, "- %q -> run: %s\n", r.Match, r.Run)
			} else {
				fmt.Fprintf(&b, "- %q -> say: %s\n", r.Match, r.Say)
			}
		}
	}
	return b.String()
}

var (
	itemLine = regexp.MustCompile(`^-\s*([\w-]+)\s*:\s*(.*)$`)
	ruleLine = regexp.MustCompile(`^-\s*"((?:[^"\\]|\\.)*)"\s*->\s*(\w+)\s*:\s*(.+)$`)
)

// parseRunMD reads RUN.md. Only the title, parts, their keys and the rules count;
// any other text is for people and is ignored. Every mistake is reported with its line.
func parseRunMD(text string) (*Plan, []error) {
	pl := &Plan{}
	var errs []error
	var part *Part
	rules := false
	for i, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		n, l := i+1, strings.TrimSpace(raw)
		bad := func(f string, a ...any) { errs = append(errs, fmt.Errorf("line %d: "+f, append([]any{n}, a...)...)) }
		switch {
		case strings.HasPrefix(l, "## "):
			name := strings.TrimSpace(l[3:])
			part, rules = nil, strings.EqualFold(name, "when it fails")
			if !rules {
				part = &Part{Name: name}
				pl.Parts = append(pl.Parts, part)
			}
		case strings.HasPrefix(l, "# ") && pl.Name == "" && part == nil && !rules:
			pl.Name = strings.TrimSpace(l[2:])
		case rules && strings.HasPrefix(l, "-"):
			m := ruleLine.FindStringSubmatch(l)
			if m == nil {
				bad(`a rule looks like: - "text in the output" -> say: advice  (or -> run: command)`)
				continue
			}
			match, _ := strconv.Unquote(`"` + m[1] + `"`)
			switch m[2] {
			case "say":
				pl.Rules = append(pl.Rules, PlanRule{Match: match, Say: m[3]})
			case "run":
				pl.Rules = append(pl.Rules, PlanRule{Match: match, Run: m[3]})
			default:
				msg := fmt.Sprintf("a rule can say or run, not %q", m[2])
				if c := closest(m[2], []string{"say", "run"}); c != "" {
					msg += ". Did you mean " + c + "?"
				}
				bad("%s", msg)
			}
		case part != nil && strings.HasPrefix(l, "-"):
			m := itemLine.FindStringSubmatch(l)
			if m == nil {
				bad("a key looks like: - run: npm start")
				continue
			}
			if err := part.set(strings.ToLower(m[1]), strings.TrimSpace(m[2])); err != "" {
				bad("%s", err)
			}
		}
	}
	return pl, errs
}

func (p *Part) set(k, v string) string {
	list := func() []string {
		var out []string
		for _, s := range strings.Split(v, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	switch k {
	case "folder":
		p.Folder = v
	case "install":
		p.Install = v
	case "build":
		p.Build = v
	case "test":
		p.Test = v
	case "run":
		p.Run = v
	case "port":
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			return "port must be a number from 1 to 65535"
		}
		p.Port = n
	case "needs":
		p.Needs = append(p.Needs, list()...)
	case "env":
		if !strings.Contains(v, "=") {
			return "env looks like: NAME=value"
		}
		p.Env = append(p.Env, v)
	case "after":
		p.After = append(p.After, list()...)
	default:
		msg := fmt.Sprintf("unknown key %q", k)
		if c := closest(k, planKeys); c != "" {
			msg += ". Did you mean " + c + "?"
		} else {
			msg += ". Keys are: " + strings.Join(planKeys, ", ")
		}
		return msg
	}
	return ""
}
