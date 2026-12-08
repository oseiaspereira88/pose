package pose

import "testing"

// Batch round 14 of pose-review-continuation-keeps-its-purpose
// (legacy-purpose-lost-at-publication): a continuation of a legacy run, which
// recorded no purpose, records the plan's normalized purpose instead of an
// empty one; a recorded purpose is kept.
func TestAContinuationRecordsAPurpose(t *testing.T) {
	if got := continuationPurpose("", DelegationPurposeReview); got != DelegationPurposeReview {
		t.Fatalf("a legacy continuation records %q", got)
	}
	if got := continuationPurpose("task", DelegationPurposeReview); got != "task" {
		t.Fatalf("a recorded purpose was replaced: %q", got)
	}
}
