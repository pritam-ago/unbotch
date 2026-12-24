package main

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/testkit"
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
		f := installWhy(out, "npm install")
		s := f.cause + "\n" + strings.Join(f.checks, "\n")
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
			f := installWhy(c.out, c.cmd)
			if f == nil || !strings.Contains(f.cause, c.pkg) {
				t.Fatalf("want %q named: %+v", c.pkg, f)
			}
			if c.advice != "" && !strings.Contains(strings.Join(f.advice, " "), c.advice) {
				t.Errorf("want advice with %q: %q", c.advice, f.advice)
			}
		})
	}
}

// pnpm or yarn missing: the command that installs one that works on this Node.
func TestPackageManagerInstall(t *testing.T) {
	for _, c := range []struct{ tool, node, field, want string }{
		{"pnpm", "22.11.0", "", "npm install -g pnpm"},
		{"pnpm", "22.11.0", "pnpm@9.15.0", "npm install -g pnpm@9.15.0"},
		{"pnpm", "16.20.2", "", "npm install -g pnpm@8"},
		{"pnpm", "14.21.3", "", "npm install -g pnpm@7"},
		{"pnpm", "16.20.2", "pnpm@9.15.0", "pnpm 9.15.0 needs Node 18.12 or newer, and this is Node 16.20.2"},
		{"yarn", "22.11.0", "", "npm install -g yarn"},
		{"yarn", "22.11.0", "yarn@4.5.0", "corepack enable"},
		{"pnpm", "", "", "npm install -g pnpm"},
	} {
		got := managerInstall(c.tool, c.node, c.field)
		if !strings.Contains(got, c.want) {
			t.Errorf("%s on Node %q, packageManager %q: %q, want %q", c.tool, c.node, c.field, got, c.want)
		}
		if c.want == "npm install -g pnpm" && strings.Contains(got, "pnpm@") {
			t.Errorf("no version needed: %q", got)
		}
	}
}

// In unbotch up, the missing-tool line says how to get it.
func TestUpMissingPnpmSaysHow(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web","packageManager":"pnpm@9.15.0","scripts":{"dev":"next dev"}}`})
	p := &upPart{Part: &Part{Name: "web", Folder: "web", Install: "pnpm install", Run: "pnpm run dev"}, kind: "node", dir: filepath.Join(root, "web"), root: root}
	t.Setenv("PATH", t.TempDir())
	old := nodeVersionNow
	nodeVersionNow = func() string { return "22.11.0" }
	defer func() { nodeVersionNow = old }()
	why := checkPart(p, []*upPart{p}, map[int]string{})
	if !strings.Contains(why, "pnpm isn't installed") || !strings.Contains(why, "npm install -g pnpm@9.15.0") {
		t.Errorf("how to get it: %q", why)
	}
}

// A long install shows it's still going: the time, and its latest line.
func TestLongInstallShowsProgress(t *testing.T) {
	cmd := "echo fetching left-pad; sleep 3; echo done"
	if runtime.GOOS == "windows" {
		cmd = "echo fetching left-pad& ping -n 4 127.0.0.1 >nul& echo done"
	}
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web"}`})
	p := &upPart{Part: &Part{Name: "web", Folder: "web", Install: cmd}, kind: "node", dir: filepath.Join(root, "web"), root: root}
	old := progressEvery
	progressEvery = time.Second
	defer func() { progressEvery = old }()
	out := testkit.CaptureStderr(t, func() { stepOutAs(p, "install", cmd) })
	if !strings.Contains(out, "still running") || !strings.Contains(out, "fetching left-pad") {
		t.Errorf("progress with the latest line:\n%s", out)
	}
}

// Plain unbotch on a failed npm install: the same right pair.
func TestPlainPeerConflictNamesTheRightPair(t *testing.T) {
	out := "npm ERR! code ERESOLVE\nnpm ERR! Found: react@18.2.0\nnpm ERR!   peer react@\">=16.8.0\" from @emotion/react@11.11.1\nnpm ERR!\n" +
		"npm ERR! Could not resolve dependency:\nnpm ERR! peer react@\"^16.8.0 || ^17.0.0\" from @material-ui/core@4.12.4\n"
	s := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"npm", "start"}}, &Result{exit: 1, out: out}))
	if !strings.Contains(s, "@material-ui/core@4.12.4 wants react") || strings.Contains(s, "@emotion/react") {
		t.Errorf("the conflicting pair:\n%s", s)
	}
}
