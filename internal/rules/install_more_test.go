package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// npm lists, under "Found:", the packages that are fine with what's installed; the conflict is
// the peer line under "Could not resolve dependency:". The first peer line is the wrong pair.
func TestPeerConflictNamesTheRightPair(t *testing.T) {
	for _, prefix := range []string{"npm ERR! ", "npm error "} {
		out := strings.ReplaceAll(`X code ERESOLVE
X ERESOLVE unable to resolve dependency tree
X
X While resolving: frontend@0.1.0
X Found: react@18.2.0
X node_modules/react
X   react@"^18.2.0" from the root project
X   peer react@">=16.8.0" from @emotion/react@11.11.1
X   node_modules/@emotion/react
X
X Could not resolve dependency:
X peer react@"^16.8.0 || ^17.0.0" from @material-ui/core@4.12.4
X node_modules/@material-ui/core
X   @material-ui/core@"^4.12.4" from the root project
`, "X ", prefix)
		f := InstallWhy(out, "npm install")
		s := f.Cause + "\n" + strings.Join(f.Checks, "\n")
		for _, w := range []string{`@material-ui/core@4.12.4 wants react ^16.8.0 || ^17.0.0`, "the project has react@18.2.0"} {
			if !strings.Contains(s, w) {
				t.Errorf("%q: missing %q:\n%s", prefix, w, s)
			}
		}
		if strings.Contains(s, "@emotion/react") {
			t.Errorf("%q: names the pair that's fine:\n%s", prefix, s)
		}
	}
}

// A native build that failed: which package, and for the ones known not to build on new Node,
// what to use instead.
func TestNativeBuildNamesThePackage(t *testing.T) {
	for _, c := range []struct{ name, cmd, out, pkg, advice string }{
		{"npm, node-sass (seen on a real project)", "npm install",
			"npm error code 1\nnpm error path /app/node_modules/node-sass\nnpm error command failed\nnpm error command sh -c node scripts/build.js\nnpm error gyp ERR! build error\n",
			"node-sass", "sass"},
		{"old npm, node-sass", "npm install",
			"gyp ERR! build error\nnpm ERR! node-sass@4.14.1 postinstall: `node scripts/build.js`\nnpm ERR! Exit status 1\n",
			"node-sass", "sass"},
		{"yarn, bcrypt", "yarn install",
			"error /app/node_modules/bcrypt: Command failed.\nExit code: 1\ngyp ERR! build error\n",
			"bcrypt", "bcryptjs"},
		{"pnpm, some package", "pnpm install",
			"node_modules/.pnpm/better-sqlite3@7.1.0/node_modules/better-sqlite3: Running install script, failed in 3.2s\ngyp ERR! build error\n",
			"better-sqlite3", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := InstallWhy(c.out, c.cmd)
			if f == nil || !strings.Contains(f.Cause, c.pkg) {
				t.Fatalf("want %q named: %+v", c.pkg, f)
			}
			if c.advice != "" && !strings.Contains(strings.Join(f.Advice, " "), c.advice) {
				t.Errorf("want advice with %q: %q", c.advice, f.Advice)
			}
		})
	}
}

// Plain unbotch on a failed npm install: the same right pair.
func TestPlainPeerConflictNamesTheRightPair(t *testing.T) {
	out := "npm ERR! code ERESOLVE\nnpm ERR! Found: react@18.2.0\nnpm ERR!   peer react@\">=16.8.0\" from @emotion/react@11.11.1\nnpm ERR!\n" +
		"npm ERR! Could not resolve dependency:\nnpm ERR! peer react@\"^16.8.0 || ^17.0.0\" from @material-ui/core@4.12.4\n"
	s := upkit.DiagText(Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "start"}}, &Result{Exit: 1, Out: out}))
	if !strings.Contains(s, "@material-ui/core@4.12.4 wants react") || strings.Contains(s, "@emotion/react") {
		t.Errorf("the conflicting pair:\n%s", s)
	}
}
