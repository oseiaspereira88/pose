package cli

import (
	"encoding/json"
	"fmt"
	"testing"
)

// Batch round 32, Fit52: a complete dependency graph of 80 members split
// into 80 parts records its original graph once and reads back whole.
func TestASplitFamilyIsRecordedOnce(t *testing.T) {
	t.Parallel()
	members := []string{}
	for i := 0; i < 80; i++ {
		members = append(members, fmt.Sprintf("spec-slug-%06d", i))
	}
	edges := [][2]string{}
	for i := range members {
		for j := i + 1; j < len(members); j++ {
			edges = append(edges, [2]string{members[i], members[j]})
		}
	}
	b := &reviewBatch{Schema: reviewBatchSchema, ID: "x", State: "open"}
	for i, m := range members {
		b.Groups = append(b.Groups, reviewBatchGroup{Name: fmt.Sprintf("g-%d", i), Members: []string{m}, SplitFrom: "g", Original: members, OriginalEdges: edges})
	}
	raw, err := batchRecordBytes(b)
	if err != nil {
		t.Fatalf("Fit52: the record is refused: %v", err)
	}
	var back reviewBatch
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	back.restoreSplitFamilies()
	for _, g := range back.Groups {
		if len(g.Original) != 80 || len(g.OriginalEdges) != len(edges) {
			t.Fatalf("Fit52: part %s reads back %d members and %d edges", g.Name, len(g.Original), len(g.OriginalEdges))
		}
	}
	if len(b.Groups[0].Original) != 80 {
		t.Fatal("recording the batch changed its groups in memory")
	}
}

// Batch round 32, Fit51: a group whose preflight failed, its members not
// started with no run and no limit, is fitted again to more workers; one
// waiting for a limit keeps its identity.
func TestANeverStartedGroupIsFittedAgain(t *testing.T) {
	t.Parallel()
	members := []string{"a", "b", "c", "d"}
	edges := [][2]string{{"a", "b"}, {"b", "c"}, {"c", "d"}}
	batch := func(limited bool) *reviewBatch {
		b := &reviewBatch{Groups: []reviewBatchGroup{{Name: "g", Members: members, Edges: edges}}}
		for _, m := range members {
			b.Scopes = append(b.Scopes, reviewBatchScope{Slug: m, State: batchNotStarted, Group: "g", UsageLimited: limited})
		}
		return b
	}
	b := batch(false)
	refitFreshGroups(b, 4, nil)
	if len(b.Groups) != 4 {
		t.Fatalf("Fit51: a never-started quartet was not fitted to four workers: %+v", b.Groups)
	}
	b = batch(true)
	refitFreshGroups(b, 4, nil)
	if len(b.Groups) != 1 {
		t.Fatalf("Fit51: a group waiting for a limit was refitted: %+v", b.Groups)
	}
}
