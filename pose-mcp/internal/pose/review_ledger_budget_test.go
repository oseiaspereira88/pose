package pose

import "testing"

// Spec pose-review-ledger-read-budget-scales: the ledger is read under a
// bound well above what eleven batch rounds produced (R1), and a refusal
// that judged nothing — the run's record could not be read — is concluded
// again, while one that judged the run stays final (R2).
func TestReviewLedgerBudgetAndRetryableRefusals(t *testing.T) {
	if reviewLedgerReadBudget < 256<<20 {
		t.Fatalf("the ledger read budget is %d bytes", reviewLedgerReadBudget)
	}
	unread := ReviewConclusion{State: ReviewConclusionRefused, Reasons: []string{"the run's record cannot be read: run provenance history is incomplete"}}
	if !reviewConclusionRefusalIsRetryable(unread) {
		t.Fatal("a refusal for an unreadable record was final")
	}
	judged := ReviewConclusion{State: ReviewConclusionRefused, Reasons: []string{"the draft approves with an open finding"}}
	mixed := ReviewConclusion{State: ReviewConclusionRefused, Reasons: []string{"the run's record cannot be read: x", "the draft approves with an open finding"}}
	recorded := ReviewConclusion{State: ReviewConclusionRecorded, Reasons: []string{"the run's record cannot be read: x"}}
	for name, c := range map[string]ReviewConclusion{"judged": judged, "mixed": mixed, "recorded": recorded} {
		if reviewConclusionRefusalIsRetryable(c) {
			t.Errorf("a %s conclusion was retried", name)
		}
	}
}
