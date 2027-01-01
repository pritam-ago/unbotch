package rules

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// rubyUncaught is how Ruby 3 ends on an exception: a.rb:1:in `a': message (NoMethodError).
var rubyUncaught = checks.Rx(`(?m)^(\S+?):(\d+):in [\x60'][^'\n]*': (.+?) \(([A-Z]\w*(?:::\w+)*)\)\s*$`)

func rubyRules(t *Target, r *Result) *checks.Diagnosis {
	bundleInstall := checks.Fix{Desc: "install the project's gems (bundle install)", Does: checks.Installs,
		Apply: func() error { return checks.Loud("bundle", "install") }}
	if m := checks.Find(`Could not find (?:gem )?'?([\w.-]+)[^\n]*? in (?:any of the sources|locally installed gems)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "a gem in the Gemfile isn't installed: " + m[1]}
		if checks.Exists("Gemfile") && checks.Has("bundle") {
			d.Check("this project has a Gemfile, and Bundler is installed")
			d.Fixes = []checks.Fix{bundleInstall}
		} else {
			d.Advise("run bundle install in the folder with the Gemfile")
		}
		return d
	}
	if m := checks.Find(`Your Ruby version is ([\d.]+)[^\n,]*, but your Gemfile specified ([^\n]+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "the project wants Ruby " + m[2] + ", and this is Ruby " + m[1]}
		want := strings.TrimSpace(m[2])
		if checks.Pat(`^[\d.]+$`).MatchString(want) {
			d.Advise("install that version beside this one and use it here: rbenv install %s && rbenv local %s (asdf, mise and rvm can too)", want, want)
		} else {
			d.Advise("use a Ruby that fits %s for this project: rbenv, asdf, mise and rvm can switch per project", want)
		}
		return d
	}
	if m := checks.Find(`Error loading the '(\w+)' Active Record adapter\. Missing a gem it depends on\? ([\w-]+) is not part of the bundle`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "config/database.yml asks for " + m[1] + ", and the gem for it, " + m[2] + ", isn't in the Gemfile"}
		d.Advise("add it: bundle add %s. Or change the adapter in config/database.yml to the database you use", m[2])
		return d
	}
	if m := checks.Find(`A server is already running \(pid: (\d+), file: ([^)\n]+)\)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "Rails thinks its server is already running (process " + m[1] + "), because " + rubyRel(m[2]) + " says so"}
		d.Advise("if it's still running, stop it or use it. If it crashed, delete %s and start again", rubyRel(m[2]))
		return d
	}
	if strings.Contains(r.Out, "ActiveRecord::PendingMigrationError") || strings.Contains(r.Out, "Migrations are pending. To resolve this issue, run:") {
		d := &checks.Diagnosis{Cause: "Rails has migrations that haven't been applied to the database"}
		if cmd := migrateCommand(); cmd != nil {
			d.Check("this project migrates with: %s", strings.Join(cmd, " "))
			d.Fixes = []checks.Fix{{Desc: "run the migrations (" + strings.Join(cmd, " ") + ")", Does: "changes the database",
				Apply: func() error { return checks.Loud(cmd[0], cmd[1:]...) }}}
		} else {
			d.Advise("run bin/rails db:migrate")
		}
		return d
	}
	if m := checks.Find(`cannot load such file -- (\S+) \(LoadError\)`, r.Out); m != nil {
		return rubyMissing(t, m[1])
	}
	if m := checks.Find(`(?m)^(\S+\.rb):(\d+): (?:syntax errors? found|syntax error, ([^\n]+?))(?: \(SyntaxError\))?$`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "Ruby can't read this file: it has a syntax error", File: m[1], Line: checks.Atoi(m[2])}
		if m[3] != "" {
			d.Cause += " (" + m[3] + ")"
		}
		if strings.Contains(r.Out, "Unmatched keyword, missing `end'") || strings.Contains(m[3], "unexpected end-of-input") {
			d.Advise("a def, do, if or class has no end")
		}
		return d
	}
	m := rubyUncaught.FindStringSubmatch(r.Out)
	if m == nil {
		return nil
	}
	file, line, msg, kind := m[1], checks.Atoi(m[2]), m[3], m[4]
	if kind == "Errno::ENOENT" || kind == "Errno::EACCES" || kind == "Errno::EADDRINUSE" || kind == "Errno::ECONNREFUSED" {
		return nil // the shared rules do these better
	}
	if !checks.UserFile(file) { // inside a gem: the first line of the user's own
		for _, f := range checks.Pat(`(?m)^\s+from (\S+?):(\d+):in `).FindAllStringSubmatch(r.Out, -1) {
			if checks.UserFile(f[1]) {
				file, line = f[1], checks.Atoi(f[2])
				break
			}
		}
	}
	d := &checks.Diagnosis{Cause: kind + ": " + msg}
	if checks.UserFile(file) {
		d.File, d.Line = file, line
	}
	if k := checks.Find(`^key not found: "(\w+)"$`, msg); k != nil && kind == "KeyError" && strings.Contains(SrcLine(file, line), "ENV") {
		d.Cause = "the environment variable " + k[1] + " isn't set"
		if _, ok := checks.ParseEnvFile(".env")[k[1]]; ok {
			d.Check(".env has %s, but nothing loaded that file", k[1])
			d.Advise("the gem dotenv-rails (or dotenv) loads .env when the app starts")
		} else {
			d.Advise("run it like this: unbotch %s=value %s", k[1], strings.Join(t.Cmd, " "))
		}
		return d
	}
	switch {
	case kind == "NoMethodError" && checks.Pat(` for nil(?::NilClass)?$`).MatchString(msg):
		d.Cause = "something is nil where a real value was expected (" + msg + ")"
		d.Advise("find where that value comes from. find_by and a missing hash key give nil")
	case kind == "NameError":
		d.Advise("check the spelling, and that it's assigned before this line")
	case kind == "SystemStackError":
		d.Cause = "a method keeps calling itself and never stops"
	case kind == "ZeroDivisionError":
		d.Cause = "it divided by zero"
	}
	return d
}

