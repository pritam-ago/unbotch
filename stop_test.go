package main

import (
	"os"
	"testing"
)

func TestCantStop(t *testing.T) {
	for _, o := range []*owner{{pid: 4, name: "System"}, {pid: 812, name: "svchost.exe"}, {pid: 1, name: "launchd"},
		{pid: os.Getpid(), name: "unbotch.test"}, {pid: os.Getppid(), name: "go"}} { // the last one started this test
		if cantStop(o) == "" {
			t.Errorf("%+v may be stopped", o)
		}
	}
	c := startPy(t, "import time\ntime.sleep(30)\n")
	if why := cantStop(&owner{pid: c.Process.Pid, name: "python"}); why != "" {
		t.Errorf("a program this test started: %s", why)
	}
}
