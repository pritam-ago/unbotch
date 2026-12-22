package main

import (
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
	return nil
}

func nodeVersion() string {
	out, err := quiet(5*time.Second, nil, "node", "--version")
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(out), "v")
}
