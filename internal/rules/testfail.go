package rules

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// Test runners say which tests failed among everything else they print. When no rule knows a
// deeper cause, that's the answer: the program ran, and a test disagrees with it.

// aRunner is how one test runner says how many failed, how many there were, and the first.
type aRunner struct {
	failed, total *regexp.Regexp // a number each
	passed        *regexp.Regexp // when it only says how many passed
	first         *regexp.Regexp // the groups together name the first failing test
	at            *regexp.Regexp // file and line of the failure
}

func rx(s string) *regexp.Regexp { return regexp.MustCompile(s) }

var testRunners = []aRunner{
	{failed: rx(`(?m)^\s*Tests\s+(\d+) failed`), total: rx(`(?m)^\s*Tests\s+\d+ failed.*\((\d+)\)`), first: rx(`(?m)^ FAIL  (\S+ > .+)$`), at: rx(`(?m)^ ❯ (?:.* )?([^\s()]+\.[cm]?[jt]sx?):(\d+):\d+$`)},
	{failed: rx(`(?m)^Tests:\s+(\d+) failed`), total: rx(`(?m)^Tests:.*?(\d+) total`), first: rx(`(?m)^  ● (.+)$`), at: rx(`(?m)^\s+at .*?\(?([^\s()]+\.(?:spec|test)\.[cm]?[jt]sx?):(\d+):\d+\)?$`)},
	{failed: rx(`(?m)^\s+(\d+) failing\b`), passed: rx(`(?m)^\s+(\d+) passing\b`), first: rx(`(?m)^  1\) ([^\n]+)\n\s+([^\n]+?):?\n`), at: rx(`(?m)^\s+at .*?\(?([^\s()]+\.[cm]?[jt]sx?):(\d+):\d+\)?$`)},
	{failed: rx(`(?m)^[#ℹ] fail ([1-9]\d*)`), total: rx(`(?m)^[#ℹ] tests (\d+)`), first: rx(`(?m)^(?:\s*not ok \d+ - |✖ )(.+?)(?: \([\d.]+ms\))?$`), at: rx(`(?m)location: '([^']+?):(\d+):\d+'|test at ([^\s:]+):(\d+)`)},
	{failed: rx(`(?m)^=+ .*?\b(\d+) failed\b.* in [\d.]+s`), passed: rx(`(?m)^=+ .*?\b(\d+) passed\b.* in [\d.]+s`), first: rx(`(?m)^FAILED (\S+::.+)$`), at: rx(`(?m)^([^\s:]+\.py):(\d+): \w+`)},
	{failed: rx(`(?m)^FAILED \((?:.*?)(?:failures|errors)=(\d+)`), total: rx(`(?m)^Ran (\d+) tests? in`), first: rx(`(?m)^(?:FAIL|ERROR): (.+)$`), at: rx(`File "([^"]+)", line (\d+), in test`)},
	{first: rx(`(?m)^\s*--- FAIL: (\S+)`), at: rx(`(?m)^\s+(\S+_test\.go):(\d+):`)},
	// cargo test
	{failed: rx(`(?m)^test result: FAILED\. \d+ passed; (\d+) failed`), passed: rx(`(?m)^test result: FAILED\. (\d+) passed`), first: rx(`(?m)^failures:\n    (\S.*)$`), at: rx(`panicked at ([^\s:]+\.rs):(\d+)`)},
	// minitest, also under Rails, then RSpec
	{failed: rx(`(?m)^\d+ (?:runs|tests), \d+ assertions, (\d+) failures, (\d+) errors`), total: rx(`(?m)^(\d+) (?:runs|tests), \d+ assertions`), first: rx(`(?m)^(?:\s+1\) )?(?:Failure|Error):\n(\w[\w:]*#\S+?):?(?: \[|$)`), at: rx(`(?m)\[([^\s:\]]+\.rb):(\d+)\]|^\s+([^\s:]+\.rb):(\d+):in`)},
	{failed: rx(`(?m)^\d+ examples?, (\d+) failures?`), total: rx(`(?m)^(\d+) examples?,`), first: rx(`(?m)^\s+1\) (.+)$`), at: rx(`(?m)^\s+# (?:\./)?([^\s:]+_spec\.rb):(\d+)`)},
	// PHPUnit
	{failed: rx(`(?m)^Tests: \d+, Assertions: \d+(?:, Errors: (\d+))?(?:, Failures: (\d+))?`), total: rx(`(?m)^Tests: (\d+), Assertions:`), first: rx(`(?m)^1\) (\S+::.+)$`), at: rx(`(?m)^(\S+\.php):(\d+)$`)},
	// Maven's Surefire, then Gradle
	{failed: rx(`(?m)^\[ERROR\] Tests run: \d+, Failures: (\d+), Errors: (\d+), Skipped: \d+\s*$`), total: rx(`(?m)^\[ERROR\] Tests run: (\d+), Failures: \d+, Errors: \d+, Skipped: \d+\s*$`), first: rx(`(?m)^\[ERROR\]\s+(\w[\w.$]*\.\w+)(?::\d+| »|->| -- Time)|^\[ERROR\] (\w+\([\w.$]+\))\s+Time elapsed`)},
	{failed: rx(`(?m)^\d+ tests? completed, (\d+) failed`), total: rx(`(?m)^(\d+) tests? completed`), first: rx(`(?m)^(\S.*? > .+) FAILED$`)},
	// dotnet test
	{failed: rx(`(?m)^\s*Failed!\s+- Failed:\s+(\d+)`), total: rx(`(?m)^\s*Failed!\s+- Failed:.*?Total:\s+(\d+)`), first: rx(`(?m)^\s+Failed (\S.*?) \[[^\]]*\]\s*$`), at: rx(`(?m) in ([^\n]+\.(?:cs|fs|vb)):line (\d+)`)},
	// bun test
	{failed: rx(`(?m)^\s*(\d+) fail$`), passed: rx(`(?m)^\s*(\d+) pass$`), first: rx(`(?m)^\(fail\) (.+?)(?: \[[\d.]+m?s\])?$`), at: rx(`(?m)\(([^\s()]+\.(?:test|spec)\.[cm]?[jt]sx?):(\d+):\d+\)`)},
	// GoogleTest, then CTest, which may run it
	{failed: rx(`(?m)^\[  FAILED  \] (\d+) tests?, listed`), total: rx(`(?m)^\[=+\] (\d+) tests? from .* ran`), first: rx(`(?m)^\[  FAILED  \] ([^\s,]+\.[^\s,]+)`), at: rx(`(?m)^([^\s:]+\.\w+):(\d+): Failure`)},
	{failed: rx(`(?m)tests passed, (\d+) tests? failed out of \d+`), total: rx(`(?m)tests passed, \d+ tests? failed out of (\d+)`), first: rx(`(?s)The following tests FAILED:\n\s+\d+ - ([^\n]+?) \([\w ]+\)`)},
	// dart test and flutter test, in a terminal and in GitHub Actions
	{failed: rx(`(?m)^\d\d:\d\d \+\d+(?: ~\d+)? -(\d+): Some tests failed\.`), passed: rx(`(?m)^\d\d:\d\d \+(\d+)(?: ~\d+)? -\d+: Some tests failed\.`), first: rx(`(?m)^\d\d:\d\d [^:\n]*: (.+) \[E\]$`), at: rx(`(?m)^\s+(\S+_test\.dart) (\d+):\d+ `)},
	{failed: rx(`(?m)^\S*?\d+ tests? passed, (\d+) failed`), passed: rx(`(?m)^\S*?(\d+) tests? passed, \d+ failed`), first: rx(`(?m)^\S*?❌ (.+?)(?: \(failed\))?$`)},
	// Perl's Test::More, ExUnit, XCTest
	{failed: rx(`(?m)^# Looks like you failed (\d+) tests? of`), total: rx(`(?m)^# Looks like you failed \d+ tests? of (\d+)`), first: rx(`(?m)^#\s+Failed test '(.+)'$`), at: rx(`(?m)^#\s+at (\S+) line (\d+)`)},
	{failed: rx(`(?m)^(?:\d+ \w+, )*?\d+ tests?, (\d+) failures?`), total: rx(`(?m)^(?:\d+ (?:doctests?|properties|property), )*(\d+) tests?, \d+ failure`), first: rx(`(?m)^\s+1\) (.+?) \([\w.]+\)$`), at: rx(`(?m)^\s+(\S+_test\.exs):(\d+)`)},
	{failed: rx(`Executed \d+ tests?, with (?:\d+ tests? skipped and )?(\d+) failures?`), total: rx(`Executed (\d+) tests?, with`), first: rx(`error: (?:-\[)?([\w.]+[. ]\w+)\]? : `), at: rx(`(?m)^(\S+\.swift):(\d+): error`)},
}

