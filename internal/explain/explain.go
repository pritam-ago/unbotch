// Package explain reads an error someone pasted or piped in, with no program to run, and says
// what it means: the same rules unbotch uses when it runs a program, then the error pages.
// It never changes anything: a fix it knows is named, for unbotch to apply when it runs.
package explain

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/learn"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/run"
	"github.com/pritam-ago/unbotch/internal/term"
)

// SiteErrors is where the error pages are.
const SiteErrors = "https://pritam-ago.github.io/unbotch/errors/"

type page struct {
	n          int
	text, slug string
	also       []string // other real wordings of the same error
	fixes      bool
	cause      string
	fix        []string
	ways       []way
}

// way is one wording of a page's error, as regexps: exact, and with any number (nil without).
type way struct {
	n            int // its length, so the longest, most specific wording wins
	match, loose *regexp.Regexp
}

// Num is the problem's number in docs/problems.md.
func (p *page) Num() int { return p.n }

// URL is the page's address.
func (p *page) URL() string { return SiteErrors + p.slug + "/" }

func init() {
	for i := range pages {
		p := &pages[i]
		for _, text := range append([]string{p.text}, p.also...) {
			w := way{n: len(text), match: regexp.MustCompile("(?i)" + pattern(text, false))}
			// Numbers in a message are often a port or a time that changes ("port 3000", "10000ms").
			// An address is the exception: 127.0.0.1:5432 and :6379 are different pages.
			if regexp.MustCompile(`\d`).MatchString(text) && !strings.Contains(text, "ECONNREFUSED") {
				w.loose = regexp.MustCompile("(?i)" + pattern(text, true))
			}
			p.ways = append(p.ways, w)
		}
	}
}

var quotes = regexp.MustCompile("[`'\"\u2018\u2019\u201c\u201d]")

// npm 10 begins its lines with "npm error", older npm with "npm ERR!": the pages have the old.
var npmError = regexp.MustCompile(`(?m)^npm error\b`)

// plain is text as pages are matched: no quotes, since tools change them ("start" or start,
// 'main.X' or `main.X`), and npm's old prefix.
func plain(s string) string {
	return quotes.ReplaceAllString(npmError.ReplaceAllString(s, "npm ERR!"), "")
}

// pattern turns an error text into a regexp that ignores spacing and quotes.
func pattern(text string, loose bool) string {
	var b strings.Builder
	for _, f := range strings.Fields(text) {
		if b.Len() > 0 {
			b.WriteString(`\s+`)
		}
		f = plain(f)
		if f == "" {
			continue
		}
		q := regexp.QuoteMeta(f)
		if loose {
			q = regexp.MustCompile(`\d+`).ReplaceAllString(q, `\d+`)
		}
		b.WriteString(q)
	}
	return b.String()
}

// Page finds the error page for text: the longest page text in it, exact numbers first.
func Page(text string) *page {
	t := plain(text)
	var best *page
	bestLen, bestExact := 0, false
	for i := range pages {
		p := &pages[i]
		for _, w := range p.ways {
			exact := w.match.MatchString(t)
			if !exact && (w.loose == nil || !w.loose.MatchString(t)) {
				continue
			}
			if best == nil || exact && !bestExact || exact == bestExact && w.n > bestLen {
				best, bestLen, bestExact = p, w.n, exact
			}
		}
	}
	return best
}

// Result is what explain found.
type Result struct {
	Known     bool
	Diagnosis *checks.Diagnosis // from a rule, or nil
	Page      *page             // the error's page on the site, or nil
	Lang      string            // the language the error seems to come from
}

var langSigns = []struct {
	lang string
	re   *regexp.Regexp
}{
	{"python", regexp.MustCompile(`Traceback \(most recent call last\)|(?m)^\w+(Error|Exception): |File "[^"]+\.py", line \d+|No module named|pip install|\bvenv\b`)},
	{"node", regexp.MustCompile(`npm (ERR!|error|warn)|node:internal|node_modules|\.m?[jt]sx?:\d+|ERR_[A-Z_]+|ERR_PNPM|yarn |pnpm |\bnpx\b|Node\.js|\bvite\b|\bnext\b|MongooseError|Mongo\w*Error`)},
	{"go", regexp.MustCompile(`(?m)^go: |\.go:\d+|go\.mod|go\.sum|GOROOT|GOPATH|goroutine \d+|dial tcp`)},
	{"java", regexp.MustCompile(`Exception in thread|\.java:\d+|\bjavac\b|\[ERROR\]|BUILD FAILED|UnsupportedClassVersionError|class file version|\bmvn\b|[Gg]radle|JAVA_HOME`)},
	{"rust", regexp.MustCompile(`error\[E\d{4}\]|\bcargo\b|rustc`)},
	{"c", regexp.MustCompile(`\.(c|cc|cpp|h|hpp):\d+:\d+: (fatal )?error|undefined reference to|collect2|\bgcc\b|\bg\+\+`)},
}

