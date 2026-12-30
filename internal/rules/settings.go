package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// Programs that check all their settings at the start, and the words each checker uses.
var (
	envalidMissing = regexp.MustCompile(`(?s)Missing environment variables:\n(.*?)\n\s*(?:=|\n)`)
	zodPath        = regexp.MustCompile(`(?s)path['"]?: \[\s*['"]([A-Z][A-Z0-9_]*)['"]\s*\],\s*['"]?message['"]?: ['"][^'"\n]*(?:received undefined|received NaN|Required)`)
	classValidator = regexp.MustCompile(`property ([A-Z][A-Z0-9_]*) has failed the following constraints`)
	joiRequired    = regexp.MustCompile(`"([A-Z][A-Z0-9_]*)" is required`)
	pydanticHead   = regexp.MustCompile(`\d+ validation errors? for \w*(?i:settings|config|env)\w*\n`)
	pydanticField  = regexp.MustCompile(`(?m)^(\w+)\n  Field required`)
	setThese       = regexp.MustCompile(`(?m)^(?:\w*(?i:error): )?(?:Please s|S)et ((?:[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+(?:, and |, | and ))+[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)\b`)
	listedRequired = regexp.MustCompile(`(?m)^\s*[-*•] ([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+): (?i:required|missing|not set)\b`)
	saysNotSet     = regexp.MustCompile(`\b([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)\b['"]? (?:is required|is not set|isn't set|must be set|is missing|environment variable (?:is|must|not))`)
)

// settingsRule explains a program that listed the settings it's missing.
func settingsRule(t *Target, r *Result) *checks.Diagnosis {
	if r.building {
		return nil
	}
	out := checks.Ansi.ReplaceAllString(r.Out, "")
	var names []string
	add := func(ms [][]string) {
		for _, m := range ms {
			if n := strings.ToUpper(m[1]); !checks.Contains(names, n) && !t.HasEnv(n) {
				names = append(names, n)
			}
		}
	}
	if m := envalidMissing.FindStringSubmatch(out + "\n\n"); m != nil {
		add(regexp.MustCompile(`(?m)^\s+(\w+):`).FindAllStringSubmatch(m[1], -1))
	}
	add(zodPath.FindAllStringSubmatch(out, -1))
	add(classValidator.FindAllStringSubmatch(out, -1))
	add(joiRequired.FindAllStringSubmatch(out, -1))
	add(listedRequired.FindAllStringSubmatch(out, -1))
	if pydanticHead.MatchString(out) {
		add(pydanticField.FindAllStringSubmatch(out, -1))
	}
	if m := setThese.FindStringSubmatch(out); m != nil {
		add(regexp.MustCompile(`([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)`).FindAllStringSubmatch(m[1], -1))
	}
	if len(names) == 0 {
		add(saysNotSet.FindAllStringSubmatch(out, -1))
	}
	if len(names) == 0 {
		return nil
	}
	d := missingEnv(t, names[0])
	if len(names) == 1 {
		d.Cause = "the setting " + names[0] + ", which the app needs, isn't set"
		return d
	}
	d.Cause = fmt.Sprintf("%d settings the app needs aren't set: %s", len(names), strings.Join(names, ", "))
	d.File, d.Line = "", 0
	if len(d.Fixes) == 0 {
		d.Advice = []string{"put them in a .env file (NAME=value, one a line), if the app reads one, or in your terminal's environment"}
	}
	return d
}
