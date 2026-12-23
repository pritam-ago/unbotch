package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// goParts writes a project of Go parts, from name -> port (0 for none) and RUN.md, and trusts it.
func goParts(t *testing.T, runmd string, parts map[string]string) string {
	files := map[string]string{"RUN.md": runmd}
	for name, body := range parts {
		files[name+"/go.mod"] = "module " + name + "\n\ngo 1.22\n"
		files[name+"/main.go"] = "package main\n\nimport (\n\t\"net/http\"\n\t\"os\"\n)\n\nvar _ = os.Exit\nvar _ = http.ListenAndServe\n\nfunc main() {\n" + body + "\n}\n"
	}
	dir := setup(t, files)
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	if err := trust(dir, planHash(runmd)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func serve(port int) string {
	return fmt.Sprintf("\tprintln(\"serving\")\n\thttp.ListenAndServe(\"127.0.0.1:%d\", nil)", port)
}

// waitOut waits until out has every one of want, up to 90s.
func waitOut(t *testing.T, out *tail, want ...string) string {
	t.Helper()
	for i := 0; i < 900; i++ {
		b, _ := out.snapshot()
		ok := true
		for _, w := range want {
			ok = ok && strings.Contains(string(b), w)
		}
		if ok {
			return string(b)
		}
		time.Sleep(100 * time.Millisecond)
	}
	b, _ := out.snapshot()
	t.Fatalf("waited 90s for %q:\n%s", want, b)
	return ""
}

func TestUpSeveralParts(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	a, w := freeTestPorts(t)
	runmd := fmt.Sprintf("# shop\n\n## web\n- folder: web\n- run: go run .\n- port: %d\n- after: api\n\n## api\n- folder: api\n- run: go run .\n- port: %d\n\n## bad\n- folder: bad\n- run: go run .\n", w, a)
	dir := goParts(t, runmd, map[string]string{"api": serve(a), "web": serve(w), "bad": "\tprintln(\"broken config\")\n\tos.Exit(1)"})
	up, out := startUp(t, dir, newGroup())
	text := waitOut(t, out, "web        ready", "api | serving", "web | serving", "bad        stopped")
	if strings.Index(text, "api        ready") > strings.Index(text, "web        run") {
		t.Errorf("web started before api was ready:\n%s", text)
	}
	if !strings.Contains(text, "The other parts keep running") || !listening(fmt.Sprintf("127.0.0.1:%d", a)) || !listening(fmt.Sprintf("127.0.0.1:%d", w)) {
		t.Errorf("bad failing should leave api and web running:\n%s", text)
	}
	tree := procTree(up.Process.Pid)
	if err := interrupt(up.Process.Pid); err != nil {
		t.Skip("can't send Ctrl+C here: ", err)
	}
	up.Wait()
	b, _ := out.snapshot()
	if left := leftovers(tree, a); left != nil || listening(fmt.Sprintf("127.0.0.1:%d", w)) || !strings.Contains(string(b), "everything stopped") {
		t.Errorf("left behind: %v\n%s", left, b)
	}
}

func TestUpSamePortAndFailedDependency(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	p := freeTestPort(t)
	runmd := fmt.Sprintf("# x\n\n## one\n- folder: one\n- run: go run .\n- port: %d\n\n## two\n- folder: two\n- run: go run .\n- port: %d\n\n"+
		"## db\n- folder: db\n- run: go run .\n\n## app\n- folder: app\n- run: go run .\n- after: db\n", p, p)
	dir := goParts(t, runmd, map[string]string{"one": serve(p), "two": serve(p), "db": "\tos.Exit(3)", "app": "\tos.Exit(0)"})
	up, out := startUp(t, dir, newGroup())
	text := waitOut(t, out, "one wants port", "db stopped, so app isn't started")
	if strings.Contains(text, "two        run") || strings.Contains(text, "app        run") {
		t.Errorf("two and app must not run:\n%s", text)
	}
	tree := procTree(up.Process.Pid)
	interrupt(up.Process.Pid)
	up.Wait()
	if left := leftovers(tree, p); left != nil {
		t.Errorf("left behind: %v", left)
	}
}

// A child's question is asked naming its part, and the answer goes back to that child.
func TestUpQuestionNamesThePart(t *testing.T) {
	q := withInput(t, "y\nn\n")
	var answers strings.Builder
	r := &running{upPart: &upPart{Part: &Part{Name: "api"}}, stdin: nopCloser{&answers}}
	r.pump(strings.NewReader("starting\n"+askMark+"Apply it and run again?\n"+askMark+"Stop it?\n"), &labels{width: 3}, &broker{})
	if len(q.asked) != 2 || q.asked[0] != "api: Apply it and run again?" || answers.String() != "y\nn\n" {
		t.Errorf("asked %q, answered %q", q.asked, answers.String())
	}
}

type nopCloser struct{ *strings.Builder }

func (nopCloser) Close() error { return nil }

// A part's env lines from RUN.md reach its program.
func TestUpPassesEnv(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	runmd := "# x\n\n## hello\n- folder: hello\n- run: go run .\n- env: GREETING=hello from RUN.md\n"
	dir := goParts(t, runmd, map[string]string{"hello": "\tprintln(os.Getenv(\"GREETING\"))"})
	_, out := startUpUntil(t, dir, nil, "hello      stopped")
	if b, _ := out.snapshot(); !strings.Contains(string(b), "hello | hello from RUN.md") {
		t.Errorf("env not passed:\n%s", b)
	}
}

// A part's check that warned doesn't say ok: it says how many warnings.
func TestUpCheckWarnings(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	runmd := "# two\n\n## api\n- folder: api\n- run: go run .\n\n## web\n- folder: web\n- run: go run .\n"
	dir := goParts(t, runmd, map[string]string{"api": "\tprintln(\"done\")", "web": "\tprintln(\"done\")"})
	os.WriteFile(filepath.Join(dir, "api", ".env.example"), []byte("X=1\n"), 0o644) // no .env: one warning
	out, _, _ := runIn(t, dir, "up")
	if !strings.Contains(out, "api        check    1 warning") || strings.Contains(out, "api        check    ok") {
		t.Errorf("api warned once:\n%s", out)
	}
	if !strings.Contains(out, "web        check    ok") {
		t.Errorf("web had nothing to warn about:\n%s", out)
	}
}

// "The other parts keep running" only when another part is running or will still start.
func TestUpOthersKeepRunningOnlyIfTrue(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	t.Setenv("UNBOTCH_WAIT_LIMIT", "20s")
	for _, c := range []struct{ name, runmd string }{
		{"the only part", "# one\n\n## a\n- folder: a\n- run: go run .\n"},
		{"the only other part waits for it", "# two\n\n## a\n- folder: a\n- run: go run .\n\n## b\n- folder: b\n- run: go run .\n- after: a\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := goParts(t, c.runmd, map[string]string{"a": "\tos.Exit(3)", "b": "\tprintln(\"b ran\")"})
			out, _, _ := runIn(t, dir, "up")
			if !strings.Contains(out, "a          stopped  exit") || strings.Contains(out, "keep running") || strings.Contains(out, "b ran") {
				t.Errorf("nothing else runs, so don't say it does:\n%s", out)
			}
		})
	}
}
