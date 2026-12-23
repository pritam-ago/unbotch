package main

import (
	"regexp"
	"strings"
)

// Tools whose commands a program may tell you to run. Nothing else is repeated: not rm, not sudo.
var adviceTools = map[string]bool{"docker": true, "docker-compose": true, "podman": true, "npm": true, "npx": true,
	"pnpm": true, "yarn": true, "bun": true, "node": true, "go": true, "make": true, "python": true, "python3": true,
	"pip": true, "prisma": true, "mvn": true, "gradle": true, "cargo": true, "brew": true, "createdb": true, "redis-server": true,
	"mongod": true, "pg_ctl": true}

var suggested = regexp.MustCompile("`([^`\n]{3,80})`|(?i)\b(?:run|try|use|start it with|start one with)[: ]+['\"]([^'\"\n]{3,80})['\"]")

// programSuggests finds commands the program's own output tells you to run, like
// "Is MongoDB running? `docker compose up -d` starts one locally."
func programSuggests(out string) []string {
	var cmds []string
	for _, m := range suggested.FindAllStringSubmatch(out, -1) {
		c := strings.TrimSpace(m[1] + m[2])
		c = strings.TrimPrefix(c, "$ ")
		if f := strings.Fields(c); len(f) > 1 && adviceTools[f[0]] && !contains(cmds, c) {
			cmds = append(cmds, c)
		}
	}
	return cmds
}
