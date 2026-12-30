package rules

import (
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// A program often prints a problem it copes with ("port 3000 is in use, using 3001 instead"),
// and stops later on another. The rules read words, so without this file the first problem they
// know would be blamed. Here the output is cut in two: what the program stopped on, and what it
// said before that.

var (
	nodeEnd = regexp.MustCompile(`(?m)^Node\.js v\d+`)
	// nodeHead is the place Node prints above an uncaught error: "/app/a.js:3", the line, a caret.
	nodeHead  = regexp.MustCompile(`(?m)^(?:node:[\w/]+|<[\w ]+>|file://\S.*|/.*|[A-Za-z]:[\\/].*):\d+\n(?:.*\n){1,3}?[ \t]*\^+[ \t]*$`)
	pyHead    = regexp.MustCompile(`(?m)^Traceback \(most recent call last\):`)
	pyChain   = regexp.MustCompile(`(?:During handling of the above exception, another exception occurred|The above exception was the direct cause of the following exception):\s*$`)
	pyLast    = regexp.MustCompile(`(?m)^[A-Za-z_][\w.]*(?:: .*)?$`)
	goHead    = regexp.MustCompile(`(?m)^(?:panic: |fatal error: )`)
	javaHead  = regexp.MustCompile(`(?m)^Exception in thread "[^"]*" `)
	rustHead  = regexp.MustCompile(`(?m)^thread '[^']*'(?: \(\d+\))? panicked at `)
	wrapperRe = regexp.MustCompile(`^(?:\[nodemon\] app crashed|npm (?:error|ERR!|notice)|error Command failed|info Visit |\s*ELIFECYCLE|make: \*\*\*|exit status \d+|error: script ".*" exited)`)
)

// carriesOn is a line whose own words say the program copes and goes on.
var carriesOn = regexp.MustCompile(`(?i)\bcontinuing (?:without|anyway|with)\b|\b(?:falling|fall) back\b|\busing (?:port )?\S+ instead\b|\btrying (?:another|the next)\b|\b(?:reporting|tracking|telemetry|analytics|metrics|cache|caching|emails?) (?:is |are |will be )?(?:disabled|turned off|off)\b|\bthis is optional\b|\(optional\)`)

// warned is a line logged as a warning. Tools like npm and pip have rules that read theirs.
var warned = regexp.MustCompile(`(?i)^(?:\S+[ \t]+){0,2}\[?warn(?:ing)?\]?\b`)
var toolWarned = regexp.MustCompile(`(?i)^(?:npm|pnpm|yarn|pip|docker)\b`)

// errorLine is a line that begins like an error message.
var errorLine = regexp.MustCompile(`^\s*(?:Uncaught )?(?:[\w.$]*(?:Error|Exception)\b|error\b|ERROR\b|panic:|fatal\b|FATAL\b)`)

// ending cuts out into what the program stopped on and what it said before. sure: last is the
// crash itself, printed by the language as it died. last is "" when the output doesn't tell.
func ending(r *Result) (last, before string, sure bool) {
	out := r.Out
	if i := crashStart(r); i >= 0 {
		return out[i:], out[:i], true
	}
	// No crash printed: the program ended itself. Set aside the lines it says it copes with.
	var rest, coped []string
	lines := strings.Split(out, "\n")
	failed := false
	for _, l := range lines {
		failed = failed || errorLine.MatchString(l)
	}
	for _, l := range lines {
		if carriesOn.MatchString(l) || failed && warned.MatchString(l) && !toolWarned.MatchString(l) {
			coped = append(coped, l)
		} else {
			rest = append(rest, l)
		}
	}
	if len(coped) == 0 {
		return "", "", false
	}
	return strings.Join(rest, "\n"), strings.Join(coped, "\n") + "\n", false
}

// crashStart is where the crash that ended the program begins in the output, or -1.
func crashStart(r *Result) int {
	out := r.Out
	if e := lastIndex(nodeEnd, out); e >= 0 && onlyWrappers(afterLine(out, e)) {
		if i := lastIndex(nodeHead, out[:e]); i >= 0 {
			return i
		}
	}
	if all := pyHead.FindAllStringIndex(out, -1); all != nil {
		i := len(all) - 1
		for i > 0 && pyChain.MatchString(out[:all[i][0]]) {
			i--
		}
		tail := out[all[len(all)-1][0]:]
		m := pyLast.FindStringIndex(afterLine(tail, 0))
		if r.Py != nil || m != nil && onlyWrappers(afterLine(tail, len(tail)-len(afterLine(tail, 0))+m[0])) {
			return all[i][0]
		}
	}
	if m := goHead.FindStringIndex(out); m != nil && strings.Contains(out[m[0]:], "\ngoroutine ") {
		return m[0]
	}
	if i := lastIndex(javaHead, out); i >= 0 {
		return i
	}
	if i := lastIndex(rustHead, out); i >= 0 {
		return i
	}
	return -1
}

func lastIndex(re *regexp.Regexp, s string) int {
	if all := re.FindAllStringIndex(s, -1); all != nil {
		return all[len(all)-1][0]
	}
	return -1
}

// afterLine is what follows the line that position i of s is on.
func afterLine(s string, i int) string {
	if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
		return s[i+n+1:]
	}
	return ""
}

