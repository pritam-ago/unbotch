package main

import (
	"reflect"
	"strings"
	"testing"
)

func samplePlan() *Plan {
	return &Plan{Name: "Shop", Parts: []*Part{
		{Name: "server", Folder: "server", Install: "npm install", Test: "npm test", Run: "npm run dev", Port: 5000,
			Needs: []string{"mongodb"}, Env: []string{"NODE_ENV=development"}},
		{Name: "client", Folder: "client", Install: "npm install", Build: "npm run build", Run: "npm run dev", Port: 5173, After: []string{"server"}},
	}, Rules: []PlanRule{{Match: "ECONNREFUSED 127.0.0.1:27017", Say: "start MongoDB first"}, {Match: "Cannot find module", Run: "npm install"}}}
}

func TestRunMDRoundTrip(t *testing.T) {
	p := samplePlan()
	text := p.RunMD()
	for _, w := range []string{"# Shop\n", "## server\n- folder: server\n- install: npm install\n", "- port: 5000\n", "- needs: mongodb\n",
		"- env: NODE_ENV=development\n", "## client\n", "- after: server\n", "## when it fails\n",
		"- \"ECONNREFUSED 127.0.0.1:27017\" -> say: start MongoDB first\n", "- \"Cannot find module\" -> run: npm install\n"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q in:\n%s", w, text)
		}
	}
	back, errs := parseRunMD(text)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if !reflect.DeepEqual(stripWhy(back), stripWhy(p)) {
		t.Errorf("read back differently:\n%+v\nwant\n%+v", back, p)
	}
}

func TestRunMDErrors(t *testing.T) {
	text := "# Shop\nSome words for people, ignored.\n\n## server\n- folder: server\n- intsall: npm install\n- port: fivethousand\n" +
		"- run: npm start\n\n## when it fails\n- ECONNREFUSED -> say: start it\n- \"x\" -> shout: hi\n"
	p, errs := parseRunMD(text)
	want := []string{"line 6: unknown key \"intsall\". Did you mean install?", "line 7: port must be a number", "line 11:", "line 12:"}
	if len(errs) != len(want) {
		t.Fatalf("got %d errors: %v", len(errs), errs)
	}
	for i, w := range want {
		if !strings.HasPrefix(errs[i].Error(), w) {
			t.Errorf("error %d: got %q, want it to start with %q", i, errs[i], w)
		}
	}
	if p == nil || len(p.Parts) != 1 || p.Parts[0].Run != "npm start" {
		t.Errorf("the good lines should still be read: %+v", p)
	}
}

// stripWhy drops where guesses came from: RUN.md doesn't keep that.
func stripWhy(p *Plan) *Plan {
	c := *p
	c.Text, c.Libraries = "", nil
	c.Parts = nil
	for _, x := range p.Parts {
		y := *x
		y.Why = nil
		c.Parts = append(c.Parts, &y)
	}
	return &c
}

// One-time setup steps and several ports, and RUN.md files written before either existed.
func TestRunMDSetupAndPorts(t *testing.T) {
	p := &Plan{Name: "Shop", Parts: []*Part{{Name: "app", Folder: ".", Install: "npm install",
		Setup: []string{"npx prisma migrate deploy", "npm run seed"}, Run: "npm run dev", Port: 5000, MorePorts: []int{3000}}}}
	text := p.RunMD()
	for _, w := range []string{"- setup: npx prisma migrate deploy\n- setup: npm run seed\n", "- port: 5000, 3000\n"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q in:\n%s", w, text)
		}
	}
	back, errs := parseRunMD(text)
	if len(errs) > 0 || !reflect.DeepEqual(stripWhy(back), stripWhy(p)) {
		t.Errorf("read back differently (%v):\n%s", errs, back.RunMD())
	}
	old := "# Shop\n\n## server\n- folder: server\n- run: npm start\n- port: 5000\n"
	if pl, errs := parseRunMD(old); len(errs) > 0 || pl.Parts[0].Port != 5000 || len(pl.Parts[0].MorePorts) != 0 || pl.RunMD() != old {
		t.Errorf("an old RUN.md: %v\n%s", errs, pl.RunMD())
	}
	if _, errs := parseRunMD("# x\n## a\n- port: 5000, web\n"); len(errs) != 1 || !strings.Contains(errs[0].Error(), "line 3: port") {
		t.Errorf("a bad port in a list: %v", errs)
	}
	if e := p.Explain(); !strings.Contains(e, "setup    npx prisma migrate deploy") || !strings.Contains(e, "one-time steps: unbotch asks before running them") {
		t.Errorf("plan should show setup steps and say they're asked about:\n%s", e)
	}
}
