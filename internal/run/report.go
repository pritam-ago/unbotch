package run

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

const reportFile, reportHead = "unbotch-report.md", "# unbotch report"

// ReportOptions say where unbotch report writes. GitHub writes a job summary and an annotation
// for GitHub Actions instead of unbotch-report.md.
type ReportOptions struct {
	Out    string // the file to write, instead of unbotch-report.md
	GitHub bool
}

// Report runs the program once, diagnoses it without fixing anything, and writes a report
// the user can share. It never sends it anywhere.
func Report(t *rules.Target, version string, o ReportOptions) int {
	file := reportFile
	if o.Out != "" {
		file = o.Out
	}
	// In GitHub Actions the report goes into the job summary. GitHub keeps that file for this
	// step only, and other steps' summaries are added to, not replaced.
	summary := o.GitHub && o.Out == "" && os.Getenv("GITHUB_STEP_SUMMARY") != ""
	if summary {
		file = os.Getenv("GITHUB_STEP_SUMMARY")
	} else if b, err := os.ReadFile(file); err == nil && !bytes.HasPrefix(b, []byte(reportHead)) && !bytes.HasPrefix(b, []byte(githubHead)) {
		term.Say(term.Red("unbotch: ") + file + " is already here and unbotch didn't write it, so I left it alone")
		return 2
	}
	term.Say(term.Dim("> " + t.String()))
	t.AllOut = true // go test and pytest print their failures on stdout
	r := run(t)
	var d *checks.Diagnosis
	if !r.Ok() {
		d = diagnoseScript(t, r)
		d.Print(0)
	}
	if o.GitHub && d == nil {
		return r.Exit // it passed: nothing to add to the summary
	}
	env := map[string]string{}
	for _, f := range envFiles(".") {
		for k, v := range checks.ParseEnvFile(f) {
			env[k] = v
		}
	}
	var text string
	if o.GitHub {
		text = githubText(t, r, d, version)
	} else {
		text = reportText(t, r, d, version)
	}
	text, n := redact(text, env)
	if o.GitHub {
		text += githubFoot(n, version)
	} else {
		text += fmt.Sprintf("\n## Removed\n\n- %d values from .env files and secret environment variables\n- %d passwords in URLs\n"+
			"- %d tokens, keys and other secrets\n- %d names, emails and home folders\n", n.env, n.urls, n.secrets, n.names)
	}
	var err error
	if summary {
		err = appendFile(file, text)
	} else {
		err = os.WriteFile(file, []byte(text), 0o644)
	}
	if err != nil {
		term.Say(term.Red("unbotch: ") + err.Error())
		return 2
	}
	if o.GitHub {
		if a := annotation(d, env); a != "" {
			fmt.Println(a)
		}
		if summary {
			term.Say(term.Green("\nWrote ") + "why it failed to this step's job summary. Secrets and personal details are taken out.")
			return r.Exit
		}
	}
	term.Say(term.Green("\nWrote ") + file + ". Secrets and personal details are taken out, but read it before you share it. Nothing was sent anywhere.")
	return r.Exit
}

// envFiles are every .env file in the project, also in its parts' folders.
func envFiles(dir string) []string {
	var fs []string
	filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() {
			if p != dir && checks.NotTheApp[e.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(e.Name(), ".env") || strings.HasSuffix(e.Name(), ".env") {
			fs = append(fs, p)
		}
		return nil
	})
	return fs
}

