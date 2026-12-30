package rules

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var pipName = map[string]string{"cv2": "opencv-python", "PIL": "Pillow", "yaml": "PyYAML", "sklearn": "scikit-learn",
	"bs4": "beautifulsoup4", "dotenv": "python-dotenv", "serial": "pyserial", "Crypto": "pycryptodome", "jwt": "PyJWT",
	"dateutil": "python-dateutil", "MySQLdb": "mysqlclient", "psycopg2": "psycopg2-binary", "docx": "python-docx",
	"fitz": "PyMuPDF", "skimage": "scikit-image", "telegram": "python-telegram-bot", "OpenSSL": "pyOpenSSL",
	"decouple": "python-decouple", "environ": "django-environ", "rest_framework": "djangorestframework", "corsheaders": "django-cors-headers",
	"dns": "dnspython", "jose": "python-jose", "multipart": "python-multipart", "magic": "python-magic", "slugify": "python-slugify",
	"git": "GitPython", "zmq": "pyzmq", "discord": "discord.py", "socks": "PySocks", "nacl": "PyNaCl", "ldap": "python-ldap", "pptx": "python-pptx",
	"websocket": "websocket-client", "socketio": "python-socketio", "engineio": "python-engineio", "attr": "attrs", "ruamel": "ruamel.yaml",
	"usb": "pyusb", "Xlib": "python-xlib", "wx": "wxPython", "gi": "PyGObject", "cairo": "pycairo", "mpl_toolkits": "matplotlib",
	"win32api": "pywin32", "win32con": "pywin32", "win32gui": "pywin32", "win32com": "pywin32", "pythoncom": "pywin32", "pywintypes": "pywin32"}

func norm(s string) string {
	return regexp.MustCompile(`[-_.]+`).ReplaceAllString(strings.ToLower(s), "-")
}

func declaredPy(pkg string) string {
	fs, _ := filepath.Glob("requirements*.txt")
	for _, f := range append(fs, "pyproject.toml") {
		for _, l := range checks.ReadLines(f) {
			for _, m := range regexp.MustCompile(`[A-Za-z0-9][\w.\-]*`).FindAllString(strings.SplitN(l, "#", 2)[0], -1) {
				if norm(m) == norm(pkg) {
					return f
				}
				if strings.HasSuffix(f, ".txt") {
					break // only the first word on a requirements line is a name
				}
			}
		}
	}
	return ""
}

func (t *Target) pyExe() string {
	if strings.HasPrefix(checks.ToolName(t.Cmd[0]), "py") && checks.ToolName(t.Cmd[0]) != "pytest" {
		return t.Cmd[0]
	}
	return checks.Python()
}

// pipInstall installs into a virtual environment, creating .venv if there isn't one.
func (t *Target) pipInstall(args ...string) error {
	py := t.pyExe()
	if out, _ := checks.Quiet(10*time.Second, nil, py, "-c", "import sys;print(sys.prefix!=sys.base_prefix)"); !strings.Contains(out, "True") {
		if v := checks.VenvPython(); v != "" {
			py = v
		} else {
			if err := checks.Loud(py, "-m", "venv", ".venv"); err != nil {
				return err
			}
			py = checks.VenvPython()
		}
		if t.pyExe() == t.Cmd[0] {
			t.Cmd[0] = py
		} else { // flask, uvicorn...: run them from the environment
			t.Cmd = append([]string{py, "-m"}, t.Cmd...)
		}
	}
	return checks.Loud(py, append([]string{"-m", "pip", "install", "-q", "--disable-pip-version-check"}, args...)...)
}

// jsFrames is Node's version line or its stack: the SyntaxError beside it is JavaScript's.
var jsFrames = regexp.MustCompile(`(?m)^Node\.js v|^\s+at .*\(?(?:node:|file://|\S+\.[cm]?[jt]sx?:\d+)`)

