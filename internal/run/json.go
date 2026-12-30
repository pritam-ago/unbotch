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

// unbotch --json runs a command, applies no fix, and prints one JSON object in place of the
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
	Note      string         `json:"note,omitempty"`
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
	Apply    string `json:"apply,omitempty"` // how to have unbotch make it, for one that needs no question
	Keep     string `json:"keep,omitempty"`  // how to make it permanent
}

// Unknown says whether no rule knew the error, so that the cause only repeats it.
func Unknown(d *checks.Diagnosis) bool {
	return d.Echo || strings.HasPrefix(d.Cause, "I don't recognise")
}

// withY is how a fix that changes one run is applied. It names no command: the one that ran may
// hold a secret, or need other quotes.
const withY = "run the same command with -y in place of --json"

// ToJSON turns d into its JSON form, secrets taken out. rerun says whether unbotch -y would meet
// the same error and make its fix.
func ToJSON(d *checks.Diagnosis, rerun bool) *JSONDiagnosis {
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
		if f.Auto() && rerun {
			x.Apply = withY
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

// JSON runs t and writes what came of it to standard output, with nothing else around it.
// args are the command as it was typed. It returns the exit code: the program's own, 0 for a
// server that came up.
func JSON(t *rules.Target, args []string, version string) int {
	command := quoted(args)
	out, errs := os.Stdout, os.Stderr
	if null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = null, null // the program's output and unbotch's own words
		defer null.Close()
	}
	j, code := jsonRun(t)
	os.Stdout, os.Stderr = out, errs
	j.Unbotch, j.Command = version, secretsOut()(command)
	if command == "" {
		j.Command = t.String() // unbotch picked it
	}
	WriteJSON(out, j)
	return code
}

// quoted joins args so that a reader sees where each begins and ends.
func quoted(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if out[i] = a; a == "" || strings.ContainsAny(a, " \t\"'&|;<>()$`*?") {
			out[i] = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
	}
	return strings.Join(out, " ")
}

func jsonRun(t *rules.Target) (JSONRun, int) {
	t.AllOut, t.Probe = true, true
	r := runOnce(t)
	if r.Ok() && quietCrash(t, r) {
		r.Exit = 1
	}
	j := JSONRun{Exit: &r.Exit}
	var d *checks.Diagnosis
	switch {
	case r.Live != nil:
		d = r.Live
		// It has stopped, so the whole output is there. The watcher explained one line at a time, and
		// a later line of the same error ("code: 'ECONNREFUSED'") can say less than the first.
		if buildFailed(r.Out) == nil {
			if whole := rules.Diagnose(t, &rules.Result{Exit: 1, Out: r.Out}); !Unknown(whole) {
				d = whole
			}
		}
		j.Exit = nil
		if r.Limited {
			j.Note = limitNote(t.Limit)
		}
	case r.Limited:
		j.Result, j.Exit, j.Note, j.Output = stopped, nil, limitNote(t.Limit), tailOf(r.Out)
		return j, 1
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
	rerun := true
	if d == nil {
		if shellScript(t.Cmd) != "" {
			d = diagnoseScript(t, r)
			rerun = false // -y looks at the whole script, and may not see this command in it
		}
		if d == nil || Unknown(d) {
			d = rules.Diagnose(t, r)
			shown := *r
			shown.Out = secretsOut()(r.Out) // before a line is cut: half a secret isn't recognised
			addChanges(d, t, &shown, toolVersions(t.Lang))
		}
	}
	j.Result, j.Diagnosis = failed, ToJSON(d, rerun)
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
	lines := strings.Split(strings.TrimSpace(secretsOut()(s)), "\n") // secrets first: a cut would hide half of one
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	for i, l := range lines {
		if r := []rune(l); len(r) > 300 {
			lines[i] = string(r[:300]) + "..."
		}
	}
	return strings.Join(lines, "\n")
}

// authValue is authHeader without its bare "token" and "basic", which are also words in ordinary
// errors: "Unexpected token something".
var authValue = regexp.MustCompile(`(?i)\b(Bearer\s+|Authorization["']?\s*[:=]\s*["']?\w+\s+)[\w.~+/=-]{6,}`)

// More names of secrets, for .env files and the environment. PWD alone is the working folder.
var alsoSecret = regexp.MustCompile(`(?i)PASS|DSN|_PWD|PWD_|DBPWD`)

// Settings whose names look secret and whose values are ordinary words: SESSION_DRIVER=database.
var (
	choiceName = regexp.MustCompile(`(?i)_(DRIVER|TYPE|STORE|CONNECTION|LIFETIME|DOMAIN|NAME|PATH|DIR|FILE|HOST|URL|URI|PORT|MODE|METHOD|ALGORITHM|EXPIRY|EXPIRES_IN|DESKTOP|CLASS|SOCK)$`)
	plainWord  = regexp.MustCompile(`(?i)^(postgres|postgresql|root|admin|user|guest|mysql|mongo|redis|database|cookie|file|array|memcached|password|secret|example|change[-_]?me)$`)
)

func secretSetting(name, value string) bool {
	return (secretName.MatchString(name) || alsoSecret.MatchString(name)) && !choiceName.MatchString(name) &&
		len(value) >= 4 && !harmless.MatchString(value) && !plainWord.MatchString(value)
}

// secretsOut takes secrets out of what a coding agent will read, since it may send that on. Paths,
// names and plain settings stay: without them the answer can't be acted on.
func secretsOut() func(string) string {
	var vals []string
	for _, f := range envFiles(".") {
		for k, v := range checks.ParseEnvFile(f) {
			if secretSetting(k, v) {
				vals = append(vals, v)
			}
		}
	}
	for _, e := range os.Environ() {
		if k, v, _ := strings.Cut(e, "="); secretSetting(k, v) && len(v) >= 6 {
			vals = append(vals, v)
		}
	}
	return func(s string) string {
		s, _ = redactSecrets(s, vals, authValue)
		return s
	}
}
