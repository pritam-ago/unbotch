package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A path that can't be created or opened, set in .env: name the setting.
func TestPathFromEnvNamesTheSetting(t *testing.T) {
	for _, c := range []struct{ name, env, out, want string }{
		{"mkdir refused (seen on a real project)", "BC_CDN_ROOT=/var/www/cdn/bookcars\nPORT=4000\n",
			"Error: EACCES: permission denied, mkdir '/var/www/cdn'\n", "BC_CDN_ROOT in .env"},
		{"a missing folder", "UPLOAD_DIR=\"/data/uploads\"\n",
			"Error: ENOENT: no such file or directory, open '/data/uploads/a.png'\n", "UPLOAD_DIR in .env"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := testkit.Setup(t, map[string]string{".env": c.env, "server.js": "x"})
			testkit.InDir(t, dir)
			s := upkit.DiagText(Diagnose(&Target{Lang: "node", Cmd: []string{"node", "server.js"}}, &Result{Exit: 1, Out: c.out}))
			if !strings.Contains(s, c.want) {
				t.Errorf("want %q:\n%s", c.want, s)
			}
		})
	}
}
