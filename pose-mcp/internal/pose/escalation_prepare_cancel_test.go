package pose

import (
	stdcontext "context"
	"errors"
	"testing"
	"time"
)

// Batch round 28, G45-JournalBoundary: a signal that arrives during the
// escalation's journal lookup and preparation, before CreateExclusive,
// opens nothing.
func TestAnEscalationCancelledDuringPreparationOpensNothing(t *testing.T) {
	f, _ := conclusionFixture(t)
	view := openReviewRequest(t, f, DelegationPurposeReview)
	before, err := ActionHistoryFor(f.store).ListActionRequests()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := stdcontext.WithCancel(stdcontext.Background())
	defer cancel()
	escalationAfterPrepare = cancel
	t.Cleanup(func() { escalationAfterPrepare = nil })
	id, err := DelegationFor(f.store).EscalateDelegatedReviewContext(ctx, view.Request, EscalationBusiness, "Ship now?", "", nil, time.Now())
	if id != "" || !errors.Is(err, stdcontext.Canceled) {
		t.Fatalf("G45-JournalBoundary: the escalation opened %q: %v", id, err)
	}
	after, err := ActionHistoryFor(f.store).ListActionRequests()
	if err != nil || len(after) != len(before) {
		t.Fatalf("G45-JournalBoundary: %d requests before, %d after: %v", len(before), len(after), err)
	}
}
