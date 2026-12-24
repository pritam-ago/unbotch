package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// npmScriptLine is how npm shows the script it runs: "> name@1.0.0 dev" then "> the command".
var npmScriptLine = regexp.MustCompile(`(?m)^> .+@\S+ ([\w:.-]+)\r?\n> (.+)$`)

// shNotFound is a shell saying a command isn't there: dash, bash, zsh.
var shNotFound = regexp.MustCompile(`(?m)^(?:/bin/)?(?:sh|bash|zsh)(?:: \d+| -c)?: (?:line \d+: )?([\w@./-]+): (?:not found|command not found)\s*$`)

// shOpenQuote is a shell finding a quote that isn't closed.
var shOpenQuote = regexp.MustCompile("(?m)Syntax error: Unterminated quoted string|unexpected EOF while looking for matching [`'\"]")

// toolPackage is the npm package that gives a command, where the names differ.
var toolPackage = map[string]string{"tsc": "typescript", "ts-node-dev": "ts-node-dev", "react-scripts": "react-scripts",
	"next": "next", "vite": "vite", "nest": "@nestjs/cli", "ng": "@angular/cli", "vue-cli-service": "@vue/cli-service",
	"tailwindcss": "tailwindcss", "prisma": "prisma", "sequelize": "sequelize-cli", "knex": "knex"}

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
	pm := checks.NpmTool()
	listed := pkg != nil && (pkg.Dependencies[name] != "" || pkg.DevDependencies[name] != "")
	switch {
	case listed:
		d.Check("package.json lists it, but it isn't installed yet")
		d.Advise("install the project's packages: %s install", pm)
	case pkg != nil:
		d.Check("package.json doesn't list it, so installing the project's packages won't bring it")
		add := map[string]string{"npm": "npm install --save-dev ", "yarn": "yarn add --dev ", "pnpm": "pnpm add --save-dev "}[pm] + name
		d.Advise("add it to the project: %s", add)
		d.Advise("or, if the project expects it installed for everyone: npm install -g %s", name)
	default:
		d.Advise("install it: npm install --save-dev %s", name)
	}
	return d
}
