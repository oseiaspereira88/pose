package cli

import (
	"testing"
)

// Batch round 35, operator Recover8: a scope's decision committed by a
// triage whose batch record was not saved is adopted by the next triage of
// another scope, and its approval is settled there too, never left
// changes-requested for run to skip.
func TestARecoveredApprovalIsSettled(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f1)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 {
		t.Fatalf("run: %s", out)
	}
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("beta was not held for triage: %s", out)
	}
	// A second approved scope with a follow-up: alpha, as the record
	// holds it.
	other := "alpha"
	loaded, err := loadOpenBatch(root)
	if err != nil || loaded == nil || loaded.scope(other) == nil {
		t.Fatalf("fixture: %v", err)
	}
	a := loaded.scope(other)
	a.State, a.Approved, a.Run, a.Triage = batchApproved, true, "rrn-alpha", []batchFollowUp{{ID: "F1"}}
	if err := saveBatch(root, loaded); err != nil {
		t.Fatal(err)
	}
	if code, doc, out = runBatch(t, root, "triage", "beta", "F1", "fix", "--reason", "fixed in the fixture"); code != 0 || doc.Batch.scope("beta").State != batchChangesRequested {
		t.Fatalf("the fix did not send beta back: %d %s", code, out)
	}
	// An earlier triage changed beta's fix to wait and committed its
	// record, then failed before the batch record was saved.
	b := doc.Batch
	s := b.scope("beta")
	s.Triage[0].Disposition, s.Triage[0].Reason = triageWait, "the rename is its own change"
	rel, err := writeTriageRecord(b.Worktree, &b, s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := commitPaths(b.Worktree, []string{rel}, "chore(pose): record the triage of spec:beta follow-up F1", b.Trailer); err != nil {
		t.Fatal(err)
	}
	code, doc, out = runBatch(t, root, "triage", other, "F1", "wait", "--reason", "a second module waits for the package layout")
	if code != 0 {
		t.Fatalf("triage of %s: %s", other, out)
	}
	if got := doc.Batch.scope("beta").State; got == batchChangesRequested {
		t.Fatalf("Recover8: the recovered approval of beta was left changes-requested: %s", out)
	}
}
