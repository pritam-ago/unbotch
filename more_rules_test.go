package main

import (
	"os"
	"strings"
	"testing"
)

// A rule case: real error text, what the diagnosis must say, and its fix.
type ruleCase struct {
	name, lang, out string
	want            string            // in the cause, a check or the advice
	fix             string            // in the first fix; "" means it can only explain; "?" means it depends on this machine
	files           map[string]string // a project to run it in
}

var moreCases = []ruleCase{
	{name: "node openssl", lang: "node", out: "node:internal/crypto/hash:71\n  this[kHandle] = new _Hash(algorithm, xofLen);\n  ^\n\nError: error:0308010C:digital envelope routines::unsupported\n    at new Hash (node:internal/crypto/hash:71:19)\n    at Object.createHash (node:crypto:133:10)\n    at module.exports (/app/node_modules/webpack/lib/util/createHash.js:135:53) {\n  opensslErrorStack: [ 'error:03000086:digital envelope routines::initialization error' ],\n  library: 'digital envelope routines',\n  reason: 'unsupported',\n  code: 'ERR_OSSL_EVP_UNSUPPORTED'\n}\n",
		want: "turned off", fix: "--openssl-legacy-provider"},
}

func TestMoreRules(t *testing.T) {
	for _, c := range moreCases {
		t.Run(c.name, func(t *testing.T) { checkRule(t, c) })
	}
}

func checkRule(t *testing.T, c ruleCase) {
	if c.files != nil {
		wd, _ := os.Getwd()
		os.Chdir(setup(t, c.files))
		defer os.Chdir(wd)
	}
	cmd := map[string][]string{"node": {"npm", "start"}, "python": {"python", "app.py"}, "go": {"go", "run", "."}, "java": {"mvn", "compile"}}[c.lang]
	d := diagnose(&Target{Lang: c.lang, Cmd: cmd}, &Result{exit: 1, out: c.out})
	all := d.Cause + "\n" + strings.Join(d.Checks, "\n") + "\n" + strings.Join(d.Advice, "\n")
	if !strings.Contains(all, c.want) {
		t.Errorf("want %q in:\n%s", c.want, all)
	}
	switch {
	case c.fix == "?":
	case c.fix == "" && len(d.Fixes) > 0:
		t.Errorf("it can only explain, but offers %q", d.Fixes[0].Desc)
	case c.fix != "" && (len(d.Fixes) == 0 || !strings.Contains(d.Fixes[0].Desc, c.fix)):
		t.Errorf("want the fix %q, got %+v", c.fix, d.Fixes)
	}
}
