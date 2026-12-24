package main

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// A long install shows it's still going: the time, and its latest line.
func TestLongInstallShowsProgress(t *testing.T) {
	cmd := "echo fetching left-pad; sleep 3; echo done"
	if runtime.GOOS == "windows" {
		cmd = "echo fetching left-pad& ping -n 4 127.0.0.1 >nul& echo done"
	}
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web"}`})
	p := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Install: cmd}, Kind: "node", Dir: filepath.Join(root, "web"), Root: root}
	old := progressEvery
	progressEvery = time.Second
	defer func() { progressEvery = old }()
	out := testkit.CaptureStderr(t, func() { stepOutAs(p, "install", cmd) })
	if !strings.Contains(out, "still running") || !strings.Contains(out, "fetching left-pad") {
		t.Errorf("progress with the latest line:\n%s", out)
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
	p := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Install: "pnpm install", Run: "pnpm run dev"}, Kind: "node", Dir: filepath.Join(root, "web"), Root: root}
	t.Setenv("PATH", t.TempDir())
	old := nodeVersionNow
	nodeVersionNow = func() string { return "22.11.0" }
	defer func() { nodeVersionNow = old }()
	why := checkPart(p, []*plan.UpPart{p}, map[int]string{})
	if !strings.Contains(why, "pnpm isn't installed") || !strings.Contains(why, "npm install -g pnpm@9.15.0") {
		t.Errorf("how to get it: %q", why)
	}
}
