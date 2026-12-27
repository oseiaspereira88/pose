package pose

import (
	"strings"
	"testing"
)

func TestFollowupMetadataCalendar(t *testing.T) {
	for _, date := range []string{"2026-99-99", "2026-02-29", "2028-2-29", "0000-01-01", "2027-04-31", "1900-02-29"} {
		_, _, _, review, _, err := ParseFollowupMeta("triage (owner:@a crit:low review:" + date + ")")
		if review != "" || !strings.Contains(err, "invalid review") {
			t.Fatal(date, review, err)
		}
	}
	for _, fields := range []string{"owner:@a owner:@a crit:low review:2028-02-29", "owner:@a crit:low review:2028-02-29 review:2028-03-01", "owner:@a crit:low review:2028-02-29 x:1", "owner: crit:low", "owner:! crit:high review:2028-02-29", "crit:low review:2028-02-29", "owner:@a"} {
		text, _, _, review, _, err := ParseFollowupMeta("triage (" + fields + ")")
		if text != "triage" || review != "" || err == "" {
			t.Fatal(fields, review, err)
		}
	}
	_, owner, _, review, _, err := ParseFollowupMeta("triage (owner:@a crit:high review:2028-02-29)")
	if err != "" || owner != "@a" || ReviewOverdue(review, review) || !ReviewOverdue(review, "2028-03-01") || ReviewOverdue("", "2028-03-01") {
		t.Fatal(owner, review, err)
	}
}

func TestFollowupRoutingGraph(t *testing.T) {
	var idx routeIndex
	item := SpecFollowup{RawDisposition: "covered", Target: "a", ResidualIdentity: ResidualIdentity{TrackedID: "spec:origin#cache"}}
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
