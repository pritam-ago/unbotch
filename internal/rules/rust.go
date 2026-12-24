package rules

import (
	"github.com/pritam-ago/unbotch/internal/checks"
)

func rustRules(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find(`panicked at ([^\s:]+):(\d+):\d+:\n(.+)`, r.Out); m != nil {
		return &checks.Diagnosis{Cause: "panic: " + m[3], File: m[1], Line: checks.Atoi(m[2])}
	}
	if m := checks.Find(`(?m)^error(?:\[(E\d+)\])?: (.+)$`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "it doesn't compile: " + m[2]}
		if m[1] != "" {
			d.Advise("for the full explanation: rustc --explain %s", m[1])
		}
		return d
	}
	return nil
}
