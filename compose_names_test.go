package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// .env names a compose service (mongo:27017, redis:6379): that name only works inside Docker's
// network. unbotch says so and gives the line to use outside it, never "another machine" or DNS.

const composeNamesFile = "services:\n" +
	"  mongo:\n    image: mongo:7\n    ports:\n      - \"27018:27017\"\n" +
	"  redis:\n    image: redis:7\n"

func TestUpComposeServiceNames(t *testing.T) {
	root := testkit.Setup(t, map[string]string{
		"docker-compose.yml": composeNamesFile,
		"api/.env":           "MONGO_URI=mongodb://admin:s3cret@mongo:27017/shop?authSource=admin\nREDIS_URL=redis://redis:6379\n",
	})
	p := &upPart{Part: &Part{Name: "api", Folder: "api", Run: "node a.js"}, kind: "node", dir: filepath.Join(root, "api"), root: root}
	out := testkit.CaptureStderr(t, func() { checkPart(p, []*upPart{p}, map[int]string{}) })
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

func TestDiagnoseComposeServiceName(t *testing.T) {
	for _, out := range []string{
		"MongooseServerSelectionError: getaddrinfo EAI_AGAIN mongo\n",
		"MongooseServerSelectionError: getaddrinfo ENOTFOUND mongo\n",
	} {
		dir := testkit.Setup(t, map[string]string{
			"docker-compose.yml": composeNamesFile,
			".env":               "MONGO_URI=mongodb://mongo:27017/shop\n",
			"server.js":          "require('mongoose').connect(process.env.MONGO_URI)\n",
		})
		testkit.InDir(t, dir)
		s := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"node", "server.js"}}, &Result{exit: 1, out: out}))
		for _, w := range []string{"mongo is a service in docker-compose.yml: that name only works inside Docker's network",
			"MONGO_URI=mongodb://localhost:27018/shop"} {
			if !strings.Contains(s, w) {
				t.Errorf("%s: missing %q:\n%s", out, w, s)
			}
		}
		for _, w := range []string{"DNS", "not a wrong name", "another machine"} {
			if strings.Contains(s, w) {
				t.Errorf("%s: says %q:\n%s", out, w, s)
			}
		}
	}
}
