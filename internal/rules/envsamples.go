package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// envSampleName is a file that shows which settings a .env needs, without the real values:
// .env.example, .env.sample, .env.template, .env.local.example, example.env, example-env.env ...
var envSampleName = checks.Rx(`(?i)^(?:\.env(?:\.[\w-]+)*\.(?:example|sample|template|dist|defaults|tpl)|(?:example|sample)[.-]env(?:\.env)?|env\.(?:example|sample))$`)

// envSample is a sample file and the .env it stands for, beside it.
type envSample struct{ Sample, Target string }

// EnvSamplesNear finds the sample .env files for a program in dir: in dir, in the folders just
// below it (a root script that runs backend/ and frontend/), and if neither has one, in the
// folder above.
func EnvSamplesNear(dir string) []envSample {
	var found []envSample
	look := func(d string) {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			if !e.IsDir() && envSampleName.MatchString(e.Name()) {
				found = append(found, envSample{Sample: filepath.Join(d, e.Name()), Target: filepath.Join(d, envTargetName(e.Name()))})
			}
		}
	}
	look(dir)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() && !checks.NotTheApp[e.Name()] && !strings.HasPrefix(e.Name(), ".") {
			look(filepath.Join(dir, e.Name()))
		}
	}
	if len(found) == 0 {
		if up := filepath.Dir(dir); up != dir {
			look(up)
		}
	}
	return found
}

// envTargetName is the .env a sample stands for: .env.local.example is for .env.local; every
// other sample is for .env.
func envTargetName(sample string) string {
	if m := checks.Pat(`(?i)^(\.env(?:\.[\w-]+)*)\.(?:example|sample|template|dist|defaults|tpl)$`).FindStringSubmatch(sample); m != nil {
		return m[1]
	}
	return ".env"
}

// RelSlash is p from dir, with forward slashes, for people.
func RelSlash(dir, p string) string {
	if r, err := filepath.Rel(dir, p); err == nil {
		return filepath.ToSlash(r)
	}
	return filepath.ToSlash(p)
}

// createEnvFix offers to create a .env from its sample. It never overwrites one, and never
// shows a value: they're the sample's, to be filled in.
func createEnvFix(dir string, s envSample) checks.Fix {
	return checks.Fix{Desc: fmt.Sprintf("create %s from %s (then fill in the real values)", RelSlash(dir, s.Target), RelSlash(dir, s.Sample)), Does: "writes a new file in this project",
		Apply: func() error { return CopyNew(s.Sample, s.Target) }}
}

// envReads finds the names of the settings the code in dir reads: process.env.X, import.meta.env.X,
// os.Getenv("X"), os.environ["X"]. Names only: it never reads a value.
var envReads = checks.Rx(`process\.env\.([A-Z_][A-Z0-9_]*)|process\.env\[['"]([A-Z_][A-Z0-9_]*)['"]\]|import\.meta\.env\.([A-Z_][A-Z0-9_]*)|os\.(?:Getenv|getenv)\(\s*["']([A-Z_][A-Z0-9_]*)["']|os\.environ(?:\.get)?[\[(]\s*["']([A-Z_][A-Z0-9_]*)["']`)

func envNamesRead(dir string) []string {
	seen := map[string]bool{}
	files := 0
	filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || files > 2000 {
			return filepath.SkipDir
		}
		if e.IsDir() {
			if p != dir && (checks.NotTheApp[e.Name()] || strings.HasPrefix(e.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(p) {
		case ".js", ".mjs", ".cjs", ".ts", ".jsx", ".tsx", ".py", ".go":
		default:
			return nil
		}
		files++
		b, _ := os.ReadFile(p)
		for _, m := range envReads.FindAllStringSubmatch(string(b), -1) {
			for _, g := range m[1:] {
				if g != "" && g != "NODE_ENV" {
					seen[g] = true
				}
			}
		}
		return nil
	})
	var names []string
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// envFileRule: node --env-file=.env, and there's no .env. A sample beside it is offered; without
// one, the names of the settings the code reads.
func envFileRule(t *Target, r *Result) *checks.Diagnosis {
	m := checks.Find(`(?m)^node: (\S+): not found`, r.Out)
	if m == nil {
		return nil
	}
	file := m[1]
	d := &checks.Diagnosis{Cause: fmt.Sprintf("node was started with --env-file=%s, and there's no %s", file, file)}
	want, _ := filepath.Abs(file)
	for _, s := range EnvSamplesNear(".") {
		if got, _ := filepath.Abs(s.Target); got == want {
			d.Check("%s shows the settings it needs", RelSlash(".", s.Sample))
			d.Fixes = []checks.Fix{createEnvFix(".", s)}
			d.Advise("then fill in the real values in %s", file)
			return d
		}
	}
	if names := envNamesRead("."); len(names) > 0 {
		d.Check("there's no sample of it, but the code reads these settings: %s", strings.Join(names, ", "))
		d.Advise("create %s with the ones the app needs (NAME=value, one a line), and fill in their values", file)
		return d
	}
	d.Advise("create %s with the settings the app needs (NAME=value, one a line)", file)
	return d
}

// CopyNew copies a file to a path that must not exist yet.
func CopyNew(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(b)
	return err
}
