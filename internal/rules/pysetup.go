package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// ToolInstall is how to install a language's tool, as its own documentation says. "" when
// this isn't one.
func ToolInstall(tool, goos string) string {
	switch tool {
	case "uv":
		if goos == "windows" {
			return `powershell -ExecutionPolicy ByPass -c "irm https://astral.sh/uv/install.ps1 | iex"`
		}
		return "curl -LsSf https://astral.sh/uv/install.sh | sh"
	case "poetry", "pipenv":
		return "pipx install " + tool
	case "dotnet":
		return "the SDK from https://dotnet.microsoft.com/download"
	case "cargo":
		return "follow https://rustup.rs"
	case "bundle":
		return "gem install bundler"
	case "composer":
		if goos == "darwin" {
			return "brew install composer"
		}
		return "follow https://getcomposer.org/download"
	case "mix", "elixir", "iex":
		return "follow https://elixir-lang.org/install.html"
	case "dart":
		return "follow https://dart.dev/get-dart"
	case "flutter":
		return "follow https://docs.flutter.dev/get-started/install"
	case "dart_frog":
		return "dart pub global activate dart_frog_cli"
	case "jaspr":
		return "dart pub global activate jaspr_cli"
	case "sbt", "scala":
		return "follow https://www.scala-lang.org/download"
	case "swift":
		return "follow https://www.swift.org/install"
	case "zig":
		return "follow https://ziglang.org/learn/getting-started"
	case "stack", "cabal", "ghc", "runghc":
		return "follow https://www.haskell.org/ghcup"
	case "lein":
		return "follow https://leiningen.org"
	case "clojure", "clj":
		return "follow https://clojure.org/guides/install_clojure"
	case "cpanm":
		return "cpan App::cpanminus"
	case "morbo", "hypnotoad":
		return "cpanm Mojolicious"
	case "plackup":
		return "cpanm Plack"
	case "lapis":
		return "luarocks install lapis (it also needs OpenResty: https://openresty.org)"
	case "love":
		return "follow https://love2d.org"
	case "Rscript", "R":
		return "follow https://cran.r-project.org"
	case "ruby", "php":
		switch goos {
		case "darwin":
			return "brew install " + tool
		case "windows":
			return map[string]string{"ruby": "use the installer from https://rubyinstaller.org", "php": "follow https://www.php.net/downloads"}[tool]
		}
		return map[string]string{"ruby": "sudo apt install ruby-full (Debian and Ubuntu)", "php": "sudo apt install php-cli (Debian and Ubuntu)"}[tool]
	}
	return ""
}

// pythonSetup explains what stops a Python project before its own code runs: a server told the
// wrong module, a package with no release for this Python, and one that needs a system library.
func pythonSetup(t *Target, r *Result) *checks.Diagnosis {
	if regexp.MustCompile(`pg_config executable not found|libpq-fe\.h['"]?: No such file`).MatchString(r.Out) {
		d := &checks.Diagnosis{Cause: "psycopg2 was built from source, and PostgreSQL's development files aren't here"}
		if !checks.Has("pg_config") {
			d.Check("pg_config isn't on your PATH")
		}
		d.Advise("the easy way: use psycopg2-binary, the same package already built. In requirements.txt, change psycopg2 to psycopg2-binary")
		switch runtime.GOOS {
		case "darwin":
			d.Advise("or install the files: brew install libpq, and follow what it says about PATH")
		case "windows":
			d.Advise("or install PostgreSQL, and put its bin folder on PATH")
		default:
			d.Advise("or install the files (Debian and Ubuntu: sudo apt install libpq-dev python3-dev build-essential)")
		}
		return d
	}
	if m := checks.Find(`Error loading ASGI app\. Could not import module "([\w.]+)"`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "uvicorn can't import the module " + m[1]}
		return serverTarget(t, d, m[1], "")
	}
	if m := checks.Find(`Error loading ASGI app\. Attribute "([\w.]+)" not found in module "([\w.]+)"`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("the module %s has nothing called %s for uvicorn to run", m[2], m[1])}
		return serverTarget(t, d, m[2], m[1])
	}
	if strings.Contains(r.Out, "Could not locate a Flask application.") {
		d := &checks.Diagnosis{Cause: "flask doesn't know which file has your app: it only looks for app.py and wsgi.py here"}
		f, _, _ := checks.GrepLang(regexp.MustCompile(`=\s*Flask\(|def create_app\(`), "python")
		if f == "" {
			d.Advise("name it: flask --app <file without .py> run")
			return d
		}
		mod := pyModule(f)
		d.Check("your Flask app is in %s", f)
		if n := len(t.Cmd); n >= 2 && checks.ToolName(t.Cmd[0]) == "flask" && t.Cmd[1] == "run" {
			d.Fixes = []checks.Fix{{Desc: "run it with flask --app " + mod, Safe: true, Keep: "set FLASK_APP=" + mod + " in .flaskenv, or always pass --app",
				Apply: func() error { t.Cmd = append([]string{t.Cmd[0], "--app", mod}, t.Cmd[1:]...); return nil }}}
		} else {
			d.Advise("name it: flask --app %s run", mod)
		}
		return d
	}
	if m := checks.Find(`Could not find a version that satisfies the requirement ([A-Za-z0-9][\w.-]*)(\S*)[^\n]*\(from versions: ([^)\n]*)\)`, r.Out); m != nil {
		return noRelease(r, m[1], m[2], m[3])
	}
	if strings.Contains(r.Out, "pyproject.toml changed significantly since poetry.lock was last generated") {
		d := &checks.Diagnosis{Cause: "poetry.lock is older than pyproject.toml, so Poetry won't install from it"}
		d.Advise("if you changed pyproject.toml: poetry lock, then poetry install. If you didn't, pull the project's latest poetry.lock")
		return d
	}
	return nil
}

