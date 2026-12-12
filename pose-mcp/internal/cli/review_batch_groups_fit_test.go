package cli

import (
	"strings"
	"testing"
)

type fieldLines struct{ lines []string }

func (f *fieldLines) Field(name, value string) { f.lines = append(f.lines, name+"="+value) }

// Spec pose-review-batch-groups-fit-the-workers R2: with more workers than
// groups the largest group is split in two, members in order, until the
// groups reach the workers or no group has more than one member.
func TestGroupsAreSplitToFitTheWorkers(t *testing.T) {
	groups := []reviewBatchGroup{{Name: "big", Members: []string{"a", "b", "c", "d", "e"}}, {Name: "small", Members: []string{"x", "y"}}}
	got := splitGroupsToFit(groups, 4)
	names := []string{}
	for _, g := range got {
		names = append(names, g.Name+":"+strings.Join(g.Members, ","))
	}
	if strings.Join(names, " ") != "big-a-a:a,b big-a-b:c big-b:d,e small:x,y" {
		t.Fatalf("split: %v", names)
	}
	for _, g := range got[:3] {
		if g.Reason != "split to fit 4 workers" {
			t.Fatalf("R3: the part says no reason: %+v", g)
		}
	}
	if got[3].Reason != "" {
		t.Fatalf("an unsplit group got a reason: %+v", got[3])
	}
	// No group is split below one member, and fewer workers split nothing.
	if got := splitGroupsToFit([]reviewBatchGroup{{Name: "p", Members: []string{"a", "b"}}}, 9); len(got) != 2 {
		t.Fatalf("singletons: %+v", got)
	}
	if got := splitGroupsToFit(groups, 2); len(got) != 2 || got[0].Reason != "" {
		t.Fatalf("enough groups were split: %+v", got)
	}
	// The strategy's fixture: groups of 6, 5 and 1 with 8 workers give 8
	// groups, members in their order, none larger than needed.
	six := reviewBatchGroup{Name: "six", Members: []string{"a1", "a2", "a3", "a4", "a5", "a6"}}
	five := reviewBatchGroup{Name: "five", Members: []string{"b1", "b2", "b3", "b4", "b5"}}
	one := reviewBatchGroup{Name: "one", Members: []string{"c1"}}
	fit := splitGroupsToFit([]reviewBatchGroup{six, five, one}, 8)
	order, largest := []string{}, 0
	for _, g := range fit {
		order = append(order, g.Members...)
		largest = max(largest, len(g.Members))
	}
	if len(fit) != 8 || largest > 2 || strings.Join(order, ",") != "a1,a2,a3,a4,a5,a6,b1,b2,b3,b4,b5,c1" {
		t.Fatalf("6+5+1 over 8 workers: %+v", fit)
	}
	// D1: the largest group is split, wherever it is.
	if got := splitGroupsToFit([]reviewBatchGroup{{Name: "s", Members: []string{"x", "y"}}, {Name: "l", Members: []string{"a", "b", "c"}}}, 3); len(got) != 3 || got[0].Name != "s" || got[1].Name != "l-a" {
		t.Fatalf("D1: the largest group was not the one split: %+v", got)
	}
	if name := splitGroupName(strings.Repeat("g", 63), "a"); len(name) > 64 || !strings.HasSuffix(name, "-a") {
		t.Fatalf("a long name: %q", name)
	}
}

// R2 with the setting, D2 and R3: an integer parallelism splits, groups does
// not, and the status shows each part with its reason.
func TestBatchGroupsFitTheResolvedParallelism(t *testing.T) {
	root := newGitRepo(t)
	t.Cleanup(func() { reviewBatchParallel = 0 })
	reviewBatchParallel = 0
	groups := []reviewBatchGroup{{Name: "big", Members: []string{"a", "b", "c"}}}
	if code, out, errOut := runPoseSplit(t, root, "settings", "set", "review.batch_parallel_groups", "3", "--apply"); code != 0 {
		t.Fatalf("settings set: %s %s", out, errOut)
	}
	sealed := map[string]bool{"a": true, "b": true, "c": true}
	fitted := preparedBatchGroups(root, "b1", groups, nil, sealed)
	if len(fitted) != 3 {
		t.Fatalf("an integer parallelism did not split: %+v", fitted)
	}
	var f fieldLines
	renderBatch(&f, &reviewBatch{ID: "b1", State: "open", Groups: fitted})
	if out := strings.Join(f.lines, "\n"); !strings.Contains(out, "review_batch.group.big-a-a=a — split to fit 3 workers") {
		t.Fatalf("R3: the status does not show the split:\n%s", out)
	}
	if code, out, errOut := runPoseSplit(t, root, "settings", "set", "review.batch_parallel_groups", "groups", "--apply"); code != 0 {
		t.Fatalf("settings set: %s %s", out, errOut)
	}
	if fitted := preparedBatchGroups(root, "b1", groups, nil, sealed); len(fitted) != 1 {
		t.Fatalf("D2: groups split the batch: %+v", fitted)
	}
}

