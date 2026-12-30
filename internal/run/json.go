package run

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
)

// unbotch --json runs a command once, changes nothing, and prints one JSON object in place of the
// program's output: for scripts and coding agents, which would otherwise read the whole log.

// What a run came to, in JSONRun.Result.
const (
	passed    = "passed"    // it ended with 0
	failed    = "failed"    // it ended with an error, or reported a problem while it ran
	listening = "listening" // a server: it came up, so unbotch stopped it
	stopped   = "stopped"   // something else stopped it before it ended
)

// JSONRun is what unbotch --json <command> prints.
type JSONRun struct {
	Unbotch   string         `json:"unbotch"` // the version
	Command   string         `json:"command"`
	Result    string         `json:"result"`
	Exit      *int           `json:"exit,omitempty"` // the program's own, when it ended by itself
	Ports     []int          `json:"ports,omitempty"`
	Diagnosis *JSONDiagnosis `json:"diagnosis,omitempty"`
	Output    string         `json:"output_tail,omitempty"` // only when the cause isn't known for sure
}

// JSONDiagnosis is a checks.Diagnosis for programs to read.
type JSONDiagnosis struct {
	Confidence string    `json:"confidence"` // known, likely or unknown
	Cause      string    `json:"cause"`
	File       string    `json:"file,omitempty"`
	Line       int       `json:"line,omitempty"`
	Source     string    `json:"source,omitempty"` // the text of that line
	Checked    []string  `json:"checked,omitempty"`
	Earlier    string    `json:"earlier,omitempty"`
	Try        []string  `json:"try,omitempty"`
	Fixes      []JSONFix `json:"fixes,omitempty"`
}

// JSONFix is a fix unbotch knows. None is applied under --json.
type JSONFix struct {
	Fix      string `json:"fix"`
	AskFirst bool   `json:"ask_first"`       // it changes more than one run, or isn't certain
	Does     string `json:"does,omitempty"`  // what it does beyond this run
	Apply    string `json:"apply,omitempty"` // the command that applies it, for one that needs no question
	Keep     string `json:"keep,omitempty"`  // how to make it permanent
}

// Unknown says whether no rule knew the error, so that the cause only repeats it.
func Unknown(d *checks.Diagnosis) bool {
	return d.Echo || strings.HasPrefix(d.Cause, "I don't recognise")
}

// ToJSON turns d into its JSON form, secrets taken out. command is what unbotch was asked to run, or
// "none" when there is nothing to run again.
func ToJSON(d *checks.Diagnosis, command string) *JSONDiagnosis {
	clean := secretsOut()
	all := func(in []string) (out []string) {
		for _, s := range in {
			out = append(out, clean(s))
		}
		return out
	}
	j := &JSONDiagnosis{Confidence: "known", Cause: clean(d.Cause), Checked: all(d.SharedChecks()), Earlier: clean(d.Earlier), Try: all(d.Advice)}
	if Unknown(d) {
		j.Confidence = "unknown"
	} else if d.Likely {
		j.Confidence = "likely"
	}
	if d.File != "" {
		j.File, j.Line = d.File, d.Line
		if rel := checks.RelPath(d.File); rel != "" {
			j.File = rel
		}
		j.File = filepath.ToSlash(j.File)
		j.Source = clean(rules.SrcLine(d.File, d.Line))
	}
	for _, f := range d.Fixes {
		x := JSONFix{Fix: clean(f.Desc), AskFirst: !f.Auto(), Does: f.Does, Keep: clean(f.Keep)}
		if f.Auto() && command != "none" {
			x.Apply = strings.TrimSpace("unbotch -y " + clean(command))
		}
		j.Fixes = append(j.Fixes, x)
	}
	return j
}

// WriteJSON prints v the way every --json does.
func WriteJSON(w io.Writer, v any) {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false) // <file> and && stay readable
	e.SetIndent("", "  ")
	e.Encode(v)
}

