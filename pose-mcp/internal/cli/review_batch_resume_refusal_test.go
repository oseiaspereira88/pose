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
	spent := &posemodel.DelegationRefusal{Code: posemodel.DelegationReasonBudgetExhausted, Err: errors.New("resume budget exhausted")}
	if !resumeRefusalReseals(fmt.Errorf("plan: %w", spent)) {
		t.Fatal("N45: a spent continuation budget stops the batch")
	}
	if resumeRefusalReseals(errors.New("the run's transcript is unreadable")) {
		t.Fatal("an unclassified refusal was resealed")
	}
}
