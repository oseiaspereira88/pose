package pose

import (
	"slices"
	"testing"
)

// Batch round 30, C41 and C42: the carry walk covers both sides of a rename
// in either bundle, and an empty side is not a pathspec.
func TestTheCarryWalkCoversBothSidesOfARename(t *testing.T) {
	approved := ReviewBundle{Payload: ReviewBundlePayload{Subject: ReviewBundleSubject{Entries: []ReviewBundleSubjectEntry{{Action: "renamed", OldPath: "a/src.go", NewPath: "a/dst.go"}}}}}
	prepared := ReviewBundle{Payload: ReviewBundlePayload{Subject: ReviewBundleSubject{
		Entries:     []ReviewBundleSubjectEntry{{Action: "modified", Path: "a/other.go"}},
		Attribution: []ReviewBundlePathAttribution{{Path: "a/dst.go"}},
	}}}
	got := carryWalkPaths(approved, prepared)
	for _, want := range []string{"a/src.go", "a/dst.go", "a/other.go"} {
		if !slices.Contains(got, want) {
			t.Fatalf("C41: the walk misses %s: %v", want, got)
		}
	}
	if slices.Contains(got, "") || len(got) != 3 {
		t.Fatalf("C42: the walk holds an empty or repeated path: %q", got)
	}
}

// Batch round 30, C47: an approval with reservations the sealed gates allow
// is carried as the attestation gate admits it; without the gate it is not.
func TestACarriedDecisionIsTheGatesApproval(t *testing.T) {
	allowed := ReviewBundle{Payload: ReviewBundlePayload{Gates: &ReviewBundleGates{AllowApprovedWithReservations: true}}}
	if !carryableDecision(allowed, ReviewAttestation{Decision: "approved-with-reservations"}) || !carryableDecision(ReviewBundle{}, ReviewAttestation{Decision: "approved"}) {
		t.Fatal("C47: a gate-permitted approval is not carried")
	}
	if carryableDecision(ReviewBundle{}, ReviewAttestation{Decision: "approved-with-reservations"}) || carryableDecision(allowed, ReviewAttestation{Decision: "changes-requested"}) {
		t.Fatal("C47: a decision the gate refuses is carried")
	}
}