// commands are what a target of each language runs. Rules look at the command's name, never
// run it: explain gives them made-up targets that start nothing.
var commands = map[string][][]string{
	"python": {{"python"}},
	"node":   {{"node"}, {"npm", "install"}},
	"go":     {{"go", "build"}},
	"java":   {{"javac"}, {"java"}},
	"rust":   {{"cargo", "build"}},
	"c":      {{"gcc"}},
}

// Explain works out what text means. Rules check this machine and this folder as they would
// for a real run, so run it where the error happened when you can.
func Explain(text string) Result {
	text = Clean(text)
	var r Result
	r.Page = Page(text)
	res := &rules.Result{Exit: 1, Out: text}
	for _, l := range langSigns {
		if l.re.MatchString(text) {
			if r.Lang == "" {
				r.Lang = l.lang
			}
			for _, c := range commands[l.lang] {
				if d := diagnose(&rules.Target{Lang: l.lang, Cmd: append([]string(nil), c...)}, res); d != nil {
					r.Known, r.Diagnosis = true, d
					return r
				}
			}
		}
	}
	if d := diagnose(&rules.Target{Cmd: []string{"unbotch-explain"}}, res); d != nil {
		r.Known, r.Diagnosis = true, d
		return r
	}
	r.Known = r.Page != nil
	return r
}

// diagnose asks the rules, and says nil when none of them knows the error.
func diagnose(t *rules.Target, r *rules.Result) *checks.Diagnosis {
	t.Runner = func(*rules.Target) *rules.Result { return r } // a rule that tries again gets the same error, never a real run
	d := rules.Diagnose(t, r)
	if d.Echo && strings.Contains(d.Cause, "its own error") || strings.HasPrefix(d.Cause, "I don't recognise") {
		return nil
	}
	return d
}

// Clean takes colours and Windows line ends out, and keeps the end of a long log, which is
// where the error is.
func Clean(s string) string {
	s = strings.ReplaceAll(checks.Ansi.ReplaceAllString(s, ""), "\r\n", "\n")
	const keep = 256 << 10
	if len(s) > keep {
		s = s[len(s)-keep:]
	}
	return s
}

const usage = `usage: unbotch explain [--json] "the error text"
       some-command 2>&1 | unbotch explain
       unbotch explain build.log
`

// Command is unbotch explain. It exits 0 when it knew the error, 1 when it didn't.
func Command(args []string) int {
	var rest []string
	asJSON := false
	for _, a := range args {
		if a == "--learn" {
			learn.On = true
		} else if a == "--json" {
			asJSON = true
		} else {
			rest = append(rest, a)
		}
	}
	text, err := input(rest)
	if err != nil {
		fmt.Fprint(os.Stderr, term.Red("unbotch: ")+err.Error()+"\n\n"+usage)
		return 2
	}
	if strings.TrimSpace(text) == "" {
		fmt.Fprint(os.Stderr, "unbotch: there's no error text to explain\n\n"+usage)
		return 2
	}
	r := Explain(text)
	if asJSON {
		run.WriteJSON(os.Stdout, ToJSON(r))
	} else {
		Print(os.Stdout, r, term.StyledOut())
	}
	if r.Known {
		return 0
	}
	return 1
}

// JSON is what unbotch explain --json prints.
type JSON struct {
	Known     bool               `json:"known"`
	Diagnosis *run.JSONDiagnosis `json:"diagnosis,omitempty"`
	Page      string             `json:"page,omitempty"`
}