// JSON runs t once and writes what came of it to standard output, with nothing else around it.
// args are the command as it was typed. It returns the exit code: the program's own, 0 for a
// server that came up.
func JSON(t *rules.Target, args []string, version string) int {
	command := quoted(args)
	out, errs := os.Stdout, os.Stderr
	if null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = null, null // the program's output and unbotch's own words
		defer null.Close()
	}
	j, code := jsonRun(t, command)
	os.Stdout, os.Stderr = out, errs
	j.Unbotch, j.Command = version, secretsOut()(command)
	if command == "" {
		j.Command = t.String() // unbotch picked it
	}
	WriteJSON(out, j)
	return code
}

// quoted joins args as a shell would need them typed.
func quoted(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if out[i] = a; a == "" || strings.ContainsAny(a, " \t\"'&|;<>()$`*?") {
			out[i] = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
	}
	return strings.Join(out, " ")
}

func jsonRun(t *rules.Target, command string) (JSONRun, int) {
	t.AllOut, t.Probe = true, true
	r := runOnce(t)
	if r.Ok() && quietCrash(t, r) {
		r.Exit = 1
	}
	j := JSONRun{Exit: &r.Exit}
	var d *checks.Diagnosis
	switch {
	case r.Live != nil && (r.Restart || r.Interrupted):
		d = r.Live
		// It has stopped, so the whole output is there. The watcher explained one line at a time, and
		// a later line of the same error ("code: 'ECONNREFUSED'") can say less than the first.
		if buildFailed(r.Out) == nil {
			if whole := rules.Diagnose(t, &rules.Result{Exit: 1, Out: r.Out}); !Unknown(whole) {
				d = whole
			}
		}
		j.Exit, j.Ports = nil, t.SeenPorts
	case r.Restart:
		j.Result, j.Exit, j.Ports = listening, nil, t.SeenPorts
		recordGood(t, toolVersions(t.Lang))
		return j, 0
	case r.Interrupted:
		j.Result, j.Exit, j.Output = stopped, nil, tailOf(r.Out)
		return j, 1
	default:
		if d = endedWithoutPort(t, r); d == nil && r.Ok() {
			j.Result = passed
			recordGood(t, toolVersions(t.Lang))
			return j, 0
		}
	}
	if d == nil {
		if shellScript(t.Cmd) != "" {
			d = diagnoseScript(t, r)
		}
		if d == nil || Unknown(d) {
			d = rules.Diagnose(t, r)
			addChanges(d, t, r, toolVersions(t.Lang))
		}
	}
	j.Result, j.Diagnosis = failed, ToJSON(d, command)
	if j.Diagnosis.Confidence != "known" {
		j.Output = tailOf(r.Out)
	}
	if r.Exit == 0 {
		return j, 1
	}
	return j, r.Exit
}

// tailOf is the last 40 lines of the output, long lines cut.
func tailOf(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	for i, l := range lines {
		if r := []rune(l); len(r) > 300 {
			lines[i] = string(r[:300]) + "..."
		}
	}
	return secretsOut()(strings.Join(lines, "\n"))
}

// authValue is authHeader without its bare "token" and "basic", which are also words in ordinary
// errors: "Unexpected token something".
var authValue = regexp.MustCompile(`(?i)\b(Bearer\s+|Authorization["']?\s*[:=]\s*["']?\w+\s+)[\w.~+/=-]{6,}`)

// secretsOut takes secrets out of what a coding agent will read, since it may send that on. Paths,
// names and plain settings stay: without them the answer can't be acted on.
func secretsOut() func(string) string {
	env := map[string]string{}
	for _, f := range envFiles(".") {
		for k, v := range checks.ParseEnvFile(f) {
			if secretName.MatchString(k) {
				env[k] = v
			}
		}
	}
	return func(s string) string {
		s, _ = redactSecrets(s, env, authValue)
		return s
	}
}
