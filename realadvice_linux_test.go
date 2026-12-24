package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/services"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// What unbotch up's checks say, followed as written where there's no warning beside it, must
// keep the existing container and what's inside it.
func TestRealAdviceKeepsExisting(t *testing.T) {
	if !testkit.RealDockerAsked() || os.Getenv("UNBOTCH_TEST_DOCKER") != "1" {
		t.Skip("real containers only in CI: UNBOTCH_TEST_DOCKER=1")
	}
	if services.DockerDown() != "" {
		t.Fatal("Docker isn't running on this CI runner")
	}
	have, want := testkit.FreePort(t), testkit.FreePort(t)
	root, parts, dc := upkit.RealCompose(t, "advice", testkit.KeepCompose(have), want)
	dc("up", "-d")
	cache := dc("ps", "-a", "-q", "cache")
	dc("exec", "cache", "sh", "-c", "echo kept > /marker")
	dc("stop")
	upkit.WithInput(t, "")
	out := testkit.CaptureStderr(t, func() { checkPart(parts[0], parts, map[int]string{}) })
	t.Logf("the checks said:\n%s", out)
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		near := strings.Join(lines[i:min(i+3, len(lines))], "\n")
		if strings.Contains(near, "Warning") || strings.Contains(near, "already exists") {
			continue // the user is told what it costs
		}
		if m := regexp.MustCompile(`add this line to (\S+) \(the \.env beside \S+\): (\w+=\d+)`).FindStringSubmatch(l); m != nil {
			f, _ := os.OpenFile(filepath.Join(root, m[1]), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			f.WriteString(m[2] + "\n")
			f.Close()
		}
		for _, c := range regexp.MustCompile(`docker compose[^()\n]*?(?:\s\(in |$)`).FindAllString(l, -1) {
			c = strings.TrimSuffix(strings.TrimSpace(c), " (in")
			t.Logf("following: %s", c)
			sh := exec.Command("sh", "-c", c)
			sh.Dir = root
			sh.CombinedOutput()
		}
	}
	if id := dc("ps", "-a", "-q", "cache"); id != cache {
		t.Fatalf("following the advice replaced cache (%s, was %s)", id, cache)
	}
	if b, err := exec.Command("docker", "cp", cache+":/marker", "-").CombinedOutput(); err != nil || !strings.Contains(string(b), "kept") {
		t.Fatalf("following the advice lost the data inside cache: %v %s", err, b)
	}
}
