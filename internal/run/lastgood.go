package run

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
)

// goodRun is what a project looked like the last time its program ran fine. It's kept in the
// config folder, never in the project, and holds .env names only, never values.
type goodRun struct {
	When     time.Time
	Packages map[string]string // name -> version
	Tools    map[string]string // node -> v20.11.0
	EnvNames []string
	Commit   string
	Ports    []int // where the program listened, when unbotch saw it
}

// toolVersions gives the versions of the tools a language uses.
func toolVersions(lang string) func() map[string]string {
	return func() map[string]string {
		m := map[string]string{}
		get := func(name string, args ...string) {
			if checks.Has(name) {
				if out, err := checks.Quiet(10*time.Second, nil, name, args...); err == nil {
					m[name] = strings.TrimSpace(strings.TrimPrefix(firstLineOf(out), "go version "))
				}
			}
		}
		switch lang {
		case "node", "":
			get("node", "--version")
			if v := npmVersion(); v != "" {
				m["npm"] = v
			} else {
				get("npm", "--version")
			}
		case "go":
			get("go", "version")
		case "python":
			get(checks.Python(), "--version")
		}
		return m
	}
}

// npmVersion reads npm's version from its own package.json, or gives "" when it isn't where npm is
// usually installed. Asking npm itself starts Node, a wait after every program that ran fine.
func npmVersion() string {
	bin, err := exec.LookPath("npm")
	if err != nil {
		return ""
	}
	var files []string
	if runtime.GOOS == "windows" { // npm.cmd starts the npm that npm install -g npm put in AppData, if there is one
		files = []string{filepath.Join(os.Getenv("APPDATA"), "npm", "node_modules", "npm", "package.json"),
			filepath.Join(filepath.Dir(bin), "node_modules", "npm", "package.json")}
	} else if real, err := filepath.EvalSymlinks(bin); err == nil { // .../npm/bin/npm-cli.js
		files = []string{filepath.Join(filepath.Dir(filepath.Dir(real)), "package.json")}
	}
	for _, f := range files {
		var p struct{ Name, Version string }
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &p) == nil && p.Name == "npm" {
			return p.Version
		}
	}
	return ""
}

func goodFile(t *rules.Target) string {
	wd, _ := os.Getwd()
	sum := sha256.Sum256([]byte(wd + "\x00" + strings.Join(t.Cmd, " ")))
	return filepath.Join(plan.ConfigDir(), "state", "lastgood-"+hex.EncodeToString(sum[:8])+".json")
}

// snapshotNow reads the project in the working folder.
func snapshotNow(t *rules.Target, tools func() map[string]string) goodRun {
	g := goodRun{When: time.Now(), Packages: map[string]string{}, Tools: tools(), Ports: t.SeenPorts}
	if pkg := plan.ReadJSONPkg("package.json"); pkg != nil {
		for name, spec := range pkg.AllDeps() {
			v := spec
			if inst := plan.ReadJSONPkg(filepath.Join("node_modules", name, "package.json")); inst != nil && inst.Version != "" {
				v = inst.Version
			}
			g.Packages[name] = v
		}
	}
	for _, m := range regexp.MustCompile(`(?m)^\s*(?:require\s+)?([\w.\-/]+\.[\w.\-/]+)\s+(v[\w.\-+]+)`).FindAllStringSubmatch(strings.Join(checks.ReadLines("go.mod"), "\n"), -1) {
		g.Packages[m[1]] = m[2]
	}
	for k := range checks.ParseEnvFile(".env") {
		g.EnvNames = append(g.EnvNames, k)
	}
	sort.Strings(g.EnvNames)
	if checks.Has("git") {
		if out, err := checks.Quiet(5*time.Second, nil, "git", "rev-parse", "HEAD"); err == nil {
			g.Commit = strings.TrimSpace(out)
		}
	}
	return g
}

// recordGood remembers the project as it is: its program just ran fine.
func recordGood(t *rules.Target, tools func() map[string]string) {
	b, err := json.Marshal(snapshotNow(t, tools))
	if err != nil {
		return
	}
	f := goodFile(t)
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, b, 0o600)
}

// lastGood reads what recordGood kept, or nil.
func lastGood(t *rules.Target) *goodRun {
	b, err := os.ReadFile(goodFile(t))
	if err != nil {
		return nil
	}
	var g goodRun
	if json.Unmarshal(b, &g) != nil {
		return nil
	}
	return &g
}

