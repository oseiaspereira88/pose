package pose

import (
	"strings"
	"testing"
)

// Batch round 33, N1: a confirmation round makes a medium that is no
// regression a follow-up, so a rule that can confirm needs medium accepted
// even under any, and is not offered any as a remedy.
func TestAConfirmingRuleNeedsMediumAccepted(t *testing.T) {
	rule := &ReviewConvergence{Blocks: ConvergenceBlocksAny, ConfirmationAfterRound: 10}
	why := ReviewConvergenceContradiction(ReviewPolicy{Convergence: rule, AcceptedRiskSeverities: []string{"low"}})
	if !strings.Contains(why, "medium") || strings.Contains(why, "set convergence.blocks to any") {
		t.Fatalf("N1: %q", why)
	}
	if why := ReviewConvergenceContradiction(ReviewPolicy{Convergence: rule, AcceptedRiskSeverities: []string{"low", "medium"}}); why != "" {
		t.Fatalf("a confirming rule with medium accepted: %q", why)
	}
}
