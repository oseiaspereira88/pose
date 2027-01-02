package cli

import (
	"errors"
	"fmt"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 27, N45: a resume refused because the attempt's continuation
// budget is spent seals the member again instead of stopping the batch.
func TestASpentContinuationBudgetResealsTheMember(t *testing.T) {
	t.Parallel()
	spent := &posemodel.DelegationRefusal{Code: posemodel.DelegationReasonBudgetExhausted, Err: errors.New("resume budget exhausted")}
	if !resumeRefusalReseals(fmt.Errorf("plan: %w", spent)) {
		t.Fatal("N45: a spent continuation budget stops the batch")
	}
	if resumeRefusalReseals(errors.New("the run's transcript is unreadable")) {
		t.Fatal("an unclassified refusal was resealed")
	}
}

// Batch round 28, N52: a pending nudge refused for a spent budget records
// the rejected run as sent back, so the resealed group never recovers it,
// and the bound on fresh sessions applies.
func TestARefusedNudgeChargesAFreshSession(t *testing.T) {
	t.Parallel()
	s := &reviewBatchScope{Slug: "x", Run: "rrn-1", Nudge: true}
	if !s.chargeRefusedNudge("budget") || !s.unengaged("rrn-1") || s.Nudge {
		t.Fatalf("N52: the refused nudge was not charged: %+v", s)
	}
	s = &reviewBatchScope{Slug: "x", Run: "rrn-3", Nudge: true, Unengaged: []string{"rrn-1", "rrn-2"}}
	if s.chargeRefusedNudge("budget") || s.State != batchFailed {
		t.Fatalf("N52: the bound on fresh sessions was not applied: %+v", s)
	}
}
