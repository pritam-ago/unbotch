package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

// nodeVersionNow is this machine's Node version; tests replace it.
var nodeVersionNow = rules.NodeVersion

// progressEvery is how often a long step says it's still running.
var progressEvery = 30 * time.Second

// nodeAtLeast says whether version v ("22.11.0", "v16.20.2") is at least major.minor.
func nodeAtLeast(v string, major, minor int) bool {
	f := strings.Split(strings.TrimPrefix(v, "v"), ".")
	ma, _ := strconv.Atoi(f[0])
	mi := 0
	if len(f) > 1 {
		mi, _ = strconv.Atoi(f[1])
	}
	return ma > major || ma == major && mi >= minor
}

// pnpmNode is the oldest Node each pnpm major runs on.
var pnpmNode = map[int][2]int{10: {18, 12}, 9: {18, 12}, 8: {16, 14}, 7: {14, 6}, 6: {12, 17}}

// managerInstall is how to install tool (pnpm or yarn) so it works on Node node (the version
// here, "" if unknown). field is package.json's packageManager, like "pnpm@9.15.0+sha512...":
// that version, when it's the same tool.
func managerInstall(tool, node, field string) string {
	want := ""
	if name, v, ok := strings.Cut(field, "@"); ok && name == tool {
		want = strings.SplitN(v, "+", 2)[0]
	}
	switch tool {
	case "pnpm":
		if want != "" {
			major, _ := strconv.Atoi(strings.SplitN(want, ".", 2)[0])
			if need, ok := pnpmNode[major]; ok && node != "" && !nodeAtLeast(node, need[0], need[1]) {
				return fmt.Sprintf("pnpm %s needs Node %d.%d or newer, and this is Node %s (package.json's packageManager asks for that pnpm): use a newer Node for this project (nvm, fnm or volta), then npm install -g pnpm@%s",
					want, need[0], need[1], strings.TrimPrefix(node, "v"), want)
			}
			return "npm install -g pnpm@" + want + " (the version packageManager in package.json asks for)"
		}
		switch {
		case node == "" || nodeAtLeast(node, 18, 12):
			return "npm install -g pnpm"
		case nodeAtLeast(node, 16, 14):
			return "npm install -g pnpm@8 (the last pnpm for Node " + strings.TrimPrefix(node, "v") + ")"
		case nodeAtLeast(node, 14, 6):
			return "npm install -g pnpm@7 (the last pnpm for Node " + strings.TrimPrefix(node, "v") + ")"
		}
		return "npm install -g pnpm@6 (the last pnpm for Node " + strings.TrimPrefix(node, "v") + ")"
	case "yarn":
		if want != "" && !strings.HasPrefix(want, "1.") {
			if node != "" && !nodeAtLeast(node, 16, 10) {
				return fmt.Sprintf("yarn %s (packageManager in package.json) comes through corepack, which needs Node 16.10 or newer, and this is Node %s", want, strings.TrimPrefix(node, "v"))
			}
			return "corepack enable (it comes with Node; it then runs yarn " + want + ", as packageManager in package.json asks)"
		}
		return "npm install -g yarn"
	}
	return ""
}

// packageManagerField is packageManager from the package.json in dir, or in root.
func packageManagerField(root, dir string) string {
	for _, d := range []string{dir, root} {
		if pkg := plan.ReadJSONPkg(filepath.Join(d, "package.json")); pkg != nil && pkg.PackageManager != "" {
			return pkg.PackageManager
		}
	}
	return ""
}

// stepBuf keeps a step's output as it comes, for its last line while it runs.
type stepBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *stepBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *stepBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// lastLine is the latest line with something on it, progress bars included (\r), short.
func (s *stepBuf) lastLine() string {
	lines := regexp.MustCompile(`[\r\n]+`).Split(checks.Ansi.ReplaceAllString(s.String(), ""), -1)
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			if len(l) > 100 {
				l = l[:100] + "..."
			}
			return l
		}
	}
	return ""
}

// stepOutAs runs one of a part's commands in its folder, and gives its output. Its output is
// only shown if it fails; while it runs long, it says so every progressEvery under label, with
// how long and its latest line.
func stepOutAs(p *plan.UpPart, label, cmd string) (string, error) {
	c := shellCmd(cmd)
	c.Dir = p.Dir
	c.Env = append(os.Environ(), p.Env...)
	var buf stepBuf
	c.Stdout, c.Stderr = &buf, &buf
	if err := c.Start(); err != nil {
		return "", err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	start := time.Now()
	tick := time.NewTicker(progressEvery)
	defer tick.Stop()
	var err error
wait:
	for {
		select {
		case err = <-done:
			break wait
		case <-tick.C:
			if label != "" {
				msg := "still running (" + time.Since(start).Round(time.Second).String() + ")"
				if l := buf.lastLine(); l != "" {
					msg += ": " + l
				}
				plan.UpSay(p, label, term.Dim(msg))
			}
		}
	}
	out := buf.String()
	if err != nil {
		lines := strings.Split(strings.TrimRight(strings.ReplaceAll(out, "\r\n", "\n"), "\n"), "\n")
		if len(lines) > 15 {
			lines = lines[len(lines)-15:]
		}
		for _, l := range lines {
			term.Say(term.Dim(p.Name+" | ") + l)
		}
	}
	return out, err
}

// stepFailed says why a step of p after the install failed, from its output: the same cause
// an earlier step found, said as that, or its own. It says whether it knew why; when it
// didn't, it says nothing, and the caller says "failed".
func stepFailed(p *plan.UpPart, label, out string) bool {
	cmd := map[string]string{"build": p.Build, "test": p.Test}[label]
	f := rules.InstallWhy(out, cmd)
	switch {
	case f == nil:
		return false
	case checks.Contains(p.Found, f.Cause):
		plan.UpSay(p, label, term.Red("failed: ")+"the same cause the install found: "+f.Cause)
	default:
		p.Found = append(p.Found, f.Cause)
		plan.UpSay(p, label, term.Red("failed: ")+f.Cause)
		for _, c := range f.Checks {
			plan.UpSay(p, label, term.Dim("  "+c))
		}
		for _, a := range f.Advice {
			plan.UpSay(p, label, term.Dim("  "+a))
		}
	}
	return true
}
