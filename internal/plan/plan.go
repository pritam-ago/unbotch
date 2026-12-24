// Package plan reads a project and works out how to run it: its parts, what each one needs, RUN.md,
// and whether you have trusted it. It only reads files: nothing from the project is run here.
package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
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
	Setup                     []string          // one-time steps, like migrations: never run without asking
	Port                      int               // the main port
	MorePorts                 []int             // any others, like a frontend a root script starts too
	Needs, Env, After         []string          // a need is a service, with ":port" when it isn't the usual one
	Remote                    []string          // services on other machines: "redis at cache.example.com:6380"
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
	for _, s := range p.Setup {
		add("setup", s)
	}
	add("build", p.Build)
	add("test", p.Test)
	add("run", p.Run)
	if p.Port > 0 {
		ports := []string{strconv.Itoa(p.Port)}
		for _, n := range p.MorePorts {
			ports = append(ports, strconv.Itoa(n))
		}
		add("port", strings.Join(ports, ", "))
	}
	add("needs", strings.Join(p.Needs, ", "))
	add("remote", strings.Join(p.Remote, ", "))
	for _, e := range p.Env {
		add("env", e)
	}
	add("after", strings.Join(p.After, ", "))
	return f
}

var planKeys = []string{"folder", "install", "setup", "build", "test", "run", "port", "needs", "remote", "env", "after"}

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

// ParseRunMD reads RUN.md. Only the title, parts, their keys and the rules count;
// any other text is for people and is ignored. Every mistake is reported with its line.
func ParseRunMD(text string) (*Plan, []error) {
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
				if c := checks.Closest(m[2], []string{"say", "run"}); c != "" {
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
	case "setup":
		p.Setup = append(p.Setup, v)
	case "build":
		p.Build = v
	case "test":
		p.Test = v
	case "run":
		p.Run = v
	case "port": // one, or several: 5000, 3000
		var ports []int
		for _, s := range list() {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > 65535 {
				return "port must be a number from 1 to 65535, or several separated by commas"
			}
			ports = append(ports, n)
		}
		if len(ports) > 0 {
			p.Port, p.MorePorts = ports[0], ports[1:]
			if len(p.MorePorts) == 0 {
				p.MorePorts = nil
			}
		}
	case "needs":
		p.Needs = append(p.Needs, list()...)
	case "remote":
		p.Remote = append(p.Remote, list()...)
	case "env":
		if !strings.Contains(v, "=") {
			return "env looks like: NAME=value"
		}
		p.Env = append(p.Env, v)
	case "after":
		p.After = append(p.After, list()...)
	default:
		msg := fmt.Sprintf("unknown key %q", k)
		if c := closestKey(k); c != "" {
			msg += ". Did you mean " + c + "?"
		} else {
			msg += ". Keys are: " + strings.Join(planKeys, ", ")
		}
		return msg
	}
	return ""
}

// Explain prints the plan with where each guess came from.
func (pl *Plan) Explain() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Plan for %s (worked out by reading files; nothing was run)\n", pl.Name)
	if pl.Text != "" {
		fmt.Fprintf(&b, "%s\n", pl.Text)
	}
	for _, p := range pl.Parts {
		fmt.Fprintf(&b, "\n%s\n", term.Bold(p.Name))
		for _, f := range p.fields() {
			line := fmt.Sprintf("  %-8s %s", f[0], f[1])
			if why := p.Why[f[0]]; why != "" {
				line = fmt.Sprintf("%-40s %s", line, term.Dim("from "+why))
			}
			b.WriteString(line + "\n")
		}
	}
	for _, p := range pl.Parts {
		if len(p.Setup) > 0 {
			b.WriteString(term.Dim("\nsetup lines are one-time steps: unbotch asks before running them.") + "\n")
			break
		}
	}
	if len(pl.Libraries) > 0 && len(pl.Parts) > 0 {
		fmt.Fprintf(&b, "\nLibraries, nothing to run: %s\n", strings.Join(pl.Libraries, ", "))
	}
	if len(pl.Rules) > 0 {
		b.WriteString("\nWhen it fails:\n")
		for _, r := range pl.Rules {
			fmt.Fprintf(&b, "  %q -> say: %s\n", r.Match, r.Say)
		}
	}
	return b.String()
}

// PlanCommand: unbotch plan [folder] prints the plan, and checks RUN.md if there is one.
// unbotch init [folder] writes the plan as RUN.md, but never over an existing one.
func PlanCommand(cmd string, args []string) int {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		term.Say(term.Red("unbotch: ") + "no folder called " + dir)
		return 2
	}
	abs, _ := filepath.Abs(dir)
	pl := ScanProject(abs)
	runmd := filepath.Join(dir, "RUN.md")
	if cmd == "plan" {
		fmt.Print(pl.Explain())
		if b, err := os.ReadFile(runmd); err == nil {
			_, errs := ParseRunMD(string(b))
			if len(errs) == 0 {
				term.Say(term.Dim("\nRUN.md is here and reads fine."))
				return 0
			}
			term.Say(term.Yellow("\nRUN.md has mistakes:"))
			for _, e := range errs {
				term.Say("  RUN.md " + e.Error())
			}
			return 1
		}
		term.Say(term.Dim("\nunbotch init writes this as RUN.md."))
		return 0
	}
	if _, err := os.Stat(runmd); err == nil {
		term.Say(term.Red("unbotch: ") + "RUN.md is already here, and I never overwrite it. unbotch plan shows what I'd write")
		return 1
	}
	text := "How to run this project. unbotch init wrote it by reading the project's files; nothing was run.\n" +
		"Check the guesses (unbotch plan says where each came from), then edit freely: text like this is for people."
	if pl.Text != "" {
		text += "\n" + pl.Text
	}
	pl.Text = text
	if err := os.WriteFile(runmd, []byte(pl.RunMD()), 0o644); err != nil {
		term.Say(term.Red("unbotch: ") + err.Error())
		return 2
	}
	term.Say(term.Green("Wrote RUN.md") + fmt.Sprintf(" with %d parts. unbotch plan shows where each guess came from.", len(pl.Parts)))
	return 0
}

// closestKey finds the key a typo meant. The keys are few and short, so two slips
// (like "rnu" for run) still count.
func closestKey(k string) string { return ClosestWithin(k, planKeys, 2) }

// ClosestWithin finds the name in have closest to want, at most max edits away.
func ClosestWithin(want string, have []string, max int) string {
	best, bd := "", max+1
	for _, h := range have {
		if d := checks.Distance(want, h); d < bd && h != want {
			best, bd = h, d
		}
	}
	return best
}
