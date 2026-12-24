package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each common install failure, as npm, yarn and pnpm print it: why, and the manager's own way out.
func TestInstallWhy(t *testing.T) {
	for _, c := range []struct {
		name, cmd, out, cause, way string
	}{
		{"yarn: a pinned Node (seen on a real project)", "yarn install",
			"error mern-social@2.0.0: The engine \"node\" is incompatible with this module. Expected version \"13.12.0\". Got \"22.24.0\"\nerror Found incompatible module.\n",
			"wants Node 13.12.0", "yarn install --ignore-engines"},
		{"npm: a pinned Node", "npm install",
			"npm error code EBADENGINE\nnpm error notsup Required: {\"node\":\"13.12.0\"}\nnpm error notsup Actual:   {\"npm\":\"11.5.2\",\"node\":\"v22.18.0\"}\n",
			"wants Node 13.12.0", "npm install --engine-strict=false"},
		{"pnpm: a pinned Node", "pnpm install",
			" ERR_PNPM_UNSUPPORTED_ENGINE  Unsupported environment (bad pnpm and/or Node.js version)\n\nYour Node version is incompatible with \"/app\".\n\nExpected version: 13.12.0\nGot: v22.18.0\n",
			"wants Node 13.12.0", "pnpm install --config.engine-strict=false"},
		{"npm: a peer dependency conflict (seen on a real project)", "npm install",
			"npm error code ERESOLVE\nnpm error ERESOLVE could not resolve\nnpm error Conflicting peer dependency: react@17.0.2\nnpm error   peer react@\"^15.3.0 || ^16.0.0 || ^17.0.0\" from react-swipeable-views@0.14.0\n",
			"react-swipeable-views@0.14.0 wants react", "npm install --legacy-peer-deps"},
		{"pnpm: peer dependencies", "pnpm install", " ERR_PNPM_PEER_DEP_ISSUES  Unmet peer dependencies\n",
			"peer dependenc", "pnpm install --config.strict-peer-dependencies=false"},
		{"npm ci: the lock file is out of date", "npm ci",
			"npm error `npm ci` can only install packages when your package.json and package-lock.json or npm-shrinkwrap.json are in sync. Please update your lock file with `npm install` before continuing.\n",
			"package-lock.json doesn't match package.json", "npm install"},
		{"yarn: a frozen lock file", "yarn install --frozen-lockfile",
			"error Your lockfile needs to be updated, but yarn was run with `--frozen-lockfile`.\n",
			"yarn.lock doesn't match package.json", "yarn install"},
		{"pnpm: an outdated lock file", "pnpm install --frozen-lockfile",
			" ERR_PNPM_OUTDATED_LOCKFILE  Cannot install with \"frozen-lockfile\" because pnpm-lock.yaml is not up to date with package.json\n",
			"pnpm-lock.yaml doesn't match package.json", "pnpm install --no-frozen-lockfile"},
		{"a native build", "npm install", "gyp ERR! build error\ngyp ERR! stack Error: `make` failed with exit code: 2\n",
			"builds native code", ""},
		{"a package that doesn't exist", "npm install",
			"npm error code E404\nnpm error 404 Not Found - GET https://registry.npmjs.org/no-such-pkg-xyz - Not found\n",
			"no-such-pkg-xyz isn't in the npm registry", ""},
		{"a version that doesn't exist", "npm install", "npm error code ETARGET\nnpm error notarget No matching version found for react@99.0.0.\n",
			"no version of react matches 99.0.0", ""},
		{"no network", "npm install", "npm error code ENOTFOUND\nnpm error network request to https://registry.npmjs.org/express failed, reason: getaddrinfo ENOTFOUND registry.npmjs.org\n",
			"can't reach the package registry", ""},
		{"no permission", "npm install -g nodemon", "npm error code EACCES\nnpm error syscall mkdir\nnpm error path /usr/lib/node_modules/nodemon\n",
			"isn't allowed to write", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := InstallWhy(c.out, c.cmd)
			if f == nil {
				t.Fatal("not explained")
			}
			if !strings.Contains(f.Cause+" "+strings.Join(f.Checks, " "), c.cause) {
				t.Errorf("cause %q, checks %q; want %q", f.Cause, f.Checks, c.cause)
			}
			if f.Way != c.way {
				t.Errorf("way out %q, want %q", f.Way, c.way)
			}
			if f.Way != "" && f.Risk == "" {
				t.Errorf("a way out says what it risks")
			}
		})
	}
	if InstallWhy("added 120 packages in 3s\n", "npm install") != nil {
		t.Errorf("a good install isn't a failure")
	}
}

// The way out reaches every install in a chained command.
func TestWithFlag(t *testing.T) {
	for cmd, want := range map[string]string{
		"npm install": "npm install --legacy-peer-deps",
		"npm install && npm install --prefix client": "npm install --legacy-peer-deps && npm install --prefix client --legacy-peer-deps",
		"npm install --offline":                      "npm install --offline --legacy-peer-deps",
		"cd backend && npm install && npm run build": "cd backend && npm install --legacy-peer-deps && npm run build",
	} {
		if got := withFlag(cmd, "--legacy-peer-deps"); got != want {
			t.Errorf("%s: %q, want %q", cmd, got, want)
		}
	}
}

// Plain unbotch: only an install command gets an install explanation, and the existing rules
// for npm's peer conflicts and engines still answer first.
func TestInstallRuleOnlyForInstalls(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x"}`}))
	out := "npm error code ENOTFOUND\nnpm error network request to https://registry.npmjs.org/express failed, reason: getaddrinfo ENOTFOUND registry.npmjs.org\n"
	if d := installRule(&Target{Lang: "node", Cmd: []string{"npm", "start"}}, &Result{Exit: 1, Out: out}); d != nil {
		t.Errorf("npm start isn't an install: %+v", d)
	}
	if d := installRule(&Target{Lang: "node", Cmd: []string{"npm", "install"}}, &Result{Exit: 1, Out: out}); d == nil || !strings.Contains(d.Cause, "can't reach the package registry") {
		t.Errorf("npm install: %+v", d)
	}
}
