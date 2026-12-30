package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// What was still unknown, or answered wrongly, once all 199 public projects had run.
var realBuildCases3 = []ruleCase{
	{name: "the project wants another python", lang: "python", out: "Obtaining file:///home/runner/work/_temp/project\n  Checking if build backend supports build_editable ... done\nERROR: Package 'red-discordbot' requires a different Python: 3.14.4 not in '<3.12,>=3.8.1'\n",
		want: "red-discordbot needs Python <3.12,>=3.8.1, and this is Python 3.14.4"},
	{name: "pyo3 and a new python", lang: "python", out: "    |   --- stderr\n    |   error: the configured Python interpreter version (3.14) is newer than PyO3's maximum supported version (3.13)\n    |   = help: please check if an updated version of PyO3 is available. Current version: 0.23.3\n    | \U0001f4a5 maturin failed\nNote: This error originates from the build backend, and is likely not a problem with poetry but one of the following issues with watchfiles (1.0.4)\n",
		want: "watchfiles 1.0.4 is older than Python 3.14"},
	{name: "pyo3, pip", lang: "python", out: "  error: the configured Python interpreter version (3.14) is newer than PyO3's maximum supported version (3.13)\n  \U0001f4a5 maturin failed\n  ERROR: Failed building wheel for pydantic-core\n",
		want: "pydantic-core is older than Python 3.14"},
	{name: "pip, versions that don't fit", lang: "python", out: "ERROR: Cannot install -r requirements.txt (line 1) and multidict==2.1.4 because these package versions have conflicting dependencies.\n\nThe conflict is caused by:\n    The user requested multidict==2.1.4\n    aiohttp 3.14.3 depends on multidict<7.0 and >=4.5\n\nTo fix this you could try to:\n1. loosen the range of package versions you've specified\n2. remove package versions to allow pip to attempt to solve the dependency conflict\n\nERROR: ResolutionImpossible: for help visit https://pip.pypa.io/en/latest/topics/dependency-resolution/#dealing-with-dependency-conflicts\n",
		want: "aiohttp 3.14.3 wants multidict<7.0 and >=4.5, and the project asks for multidict==2.1.4"},
	{name: "a package only Windows has", lang: "python", out: "ERROR: Ignored the following versions that require a different python version: 1.21.2 Requires-Python >=3.7,<3.11; 1.21.3 Requires-Python >=3.7,<3.11\nERROR: Could not find a version that satisfies the requirement pywin32 (from versions: none)\nERROR: No matching distribution found for pywin32\n",
		want: "pywin32 is only for Windows"},
	{name: "decouple's real name", lang: "python", out: "Traceback (most recent call last):\n  File \"/p/backend/manage.py\", line 6, in <module>\n    from decouple import config\nModuleNotFoundError: No module named 'decouple'\n",
		want: "decouple", fix: "pip install python-decouple"},
	{name: "tensorflow and a newer numpy", lang: "python", out: ".venv/lib/python3.14/site-packages/tensorflow/python/ops/numpy_ops/np_dtypes.py:126: in <module>\n    issubdtype = tf_export.tf_export('experimental.numpy.issubdtype', v1=[])(\nE   AttributeError: 'builtin_function_or_method' object has no attribute '_tf_api_names' and no __dict__ for setting new attributes\n",
		want: "TensorFlow is older than the NumPy"},
	{name: "playwright has no browser", lang: "node", out: "Error: browserType.launch: Executable doesn't exist at /home/runner/.cache/ms-playwright/chromium_headless_shell-1248/chrome-headless-shell-linux64/chrome-headless-shell\n║ Looks like Playwright was just installed or updated.       ║\n║ Please run the following command to download new browsers: ║\n║     pnpm exec playwright install                           ║\n",
		want: "Playwright's browsers aren't downloaded"},
	{name: "playwright in python", lang: "python", out: "E   playwright._impl._errors.Error: BrowserType.launch: Executable doesn't exist at /root/.cache/ms-playwright/chromium-1105/chrome-linux/chrome\n",
		want: "Playwright's browsers aren't downloaded"},
	{name: "jest alias", lang: "node", out: "  ● Test suite failed to run\n\n    Configuration error:\n\n    Could not locate module @/js/api mapped as:\n    /home/runner/work/_temp/project/frontend/$1.\n\n    Please check your configuration for these entries:\n    {\n      \"moduleNameMapper\": {\n        \"/^@\\/(.*)$/\": \"/home/runner/work/_temp/project/frontend/$1\"\n      },\n",
		want: "there's no file for @/js/api where Jest's moduleNameMapper points"},
	{name: "jest environment not built", lang: "node", out: "● Validation Error:\n\n  Test environment ./lib cannot be found. Make sure the testEnvironment configuration option points to an existing node module.\n\n  Configuration Documentation:\n  https://jestjs.io/docs/configuration\n",
		want: "Jest can't find its test environment, ./lib"},
	{name: "gradle, the same file twice", lang: "java", out: "FAILURE: Build completed with 2 failures.\n\n1: Task failed with an exception.\n-----------\n* What went wrong:\nExecution failed for task ':backend:jvmDistTar' (registered by plugin class 'org.gradle.api.distribution.plugins.DistributionBasePlugin').\n> Entry backend-jvm/lib/lifecycle-runtime-desktop-2.11.0.jar is a duplicate but no duplicate handling strategy has been set. Please refer to https://docs.gradle.org/9.6.1/dsl/org.gradle.api.tasks.Copy.html\n",
		want: "two files called backend-jvm/lib/lifecycle-runtime-desktop-2.11.0.jar"},
	{name: "nimble, a library", out: "nimble.nim(344)          buildFromDir\n\n    Error:  Nothing to build. Did you specify a module to build using the `bin` key in your .nimble file?\n",
		want: "it's a library"},
	{name: "bun's own error isn't a compile error", lang: "", out: "3938 |     if (!provider) throw new Error(NO_PROVIDER_HINT)\n                                    ^\nerror: No model providers are available. Sign in to Ace.\n      at defaultModel (/p/backend/cli/src/provider/provider.ts:3938:30)\n",
		want: "the program stopped with its own error: No model providers are available"},
	{name: "a sibling package not built", lang: "node", out: "node:internal/modules/esm/resolve:275\n    throw new ERR_MODULE_NOT_FOUND(\n          ^\n\nError [ERR_MODULE_NOT_FOUND]: Cannot find module '/p/packages/cli/dist/index.mjs' imported from /p/packages/cli/bin/cli\n    at finalizeResolution (node:internal/modules/esm/resolve:275:11) {\n  code: 'ERR_MODULE_NOT_FOUND'\n}\n\nNode.js v22.24.0\n",
		want: "/p/packages/cli hasn't been built"},
	{name: "a command run from node, and why it failed", lang: "node", out: "Error: connect ECONNREFUSED 127.0.0.1:5455\n    at TCPConnectWrap.afterConnect [as oncomplete] (node:net:1555:16)\nnode:internal/errors:985\n  const err = new Error(message);\n              ^\n\nError: Command failed: npx jest --runInBand packages/*\n    at genericNodeError (node:internal/errors:985:15) {\n  status: 1\n}\n\nNode.js v22.24.0\n",
		want: "127.0.0.1:5455"},
	{name: "turbo names the package", lang: "node", out: "##[error]@happy-dom/jest-environment#test: command (/p/packages/@happy-dom/jest-environment) /opt/node/bin/npm run test exited (1)\n ERROR  @happy-dom/jest-environment#test: command (/p/packages/@happy-dom/jest-environment) /opt/node/bin/npm run test exited (1)\n\n Tasks:    0 successful, 5 total\n ERROR  run failed: command  exited (1)\n",
		want: "the test task of @happy-dom/jest-environment failed"},
	{name: "nx names the projects", lang: "node", out: " NX   Running target test for 7 projects and 1 task they depend on failed\n\nFailed tasks:\n\n- helm:test\n- brain:test\n\n ELIFECYCLE  Test failed. See above for more details.\n",
		want: "2 tasks failed, and Nx stopped: helm:test, brain:test"},
	// From 250 projects not seen before.
	{name: "flutter, several devices", lang: "dart", out: "More than one device connected; please specify a device with the '-d <deviceId>' flag, or use '-d all' to act on all devices.\n\nLinux (desktop) • linux  • linux-x64      • Ubuntu 26.04.1 LTS 7.0.0-1024-azure\nChrome (web)    • chrome • web-javascript • Google Chrome 159.0.8154.58\n",
		want: "Flutter can run the app in more than one place here: linux, chrome"},
	{name: "flutter needs gtk", lang: "dart", out: "Launching lib/main.dart on Linux in debug mode...\nBuilding Linux application...\nCMake Error at /usr/local/share/cmake-4.5/Modules/FindPkgConfig.cmake:1250 (message):\n  The following required packages were not found:\n\n   - gtk+-3.0\n\nCall Stack (most recent call first):\n  flutter/CMakeLists.txt:25 (pkg_check_modules)\n\n\nError: Unable to generate build files\n",
		want: "libgtk-3-dev"},
	{name: "cmake, swift and make", lang: "c", out: "-- The C compiler identification is GNU 15.2.0\nCMake Error at /usr/local/share/cmake-4.5/Modules/CMakeDetermineSwiftCompiler.cmake:52 (message):\n  Swift language not supported by \"Unix Makefiles\" generator\nCall Stack (most recent call first):\n  CMakeLists.txt:5 (project)\n\n\nCMake Error: CMAKE_Swift_COMPILER not set, after EnableLanguage\n",
		want: "-G Ninja"},
	{name: "docusaurus, docs made elsewhere", lang: "node", out: "[ERROR] Error: Unable to build website for locale en.\n    at tryToBuildLocale (/p/website/node_modules/@docusaurus/core/lib/commands/build/build.js:76:15) {\n  [cause]: Error: The docs folder does not exist for version \"current\". A docs folder is expected to be found at ../kebs-docs/target/mdoc.\n      at getVersionMetadataPaths (/p/website/node_modules/x.js:135:15)\n}\n[INFO] Docusaurus version: 3.10.2\nNode version: v22.24.0\nerror Command failed with exit code 1.\n",
		want: "Docusaurus reads its pages from ../kebs-docs/target/mdoc, which isn't there"},
	{name: "usage with no list of commands", lang: "dart", out: "Usage:\n  spry build [--root <dir>] [--config <file>] [--output <dir>]\n  spry build client [--root <dir>] [--config <file>]\n  spry serve [--root <dir>] [--config <file>]\n  spry mcp   [--root <dir>] [--config <file>]\n\nOptions:\n  -r, --root    Project root directory\n",
		want: "spry is a command line tool, and it wants a command: build, serve, mcp"},
	{name: "bandit's port", lang: "elixir", out: "[error] Running CodebattleWeb.Endpoint with Bandit 1.16.0 at http failed, port 4000 already in use\n", want: "port 4000"},
	{name: "postgres under its compose name", lang: "elixir", out: "08:36:45.707 [error] Postgrex.Protocol (#PID<0.3333.0> (\"db_conn_1\")) failed to connect: ** (DBConnection.ConnectionError) tcp connect (postgres:5432): non-existing domain - :nxdomain\n** (Mix) The database for Demo.Repo couldn't be created: killed\n",
		want: "postgres"},
	{name: "foundation networking", lang: "swift", out: "/p/Sources/A/Req.swift:12:18: error: 'URLSessionTask' is unavailable: This type has moved to the FoundationNetworking module. Import that module to use it.\nerror: Build failed\n",
		want: "import FoundationNetworking"},
	{name: "a module only Apple has", lang: "swift", out: "/p/Sources/A/Pty.swift:3:8: error: no such module 'Darwin'\n", want: "Darwin comes only with Apple's systems"},
	{name: "sbt version from git tags", lang: "scala", out: "[error] java.lang.RuntimeException: Failed to derive version from git tags. Maybe run `git fetch --unshallow`? Version: 0.0.0+1-3b938fc6-SNAPSHOT\n",
		want: "git fetch --unshallow --tags"},
	{name: "cabal has no package list", lang: "haskell", out: "Warning: The package list for 'hackage.haskell.org' does not exist. Run 'cabal\nupdate' to download it.\nResolving dependencies...\nError: [Cabal-7107]\nCould not resolve dependencies:\n[__0] trying: nvfetcher-0.8.1.0 (user goal)\n[__1] unknown package: unordered-containers (dependency of nvfetcher)\n[__1] fail (backjumping, conflict set: nvfetcher, unordered-containers)\n",
		want: "cabal update, then run this again"},
	{name: "cabal, base is GHC's", lang: "haskell", out: "Warning: The package list for 'hackage.haskell.org' does not exist. Run 'cabal\nupdate' to download it.\nResolving dependencies...\nError: [Cabal-7107]\nCould not resolve dependencies:\n[__0] trying: okapi-0.2.0.0 (user goal)\n[__1] next goal: base (dependency of okapi)\n[__1] rejecting: base-4.22.1.0/installed-72e1 (conflict: okapi => base^>=4.20.0.0)\n[__1] fail (backjumping, conflict set: base, okapi)\n",
		want: "okapi needs base ^>=4.20.0.0, and this GHC brings base 4.22.1.0"},
	{name: "stack, extra-deps", lang: "haskell", out: "Error: [S-4804]\n       Stack failed to construct a build plan.\n\n         * Recommended action: try\n           adding the following to your\n           extra-deps in\n           /p/stack.yaml\n           (project-level configuration):\n           - Yampa-0.14.12@sha256:0cda,7829\n           - simple-affine-space-0.2.1@sha256:bc9b,2046\n",
		want: "Yampa-0.14.12, simple-affine-space-0.2.1"},
	{name: "swift's tests crashed", lang: "swift", out: "Backtrace took 9.43s\n\nerror: Process '/p/.build/out/Products/Debug-linux-x86_64/RedisTests-test-runner' exited with unexpected signal code 4\n◇ Test run started.\n", want: "RedisTests crashed while the tests ran"},
	{name: "usage on one line", lang: "rust", out: "    Finished `dev` profile target(s) in 0.05s\n     Running `target/debug/ratatui-dashboard`\nusage: ratatui-dashboard render|idle|busy|version\n", want: "ratatui-dashboard is a command line tool, and it wants a command: render, idle, busy, version"},
	{name: "zig's build asks pkg-config", lang: "zig", out: "error: the following command exited with code 1:\npkg-config --variable=pkgdatadir wayland-scanner\nerror: configure command exited with code 1: .zig-cache/o/7575/configurer --zig /z/zig\n", want: "libwayland-dev"},
	{name: "luarocks into a system folder", lang: "lua", out: "luarocks make rockspec/apioak-master-0.rockspec --tree=/usr/local/apioak \n\nError: /usr/local/apioak/lib/luarocks/rocks-5.1 does not exist and your user does not have write permissions in /usr/local \n-- you may want to run as a privileged user or use your local tree with --local.\nmake: *** [Makefile:27: install] Error 2\n", want: "your user may not write in /usr/local"},
	{name: "prove, files that stopped", lang: "perl", out: "tests/search.t                                   (Wstat: 512 (exited 2) Tests: 0 Failed: 0)\n  Non-zero exit status: 2\n  Parse errors: No plan found in TAP output\ntests/stamp.t                                    (Wstat: 512 (exited 2) Tests: 0 Failed: 0)\n  Non-zero exit status: 2\n  Parse errors: No plan found in TAP output\nFiles=42, Tests=68,  1 wallclock secs\nResult: FAIL\n", want: "2 test files stopped before any of their tests ran, the first: tests/search.t"},
	{name: "a cut list of failures", lang: "elixir", out: "Finished in 38.1 seconds (8.5s async, 29.6s sync)\n599 tests, 5 failures\n", want: "5 of 599 tests failed"},
}

func TestRealBuilds3(t *testing.T) { runRealBuilds(t, realBuildCases3) }

func runRealBuilds(t *testing.T, cases []ruleCase) {
	defer func(os string) { libOS = os }(libOS)
	libOS = "linux"
	for _, c := range cases {
		for _, lang := range []string{c.lang, ""} {
			files := c.files
			if files == nil {
				files = map[string]string{"README.md": ""}
			}
			testkit.InDir(t, testkit.Setup(t, files))
			tgt := &Target{Lang: lang}
			if lang != "" {
				tgt.Cmd = []string{"sometool"}
			}
			d := Diagnose(tgt, &Result{Exit: 1, Out: c.out})
			text, fixes := d.Cause+"\n"+strings.Join(append(d.Checks, d.Advice...), "\n"), ""
			for _, f := range d.Fixes {
				fixes += f.Desc + "\n"
			}
			if !strings.Contains(text, c.want) {
				t.Errorf("%s (lang %q): want %q in:\n%s", c.name, lang, c.want, text)
			}
			if !strings.Contains(fixes, c.fix) {
				t.Errorf("%s (lang %q): fixes %q, want %q", c.name, lang, fixes, c.fix)
			}
			if c.lang == "" {
				break
			}
		}
	}
}