// ToJSON is r for programs to read. A cause that comes only from an error page is likely: nothing
// on this machine was checked for it.
func ToJSON(r Result) JSON {
	j := JSON{Known: r.Known}
	if r.Diagnosis != nil {
		j.Diagnosis = run.ToJSON(r.Diagnosis, "none")
	} else if r.Page != nil {
		j.Diagnosis = &run.JSONDiagnosis{Confidence: "likely", Cause: r.Page.cause, Try: r.Page.fix}
	}
	if r.Page != nil {
		j.Page = r.Page.URL()
	}
	return j
}

// input is the text: the arguments, a file named by the only argument, or what comes in on stdin.
func input(args []string) (string, error) {
	if len(args) == 1 && args[0] != "-" {
		if st, err := os.Stat(args[0]); err == nil && !st.IsDir() {
			b, err := os.ReadFile(args[0])
			return string(b), err
		}
	}
	if len(args) > 0 && !(len(args) == 1 && args[0] == "-") {
		return strings.Join(args, " "), nil
	}
	if term.IsTTY(os.Stdin) {
		fmt.Fprintln(os.Stderr, term.Dim("Paste the error, then press Ctrl-D (on Windows: Ctrl-Z, then Enter)."))
	}
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<20))
	return string(b), err
}

// Print says what the error means, then where to read more.
func Print(w io.Writer, r Result, colour bool) {
	paint := func(f func(string) string, s string) string {
		if colour {
			return f(s)
		}
		return s
	}
	var said []string
	switch {
	case r.Diagnosis != nil:
		d := r.Diagnosis
		if d.Likely {
			fmt.Fprintln(w, paint(term.Yellow, "What it means (likely, not certain): ")+d.Cause)
		} else {
			fmt.Fprintln(w, paint(term.Red, "What it means: ")+d.Cause)
		}
		said = append(said, d.Cause)
		if d.File != "" && checks.Exists(d.File) {
			name := d.File
			if rel := checks.RelPath(d.File); rel != "" {
				name = rel
			}
			fmt.Fprintf(w, "  %s:%d\n", name, d.Line)
		}
		for _, c := range d.Checks {
			fmt.Fprintln(w, "  "+paint(term.Mint, "checked  "+c))
			said = append(said, c)
		}
		if d.Earlier != "" {
			fmt.Fprintln(w, "  "+paint(term.Dim, d.EarlierNote()))
		}
		for _, a := range d.Advice {
			fmt.Fprintln(w, "  "+paint(term.Accent, "try      "+a))
			said = append(said, a)
		}
		for _, f := range d.Fixes {
			fmt.Fprintln(w, "  "+paint(term.Accent, "unbotch  can do this itself when it runs your program: "+f.Desc))
			said = append(said, f.Desc)
		}
		if len(d.Fixes) > 0 {
			fmt.Fprintln(w, paint(term.Dim, "  Run your command through unbotch, like "+example(r.Lang)+", and it asks before it changes anything."))
		}
		if len(d.Checks) > 0 {
			fmt.Fprintln(w, paint(term.Dim, "  The checks looked at this machine and this folder."))
		}
	case r.Page != nil:
		fmt.Fprintln(w, paint(term.Red, "What it means: ")+r.Page.cause)
		said = append(said, r.Page.cause)
		for _, f := range r.Page.fix {
			fmt.Fprintln(w, "  "+paint(term.Accent, "try      "+f))
			said = append(said, f)
		}
	default:
		fmt.Fprintln(w, paint(term.Yellow, "I don't recognise this error, so I won't guess."))
		fmt.Fprintln(w, "  The last line that says error, or the first line of a traceback, is usually the one that matters.")
		fmt.Fprintln(w, "  If it's a setup error others will hit, report it: https://github.com/pritam-ago/unbotch/issues")
	}
	if r.Page != nil {
		fmt.Fprintln(w, "\nMore on this error: "+paint(term.Bold, r.Page.URL()))
	}
	learn.Block(w, strings.Join(said, "\n"), func(s string) string { return paint(term.Dim, s) })
}

func example(lang string) string {
	switch lang {
	case "python":
		return "unbotch app.py"
	case "go":
		return "unbotch go run ."
	case "java":
		return "unbotch Main.java"
	case "node":
		return "unbotch npm start"
	}
	return "unbotch npm start or unbotch app.py"
}

// Pages lists the problems that have a page, by number.
func Pages() []int {
	var ns []int
	for _, p := range pages {
		ns = append(ns, p.n)
	}
	return ns
}
