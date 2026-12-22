//go:build !windows

package main

import (
	"os"
	"os/exec"
)

// Elsewhere, each child unbotch watches a pipe from unbotch up: when unbotch up ends, however
// it ends, the pipe closes and the child stops its program's whole tree.

var parentPipes []*os.File // the write ends, kept open for the life of the process

func stopWithMe() error { return nil }

// watchParent gives c the read end of a pipe as fd 3. It returns what to call once c started.
func watchParent(c *exec.Cmd) func() {
	r, w, err := os.Pipe()
	if err != nil {
		return func() {}
	}
	parentPipes = append(parentPipes, w)
	c.ExtraFiles = []*os.File{r}
	c.Env = append(c.Env, "UNBOTCH_PARENT_FD=3")
	setParentDeath(c)
	return func() { r.Close() }
}