// noRelease: pip found the package, but not a release that fits. A name it doesn't know at all
// ("from versions: none", with nothing left out for this Python) stays with the rule for typos.
func noRelease(r *Result, pkg, spec, versions string) *checks.Diagnosis {
	if versions == "none" && onlyWindows[strings.ToLower(pkg)] && libOS != "windows" {
		d := &checks.Diagnosis{Cause: pkg + " is only for Windows, so pip finds nothing to install here"}
		if f, line := reqLine(pkg); f != "" {
			d.File, d.Line = f, line
		}
		d.Advise("if the project runs without it, ask for it only on Windows: %s; sys_platform == \"win32\"", pkg+spec)
		return d
	}
	needs := ""
	if m := checks.Find(`Ignored the following versions that require a different python version: ([^\n]+)`, r.Out); m != nil {
		all := strings.Split(m[1], ";")
		for _, v := range all {
			f := strings.SplitN(strings.TrimSpace(v), " Requires-Python ", 2)
			if len(f) == 2 && (needs == "" || strings.TrimLeft(spec, "=~<>!") == f[0]) {
				needs = f[1]
			}
		}
	}
	if needs == "" && (versions == "none" || versions == "") {
		return nil
	}
	d := &checks.Diagnosis{Cause: fmt.Sprintf("%s has no release that fits this Python", pkg+spec)}
	if f, line := reqLine(pkg); f != "" {
		d.File, d.Line = f, line
	}
	v := checks.PythonVersion(checks.Python())
	if v != "" {
		d.Check("this is %s", v)
	}
	if needs != "" {
		d.Check("pip left out releases that want another Python, like %s", needs)
	}
	if b, _ := os.ReadFile("pyproject.toml"); len(b) > 0 {
		if m := checks.Find(`(?m)^\s*requires-python\s*=\s*["']([^"']+)["']`, string(b)); m != nil {
			d.Check("pyproject.toml asks for Python %s", m[1])
		}
	}
	if l := checks.ReadLines(".python-version"); len(l) > 0 && strings.TrimSpace(l[0]) != "" {
		d.Check(".python-version says %s", strings.TrimSpace(l[0]))
	}
	if list := strings.Split(versions, ", "); versions != "none" && len(list) > 0 {
		d.Check("for this Python there are releases %s to %s", list[0], list[len(list)-1])
	}
	d.Advise("use the Python the project was made for (uv python install, or pyenv), or ask for a release that exists for this one")
	return d
}

// serverTarget finds the app uvicorn should have been given, and offers to run that.
func serverTarget(t *Target, d *checks.Diagnosis, module, attr string) *checks.Diagnosis {
	f, _, m := checks.GrepLang(regexp.MustCompile(`^(\w+)\s*(?::\s*\w+\s*)?=\s*(?:FastAPI|Starlette|Quart|Litestar)\(`), "python")
	if f == "" {
		if attr == "" {
			d.Advise("run it from the project's top folder, and write folders with dots: uvicorn app.main:app")
		} else {
			d.Advise("write the name after the colon that holds your app")
		}
		return d
	}
	right := pyModule(f) + ":" + m[1]
	d.Check("your app is %s, in %s", m[1], f)
	for i, a := range t.Cmd {
		if a != right && strings.HasPrefix(a, module) && (a == module || strings.HasPrefix(a, module+":")) {
			d.Fixes = []checks.Fix{{Desc: "give uvicorn " + right + " instead", Safe: true, Keep: "start it with uvicorn " + right,
				Apply: func() error { t.Cmd[i] = right; return nil }}}
			return d
		}
	}
	if pyModule(f) == module && attr == "" { // the module is right: its own imports, or the folder, aren't
		d.Advise("the file is there, so run from the project's top folder")
		return d
	}
	d.Advise("run it with: uvicorn %s", right)
	return d
}

// pyModule is how Python imports a file: app/main.py is app.main.
func pyModule(f string) string {
	m := strings.ReplaceAll(strings.TrimSuffix(filepath.ToSlash(filepath.Clean(f)), ".py"), "/", ".")
	return strings.TrimSuffix(m, ".__init__")
}
