// Package testkit has what unbotch's own tests share: a run with no real Docker in reach, the fake
// docker, made-up projects and free ports. It is never part of the program, and imports none of it.
package testkit

import (
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// RealDockerAsked says whether this run may use the machine's real Docker: only in CI, and only
// in a job that asks for real containers.
func RealDockerAsked() bool {
	return os.Getenv("CI") != "" && (os.Getenv("UNBOTCH_TEST_DOCKER") == "1" || os.Getenv("UNBOTCH_BREAK") != "")
}

func RunIn(t *testing.T, dir string, args ...string) (string, int, time.Duration) {
	c := exec.Command(Bin(), args...)
	c.Dir = dir
	s := time.Now()
	out, _ := c.CombinedOutput()
	return string(out), c.ProcessState.ExitCode(), time.Since(s)
}

func Setup(t *testing.T, files map[string]string) string {
	dir := t.TempDir()
	for f, s := range files {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	return dir
}

func Busy(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l.Addr().(*net.TCPAddr).Port
}

func InDir(t *testing.T, dir string) {
	wd, _ := os.Getwd()
	os.Chdir(dir)
	t.Cleanup(func() { os.Chdir(wd) })
}

// CaptureStderr returns what fn prints with say, and the questions it asks.
func CaptureStderr(t *testing.T, fn func()) string {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	defer func() { os.Stderr = old }()
	fn()
	os.Stderr = old
	w.Close()
	return <-done
}
