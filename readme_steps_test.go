package main

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Only commands that are clearly steps become setup steps: no placeholders, nothing marked as
// an example, and for npm, yarn and pnpm, only a script the part has. The part's own seed script
// is a step already, from package.json.
func TestReadmeSetupOnlyRealSteps(t *testing.T) {
	pkg := `{"name":"shop","scripts":{"dev":"node index.js","seed":"node seed.js"}}`
	for _, c := range []struct {
		name, readme, want string
	}{
		{"an example with placeholders (seen on a real project)",
			"```\nnpm run seed:db [email-***@****.com] [password-******] // This is just an example.\n```\n", "npm run seed"},
		{"a script the part doesn't have", "```\nnpm run seed:db\n```\n", "npm run seed"},
		{"a script it has", "```\nnpm run seed\n```\n", "npm run seed"},
		{"square-bracket placeholder", "```\nnpm run seed [email]\n```\n", "npm run seed"},
		{"curly placeholder", "```\nnpm run seed {email}\n```\n", "npm run seed"},
		{"YOUR_ placeholder", "```\nnpm run seed YOUR_EMAIL\n```\n", "npm run seed"},
		{"marked as an example", "```\nnpm run seed -- --email you@example.com\n```\n", "npm run seed"},
		{"e.g.", "```\nnpm run seed e.g. admin\n```\n", "npm run seed"},
		{"ellipsis", "```\nnpm run seed ...\n```\n", "npm run seed"},
		{"yarn script it doesn't have", "```\nyarn seed:all\n```\n", "npm run seed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			pl := scanProject(testkit.Setup(t, map[string]string{"package.json": pkg, "index.js": "require('http').createServer().listen(3000)\n",
				"README.md": "# Shop\n\n" + c.readme}))
			if got := strings.Join(pl.Parts[0].Setup, " | "); got != c.want {
				t.Errorf("setup %q, want %q", got, c.want)
			}
		})
	}
}

// A setup step that fails only warns: the part still runs, as it does when the step is skipped.
func TestFailedSetupStepDoesntStopThePart(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	dir := testkit.Setup(t, map[string]string{"go.mod": "module app\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {}\n"})
	p := &upPart{Part: &Part{Name: "app", Folder: ".", Setup: []string{"go nosuchcommand"}, Run: "go run ."}, kind: "go", dir: dir}
	withInput(t, "y\n")
	var ok bool
	out := testkit.CaptureStderr(t, func() { ok = preparePart(p) })
	if !ok || !strings.Contains(out, "it runs anyway") {
		t.Errorf("a failed setup step stopped the part (ok %v):\n%s", ok, out)
	}
	q := withInput(t, "y\n")
	testkit.CaptureStderr(t, func() { preparePart(p) })
	if len(q.asked) != 1 {
		t.Errorf("a step that failed is asked again next time: %q", q.asked)
	}
}