func pythonRules(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find(`partially initialized module '([\w.]+)'`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "circular import: " + m[1] + " is being imported while it's still loading"}
		if checks.Exists(m[1] + ".py") {
			d.Check("you have your own %s.py. If you meant the library, your file is hiding it", m[1])
			d.Advise("rename %s.py to something else", m[1])
		}
		return d
	}
	// python -m flask says it without the exception's name: "/usr/bin/python3: No module named flask".
	if m := checks.Find(`(?:ModuleNotFoundError|ImportError|python[\w.]*): No module named '?([\w.]+)'?`, r.Out); m != nil {
		top := strings.Split(m[1], ".")[0]
		d := &checks.Diagnosis{Cause: fmt.Sprintf("Python can't find the module %q", m[1])}
		if f := checks.FindFile(top + ".py"); f != "" {
			d.Check("it's your own file, at %s, but Python isn't looking in that folder", f)
			d.Advise("run from the project's top folder with: python -m package.module")
			return d
		}
		if v := checks.VenvPython(); v != "" && t.pyExe() != v {
			if checks.VenvHas(top) { // looked for, not imported: that would run the project's own files
				d.Check("it's installed in %s, but you ran a different Python", v)
				d.Fixes = append(d.Fixes, checks.Fix{Desc: "run with the project's virtual environment", Safe: true,
					Keep:  "activate the environment before running",
					Apply: func() error { t.Cmd[0] = v; return nil }})
				return d
			}
		}
		pkg := top
		if p := pipName[top]; p != "" {
			pkg = p
			d.Check("the package for %q is called %s", top, p)
		}
		if f := declaredPy(pkg); strings.HasSuffix(f, ".txt") && likelyTypo(pkg, popularPy) != "" {
			want := likelyTypo(pkg, popularPy)
			d.Check("%s lists %s, which is one letter off %s, a package people use a lot", f, pkg, want)
			d.Advise("if you meant %s, fix the name in %s and in the import. Installing %q could fetch a look-alike package made to catch this typo", want, f, pkg)
		} else if strings.HasSuffix(f, ".txt") {
			d.Check("%s is listed in %s but isn't installed", pkg, f)
			d.Fixes = append(d.Fixes, checks.Fix{Desc: "install everything in " + f + " into a virtual environment", Does: checks.Installs,
				Apply: func() error { return t.pipInstall("-r", f) }})
			guardInstall(d, "python")
		} else {
			// Never auto-install a name that only appears in an error: typos and
			// made-up package names are a real way to get malware.
			d.Check("%s isn't in a requirements file", pkg)
			if f, name, line := reqTypo(pkg); f != "" {
				d.Check("%s:%d lists %q, which looks like a misspelling of %s", f, line, name, pkg)
				d.Advise("fix the name on that line to %s, then install the requirements again", pkg)
				return d
			}
			if n := checks.Closest(top, stdlib); n != "" {
				d.Advise("check the spelling: did you mean %s, which comes with Python?", n)
				return d // don't offer to install a likely typo
			}
			if want := likelyTypo(top, popularPy); want != "" {
				d.Check("%q is one letter off %s, a package people use a lot: probably a typo in the import", top, want)
				d.Advise("fix the import to %s. Installing %q could fetch a look-alike package made to catch this typo", want, pkg)
				d.Advise("if %s really is the package you want, check it on pypi.org first, then: pip install %s", pkg, pkg)
				return d
			}
			d.Fixes = append(d.Fixes, checks.Fix{Desc: "pip install " + pkg + " into a virtual environment", Does: checks.Installs,
				Keep:  "add " + pkg + " to requirements.txt",
				Apply: func() error { return t.pipInstall(pkg) }})
		}
		return d
	}
	if m := checks.Find(`No matching distribution found for ([A-Za-z0-9][\w.\-]*)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "pip can't find a package called " + m[1]}
		if f, line := reqLine(m[1]); f != "" {
			d.File, d.Line = f, line
		}
		if want := likelyTypo(m[1], popularPy); want != "" {
			d.Check("%s is one letter off %s, a package people use a lot", m[1], want)
			d.Advise("fix the name to %s. Don't install a look-alike name you didn't mean: some are made to catch typos", want)
		} else {
			d.Advise("check the name on pypi.org; a package can also have no release for this Python version")
		}
		return d
	}
	if m := checks.Find(`(?m)^\s*((?:Syntax|Indentation|Tab)Error): (.+)$`, r.Out); m != nil && !nodeBuiltinMissing.MatchString(r.Out) && !jsFrames.MatchString(r.Out) { // JavaScript's SyntaxError reads the same
		d := &checks.Diagnosis{Cause: "Python can't read this file: " + m[2]}
		if strings.Contains(m[2], "Missing parentheses in call to 'print'") {
			d.Advise("this is Python 2 code. Use print(...)")
		}
		return d
	}
	ms := regexp.MustCompile(`(?m)^(?:[\w.]+\.)?(\w+(?:Error|Exception|Interrupt|Iteration)): ?(.*)$`).FindAllStringSubmatch(r.Out, -1)
	if ms == nil {
		return nil
	}
	m := ms[len(ms)-1]
	kind, msg := m[1], m[2]
	if kind == "FileNotFoundError" || kind == "PermissionError" {
		return nil // the shared file rules do this better
	}
	if kind == "ValidationError" {
		if d := settingsRule(t, r); d != nil {
			return d
		}
	}
	if kind == "AssertionError" {
		if d := testsFailed(t, r); d != nil {
			return d
		}
	}
	d := &checks.Diagnosis{Cause: kind + ": " + msg}
	explain := map[string]string{
		"IndexError":         "it asked for a position past the end of a list",
		"KeyError":           "it asked a dict for a key that isn't there",
		"ZeroDivisionError":  "it divided by zero",
		"RecursionError":     "a function keeps calling itself and never stops",
		"UnicodeDecodeError": "the file isn't in the text encoding Python assumed",
		"JSONDecodeError":    "the text isn't valid JSON",
	}
	if e := explain[kind]; e != "" {
		d.Cause = e + " (" + kind + ": " + msg + ")"
	}
	if r.Py != nil {
		d.File, d.Line = r.Py.File, r.Py.Line
		for _, l := range r.Py.Locals {
			d.CheckValue(l[0], l[1], l[2])
		}
	}
	switch {
	case strings.Contains(msg, "'NoneType'"):
		d.Cause = "something is None where a real value was expected (" + msg + ")"
		d.Advise("find where that value comes from. A function with no return gives None")
	case kind == "UnicodeDecodeError":
		d.Advise(`open it with open(path, encoding="utf-8")`)
	case kind == "UnboundLocalError":
		d.Advise("the name is assigned somewhere in this function, so Python treats it as local. Pass it in, or use global")
	case kind == "KeyError":
		d.Advise("compare the key with the dict's contents, or use .get()")
	}
	return d
}

var stdlib = strings.Fields(`argparse asyncio base64 collections copy csv datetime decimal functools glob hashlib heapq http
 io itertools json logging math multiprocessing os pathlib pickle queue random re shutil socket sqlite3 statistics
 string subprocess sys tempfile threading time tkinter typing unittest urllib uuid zipfile`)

func pythonMore(t *Target, r *Result) *checks.Diagnosis {
	if strings.Contains(r.Out, "No module named 'distutils'") {
		return noDistutils(t, r)
	}
	if regexp.MustCompile(`Microsoft Visual C\+\+ [\d.]+ or greater is required|error: command '[\w./-]*(?:gcc|cc|clang)' failed`).MatchString(r.Out) {
		pkg := "a package"
		if m := checks.Find(`Failed building wheel for (\S+)|Failed to build (\S+)`, r.Out); m != nil {
			pkg = m[1] + m[2]
		}
		d := &checks.Diagnosis{Cause: "pip had to build " + pkg + " from source, and that needs a C compiler"}
		if v := checks.PythonVersion(checks.Python()); v != "" {
			d.Check("this is %s. A very new Python may not have ready-made packages (wheels) for %s yet", v, pkg)
		}
		d.Advise("install a compiler (Windows: Microsoft C++ Build Tools; Linux: build-essential and python3-dev), or use a Python version %s has wheels for", pkg)
		return d
	}
	if m := checks.Find(`You have (\d+) unapplied migration`, r.Out); m != nil && checks.Exists("manage.py") {
		d := &checks.Diagnosis{Cause: m[1] + " migrations haven't been applied to the database"}
		d.Fixes = []checks.Fix{{Desc: "apply them (python manage.py migrate)", Does: "changes the database",
			Apply: func() error { return checks.Loud(checks.Python(), "manage.py", "migrate") }}}
		return d
	}
	return nil
}

// noDistutils: Python 3.12 removed distutils. setuptools brings a stand-in for it, so older code
// and packages run again once setuptools is in the environment the program runs in.
func noDistutils(t *Target, r *Result) *checks.Diagnosis {
	py := checks.Python()
	if len(t.Cmd) > 0 && strings.HasPrefix(checks.ToolName(t.Cmd[0]), "python") {
		py = t.Cmd[0]
	}
	d := &checks.Diagnosis{Cause: "Python 3.12 removed distutils, and this code still imports it"}
	if m := checks.Find(`site-packages[\\/]([A-Za-z0-9_.-]+)[\\/][^\n]*\n\s*(?:from|import) distutils`, r.Out); m != nil {
		d.Cause = fmt.Sprintf("Python 3.12 removed distutils, and the package %s still imports it", m[1])
		d.Advise("the lasting fix: upgrade %s, since newer versions don't need distutils", m[1])
	} else {
		d.Advise("the lasting fix: use packaging.version instead of distutils.version, and setuptools instead of distutils.core")
	}
	if v := checks.PythonVersion(py); v != "" {
		d.Check("this is %s", v)
	}
	d.Fixes = []checks.Fix{{Desc: "install setuptools into this Python (" + py + " -m pip install setuptools), which brings a stand-in for distutils", Does: checks.Installs,
		Keep:  "undo it with: " + py + " -m pip uninstall setuptools",
		Apply: func() error { return checks.Loud(py, "-m", "pip", "install", "setuptools") }}}
	return d
}
