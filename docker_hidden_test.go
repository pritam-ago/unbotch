package main

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// No test may reach a real Docker. testkit.Main hides it, so every package with tests must have
// a TestMain that is only a call to testkit.Main, on every system. Any package counts, whether
// or not it calls docker today: the unbotch a test runs might.
func TestEveryPackageHidesDocker(t *testing.T) {
	if bad := unprotected(t, "."); len(bad) > 0 {
		t.Errorf("these packages have tests that could reach a real Docker. Add func TestMain(m *testing.M) { testkit.Main(m) } to a _test.go file for every system: %v", bad)
	}
	p, err := exec.LookPath("docker")
	if !testkit.RealDockerAsked() && (err != nil || !strings.Contains(p, "nodocker") || exec.Command("docker", "ps").Run() == nil) {
		t.Errorf("the docker tests find isn't the stand-in that always fails: %q %v", p, err)
	}
}

// The check itself: it must find a package without protection, and one protected on one system only.
func TestUnprotectedPackagesAreFound(t *testing.T) {
	const imports = "import (\n\t\"testing\"\n\n\t\"github.com/pritam-ago/unbotch/internal/testkit\"\n)\n\n"
	good := imports + "func TestMain(m *testing.M) { testkit.Main(m) }\n"
	dir := testkit.Setup(t, map[string]string{
		"good/a_test.go":            "package good\n\n" + good,
		"notests/a.go":              "package notests\n",
		"testdata/x/a_test.go":      "package x\n",
		"none/a_test.go":            "package none\n",
		"plain/a_test.go":           "package plain\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { m.Run() }\n",
		"late/a_test.go":            "package late\n\n" + imports + "func TestMain(m *testing.M) { m.Run(); testkit.Main(m) }\n",
		"onesystem/a_test.go":       "package onesystem\n",
		"onesystem/a_linux_test.go": "package onesystem\n\n" + good,
		"tagged/a_test.go":          "//go:build !windows\n\npackage tagged\n\n" + good,
		"tagged/b_test.go":          "package tagged\n",
	})
	if got := strings.Join(unprotected(t, dir), " "); got != "late none onesystem plain tagged" {
		t.Errorf("found %q", got)
	}
}

// unprotected lists the folders under root whose tests could run without testkit.Main, on
// Windows, Linux or macOS.
func unprotected(t *testing.T, root string) []string {
	t.Helper()
	var bad []string
	err := filepath.WalkDir(root, func(dir string, e fs.DirEntry, err error) error {
		if err != nil || !e.IsDir() {
			return err
		}
		if dir != root && (e.Name() == "testdata" || strings.HasPrefix(e.Name(), ".")) {
			return filepath.SkipDir
		}
		files, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
		if len(files) == 0 {
			return nil
		}
		for _, goos := range []string{"windows", "linux", "darwin"} {
			ctx := build.Default
			ctx.GOOS = goos
			tests, ok := false, false
			for _, f := range files {
				if match, err := ctx.MatchFile(dir, filepath.Base(f)); err != nil {
					return err
				} else if match {
					tests = true
					ok = ok || callsMain(t, f)
				}
			}
			if tests && !ok {
				rel, _ := filepath.Rel(root, dir)
				bad = append(bad, filepath.ToSlash(rel))
				return nil
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return bad
}

// callsMain says whether file has a TestMain that is only testkit.Main(m).
func callsMain(t *testing.T, file string) bool {
	t.Helper()
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.ParseFile(token.NewFileSet(), file, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "TestMain" || len(fn.Body.List) != 1 {
			continue
		}
		if x, ok := fn.Body.List[0].(*ast.ExprStmt); ok {
			if c, ok := x.X.(*ast.CallExpr); ok {
				if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Main" {
					p, ok := s.X.(*ast.Ident)
					return ok && p.Name == "testkit"
				}
			}
		}
	}
	return false
}
