package checks

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// A venv made by MSYS2's or Cygwin's Python keeps python in bin, even on Windows.
func TestVenvPythonInBin(t *testing.T) {
	exe := filepath.Join(".venv", "bin", "python")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	dir := testkit.Setup(t, map[string]string{exe: ""})
	wd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(wd)
	if got := VenvPython(); got == "" || filepath.Base(filepath.Dir(got)) != "bin" {
		t.Errorf("got %q", got)
	}
}
