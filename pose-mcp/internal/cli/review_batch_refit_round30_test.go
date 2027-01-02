package cli

import (
	"strings"
	"testing"
)

// Batch round 30, G31 and G33: a group an earlier run started keeps its
// identity even when its members show no run yet, and a split names the
// workers the run has, not the room left beside groups under way.
func TestARefitKeepsStartedGroupsAndNamesTheWorkers(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{}
	for _, m := range []string{"a", "b", "c", "d"} {
		b.Scopes = append(b.Scopes, reviewBatchScope{Slug: m, State: batchSealed, Group: "g"})
	}
	b.Groups = []reviewBatchGroup{{Name: "g", Members: []string{"a", "b", "c", "d"}, Edges: [][2]string{{"a", "b"}, {"b", "c"}, {"c", "d"}}}}
	refitFreshGroups(b, 4, map[string]bool{"g": true})
	if len(b.Groups) != 1 || b.Groups[0].Name != "g" {
		t.Fatalf("G31: a group whose run the ledger holds was refitted: %+v", b.Groups)
	}
	// One unfinished started group beside a fresh group of four, four
	// workers: the fresh group is split to three, and says four workers.
	b = &reviewBatch{}
	for _, m := range []string{"a", "b", "c", "d"} {
		b.Scopes = append(b.Scopes, reviewBatchScope{Slug: m, State: batchSealed, Group: "g"})
	}
	b.Scopes = append(b.Scopes, reviewBatchScope{Slug: "s", State: batchSealed, Group: "s", Run: "rrn-0123456789abcdef"})
	b.Groups = []reviewBatchGroup{{Name: "s", Members: []string{"s"}}, {Name: "g", Members: []string{"a", "b", "c", "d"}, Edges: [][2]string{{"a", "b"}, {"b", "c"}, {"c", "d"}}}}
	refitFreshGroups(b, 4, nil)
	if len(b.Groups) != 4 {
		t.Fatalf("fixture: %+v", b.Groups)
	}
	for _, g := range b.Groups[1:] {
		if !strings.Contains(g.Reason, "fit 4 workers") {
			t.Fatalf("G33: the split names %q", g.Reason)
		}
	}
}
