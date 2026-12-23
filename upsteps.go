package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// shellCmd runs a RUN.md command line, which may use && and quotes, through the system's shell.
func shellCmd(cmd string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/c", cmd)
	}
	return exec.Command("sh", "-c", cmd)
}

// stepCmd runs one of a part's commands in its folder. Its output is only shown if it fails.
func stepCmd(p *upPart, cmd string) error {
	_, err := stepOut(p, cmd)
	return err
}

// stepOut runs a step like stepCmd, and gives its output too.
func stepOut(p *upPart, cmd string) (string, error) {
	c := shellCmd(cmd)
	c.Dir = p.dir
	c.Env = append(os.Environ(), p.Env...)
	out, err := c.CombinedOutput()
	if err != nil {
		lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n")
		if len(lines) > 15 {
			lines = lines[len(lines)-15:]
		}
		for _, l := range lines {
			say(dim(p.Name+" | ") + l)
		}
	}
	return string(out), err
}

// marker is a file in the config folder that remembers something about a part: when it was
// last installed, or that a setup step was done. Never in the project.
func marker(p *upPart, what string) string {
	return filepath.Join(configDir(), "state", planHash(trustKey(p.dir) + "|" + what)[:24])
}

func mark(p *upPart, what string) {
	os.MkdirAll(filepath.Join(configDir(), "state"), 0o700)
	os.WriteFile(marker(p, what), []byte(trustKey(p.dir)+"\n"+what+"\n"), 0o600)
}

// lockFile is the file whose change means the dependencies changed.
func lockFile(p *upPart) string {
	names := []string{"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb", "package.json"}
	if p.kind == "go" {
		names = []string{"go.sum", "go.mod"}
	}
	for _, n := range names {
		if f := filepath.Join(p.dir, n); exists(f) {
			return f
		}
	}
	return ""
}

// needsInstall: only when the lock file is newer than the last install, or nothing is installed.
func needsInstall(p *upPart) (bool, string) {
	if p.kind == "node" && !exists(filepath.Join(p.dir, "node_modules")) {
		return true, "node_modules is missing"
	}
	m, err := os.Stat(marker(p, "install"))
	if err != nil {
		return true, "not installed by unbotch up yet"
	}
	if lock := lockFile(p); lock != "" {
		if st, err := os.Stat(lock); err == nil && st.ModTime().After(m.ModTime()) {
			return true, filepath.Base(lock) + " changed since the last install"
		}
	}
	return false, "up to date"
}

// preparePart installs, runs setup steps, builds and tests a part. It returns false when the
// part can't run: the install or the build failed. A failing setup step or test only warns.
func preparePart(p *upPart) bool {
	if p.Install != "" {
		if need, why := needsInstall(p); !need {
			upSay(p, "install", dim(why))
		} else {
			upSay(p, "install", p.Install+dim("  ("+why+")"))
			if out, err := stepOut(p, p.Install); err != nil && !installAgain(p, out) {
				upSay(p, "install", red("failed, so it won't run"))
				return false
			}
			mark(p, "install")
		}
	}
	for _, s := range p.Setup {
		if exists(marker(p, "setup "+s)) {
			continue
		}
		if questions.confirm(p.Name+": run the one-time setup step "+s+"?") != yes {
			upSay(p, "setup", yellow("skipped: ")+s)
			continue
		}
		upSay(p, "setup", s)
		if stepCmd(p, s) != nil {
			// A one-time step is asked, and may be skipped: failing, it doesn't stop the part
			// either. It's asked again next time.
			upSay(p, "setup", yellow("failed")+": it runs anyway; this step is asked again next time")
			continue
		}
		mark(p, "setup "+s)
	}
	if p.Build != "" {
		upSay(p, "build", p.Build)
		if stepCmd(p, p.Build) != nil {
			upSay(p, "build", red("failed, so it won't run"))
			return false
		}
	}
	if p.Test != "" {
		start := time.Now()
		if stepCmd(p, p.Test) != nil {
			upSay(p, "test", yellow("failed")+": it runs anyway")
		} else {
			upSay(p, "test", "passed"+dim("  ("+time.Since(start).Round(100*time.Millisecond).String()+")"))
		}
	}
	return true
}

// installAgain explains a failed install, and asks to take the manager's own way past it, with
// what it risks. It says whether the part's packages are installed now.
func installAgain(p *upPart, out string) bool {
	f := installWhy(out, p.Install)
	if f == nil {
		return false
	}
	upSay(p, "install", yellow("failed: ")+f.cause)
	for _, c := range f.checks {
		upSay(p, "install", dim("  "+c))
	}
	for _, a := range f.advice {
		upSay(p, "install", dim("  "+a))
	}
	if f.way == "" || questions.confirm(fmt.Sprintf("%s: install again with %s? It risks this: %s", p.Name, f.way, f.risk)) != yes {
		return false
	}
	upSay(p, "install", f.way)
	_, err := stepOut(p, f.way)
	return err == nil
}
