package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestUpComposeServiceNames(t *testing.T) {
	root := testkit.Setup(t, map[string]string{
		"docker-compose.yml": testkit.ComposeNamesFile,
		"api/.env":           "MONGO_URI=mongodb://admin:s3cret@mongo:27017/shop?authSource=admin\nREDIS_URL=redis://redis:6379\n",
	})
	p := &plan.UpPart{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js"}, Kind: "node", Dir: filepath.Join(root, "api"), Root: root}
	out := testkit.CaptureStderr(t, func() { checkPart(p, []*plan.UpPart{p}, map[int]string{}) })
	for _, w := range []string{
		"mongo is a service in docker-compose.yml: that name only works inside Docker's network",
		"MONGO_URI=mongodb://admin:****@localhost:27018/shop?authSource=admin",
		"redis is a service in docker-compose.yml",
		"docker-compose.yml publishes no port for redis",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q:\n%s", w, out)
		}
	}
	for _, w := range []string{"another machine", "doesn't exist", "s3cret", "DNS"} {
		if strings.Contains(out, w) {
			t.Errorf("says %q:\n%s", w, out)
		}
	}
}
