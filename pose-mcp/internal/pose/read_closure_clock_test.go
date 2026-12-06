package pose

import (
	"testing"
	"time"
)

// Batch review round 6, F7: an operation keeps the earliest instant after its
// clock at which a claim it judged changes — an expiry or an issue time still
// ahead — and its read closure carries it; past instants and claims outside
// an operation leave nothing.
func TestReadClosureCarriesTheEarliestClockHorizon(t *testing.T) {
	store, _, _ := retentionFixture(t)
	bindCurrentReviewFixture(t, store)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	var closure ReadClosure
	err := store.WithReviewCoordinator(func(shared Store) error {
		return shared.WithReviewScopeOperationView(func(scope Store) error {
			scope.noteClaimHorizon(&ReviewAuthorityClaim{IssuedAt: "2026-12-01T00:00:00Z", ExpiresAt: "2026-12-20T00:00:00Z"}, now)
			scope.noteClaimHorizon(&ReviewAuthorityClaim{IssuedAt: "2026-12-08T00:00:00Z"}, now)
			scope.noteClaimHorizon(&ReviewAuthorityClaim{IssuedAt: "2026-11-01T00:00:00Z", ExpiresAt: "2026-12-05T00:00:00Z"}, now)
			var ok bool
			closure, ok = scope.ReadClosure()
			if !ok {
				t.Fatal("the operation gave no closure")
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC); !closure.ValidUntil.Equal(want) {
		t.Fatalf("valid_until = %v, want %v", closure.ValidUntil, want)
	}
	// Outside an operation nothing is recorded, and nothing fails.
	store.noteClaimHorizon(&ReviewAuthorityClaim{ExpiresAt: "2026-12-20T00:00:00Z"}, now)
}
