package rules

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestJavaWrapperNotExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the execute bit is a Unix idea")
	}
	for _, name := range []string{"mvnw", "gradlew"} {
		t.Run(name, func(t *testing.T) {
			dir := testkit.Setup(t, map[string]string{name: "#!/bin/sh\n"})
			testkit.InDir(t, dir)
			d := Diagnose(&Target{Lang: "java", Cmd: []string{"./" + name, "test"}},
				&Result{Exit: 126, StartErr: errors.New("permission denied")})
			if !strings.Contains(d.Cause, "isn't executable") {
				t.Fatalf("cause: %s", d.Cause)
			}
			if len(d.Fixes) != 1 || d.Fixes[0].Safe {
				t.Fatalf("the chmod fix must ask first, even with -y: %+v", d.Fixes)
			}
			if !strings.Contains(d.Fixes[0].Keep, "git update-index --chmod=+x "+name) {
				t.Errorf("keep-it advice: %s", d.Fixes[0].Keep)
			}
			if err := d.Fixes[0].Apply(); err != nil {
				t.Fatal(err)
			}
			st, err := os.Stat(filepath.Join(dir, name))
			if err != nil || st.Mode().Perm()&0o111 == 0 {
				t.Errorf("after the fix the wrapper should be executable: %v %v", st, err)
			}
			// An executable wrapper that fails some other way is not this rule's business.
			if d := wrapperRule(&Target{Lang: "java", Cmd: []string{"./" + name}},
				&Result{Exit: 1, Out: "bash: ./" + name + ": Permission denied\n"}); d != nil {
				t.Errorf("executable wrapper: %+v", d)
			}
		})
	}
}

func TestJavaWrapperPermissionDeniedInOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the execute bit is a Unix idea")
	}
	dir := testkit.Setup(t, map[string]string{"gradlew": "#!/bin/sh\n"})
	testkit.InDir(t, dir)
	d := Diagnose(&Target{Lang: "java", Cmd: []string{"sh", "-c", "./gradlew test"}},
		&Result{Exit: 126, Out: "sh: 1: ./gradlew: Permission denied\n"})
	if !strings.Contains(d.Cause, "./gradlew exists but isn't executable") {
		t.Errorf("cause: %s", d.Cause)
	}
}
