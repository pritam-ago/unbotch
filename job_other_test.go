//go:build !windows

package main

import (
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"testing"
	"time"
)

// Parts start at the same moment: worker and web, once api is ready. Each one's pipe must be
// kept open. One whose write end is lost is closed by the garbage collector, and its child
// unbotch, seeing the pipe close, stops its program as if unbotch up had ended: the part exits 1
// with no output. That is how TestProveCleanStart once failed in CI.
func TestWatchParentKeepsEveryPipe(t *testing.T) {
	for round := 0; round < 20; round++ {
		before := len(parentPipes)
		const n = 50
		reads := make([]*os.File, n)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				c := exec.Command("true")
				<-start
				watchParent(c)
				if len(c.ExtraFiles) == 1 {
					reads[i] = c.ExtraFiles[0]
				}
			}(i)
		}
		close(start)
		wg.Wait()
		for i := 0; i < 3; i++ {
			runtime.GC()
			time.Sleep(20 * time.Millisecond)
		}
		closed := 0
		for _, r := range reads {
			if r == nil {
				t.Fatal("watchParent made no pipe")
			}
			r.SetReadDeadline(time.Now().Add(5 * time.Millisecond))
			if _, err := r.Read(make([]byte, 1)); err == io.EOF {
				closed++
			}
			r.Close()
		}
		kept := len(parentPipes) - before
		for _, w := range parentPipes[before:] {
			w.Close()
		}
		parentPipes = parentPipes[:before]
		if closed > 0 || kept != n {
			t.Fatalf("round %d: %d of %d parts started together lost their pipe to unbotch up (%d write ends kept)", round, closed, n, kept)
		}
	}
}
