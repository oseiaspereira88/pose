package cli

import "testing"

// Batch round 33, Fit63: fresh parts whose family is missing, or names a
// member the batch has no scope for, are fitted again as they are, never
// joined into an empty group or one with an unknown member.
func TestAnUnknownFamilyIsNotJoinedBack(t *testing.T) {
	t.Parallel()
	for name, original := range map[string][]string{
		"missing family": nil,
		"unknown member": {"a", "b", "ghost"},
	} {
		b := &reviewBatch{Groups: []reviewBatchGroup{
			{Name: "g-1", Members: []string{"a"}, SplitFrom: "g", Original: original},
			{Name: "g-2", Members: []string{"b"}, SplitFrom: "g", Original: original},
		}}
		for _, m := range []string{"a", "b"} {
			b.Scopes = append(b.Scopes, reviewBatchScope{Slug: m, State: batchSealed, Group: "g-" + map[string]string{"a": "1", "b": "2"}[m]})
		}
		_, pending := freshRefitPlan(b, nil)
		for _, g := range pending {
			if len(g.Members) == 0 {
				t.Fatalf("Fit63 %s: an empty group was joined back: %+v", name, pending)
			}
			for _, m := range g.Members {
				if b.scope(m) == nil {
					t.Fatalf("Fit63 %s: a group with no scope for %s: %+v", name, m, pending)
				}
			}
		}
		if len(pending) != 2 {
			t.Fatalf("Fit63 %s: the parts were not kept as they are: %+v", name, pending)
		}
	}
	// A known family still joins back.
	b := &reviewBatch{Groups: []reviewBatchGroup{
		{Name: "g-1", Members: []string{"a"}, SplitFrom: "g", Original: []string{"a", "b"}},
		{Name: "g-2", Members: []string{"b"}, SplitFrom: "g", Original: []string{"a", "b"}},
	}, Scopes: []reviewBatchScope{{Slug: "a", State: batchSealed, Group: "g-1"}, {Slug: "b", State: batchSealed, Group: "g-2"}}}
	if _, pending := freshRefitPlan(b, nil); len(pending) != 1 || len(pending[0].Members) != 2 {
		t.Fatalf("a known fresh family is not joined back: %+v", pending)
	}
}
