package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// .env names a compose service (mongo:27017, redis:6379): that name only works inside Docker's
// network. unbotch says so and gives the line to use outside it, never "another machine" or DNS.

func TestDiagnoseComposeServiceName(t *testing.T) {
	for _, out := range []string{
		"MongooseServerSelectionError: getaddrinfo EAI_AGAIN mongo\n",
		"MongooseServerSelectionError: getaddrinfo ENOTFOUND mongo\n",
	} {
		dir := testkit.Setup(t, map[string]string{
			"docker-compose.yml": testkit.ComposeNamesFile,
			".env":               "MONGO_URI=mongodb://mongo:27017/shop\n",
			"server.js":          "require('mongoose').connect(process.env.MONGO_URI)\n",
		})
		testkit.InDir(t, dir)
		s := upkit.DiagText(Diagnose(&Target{Lang: "node", Cmd: []string{"node", "server.js"}}, &Result{Exit: 1, Out: out}))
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