// changesSince lists what differs between then and now, as facts.
func changesSince(then, now goodRun) []string {
	var out []string
	var pk []string
	for _, n := range checks.SortedKeys(then.Packages) {
		if v, ok := now.Packages[n]; !ok {
			pk = append(pk, "removed "+n)
		} else if v != then.Packages[n] {
			pk = append(pk, fmt.Sprintf("%s %s → %s", n, then.Packages[n], v))
		}
	}
	for _, n := range checks.SortedKeys(now.Packages) {
		if _, ok := then.Packages[n]; !ok {
			pk = append(pk, fmt.Sprintf("added %s %s", n, now.Packages[n]))
		}
	}
	if len(pk) > 0 {
		out = append(out, "packages: "+strings.Join(pk, ", "))
	}
	for _, n := range checks.SortedKeys(then.Tools) {
		if v := now.Tools[n]; v != "" && v != then.Tools[n] {
			out = append(out, fmt.Sprintf("%s %s → %s", n, then.Tools[n], v))
		}
	}
	var env []string
	for _, n := range now.EnvNames {
		if !checks.Contains(then.EnvNames, n) {
			env = append(env, "added "+n)
		}
	}
	for _, n := range then.EnvNames {
		if !checks.Contains(now.EnvNames, n) {
			env = append(env, "removed "+n)
		}
	}
	if len(env) > 0 {
		out = append(out, ".env: "+strings.Join(env, "; ")+" (names only)")
	}
	if then.Commit != "" && now.Commit != "" && then.Commit != now.Commit {
		if log, err := checks.Quiet(5*time.Second, nil, "git", "log", "--format=%s", then.Commit+".."+now.Commit); err == nil {
			subjects := strings.Split(strings.TrimSpace(log), "\n")
			n := len(subjects)
			word := "commits"
			if n == 1 {
				word = "commit"
			}
			if len(subjects) > 3 {
				subjects = subjects[:3]
			}
			out = append(out, fmt.Sprintf("git: %d %s since then: %s", n, word, strings.Join(subjects, "; ")))
		} else {
			out = append(out, "git: the commit changed ("+then.Commit[:min(8, len(then.Commit))]+" then)")
		}
	}
	if len(then.Ports) > 0 && len(now.Ports) == 0 {
		var ps []string
		for _, p := range then.Ports {
			ps = append(ps, strconv.Itoa(p))
		}
		out = append(out, "last time it listened on "+strings.Join(ps, ", ")+"; this time it ended before listening")
	}
	return out
}

// errorFirst finds the first line of output that reads as an error message, not code or a frame.
var errorFirst = regexp.MustCompile(`(?m)^\s*(?:[\w.$]*(?:Error|Exception)\b|error\b|ERROR\b|panic:|fatal\b|FATAL\b)[^\n]*`)

// diagnoseWithChanges is diagnose, plus, when no rule matches, the first error line and what
// changed since the last run that worked: facts, not a guess at the cause.
func diagnoseWithChanges(t *rules.Target, r *rules.Result, tools func() map[string]string) *checks.Diagnosis {
	d := rules.Diagnose(t, r)
	if addChanges(d, t, r, tools) {
		d.Advise("unbotch report writes all this to a file you can share, with secrets taken out")
	}
	return d
}

// addChanges adds those facts to a diagnosis no rule made, and says whether it was one.
func addChanges(d *checks.Diagnosis, t *rules.Target, r *rules.Result, tools func() map[string]string) bool {
	if !Unknown(d) {
		return false
	}
	if m := errorFirst.FindString(r.Out); m != "" {
		d.Check("first error line: %s", firstLineOf(m))
	}
	if then := lastGood(t); then != nil {
		if ch := changesSince(*then, snapshotNow(t, tools)); len(ch) > 0 {
			d.Check("since the last run that worked (%s), these changed. They're facts, not necessarily the cause:", then.When.Format("Jan 2 15:04"))
			for _, c := range ch {
				d.Check("  %s", c)
			}
		}
	}
	return true
}

// firstLineOf is s's first line, trimmed and cut to 160 characters.
func firstLineOf(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	if len(s) > 160 {
		s = s[:160] + "..."
	}
	return s
}
