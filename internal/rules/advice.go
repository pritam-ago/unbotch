package rules

import (
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// Tools whose commands a program may tell you to run. Nothing else is repeated: not rm, not sudo.
var adviceTools = map[string]bool{"docker": true, "docker-compose": true, "podman": true, "npm": true, "npx": true,
	"pnpm": true, "yarn": true, "bun": true, "node": true, "go": true, "make": true, "python": true, "python3": true,
	"pip": true, "prisma": true, "mvn": true, "gradle": true, "cargo": true, "brew": true, "createdb": true, "redis-server": true,
	"mongod": true, "pg_ctl": true}

// A command in backticks, or quoted after run, try or use. The second half is a raw string so
// that \b is a word boundary (in a "..." string it was a backspace, and never matched).
var suggested = checks.Rx("`([^`\n]{3,80})`|" + `(?i)\b(?:run|try|use|start it with|start one with)[: ]+['"]([^'"\n]{3,80})['"]`)

// programSuggests finds commands the program's own output tells you to run, like
// "Is MongoDB running? `docker compose up -d` starts one locally."
func programSuggests(out string) []string {
	var cmds []string
	// nodemon's own lines say what it starts ("[nodemon] starting `npx tsx server.ts`"): that's
	// the program's command line, not advice.
	out = checks.Pat(`(?m)^.*\[nodemon\].*$`).ReplaceAllString(out, "")
	for _, m := range suggested.FindAllStringSubmatch(out, -1) {
		c := strings.TrimSpace(m[1] + m[2])
		c = strings.TrimPrefix(c, "$ ")
		// npm ends every usage error with Run "npm help ci" for more info: that's not a way out.
		if f := strings.Fields(c); len(f) > 1 && adviceTools[f[0]] && !checks.Contains(f, "help") && !checks.Contains(f, "--help") &&
			!checks.Contains(cmds, c) {
			cmds = append(cmds, c)
		}
	}
	return cmds
}

// ranAlready: the command the program names is the one that just failed (or that command
// with fewer arguments), so repeating it as the program's advice would send you round in a circle.
func ranAlready(suggested string, cmd []string) bool {
	s := strings.Fields(suggested)
	if len(cmd) == 0 || len(s) == 0 || len(s) > len(cmd) || s[0] != checks.ToolName(cmd[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] != cmd[i] {
			return false
		}
	}
	return true
}

// dockerCost says, beside a docker command someone else suggests, what it can delete or replace.
// "" for one that only starts, lists or reads.
func dockerCost(cmd string) string {
	f := strings.Fields(strings.Replace(cmd, "docker-compose", "docker compose", 1))
	has := func(w ...string) bool {
		for _, x := range w {
			if checks.Contains(f, x) {
				return true
			}
		}
		return false
	}
	if len(f) < 2 || f[0] != "docker" {
		return ""
	}
	compose := f[1] == "compose"
	switch {
	case compose && has("up") && has("--force-recreate", "-V", "--renew-anon-volumes"):
		return ". Warning: this replaces the containers, and what they keep outside a named volume is deleted"
	case compose && has("up") && !has("--no-recreate"):
		return " (if its containers already exist, this can replace them when settings changed, deleting what they keep outside a volume; docker compose up -d --no-recreate starts them as they are)"
	case compose && has("down") && has("-v", "--volumes"):
		return ". Warning: this removes the containers and their volumes: their data is deleted"
	case compose && has("down", "rm"):
		return ". Warning: this removes the containers: what they keep outside a volume is deleted"
	case has("prune"):
		return ". Warning: this deletes everything of that kind that isn't in use"
	case !compose && has("rm") || has("volume") && has("rm"):
		return ". Warning: this deletes it, and what it holds"
	}
	return ""
}