func appendFile(name, s string) error {
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(s); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// diagnoseScript diagnoses a shell script command by command: rules know `npm ci`, not
// `bash -c "npm ci && npm test"`. The first command a rule recognises wins.
func diagnoseScript(t *rules.Target, r *rules.Result) *checks.Diagnosis {
	if s := shellScript(t.Cmd); s != "" {
		for _, c := range scriptCommands(s) {
			sub := *t
			sub.Cmd, sub.Lang = c, checks.LangOfCmd(c)
			if d := rules.Diagnose(&sub, r); !d.Echo && !strings.HasPrefix(d.Cause, "I don't recognise") {
				return d
			}
		}
	}
	return rules.Diagnose(t, r)
}

// Tools whose versions matter, per language.
var langTools = map[string][]string{"node": {"node", "npm"}, "python": {"python"}, "go": {"go"}, "java": {"java", "mvn", "gradle"},
	"c": {"gcc", "clang"}, "rust": {"rustc", "cargo"}}

func toolVersion(tool string) string {
	if tool == "python" {
		tool = checks.Python()
	}
	if !checks.Has(tool) {
		return ""
	}
	arg := "--version"
	if tool == "go" {
		arg = "version"
	} else if tool == "java" {
		arg = "-version"
	}
	out, _ := checks.Quiet(10*time.Second, nil, tool, arg)
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

func reportText(t *rules.Target, r *rules.Result, d *checks.Diagnosis, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\nMade by unbotch %s on %s. Secrets and personal details were taken out (counted at the end).\n"+
		"unbotch never sends this anywhere: share it yourself if you want help.\n\n## System\n\n- %s %s\n",
		reportHead, version, time.Now().UTC().Format("2006-01-02 15:04 UTC"), runtime.GOOS, runtime.GOARCH)
	tools := langTools[t.Lang]
	if t.Lang == "" {
		tools = []string{"node", "python", "go", "java", "gcc", "rustc", "docker"}
	}
	for _, tool := range tools {
		if v := toolVersion(tool); v != "" {
			fmt.Fprintf(&b, "- %s: %s\n", tool, v)
		}
	}
	wd, _ := os.Getwd()
	fmt.Fprintf(&b, "\n## Command\n\n    %s\n\nin %s\n\n## Result\n\n", t.String(), wd)
	switch {
	case r.StartErr != nil:
		fmt.Fprintf(&b, "It couldn't start: %v\n", r.StartErr)
	case r.Ok():
		b.WriteString("It ran and exited with 0, so there's nothing to diagnose.\n")
	default:
		fmt.Fprintf(&b, "Exit code %d (%s)\n", r.Exit, r.State)
	}
	if d != nil {
		fmt.Fprintf(&b, "\n## Diagnosis\n\n%s\n", d.Cause)
		if d.Likely {
			b.WriteString("\nThis is likely, not certain.\n")
		}
		if d.File != "" {
			name := d.File
			if rel := checks.RelPath(d.File); rel != "" {
				name = rel
			}
			fmt.Fprintf(&b, "\nAt %s:%d: `%s`\n", filepath.ToSlash(name), d.Line, rules.SrcLine(d.File, d.Line))
		}
		for _, c := range d.SharedChecks() {
			fmt.Fprintf(&b, "- checked: %s\n", c)
		}
		if d.Earlier != "" {
			fmt.Fprintf(&b, "- %s\n", d.EarlierNote())
		}
		for _, a := range d.Advice {
			fmt.Fprintf(&b, "- try: %s\n", a)
		}
		for _, f := range d.Fixes {
			fmt.Fprintf(&b, "- fix unbotch can apply (not applied for this report): %s\n", f.Desc)
		}
	}
	lines := strings.Split(strings.TrimRight(r.Out, "\n"), "\n")
	if len(lines) > 80 {
		lines = lines[len(lines)-80:]
	}
	fmt.Fprintf(&b, "\n## Output\n\nThe last %d lines.\n\n~~~~\n%s\n~~~~\n", len(lines), strings.Join(lines, "\n"))
	return b.String()
}

// removed counts what redact took out, so the report can say so.
type removed struct{ env, secrets, urls, names int }

// .env values that tell what's going on without giving anything away.
var harmless = regexp.MustCompile(`(?i)^(\d+|true|false|yes|no|on|off|null|none|development|production|test|staging|local|localhost|debug|info|warn|error)$`)

var (
	privateKey = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
	urlLogin   = regexp.MustCompile(`([a-zA-Z][\w+.-]*://[^:/\s@]+):([^@/\s]+)@`)
	tokens     = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,}|npm_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|` +
		`[sr]k_(?:live|test)_[A-Za-z0-9]{10,}|sk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}|xox[abprs]-[A-Za-z0-9-]{10,}|AIza[\w-]{30,}|` +
		`eyJ[\w-]+\.eyJ[\w-]+\.[\w-]+)`)
	authHeader = regexp.MustCompile(`(?i)\b((?:Bearer|Basic|Token)\s+)[\w.~+/=-]{6,}`)
	keyValue   = regexp.MustCompile(`(?i)\b(\w*?(?:password|passwd|pwd|secret|token|api[_-]?key|apikey|credentials?|private[_-]?key))(["']?\s*[:=]\s*["']?)([^\s"'&,;}]+)`)
	usersPath  = regexp.MustCompile(`(?i)\b([A-Z]:[\\/]+Users[\\/]+)([^\\/\s"'<>:]+)`)
	unixHome   = regexp.MustCompile(`(/(?:home|Users)/)([^/\s"'<>:]+)`)
	// The domain ends in a name of letters (.com, .co.uk): ms@2.1.3 and lodash@4.17.21 are packages.
	email = regexp.MustCompile(`\b[\w.+-]+@(?:[\w-]+\.)+[A-Za-z]{2,}\b`)
)

// secretName is what a variable that holds a secret is called.
var secretName = regexp.MustCompile(`(?i)TOKEN|SECRET|PASSWORD|PASSWD|KEY|AUTH|CREDENTIAL|PRIVATE|SESSION|COOKIE`)

func replaceCounting(s string, re *regexp.Regexp, with string, count *int) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		*count++
		return re.ReplaceAllString(m, with)
	})
}

