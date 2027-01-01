package specs

import (
	"strings"
	"testing"
)

func TestFollowupRoutingGraph(t *testing.T) {
	var idx routeIndex
	item := Followup{RawDisposition: "covered", Target: "a", ResidualIdentity: ResidualIdentity{TrackedID: "spec:origin#cache"}}
	check := func(reason string, candidate bool) {
		t.Helper()
		r := idx.resolve(item)
		if r == nil || r.Candidate != candidate || !strings.Contains(r.Reason, reason) {
			t.Fatalf("want %q: %+v", reason, r)
		}
	}
	check("missing", true)
	idx.add("a", "superseded", "", "")
	check("missing", true)
	idx.add("b", "done", "a", "")
	check("equivalence", true)
	idx.add("c", "draft", "a", "")
	check("conflicting", true)
	idx = routeIndex{}
	idx.add("a", "superseded", "b", "")
	idx.add("b", "superseded", "a", "")
	check("cycle", true)
	idx = routeIndex{}
	prior := ""
	for n := 0; n <= maxFollowupRoute; n++ {
		slug := strings.Repeat("a", n+1)
		idx.add(slug, "superseded", prior, "")
		prior = slug
	}
	check("depth", true)
	if !idx.resolve(item).Incomplete {
		t.Fatal("depth cannot certify coverage")
	}
	idx = routeIndex{}
	idx.add("a", "abandoned", "", "### Decision D1\n- Selected option: abandon")
	check("spec:a#D1", true)
	idx = routeIndex{}
	idx.add("a", "done", "", "### Follow-up evidence\n- addresses: spec:origin#cache TestCache\n")
	check("missing test", true)
	idx.tests = map[string]bool{"TestCache": true}
	check("verify adequacy", false)
	item.TrackedID = "spec:origin#other"
	check("without material evidence", true)
}
