package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each kind of database failure is named; healthy lines that mention the database stay quiet.
func TestDBWhy(t *testing.T) {
	for line, want := range map[string]string{
		testkit.MongooseUndefined: "address is undefined",
		"MongooseServerSelectionError: connect ECONNREFUSED 127.0.0.1:27017": "can't reach",
		"Error: connect ECONNREFUSED 127.0.0.1:5432":                         "can't reach",
		"error: password authentication failed for user \"shop\"":            "refused the login",
		"Error: P1001: Can't reach database server at `localhost:5432`":      "can't reach",
		"Connected to MongoDB with mongoose 8":                               "",
		"GET / 200 21 - 2.231 ms":                                            "",
		"Error: connect ECONNREFUSED 127.0.0.1:8080":                         "",
	} {
		if got := DbWhy(line); want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}
