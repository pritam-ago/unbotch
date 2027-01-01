package testkit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

var (
	kitDir  string   // this run's temp folder: the stand-in docker, and unbotch once it's built
	kitRoot string   // unbotch's own folder, where go.mod is
	kitEnv  []string // the environment at the start, before any test changes PATH
	kitGo   string
)

// Main runs a package's tests with no real Docker in reach, and with a config folder of their
// own, so none writes to the real one. Every package that has tests calls it from its TestMain;
// TestEveryPackageHidesDocker fails if one doesn't.
//
// No test may reach a real Docker unless it was asked for in CI: a stand-in docker that always
// fails comes first on PATH. Tests that need docker put the fake one in front of it. Real
// containers run only in CI, and only in the jobs that ask: UNBOTCH_TEST_DOCKER (the real
// services) or UNBOTCH_BREAK. CI alone isn't enough, so CI=true on a developer's machine
// still never reaches its Docker.
func Main(m *testing.M) {
	var err error
	if kitDir, err = os.MkdirTemp("", "unbotch-test"); err != nil {
		panic(err)
	}
	os.Setenv("UNBOTCH_CONFIG_DIR", filepath.Join(kitDir, "config"))
	if kitRoot, err = os.Getwd(); err != nil {
		panic(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(kitRoot, "go.mod")); err == nil {
			break
		}
		if filepath.Dir(kitRoot) == kitRoot {
			panic("no go.mod above the tests")
		}
		kitRoot = filepath.Dir(kitRoot)
	}
	if kitGo, err = exec.LookPath("go"); err != nil {
		panic(err)
	}
	if !RealDockerAsked() {
		stub := filepath.Join(kitDir, "nodocker")
		exe := filepath.Join(stub, exeName("docker"))
		if err := buildFakeDocker(exe); err != nil {
			panic(err)
		}
		os.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
		os.Unsetenv("FAKE_DOCKER") // so the stand-in fails every call
		if p, err := exec.LookPath("docker"); err != nil || filepath.Dir(p) != stub {
			panic(fmt.Sprintf("the stand-in docker isn't the one found: %q %v", p, err))
		}
	}
	kitEnv = os.Environ()
	code := m.Run()
	os.RemoveAll(kitDir)
	os.Exit(code)
}

func exeName(s string) string {
	if runtime.GOOS == "windows" {
		s += ".exe"
	}
	return s
}

func buildFakeDocker(exe string) error {
	c := exec.Command(kitGo, "build", "-o", exe, ".")
	c.Dir = filepath.Join(kitRoot, "internal", "testkit", "testdata", "fakedocker")
	if kitEnv != nil {
		c.Env = kitEnv
	}
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("building the fake docker: %v\n%s", err, out)
	}
	return nil
}

// Bin builds the real unbotch, once per package, and returns its path.
var Bin = sync.OnceValue(func() string {
	exe := filepath.Join(kitDir, exeName("unbotch"))
	// UNBOTCH_TEST_RACE=1 builds unbotch with the race detector. GOFLAGS=-race would also reach
	// the test programs' own go run, and a deadlocked program built that way never exits.
	args := []string{"build", "-o", exe}
	if os.Getenv("UNBOTCH_TEST_RACE") != "" {
		args = append(args, "-race")
	}
	c := exec.Command(kitGo, append(args, ".")...)
	c.Dir, c.Env = kitRoot, kitEnv
	if out, err := c.CombinedOutput(); err != nil {
		panic(string(out))
	}
	return exe
})