// redactSecrets is the part of redact that takes out secrets: env's values, secret-looking
// environment variables, passwords in URLs, tokens and keys. auth finds the ones in headers.
func redactSecrets(s string, env map[string]string, auth *regexp.Regexp) (string, removed) {
	var n removed
	replace := func(re *regexp.Regexp, with string, count *int) { s = replaceCounting(s, re, with, count) }
	replace(privateKey, "<private key removed>", &n.secrets)
	replace(urlLogin, "$1:<redacted>@", &n.urls)

	// Values from .env and from secret-looking variables, also in their URL-encoded forms.
	var vals []string
	for _, v := range env {
		if len(v) >= 4 && !harmless.MatchString(v) {
			vals = append(vals, v)
		}
	}
	for _, e := range os.Environ() {
		if k, v, _ := strings.Cut(e, "="); secretName.MatchString(k) && len(v) >= 6 {
			vals = append(vals, v)
		}
	}
	sort.Slice(vals, func(i, j int) bool { return len(vals[i]) > len(vals[j]) }) // longest first
	for _, v := range vals {
		quoted := strings.Trim(strconv.Quote(v), `"`) // as it looks inside JSON or a Go error
		for _, form := range []string{v, quoted, url.QueryEscape(v), url.PathEscape(v), strings.ReplaceAll(url.QueryEscape(v), "+", "%20")} {
			if c := strings.Count(s, form); c > 0 {
				s = strings.ReplaceAll(s, form, "<redacted>")
				n.env += c
			}
		}
	}
	replace(tokens, "<redacted>", &n.secrets)
	replace(auth, "$1<redacted>", &n.secrets)
	replace(keyValue, "$1$2<redacted>", &n.secrets)
	return s, n
}

// redact removes secrets and personal details from s: .env values, secret-looking
// environment variables, passwords in URLs, tokens and keys, the user's name in paths,
// the computer's name and email addresses.
func redact(s string, env map[string]string) (string, removed) {
	s, n := redactSecrets(s, env, authHeader)
	replace := func(re *regexp.Regexp, with string, count *int) { s = replaceCounting(s, re, with, count) }
	// Personal details: the home folder, user names in paths, the user and computer names.
	if home, err := os.UserHomeDir(); err == nil && len(home) > 3 {
		for _, h := range []string{home, strings.ReplaceAll(home, `\`, "/")} {
			if c := strings.Count(strings.ToLower(s), strings.ToLower(h)); c > 0 {
				s = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(h)).ReplaceAllString(s, "~")
				n.names += c
			}
		}
	}
	replace(usersPath, "$1<user>", &n.names)
	replace(unixHome, "$1<user>", &n.names)
	names := map[string]string{}
	if u, err := user.Current(); err == nil {
		names[u.Username[strings.LastIndexAny(u.Username, `\/`)+1:]], names[u.Name] = "<user>", "<user>"
	}
	if h, err := os.Hostname(); err == nil {
		names[h] = "<computer>"
	}
	for name, with := range names {
		if len(name) >= 3 {
			replace(regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(name)+`\b`), with, &n.names)
		}
	}
	replace(email, "<email>", &n.names)
	return s, n
}
