package upkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
)

// RealCompose writes a project whose api part needs redis on port app, with this compose file,
// and removes its containers and volumes at the end (CI only).
func RealCompose(t *testing.T, name, compose string, app int) (root string, parts []*plan.UpPart, dc func(args ...string) string) {
	root = filepath.Join(t.TempDir(), name+"-"+strconv.Itoa(app))
	os.MkdirAll(filepath.Join(root, "api"), 0o755)
	file := filepath.Join(root, "docker-compose.yml")
	os.WriteFile(file, []byte(compose), 0o644)
	os.WriteFile(filepath.Join(root, "api", "package.json"), []byte(`{"name":"api"}`), 0o644)
	os.WriteFile(filepath.Join(root, "api", ".env"), []byte("REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(app)+"\n"), 0o644)
	parts = []*plan.UpPart{{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js"}, Kind: "node", Dir: filepath.Join(root, "api"), Root: root}}
	dc = func(args ...string) string {
		t.Helper()
		out, err := exec.Command("docker", append([]string{"compose", "-f", file}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker compose %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() { exec.Command("docker", "compose", "-f", file, "down", "-v").Run() })
	return root, parts, dc
}
