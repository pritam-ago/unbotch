package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// npmScriptLine is how npm shows the script it runs: "> name@1.0.0 dev" then "> the command".
var npmScriptLine = checks.Rx(`(?m)^> .+@\S+ ([\w:.-]+)\r?\n> (.+)$`)

// shNotFound is a shell saying a command isn't there: dash, bash, zsh.
var shNotFound = checks.Rx(`(?m)^(?:/bin/)?(?:sh|bash|zsh)(?:: \d+| -c)?: (?:line \d+: )?([\w@./-]+): (?:not found|command not found)\s*$`)

// shOpenQuote is a shell finding a quote that isn't closed.
var shOpenQuote = checks.Rx("(?m)Syntax error: Unterminated quoted string|unexpected EOF while looking for matching [`'\"]")

// toolPackage is the npm package that gives a command, where the names differ.
var toolPackage = map[string]string{"tsc": "typescript", "ts-node-dev": "ts-node-dev", "react-scripts": "react-scripts",
	"next": "next", "vite": "vite", "nest": "@nestjs/cli", "ng": "@angular/cli", "vue-cli-service": "@vue/cli-service",
	"tailwindcss": "tailwindcss", "prisma": "prisma", "sequelize": "sequelize-cli", "knex": "knex",
	"dotenv": "dotenv-cli", "run-s": "npm-run-all", "run-p": "npm-run-all", "svelte-kit": "@sveltejs/kit", "svelte-package": "@sveltejs/package",
	"remix": "@remix-run/dev", "react-router": "@react-router/dev", "electron-forge": "@electron-forge/cli", "babel": "@babel/cli",
	"babel-node": "@babel/node", "changeset": "@changesets/cli", "graphql-codegen": "@graphql-codegen/cli", "biome": "@biomejs/biome",
	"swc": "@swc/cli", "depcruise": "dependency-cruiser", "tauri": "@tauri-apps/cli", "cap": "@capacitor/cli", "ionic": "@ionic/cli",
	"docusaurus": "@docusaurus/core", "strapi": "@strapi/strapi", "mikro-orm": "@mikro-orm/cli", "grunt": "grunt-cli", "rw": "@redwoodjs/core",
	"tsgo": "@typescript/native-preview", "zen": "@zenstackhq/cli", "fumadocs-mdx": "fumadocs-mdx", "playwright": "@playwright/test"}

// npmScriptRule explains a shell error inside an npm script: a command that isn't installed, or
// a quote left open in the script.
func npmScriptRule(t *Target, r *Result) *checks.Diagnosis {
	script := ""
	if m := npmScriptLine.FindStringSubmatch(r.Out); m != nil {
		script = m[1]
	}
	if m := shNotFound.FindStringSubmatch(r.Out); m != nil {
		return toolMissing(m[1], script)
	}
	if shOpenQuote.MatchString(r.Out) && script != "" {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("the %s script in package.json has a quote that isn't closed", script)}
		lines := checks.ReadLines("package.json")
		for i, l := range lines {
			if strings.Contains(l, `"`+script+`"`) && strings.Contains(l, ":") {
				d.File, d.Line = "package.json", i+1
				break
			}
		}
		d.Advise("close the quote in the %s script (inside package.json, a quote in a script is written \\\")", script)
		return d
	}
	return nil
}

// toolMissing: an npm script runs a command that isn't installed.
func toolMissing(tool, script string) *checks.Diagnosis {
	pkg := plan.ReadJSONPkg("package.json")
	name := tool
	if p, ok := toolPackage[tool]; ok {
		name = p
	}
	d := &checks.Diagnosis{Cause: tool + " isn't installed"}
	if script != "" {
		d.Cause += fmt.Sprintf(": the %s script runs it", script)
	}
	if checks.Contains(managers, tool) {
		d.Check("looked in every PATH folder and didn't find it")
		offerManager(d, tool)
		return d
	}
	pm := checks.NpmTool()
	listed := pkg != nil && (pkg.Dependencies[name] != "" || pkg.DevDependencies[name] != "")
	switch {
	case listed && !checks.Exists("node_modules"):
		// The usual first run of a project just cloned or made: nothing is installed yet.
		d.Check("package.json lists it, but there's no node_modules folder: the project's packages haven't been downloaded yet")
		d.Fixes = []checks.Fix{installPackages("install the project's packages")}
		guardInstall(d, "node")
	case listed:
		d.Check("package.json lists it, but it isn't installed yet")
		d.Advise("install the project's packages: %s install", pm)
	case pkg != nil:
		d.Check("package.json doesn't list it, so installing the project's packages won't bring it")
		add := map[string]string{"npm": "npm install --save-dev ", "bun": "bun add --dev ", "yarn": "yarn add --dev ", "pnpm": "pnpm add --save-dev "}[pm] + name
		d.Advise("add it to the project: %s", add)
		d.Advise("or, if the project expects it installed for everyone: npm install -g %s", name)
	default:
		d.Advise("install it: npm install --save-dev %s", name)
	}
	return d
}

// ownScriptLoop: a script in package.json that runs itself, "test": "npm test", goes on until
// the system stops it.
func ownScriptLoop(t *Target, r *Result) *checks.Diagnosis {
	times := map[string]int{}
	for _, m := range npmScriptLine.FindAllStringSubmatch(strings.ReplaceAll(r.Out, "\r\n", "\n"), -1) {
		if regexp.MustCompile(`^(?:npm|yarn|pnpm|bun)(?: run)? ` + regexp.QuoteMeta(m[1]) + `$`).MatchString(strings.TrimSpace(m[2])) {
			if times[m[1]]++; times[m[1]] > 2 {
				d := &checks.Diagnosis{Cause: fmt.Sprintf("the %s script runs itself, so it never ends: it's set to %q", m[1], strings.TrimSpace(m[2]))}
				d.Advise("in package.json, make it run the real command, or remove it")
				return d
			}
		}
	}
	return nil
}
