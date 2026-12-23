package main

import (
	"os"
	"regexp"
	"strings"
)

// Dev servers log an error and keep running. These are the lines worth a look while a program
// runs. The list is narrow on purpose: healthy logs say "error" all the time ("0 errors",
// "GET /api/errors 200", "error handler loaded").
var liveTrigger = regexp.MustCompile(`(?m)\[nodemon\] app crashed|\[vite\] Internal server error|^Failed to compile|^ERROR in |\berror TS\d+:|` +
	`ECONNREFUSED|[Cc]onnection refused|The ` + "`uri`" + ` parameter to ` + "`openUri\\(\\)`" + `|actively refused|Mongo(?:ose)?ServerSelectionError|password authentication failed|` +
	`Access denied for user|ER_ACCESS_DENIED_ERROR|Can't reach database server|database "[^"]+" does not exist|Unknown database|` +
	`unapplied migration|relation "[^"]+" does not exist|no such table: |Table '[^']+' doesn't exist|The table ` + "`[^`]+`" + ` does not exist`)

// liveDiagnosis explains a problem in the output of a program that is still running, or
// returns nil when there's nothing to say.
func liveDiagnosis(t *Target, out string) *Diagnosis {
	if !liveTrigger.MatchString(out) {
		return nil
	}
	d := buildFailed(out)
	if d == nil {
		d = diagnose(t, &Result{exit: 1, out: out})
	}
	nodemon := strings.Contains(out, "[nodemon] app crashed")
	if strings.HasPrefix(d.Cause, "I don't recognise") {
		if !nodemon {
			return nil
		}
		d = &Diagnosis{Cause: "the app crashed"}
		d.File, d.Line = where(t, &Result{out: out})
	}
	if nodemon {
		d.check("nodemon stopped the app, and starts it again when you save a file")
	}
	return d
}

// buildFailed explains a dev server (Vite, webpack, tsc --watch) that can't build the code.
func buildFailed(out string) *Diagnosis {
	var msg, file, line string
	if m := find(`(?m)^([^\s(:]+)(?:\((\d+),\d+\)|:(\d+):\d+)(?::| -) error (TS\d+: .+)$`, out); m != nil {
		msg, file, line = m[4], m[1], m[2]+m[3]
	} else if m := find(`\[vite\] Internal server error: (.+)`, out); m != nil {
		msg = m[1]
		if f := find(`File: (\S+?):(\d+):\d+`, out); f != nil {
			file, line = f[1], f[2]
		}
	} else if m := find(`(?m)^Failed to compile\.?\s+(.+)`, out); m != nil {
		msg = m[1]
		if f := find(`(?m)^ERROR in (\S+) (\d+):`, out); f != nil {
			file, line = f[1], f[2]
		}
	} else if m := find(`(?m)^ERROR in (\S+) (\d+):\S*\s+(.+)`, out); m != nil {
		msg, file, line = m[3], m[1], m[2]
	} else {
		return nil
	}
	d := &Diagnosis{Cause: "the dev server can't build your code: " + strings.TrimSpace(msg)}
	if userFile(file) {
		d.File, d.Line = file, atoi(line)
	}
	d.advise("fix it in the code: the dev server builds again when you save. This one I can only explain, not fix")
	return d
}

// stopTree ends a program we started, with everything it started, so it can run again.
func stopTree(root int) {
	for pid := range procTree(root) {
		if p, err := os.FindProcess(pid); err == nil && pid != os.Getpid() {
			p.Kill()
		}
	}
}