// ownWords is a cause that is only an exception's own line. When a test runner says which test it
// was in, that tells more.
var ownWords = rx(`^(?:panic: |\w*(?:Error|Exception): |\S+ crashed while the tests ran)`)

var (
	noTestsJest   = rx(`(?m)^No tests found, exiting with code 1`)
	noTestsVitest = rx(`(?m)^No test files found, exiting with code 1`)
	noTestsPytest = rx(`collected 0 items\s+=+ no tests ran in`)
	pytestNoFile  = rx(`(?m)^ERROR: file or directory not found: (.+)$`)
	provedNone    = rx(`(?m)^(\S+\.t)\s+\(Wstat: [1-9]\d* \(exited \d+\) Tests: 0 Failed: 0\)`)
	unreadTests   = rx(`Interrupted: (\d+) errors? during collection`)
	noFixture     = rx(`(?m)^E\s+fixture '(\w+)' not found`)
)

// fixtureFrom is the package that brings a pytest fixture.
var fixtureFrom = map[string]string{"db": "pytest-django", "client": "pytest-django or pytest-flask", "admin_client": "pytest-django", "django_user_model": "pytest-django",
	"settings": "pytest-django", "rf": "pytest-django", "mocker": "pytest-mock", "httpx_mock": "pytest-httpx", "requests_mock": "requests-mock", "benchmark": "pytest-benchmark",
	"page": "pytest-playwright", "anyio_backend": "anyio", "event_loop": "pytest-asyncio", "aiohttp_client": "pytest-aiohttp", "faker": "Faker", "snapshot": "syrupy", "respx_mock": "respx",
	"freezer": "pytest-freezer", "httpserver": "pytest-httpserver", "datadir": "pytest-datadir", "live_server": "pytest-django or pytest-flask", "postgresql": "pytest-postgresql"}

