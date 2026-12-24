package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
)

// dbFailures are lines a program prints when it couldn't connect to its database, with why,
// in a few words. The port answering doesn't mean the app works.
var dbFailures = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile("(?i)The `uri` parameter to `openUri\\(\\)` must be a string, got \"undefined\""), "its database address is undefined: the setting it reads isn't set"},
	{regexp.MustCompile(`(?i)password authentication failed|Access denied for user|ER_ACCESS_DENIED_ERROR|MongoServerError: Authentication failed|\bP1000\b|WRONGPASS|NOAUTH Authentication required`), "its database refused the login"},
	{regexp.MustCompile(`(?i)Mongo(?:ose)?ServerSelectionError|MongoNetworkError|buffering timed out after|Can't reach database server|\bP1001\b|Sequelize\w*Connection\w*Error|ECONNREFUSED [^\s]*:(?:27017|5432|3306|6379)\b`), "it can't reach its database"},
}

// DbWhy says why a line shows the database isn't connected, or "".
func DbWhy(line string) string {
	for _, f := range dbFailures {
		if f.re.MatchString(line) {
			return f.why
		}
	}
	return ""
}

// mongooseUndefinedRule: mongoose.connect was given a setting that isn't set. It names the
// setting the code passes, and the sample that lists it.
func mongooseUndefinedRule(t *Target, r *Result) *checks.Diagnosis {
	if !dbFailures[0].re.MatchString(r.Out) {
		return nil
	}
	d := &checks.Diagnosis{Cause: "the database address is undefined: mongoose.connect got a setting that isn't set"}
	name := connectSetting(".")
	if name == "" {
		d.Advise("set your MongoDB's address in the setting the app reads (in .env), and run it again")
		return d
	}
	d.Check("the code passes %s to it", name)
	for _, s := range EnvSamplesNear(".") {
		if _, ok := checks.ParseEnvFile(s.Sample)[name]; !ok {
			continue
		}
		smp, tgt := RelSlash(".", s.Sample), RelSlash(".", s.Target)
		if checks.Exists(s.Target) {
			d.Check("%s lists it, but your %s doesn't have a value", smp, tgt)
		} else {
			d.Check("%s lists it, and there's no %s", smp, tgt)
			d.Fixes = []checks.Fix{createEnvFix(".", s)}
		}
		d.Advise("set %s in %s to your MongoDB's address", name, tgt)
		return d
	}
	d.Advise("set %s to your MongoDB's address, in a .env file the app loads", name)
	return d
}

var connectSettingRe = regexp.MustCompile(`connect\(\s*process\.env(?:\.|\[['"])([A-Z_][A-Z0-9_]*)`)

// connectSetting is the setting the code passes to connect(...), like MONGO_URL, or "".
func connectSetting(dir string) string {
	name := ""
	filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || name != "" {
			return filepath.SkipDir
		}
		if e.IsDir() {
			if p != dir && (checks.NotTheApp[e.Name()] || strings.HasPrefix(e.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(p) {
		case ".js", ".mjs", ".cjs", ".ts":
			b, _ := os.ReadFile(p)
			if m := connectSettingRe.FindSubmatch(b); m != nil {
				name = string(m[1])
			}
		}
		return nil
	})
	return name
}

// DbNote is what unbotch up says of a part running without its database.
func DbNote(why, line string) string {
	return term.Yellow("running, but its database isn't connected: ") + why + term.Dim(fmt.Sprintf("  (%s)", strings.TrimSpace(line)))
}
