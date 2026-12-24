package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// unbotch up's check lists what a part needs, says where the app and compose disagree, and
// which service isn't answering on the port the app really uses.
func TestUpCheckNeeds(t *testing.T) {
	mongo, s3 := testkit.FreePort(t), testkit.FreePort(t)
	root := testkit.Gumbo(t, map[string]string{
		"server/.env": "PORT=3000\nMONGODB_URI=mongodb://u:p@127.0.0.1:" + itoa(mongo) + "/x\nS3_ENDPOINT=http://127.0.0.1:" + itoa(s3) + "\n",
	})
	holder := testkit.ListenOn(t, s3) // MinIO answers; MongoDB doesn't
	defer holder.Close()
	p := &upPart{Part: &Part{Name: "server", Folder: "server", Run: "node server.js", Port: testkit.FreePort(t), Needs: []string{"mongodb"}},
		kind: "node", dir: filepath.Join(root, "server"), root: root}
	withInput(t, "")
	var why string
	out := testkit.CaptureStderr(t, func() { why = checkPart(p, []*upPart{p}, map[int]string{}) })
	for _, w := range []string{"needs", "MongoDB on port " + itoa(mongo), "docker-compose.yml:15", "MONGO_PORT=" + itoa(mongo),
		"MongoDB isn't answering on port " + itoa(mongo), "server/.env:2 MONGODB_URI"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q:\n%s", w, out)
		}
	}
	if strings.Contains(out, "isn't answering on port "+itoa(s3)) || strings.Contains(out, "u:p") {
		t.Errorf("MinIO answers; no login details:\n%s", out)
	}
	if why != "" {
		t.Errorf("warnings don't stop the part: %q", why)
	}
}
