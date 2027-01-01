package checks

import (
	"os"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"testing"
)

func TestNeeded(t *testing.T) {
	for _, c := range []struct {
		re   string
		want []string
	}{
		{`(?m)^error: linker (\S+) not found`, []string{"error: linker "}},
		{`(?i)EADDRINUSE|address already in use`, []string{"eaddrinuse", "address already in use"}},
		{`\d+|port`, nil},
		{`(?:port )?\d+`, nil},
		{`ab`, nil},
		{`(?:nope)*yes`, []string{"yes"}},
	} {
		p, err := syntax.Parse(c.re, syntax.Perl)
		if err != nil {
			t.Fatal(err)
		}
		got := needed(p)
		if len(got) != len(c.want) {
			t.Errorf("%s: %q, want %q", c.re, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: %q, want %q", c.re, got, c.want)
			}
		}
	}
}

func TestReIsTheSameAsRegexp(t *testing.T) {
	texts := []string{"", "Error: listen EADDRINUSE :::3000", "error: LISTEN eaddrinuse", "x\nport 80 in use\n", "ports 12", "\u0130 port"}
	for _, p := range []string{`(?i)eaddrinuse`, `EADDRINUSE`, `port (\d+)`, `(?m)^port \d+`, `(foo|port)s?`, `\d+`, `(?i)p(?:ort)+`} {
		want, got := regexp.MustCompile(p), Pat(p)
		for _, s := range texts {
			if want.MatchString(s) != got.MatchString(s) || want.FindString(s) != got.FindString(s) || want.ReplaceAllString(s, "<$0>") != got.ReplaceAllString(s, "<$0>") ||
				len(want.FindAllStringSubmatch(s, -1)) != len(got.FindAllStringSubmatch(s, -1)) {
				t.Errorf("%s differs on %q", p, s)
			}
		}
	}
}

// A long text is asked through its three-letter map first: the answer must be the plain one.
func TestLongTextIsTheSame(t *testing.T) {
	long := strings.Repeat("GET /api/items 200 in 12ms path=/srv/app/list.js\n", 200) + "ERROR: Linker `mold` Not Found\n\u0130stanbul caf\u00c9 port 80\n"
	low := newLowText(long)
	if low.threes == nil {
		t.Fatal("the text should be long enough for a map")
	}
	for _, w := range []string{"linker `mold`", "not found\n", "caf\u00e9 port", "get /api", "port 80\n", "linker `gold`", "zorble", "items 201", "list.jsx"} {
		if got, want := low.has(w), strings.Contains(strings.ToLower(long), w); got != want {
			t.Errorf("has(%q) = %v, want %v", w, got, want)
		}
	}
	for _, p := range []string{"(?i)linker `(\\w+)` not found", "Linker `(\\w+)` not found", `port (\d+)`, `(?m)^zorble|items 201`} {
		if got, want := Rx(p).FindStringSubmatch(long), regexp.MustCompile(p).FindStringSubmatch(long); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
}

// Grep passes over a file without the pattern's words, whatever its case and line ends.
func TestGrepFindsTheLine(t *testing.T) {
	wd, _ := os.Getwd()
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })
	for name, text := range map[string]string{"a.js": "// port\r\nconst x = 1\r\n", "b.js": "const y = 2\r\n  app.listen(process.env.PORT)\r\n", "c.py": "PORT = 5000\n"} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if f, n, _ := Grep(Pat(`process\.env\.PORT\b`)); f != "b.js" || n != 2 {
		t.Errorf("found %s:%d, want b.js:2", f, n)
	}
	if f, n, m := GrepLang(Pat(`(?i)port\s*=\s*(\d+)$`), "python"); f != "c.py" || n != 1 || m[1] != "5000" {
		t.Errorf("found %s:%d %q, want c.py:1", f, n, m)
	}
	if f, _, _ := Grep(Pat(`process\.env\.HOST\b`)); f != "" {
		t.Errorf("found %s for a word no file has", f)
	}
}
