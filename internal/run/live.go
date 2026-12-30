package run

import (
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
)

// Dev servers log an error and keep running. These are the lines worth a look while a program
// runs. The list is narrow on purpose: healthy logs say "error" all the time ("0 errors",
// "GET /api/errors 200", "error handler loaded").
var liveTrigger = regexp.MustCompile(`(?m)\[nodemon\] app crashed|\[vite\] Internal server error|^Failed to compile|^ERROR in |\berror TS\d+:|` +
	`ECONNREFUSED|[Cc]onnection refused|The ` + "`uri`" + ` parameter to ` + "`openUri\\(\\)`" + `|actively refused|Mongo(?:ose)?ServerSelectionError|password authentication failed|` +
	`Access denied for user|ER_ACCESS_DENIED_ERROR|Can't reach database server|database "[^"]+" does not exist|Unknown database|` +
	`unapplied migration|^(?:ModuleNotFoundError|ImportError): No module named|System limit for number of file watchers reached|relation "[^"]+" does not exist|no such table: |Table '[^']+' doesn't exist|The table ` + "`[^`]+`" + ` does not exist|` +
	`Module not found: (?:Error: )?Can't resolve '(?:@/|~/|(?:node:)?fs\b)|Invalid src prop \(`)

// liveDiagnosis explains a problem in the output of a program that is still running, or
// returns nil when there's nothing to say.
func liveDiagnosis(t *rules.Target, out string) *checks.Diagnosis {
	if !liveTrigger.MatchString(out) {
		return nil
	}
	d := buildFailed(out)
	if d == nil {
		d = rules.Diagnose(t, &rules.Result{Exit: 1, Out: out})
	}
	nodemon := strings.Contains(out, "[nodemon] app crashed")
	if strings.HasPrefix(d.Cause, "I don't recognise") {
		if !nodemon {
			return nil
		}
		d = &checks.Diagnosis{Cause: "the app crashed", Echo: true}
		d.File, d.Line = rules.Where(t, &rules.Result{Out: out})
	}
	if nodemon {
		d.Check("nodemon stopped the app, and starts it again when you save a file")
	}
	return d
}

// buildFailed explains a dev server (Vite, webpack, tsc --watch) that can't build the code.
func buildFailed(out string) *checks.Diagnosis {
	var msg, file, line string
	if m := checks.Find(`(?m)^([^\s(:]+)(?:\((\d+),\d+\)|:(\d+):\d+)(?::| -) error (TS\d+: .+)$`, out); m != nil {
		msg, file, line = m[4], m[1], m[2]+m[3]
	} else if m := checks.Find(`\[vite\] Internal server error: (.+)`, out); m != nil {
		msg = m[1]
		if f := checks.Find(`File: (\S+?):(\d+):\d+`, out); f != nil {
			file, line = f[1], f[2]
		}
	} else if m := checks.Find(`(?m)^Failed to compile\.?\s+(.+)`, out); m != nil {
		msg = m[1]
		if f := checks.Find(`(?m)^ERROR in (\S+) (\d+):`, out); f != nil {
			file, line = f[1], f[2]
		}
	} else if m := checks.Find(`(?m)^ERROR in (\S+) (\d+):\S*\s+(.+)`, out); m != nil {
		msg, file, line = m[3], m[1], m[2]
	} else {
		return nil
	}
	d := &checks.Diagnosis{Cause: "the dev server can't build your code: " + strings.TrimSpace(msg)}
	if checks.UserFile(file) {
		d.File, d.Line = file, checks.Atoi(line)
	}
	d.Advise("fix it in the code: the dev server builds again when you save. This one I can only explain, not fix")
	return d
}
