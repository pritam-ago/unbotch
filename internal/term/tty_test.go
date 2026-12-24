package term

import (
	"os"
	"path/filepath"
	"testing"
)

// NUL, pipes and files aren't terminals, on every system.
func TestNotATerminal(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	f, err := os.Create(filepath.Join(t.TempDir(), "f"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for name, file := range map[string]*os.File{"the null device": null, "a pipe's read end": r, "a pipe's write end": w, "a file": f} {
		if IsTTY(file) {
			t.Errorf("%s isn't a terminal", name)
		}
	}
}
