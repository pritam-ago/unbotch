package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// goServer is a project with one Go part that serves on port p, trusted as if the user said yes.
func goServer(t *testing.T, p int) string {
	dir := testkit.Setup(t, map[string]string{
		"RUN.md":  fmt.Sprintf("# srv\n\n## api\n- folder: .\n- build: go build ./...\n- run: go run .\n- port: %d\n", p),
		"go.mod":  "module srv\n\ngo 1.22\n",
		"main.go": fmt.Sprintf("package main\n\nimport \"net/http\"\n\nfunc main() {\n\tprintln(\"serving\")\n\thttp.ListenAndServe(\"127.0.0.1:%d\", nil)\n}\n", p),
	})
	cfg := t.TempDir()
	t.Setenv("UNBOTCH_CONFIG_DIR", cfg)
	b, _ := os.ReadFile(filepath.Join(dir, "RUN.md"))
	if err := plan.Trust(dir, plan.PlanHash(string(b))); err != nil {
		t.Fatal(err)
	}
	return dir
}

// If unbotch up is killed, everything it started stops too.
func TestUpKilled(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	p := testkit.FreePort(t)
	up, out := upkit.StartUp(t, goServer(t, p), nil)
	tree := checks.ProcTree(up.Process.Pid)
	if len(tree) < 3 {
		t.Fatalf("want unbotch up, its child and the program, got %v", tree)
	}
	up.Process.Kill()
	up.Wait()
	if left := upkit.Leftovers(tree, p); left != nil {
		b, _ := out.Snapshot()
		t.Errorf("left behind: %v\n%s", left, b)
	}
}

// Ctrl+C (Ctrl+Break on Windows) stops the part and everything it started, and says so.
func TestUpInterrupted(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	p := testkit.FreePort(t)
	up, out := upkit.StartUp(t, goServer(t, p), testkit.NewGroup())
	tree := checks.ProcTree(up.Process.Pid)
	if err := testkit.Interrupt(up.Process.Pid); err != nil {
		t.Skip("can't send Ctrl+C here: ", err)
	}
	up.Wait()
	b, _ := out.Snapshot()
	if left := upkit.Leftovers(tree, p); left != nil || !strings.Contains(string(b), "stopped") {
		t.Errorf("left behind: %v\n%s", left, b)
	}
}