// testsFailed says which tests failed, or that none were found.
func testsFailed(t *Target, r *Result) *checks.Diagnosis {
	out := checks.Ansi.ReplaceAllString(r.Out, "")
	switch {
	case noTestsJest.MatchString(out), noTestsVitest.MatchString(out):
		tool, look := "jest", checks.Find(`(?m)^  testRegex:\s+(\S.*?) - \d+ match`, out)
		if look == nil {
			look = checks.Find(`(?m)^  testMatch:\s+(\S.*?) - \d+ match`, out)
		}
		if noTestsVitest.MatchString(out) {
			tool, look = "vitest", checks.Find(`(?m)^include: (.+)$`, out)
		}
		d := &checks.Diagnosis{Cause: tool + " found no test files, and it counts that as a failure"}
		if look != nil {
			d.Check("it looks for %s", look[1])
		}
		d.Advise("if the project has no tests yet, --passWithNoTests makes this pass")
		d.Advise("if it has, check the names of the test files against what it looks for")
		return d
	case pytestNoFile.MatchString(out):
		f := strings.TrimSpace(pytestNoFile.FindStringSubmatch(out)[1])
		d := &checks.Diagnosis{Cause: "there's no " + f + " here, so pytest had nothing to run"}
		if n := checks.Closest(filepath.Base(f), checks.FileNames(filepath.Dir(f))); n != "" {
			d.Check("the closest name there is %s", n)
		}
		d.Advise("check the path, and that you're in the project's folder")
		return d
	case noTestsPytest.MatchString(out):
		d := &checks.Diagnosis{Cause: "pytest found no tests here"}
		d.Advise("it runs functions called test_... in files called test_*.py or *_test.py")
		return d
	case unreadTests.MatchString(out) && !strings.Contains(out, "\nE  "): // the errors themselves were cut off
		d := &checks.Diagnosis{Cause: unreadTests.FindStringSubmatch(out)[1] + " test files stopped before any of their tests ran"}
		if f := checks.Find(`(?m)^ERROR (\S+\.py)`, out); f != nil {
			d.Cause += ", the first: " + f[1]
			d.Advise("so many at once usually have one cause. See the first one alone: python -m pytest %s", f[1])
		}
		return d
	case noFixture.MatchString(out):
		name := noFixture.FindStringSubmatch(out)[1]
		d := &checks.Diagnosis{Cause: fmt.Sprintf("a test asks for the pytest fixture %s, and nothing here defines it", name)}
		if p := fixtureFrom[name]; p != "" {
			d.Advise("%s is a fixture that %s brings: install the project's test packages", name, p)
		} else {
			d.Advise("define it in the test file or in a conftest.py beside it or above it, or install the pytest plugin that brings it")
		}
		return d
	}
	var counted *checks.Diagnosis // a runner said how many, and the names were cut off
	for _, k := range testRunners {
		first := k.first.FindStringSubmatch(out)
		if first == nil && (k.failed == nil || counted != nil) {
			continue
		}
		n, total := 0, 0
		if k.failed == nil {
			n = len(k.first.FindAllString(out, -1))
		} else if m := k.failed.FindStringSubmatch(out); m != nil {
			for _, g := range m[1:] { // some count failures and errors apart
				f, _ := strconv.Atoi(g)
				n += f
			}
		}
		if n == 0 {
			continue
		}
		if k.total != nil {
			if m := k.total.FindStringSubmatch(out); m != nil {
				total, _ = strconv.Atoi(m[1])
			}
		} else if k.failed != nil {
			total = n
			if m := k.passed.FindStringSubmatch(out); m != nil {
				p, _ := strconv.Atoi(m[1])
				total += p
			}
		}
		many := fmt.Sprintf("%d of %d tests failed", n, total)
		if total < n || total == 1 && first == nil {
			many = fmt.Sprintf("%d tests failed", n)
			if n == 1 {
				many = "1 test failed"
			}
		}
		if first == nil {
			counted = &checks.Diagnosis{Cause: many}
			counted.Advise("the program itself ran: its tests expect something else from it. The names of the ones that failed are further up")
			continue
		}
		name := strings.TrimSpace(strings.Join(first[1:], " "))
		if n > 1 {
			many += ", the first"
		}
		d := &checks.Diagnosis{Cause: many + ": " + name}
		if k.at == nil {
			// it names the test, and no file
		} else if m := k.at.FindStringSubmatch(out); m != nil {
			f, l := m[1], m[2]
			if f == "" && len(m) > 4 {
				f, l = m[3], m[4]
			}
			if checks.UserFile(f) {
				d.File = f
				d.Line, _ = strconv.Atoi(l)
			}
		}
		d.Advise("the program itself ran: this test expects something else from it. Its own message above says what it got")
		return d
	}
	if stopped := provedNone.FindAllStringSubmatch(out, -1); counted == nil && stopped != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("%d test files stopped before any of their tests ran, the first: %s", len(stopped), stopped[0][1])}
		if len(stopped) == 1 {
			d.Cause = "a test file stopped before any of its tests ran: " + stopped[0][1]
		}
		d.Advise("run it alone to see why: prove -lv %s. Often it needs a Perl module that isn't installed", stopped[0][1])
		return d
	}
	return counted
}
