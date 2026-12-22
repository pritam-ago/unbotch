package main

import (
	"strings"
	"testing"
)

// partOf finds a part by name, or fails the test.
func partOf(t *testing.T, pl *Plan, name string) *Part {
	t.Helper()
	for _, p := range pl.Parts {
		if p.Name == name {
			return p
		}
	}
	var names []string
	for _, p := range pl.Parts {
		names = append(names, p.Name)
	}
	t.Fatalf("no part %q, only %v\n%s", name, names, pl.RunMD())
	return nil
}

func wantPart(t *testing.T, p *Part, want Part) {
	t.Helper()
	got := p.fields()
	for _, w := range want.fields() {
		ok := false
		for _, g := range got {
			ok = ok || g == w
		}
		if !ok {
			t.Errorf("%s: want %s: %s, got %v", p.Name, w[0], w[1], got)
		}
	}
	for _, f := range got { // every guess says where it came from
		if f[0] != "folder" && p.Why[f[0]] == "" {
			t.Errorf("%s: no reason given for %s", p.Name, f[0])
		}
	}
}

var mern = map[string]string{
	"README.md": "# Shop\n",
	"server/package.json": `{"name":"server","scripts":{"start":"node index.js","dev":"nodemon index.js","test":"jest"},
		"dependencies":{"express":"^4.18.2","mongoose":"^8.0.0"},"devDependencies":{"nodemon":"^3.0.0"}}`,
	"server/package-lock.json": "{}",
	"server/index.js":          "const express = require('express');\nconst app = express();\nconst PORT = process.env.PORT || 5000;\napp.listen(PORT);\n",
	"server/.env.example":      "MONGO_URI=mongodb://localhost:27017/shop\nPORT=5000\n",
	"client/package.json": `{"name":"client","scripts":{"dev":"vite","build":"vite build","test":"echo \"Error: no test specified\" && exit 1"},
		"dependencies":{"react":"^18.2.0","react-dom":"^18.2.0"},"devDependencies":{"vite":"^5.0.0"}}`,
	"client/package-lock.json":           "{}",
	"client/vite.config.js":              "export default { server: { proxy: { '/api': 'http://localhost:5000' } } }\n",
	"client/node_modules/x/package.json": `{"scripts":{"start":"node x"}}`,
}

func TestScanMERN(t *testing.T) {
	pl := scanProject(setup(t, mern))
	if len(pl.Parts) != 2 {
		t.Fatalf("want server and client:\n%s", pl.RunMD())
	}
	wantPart(t, partOf(t, pl, "server"), Part{Folder: "server", Install: "npm install", Test: "npm test", Run: "npm run dev", Port: 5000, Needs: []string{"mongodb"}})
	c := partOf(t, pl, "client")
	wantPart(t, c, Part{Folder: "client", Install: "npm install", Build: "npm run build", Run: "npm run dev", Port: 5173, After: []string{"server"}})
	if c.Test != "" {
		t.Errorf("npm's placeholder test script isn't a test: %q", c.Test)
	}
}

func TestScanNext(t *testing.T) {
	pl := scanProject(setup(t, map[string]string{
		"package.json":   `{"name":"blog","scripts":{"dev":"next dev","build":"next build","start":"next start","lint":"next lint"},"dependencies":{"next":"14.0.0","react":"18.2.0"}}`,
		"pnpm-lock.yaml": "",
		"app/page.tsx":   "export default function Page() { return null }\n",
	}))
	if len(pl.Parts) != 1 || pl.Name != "blog" {
		t.Fatalf("want one part:\n%s", pl.RunMD())
	}
	wantPart(t, pl.Parts[0], Part{Folder: ".", Install: "pnpm install", Build: "pnpm run build", Run: "pnpm run dev", Port: 3000})
	if len(pl.Parts[0].After) > 0 {
		t.Errorf("nothing to wait for: %v", pl.Parts[0].After)
	}
}

func TestScanEmpty(t *testing.T) {
	pl := scanProject(t.TempDir())
	if len(pl.Parts) != 0 || len(pl.Libraries) != 0 || !strings.Contains(pl.Text, "nothing") {
		t.Errorf("%+v", pl)
	}
}
