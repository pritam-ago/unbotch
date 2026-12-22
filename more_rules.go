package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// More rules, grouped by what they explain. Each was written from real error text,
// which its case in more_rules_test.go repeats.

// ---- Node ----

func nodeMore(t *Target, r *Result) *Diagnosis {
	if strings.Contains(r.out, "ERR_OSSL_EVP_UNSUPPORTED") || strings.Contains(r.out, "0308010C:digital envelope routines") {
		d := &Diagnosis{Cause: "an old webpack (often inside react-scripts 4) uses a hash that Node 17 and newer turned off"}
		if v := nodeVersion(); v != "" {
			d.check("this is Node %s", v)
		}
		opts := strings.TrimSpace(os.Getenv("NODE_OPTIONS") + " --openssl-legacy-provider")
		d.Fixes = []Fix{{Desc: "run with NODE_OPTIONS=--openssl-legacy-provider", Safe: true,
			Keep:  "upgrade to react-scripts 5 or webpack 5, which don't need it",
			Apply: func() error { t.setEnv("NODE_OPTIONS", opts); return nil }}}
		return d
	}
	if strings.Contains(r.out, "ERESOLVE") {
		d := &Diagnosis{Cause: "npm found a version clash between packages"}
		found, peer := find(`Found: (\S+)`, r.out), find(`peer (\S+@"[^"]*"|\S+) from (\S+)`, r.out)
		if found != nil && peer != nil {
			d.Cause = fmt.Sprintf("npm found a version clash: %s wants %s, but the project has %s", peer[2], peer[1], found[1])
		}
		d.advise("the lasting fix: upgrade the package that wants the older version, if a newer one supports yours")
		d.Fixes = []Fix{{Desc: "install anyway with npm install --legacy-peer-deps (the clash may still break at runtime)",
			Apply: func() error { return loud("npm", "install", "--legacy-peer-deps") }}}
		return d
	}
	return nil
}

func nodeVersion() string {
	out, err := quiet(5*time.Second, nil, "node", "--version")
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(out), "v")
}
