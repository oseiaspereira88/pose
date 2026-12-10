package cli

import (
	"strings"
	"testing"
)

// Batch round 22, L409 and L410: finish, with or without the worktree,
// refuses follow-ups that have no decision or that could not be read,
// unless told to abandon them.
func TestFinishHoldsTheTriageGate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		gone   bool
		mutate func(s *reviewBatchScope)
	}{
		{"undecided, worktree gone", true, func(s *reviewBatchScope) { s.Triage = []batchFollowUp{{ID: "F1", Text: "t"}} }},
		{"unread follow-ups", false, func(s *reviewBatchScope) { s.State, s.FollowUpsUnknown = batchFailed, true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := batchInstance(t, "")
			if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
				t.Fatalf("prepare: %s", out)
			}
			b, err := loadOpenBatch(root)
			if err != nil || b == nil {
				t.Fatal(b, err)
			}
			s := b.scope("beta")
			s.State = batchFailed
			tc.mutate(s)
			if err := saveBatch(root, b); err != nil {
				t.Fatal(err)
			}
			if tc.gone {
				groupGit(t, root, "merge", "-q", "--no-edit", b.Branch)
				groupGit(t, root, "worktree", "remove", "--force", b.Worktree)
			}
			code, doc, _ := runBatch(t, root, "finish")
			if code == 0 || !strings.Contains(doc.Error, "have no decision") {
				t.Fatalf("the triage gate did not hold: %d %s", code, doc.Error)
			}
			if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
				t.Fatalf("--abandon did not give them up: %s", out)
			}
		})
	}
}
