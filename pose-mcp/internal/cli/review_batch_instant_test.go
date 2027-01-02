package cli

import "testing"

// Batch round 24 of pose-review-batch-retries-an-unengaged-run, N1: a run a
// tenth of a second after the batch's creation is later than it, though its
// string sorts first.
func TestRunInstantsCompareAsTimes(t *testing.T) {
	t.Parallel()
	if !instantAfter("2026-12-10T05:00:00.1Z", "2026-12-10T05:00:00Z") {
		t.Fatal("05:00:00.1Z was not after 05:00:00Z")
	}
	if instantAfter("2026-12-10T05:00:00Z", "2026-12-10T05:00:00.1Z") {
		t.Fatal("05:00:00Z was after 05:00:00.1Z")
	}
	if instantAfter("2026-12-10T05:00:00Z", "2026-12-10T05:00:00Z") {
		t.Fatal("an instant was after itself")
	}
}