// rubyMissing: require didn't find name. It never offers to install a gem that no Gemfile lists.
func rubyMissing(t *Target, name string) *checks.Diagnosis {
	d := &checks.Diagnosis{Cause: "Ruby can't find " + name}
	if strings.ContainsAny(name, `/\`) && (filepath.IsAbs(name) || strings.HasPrefix(name, "/") || strings.HasPrefix(name, ".")) {
		d.Advise("that's a file of the project: check its path in the require line")
		return d
	}
	gem := strings.Split(name, "/")[0]
	b, _ := os.ReadFile("Gemfile")
	listed := regexp.MustCompile(`(?m)^\s*gem\s+["']` + regexp.QuoteMeta(gem) + `["']`).Match(b)
	underBundler := len(t.Cmd) > 0 && checks.ToolName(t.Cmd[0]) == "bundle"
	switch {
	case listed && !underBundler && checks.Has("bundle"):
		d.Check("%s is in the Gemfile, but this ran without Bundler", gem)
		d.Fixes = []checks.Fix{{Desc: "run it with the project's gems (bundle exec)", Safe: true, Keep: "start it with bundle exec",
			Apply: func() error { t.Cmd = append([]string{"bundle", "exec"}, t.Cmd...); return nil }}}
	case listed:
		d.Check("%s is in the Gemfile", gem)
		d.Advise("install the project's gems: bundle install")
	case len(b) > 0:
		d.Check("%s isn't in the Gemfile", gem)
		d.Advise("if it's a gem, check its name on rubygems.org, then: bundle add %s", gem)
	default:
		d.Advise("if it's a gem, check its name on rubygems.org, then: gem install %s", gem)
	}
	return d
}

// rubyRel is a path from this folder, when it's inside it.
func rubyRel(p string) string {
	wd, _ := os.Getwd()
	if rel, err := filepath.Rel(wd, p); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return p
}
