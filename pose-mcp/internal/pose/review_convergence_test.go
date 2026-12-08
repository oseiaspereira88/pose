package pose

import (
	"strings"
	"testing"
)

// Spec pose-review-convergence-is-policy R1–R3.
func TestTheConvergenceRuleIsBriefedAndAdvised(t *testing.T) {
	if note, _ := ReviewConvergenceNote(nil, 3); note != "" {
		t.Fatal("R2: a policy without the rule briefed one")
	}
	c := &ReviewConvergence{ConfirmationAfterRound: 10}
	note, err := ReviewConvergenceNote(c, 3)
	if err != nil || !strings.Contains(note, "breaks a stated requirement") || strings.Contains(note, "confirmation round") {
		t.Fatalf("R1/R2: round 3 under the default rule: %v %s", err, note)
	}
	note, _ = ReviewConvergenceNote(c, 11)
	if !strings.Contains(note, "This is a confirmation round (round 11; the policy confirms from round 10 on)") {
		t.Fatalf("R2: round 11 is not briefed as a confirmation round: %s", note)
	}
	if _, err := ReviewConvergenceNote(&ReviewConvergence{Blocks: "some"}, 1); err == nil {
		t.Fatal("R1: an unknown blocks value was accepted")
	}
	draft := &ReviewDraft{Findings: []ReviewDraftFinding{
		{ID: "L1", Severity: "low", Disposition: "blocker", Summary: "naming"},
		{ID: "M1", Severity: "medium", Disposition: "blocker", Summary: "R2 is not met when the file is empty"},
		{ID: "M2", Severity: "medium", Disposition: "blocker", Summary: "could be faster"},
		{ID: "M3", Severity: "medium", Disposition: "blocker", Summary: "regression of the latest fix: R2 fails again"},
		{ID: "H1", Severity: "high", Disposition: "blocker", Summary: "data loss"},
		{ID: "F1", Severity: "medium", Disposition: "follow-up", Summary: "later"},
	}}
	got := strings.Join(ReviewConvergenceAdvisories(c, 3, draft), "\n")
	for _, want := range []string{"L1 is a low blocker", "M2 is a medium blocker that cites no requirement"} {
		if !strings.Contains(got, want) {
			t.Fatalf("R3: round 3 advice misses %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"M1", "M3", "H1", "F1"} {
		if strings.Contains(got, not+" ") {
			t.Fatalf("R3: round 3 advised on %s:\n%s", not, got)
		}
	}
	got = strings.Join(ReviewConvergenceAdvisories(c, 11, draft), "\n")
	if !strings.Contains(got, "M1 is a medium blocker in a confirmation round") || strings.Contains(got, "M3 ") || strings.Contains(got, "H1 ") {
		t.Fatalf("R3: confirmation-round advice:\n%s", got)
	}
	// Batch round 14: the ordinary brief names the threshold (F3); the
	// confirmation rule replaces the ordinary one, in the brief and in the
	// advice, whatever blocks says (F4); a negative threshold is refused (F8).
	if note, _ := ReviewConvergenceNote(c, 3); !strings.Contains(note, "From round 10 on, a review only confirms (this is round 3)") {
		t.Fatalf("F3: the ordinary brief does not name the threshold: %s", note)
	}
	if note, _ := ReviewConvergenceNote(c, 11); strings.Contains(note, "breaks a stated requirement") {
		t.Fatalf("F4: the confirmation brief still states the ordinary rule: %s", note)
	}
	high := &ReviewConvergence{Blocks: ConvergenceBlocksHigh, ConfirmationAfterRound: 10}
	if got := strings.Join(ReviewConvergenceAdvisories(high, 11, draft), "\n"); strings.Contains(got, "M3 ") || !strings.Contains(got, "M1 is a medium blocker in a confirmation round") {
		t.Fatalf("F4: a declared medium regression was advised against under the high-only rule:\n%s", got)
	}
	if _, err := ReviewConvergenceNote(&ReviewConvergence{ConfirmationAfterRound: -1}, 1); err == nil {
		t.Fatal("F8: a negative confirmation_after_round was accepted")
	}
}
