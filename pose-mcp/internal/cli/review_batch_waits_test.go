package cli

import (
	"strings"
	"testing"
)

// Batch round 24, N601: a wait with a blank reason is no decision, as
// adoption reads it; a fix is never one that lets the approval close.
func TestOnlyAReasonedWaitLetsAnApprovalClose(t *testing.T) {
	t.Parallel()
	raw := []byte(`{"schema":"` + reviewTriageSchema + `","scope":"spec:s","run":"rrn-1","follow_ups":[` +
		`{"id":"F1","disposition":"wait","reason":"small"},{"id":"F2","disposition":"wait","reason":"  "},{"id":"F3","disposition":"fix","reason":"now"}]}`)
	got := recordedWaits(raw, "spec:s", "rrn-1")
	if !got["F1"] || got["F2"] || got["F3"] || len(got) != 1 {
		t.Fatalf("decided waits: %v", got)
	}
	if len(recordedWaits(raw, "spec:s", "rrn-2")) != 0 {
		t.Fatal("a record of another run was read")
	}
}

// Batch round 24, N602: a close to retry does not hide the triage another
// scope still owes.
func TestTheCloseRetryKeepsTheTriageGuidance(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{State: "open", Scopes: []reviewBatchScope{
		{Slug: "alpha", State: batchApproved},
		{Slug: "beta", State: batchChangesRequested, Triage: []batchFollowUp{{ID: "F1"}}},
	}}
	action := batchNextAction(b)
	if !strings.Contains(action, "closes the approved alpha") || !strings.Contains(action, "beta F1") {
		t.Fatalf("next action: %s", action)
	}
}