// onlyWrappers says whether s holds nothing but what npm, make and the like add after a failure.
func onlyWrappers(s string) bool {
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" && !wrapperRe.MatchString(l) {
			return false
		}
	}
	return true
}

// lastError is the output from its last error line on, without what npm or make add after it.
func lastError(out string) string {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if errorLine.MatchString(lines[i]) && !wrapperRe.MatchString(lines[i]) {
			return strings.Join(lines[i:], "\n")
		}
	}
	return ""
}

// part is r with only some of its output. What the rules look up in the project is shared.
func (r *Result) part(out string) *Result {
	p := *r
	p.Out = out
	return &p
}

// withoutSource takes out the line of code Node prints above an uncaught error: its words, like
// a message in a console.error on the same line, are the program's text, not its output.
func withoutSource(out string) string {
	return nodeHead.ReplaceAllStringFunc(out, func(m string) string {
		return m[:strings.IndexByte(m, '\n')]
	})
}

var childFailed = regexp.MustCompile(`(?m)^Error: Command failed: `)

func known(d *checks.Diagnosis) bool { return d != nil && !d.Echo }

// findCause asks the rules about what the program stopped on. A problem it only mentioned
// earlier is told as that, never as the cause, and no fix is offered for it.
func findCause(t *Target, r *Result) *checks.Diagnosis {
	if r.StartErr != nil || r.building {
		return firstMatch(t, r)
	}
	if r.inCode == nil {
		r.inCode = map[string]bool{}
	}
	last, before, sure := ending(r)
	last, before = withoutSource(last), withoutSource(before)
	r = r.part(withoutSource(r.Out))
	if last == "" && before == "" {
		d := firstMatch(t, r)
		if known(d) && !saysSo(t, r, d) {
			d.Likely = true
		}
		return d
	}
	var d *checks.Diagnosis
	if strings.TrimSpace(last) != "" {
		d = firstMatch(t, r.part(last))
	}
	if strings.TrimSpace(before) == "" {
		return d
	}
	b := r.part(before)
	b.Py = nil
	early := firstMatch(t, b)
	// Node's execSync says only that a command failed. What that command printed is the reason.
	if d != nil && d.Echo && known(early) && childFailed.MatchString(last) {
		early.Likely = true
		return early
	}
	if !known(d) {
		// Some rules need both halves, like the npm script's name above and the error below.
		if all := firstMatch(t, r); known(all) && (!known(early) || early.Cause != all.Cause) {
			all.Likely = !sure
			return all
		}
	}
	if known(early) && (d == nil || d.Cause != early.Cause) {
		if d == nil {
			d = unknown(t, r)
		}
		d.Earlier = lineOfCause(t, b, early)
	}
	return d
}

// saysSo is false when the program printed another error after the one d explains, so d may not
// be what stopped it.
func saysSo(t *Target, r *Result, d *checks.Diagnosis) bool {
	last := lastError(r.Out)
	i := strings.LastIndex(r.Out, last)
	if last == "" || strings.TrimSpace(r.Out[:i]) == "" {
		return true
	}
	if e := firstMatch(t, r.part(last)); known(e) && e.Cause == d.Cause {
		return true
	}
	e := firstMatch(t, r.part(r.Out[:i]))
	return !known(e) || e.Cause != d.Cause // it took the last error too
}

// lineOfCause is the line of r's output that d was read from, or d's cause when it took several.
func lineOfCause(t *Target, r *Result, d *checks.Diagnosis) string {
	lines := strings.Split(strings.TrimSpace(r.Out), "\n")
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if e := firstMatch(t, r.part(l)); known(e) && e.Cause == d.Cause {
			l = strings.TrimSpace(l)
			if len(l) > 160 {
				l = l[:160] + "..."
			}
			return l
		}
	}
	return d.Cause
}