// Batch round 28, F2: a group linked through a central spec is split so
// each part stays linked; no part holds members with no link between them.
func TestASplitKeepsEachPartLinked(t *testing.T) {
	star := reviewBatchGroup{Name: "g", Members: []string{"a", "center", "c", "d"}, Edges: [][2]string{{"center", "a"}, {"center", "c"}, {"center", "d"}}}
	out := splitGroupsToFit([]reviewBatchGroup{star}, 2)
	if len(out) != 2 {
		t.Fatalf("the group was not split in two: %+v", out)
	}
	for _, part := range out {
		if !linkedBy(part.Members, part.Edges) {
			t.Fatalf("F2: the part %v holds members with no link between them (edges %v)", part.Members, part.Edges)
		}
		if part.SplitFrom != "g" || len(part.Original) != 4 || len(part.OriginalEdges) != 3 {
			t.Fatalf("F1: the part does not record the group it came from: %+v", part)
		}
	}
	// A group with no recorded links keeps the midpoint split.
	plain := splitGroupsToFit([]reviewBatchGroup{{Name: "p", Members: []string{"a", "b", "c", "d"}}}, 2)
	if len(plain) != 2 || plain[0].Members[0] != "a" || plain[0].Members[1] != "b" {
		t.Fatalf("an unlinked group was not cut at its middle: %+v", plain)
	}
}

// Batch round 28, F1: the groups no member started are fitted to the
// workers the run resolves: a prepare split for four workers is joined back
// for one, and spread again for more; a started part keeps its identity.
func TestARunFitsTheFreshGroupsToItsWorkers(t *testing.T) {
	members := []string{"a", "b", "c", "d"}
	edges := [][2]string{{"a", "b"}, {"b", "c"}, {"c", "d"}}
	batch := func() *reviewBatch {
		b := &reviewBatch{}
		for _, m := range members {
			b.Scopes = append(b.Scopes, reviewBatchScope{Slug: m, State: batchSealed})
		}
		b.Groups = splitGroupsToFit([]reviewBatchGroup{{Name: "g", Members: members, Edges: edges}}, 4)
		for _, g := range b.Groups {
			for _, m := range g.Members {
				b.scope(m).Group = g.Name
			}
		}
		return b
	}
	b := batch()
	if len(b.Groups) != 4 {
		t.Fatalf("fixture: the prepare split gave %d groups", len(b.Groups))
	}
	refitFreshGroups(b, 1, nil)
	if len(b.Groups) != 1 || b.Groups[0].Name != "g" || len(b.Groups[0].Members) != 4 || b.scope("d").Group != "g" {
		t.Fatalf("F1: one worker still dispatches the prepare's split: %+v", b.Groups)
	}
	refitFreshGroups(b, 2, nil)
	if len(b.Groups) != 2 {
		t.Fatalf("F1: two workers were not filled: %+v", b.Groups)
	}
	// A started part is kept; only its fresh siblings could move, and they
	// are not joined to it.
	b = batch()
	started := b.Groups[0]
	b.scope(started.Members[0]).Run = "rrn-0123456789abcdef"
	refitFreshGroups(b, 1, nil)
	found := false
	for _, g := range b.Groups {
		if g.Name == started.Name && len(g.Members) == len(started.Members) {
			found = true
		}
	}
	if !found {
		t.Fatalf("F1: the started group lost its identity: %+v", b.Groups)
	}
}
