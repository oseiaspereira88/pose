package pose

import (
	"strings"
	"testing"
)

// Spec pose-inventory-reads-share-one-allowance R2, R4: under a budget that
// holds the inventory once, a second reader of the same operation is served
// from the memo and finds nothing missing; the sum charged never passes the
// limit.
func TestASecondInventoryReaderOfTheOperationIsNotChargedAgain(t *testing.T) {
	s := Store{Root: t.TempDir()}
	attemptLedgerRun(t, s, DelegatedReviewAttempt{}, ReviewRunCompleted, "decision: rejected")
	probe := newReviewInventoryBudget(reviewLedgerReadBudget)
	if _, err := s.reviewRunLedgerFindings("", probe); err != nil {
		t.Fatal(err)
	}
	once := reviewLedgerReadBudget - probe.remaining
	if once <= 0 {
		t.Fatal("fixture: the ledger read charged nothing")
	}
	s.inventory = newReviewInventoryBudget(once)
	for reader := 1; reader <= 2; reader++ {
		findings, err := s.reviewRunLedgerFindings("", nil)
		if err != nil {
			t.Fatal(err)
		}
		if joined := strings.Join(findings, ";"); strings.Contains(joined, "read budget") {
			t.Fatalf("R2: reader %d of the operation was charged again: %s", reader, joined)
		}
	}
	if s.inventory.remaining < 0 {
		t.Fatalf("R4: the operation charged %d bytes past its limit", -s.inventory.remaining)
	}
	// R3: past the budget the reader reports the typed sentinel.
	s.inventory = newReviewInventoryBudget(1)
	findings, _ := s.reviewRunLedgerFindings("", nil)
	if !strings.Contains(strings.Join(findings, ";"), errReviewLedgerBudget.Error()) {
		t.Fatalf("R3: an exhausted budget was not reported with the sentinel: %v", findings)
	}

}
