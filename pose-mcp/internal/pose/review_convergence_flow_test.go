package pose

import (
	"strings"
	"testing"
)

// Spec pose-review-convergence-rule-in-the-flow R1: a rule that makes a
// finding a follow-up needs its severity accepted as risk.
func TestAConvergenceRuleNeedsItsFollowUpsAccepted(t *testing.T) {
	rule := &ReviewConvergence{Blocks: ConvergenceBlocksHighOrContract}
	if why := ReviewConvergenceContradiction(ReviewPolicy{Convergence: rule, AcceptedRiskSeverities: []string{"low"}}); !strings.Contains(why, "medium") {
		t.Fatalf("R1: low-only risk under high-or-contract was not named: %q", why)
	}
	if why := ReviewConvergenceContradiction(ReviewPolicy{Convergence: rule, AcceptedRiskSeverities: []string{"low", "medium"}}); why != "" {
		t.Fatalf("R1: an agreeing policy was refused: %s", why)
	}
	if why := ReviewConvergenceContradiction(ReviewPolicy{Convergence: &ReviewConvergence{Blocks: ConvergenceBlocksAny}, AcceptedRiskSeverities: []string{"low"}}); why != "" {
		t.Fatalf("R1: blocks=any declares no follow-up severity: %s", why)
	}
	if why := ReviewConvergenceContradiction(ReviewPolicy{AcceptedRiskSeverities: []string{"low"}}); why != "" {
		t.Fatalf("R1: a policy without the rule was refused: %s", why)
	}
}

// R2: the brief asks, for each follow-up, the change and whether it is
// small and within the scope, in ordinary and confirmation rounds.
func TestTheConvergenceNoteAsksForTheMeritOfEachFollowUp(t *testing.T) {
	for _, round := range []int{1, 12} {
		note, err := ReviewConvergenceNote(&ReviewConvergence{ConfirmationAfterRound: 10}, round)
		if err != nil || !strings.Contains(note, "small and within this scope") || !strings.Contains(note, "on its merit") {
			t.Fatalf("R2: round %d: %v %s", round, err, note)
		}
	}
}

// Batch round 32, Flow4: a medium blocker cites the requirement or contract
// with the concrete scenario that breaks it.
func TestTheRuleAsksForTheBreakingScenario(t *testing.T) {
	note, err := ReviewConvergenceNote(&ReviewConvergence{Blocks: ConvergenceBlocksHighOrContract}, 1)
	if err != nil || !strings.Contains(note, "with the concrete scenario that breaks it") {
		t.Fatalf("Flow4: %v %s", err, note)
	}
}
