package pose

import (
	"os"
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
	err := WithReviewCoordinator(store, func(shared ProjectRead) error {
		return WithReviewScopeOperationView(shared, func(scope ProjectRead) error {
			noteClaimHorizon(FilesOrNative(scope.FS), &ReviewAuthorityClaim{IssuedAt: "2026-12-01T00:00:00Z", ExpiresAt: "2026-12-20T00:00:00Z"}, now)
			noteClaimHorizon(FilesOrNative(scope.FS), &ReviewAuthorityClaim{IssuedAt: "2026-12-08T00:00:00Z"}, now)
			noteClaimHorizon(FilesOrNative(scope.FS), &ReviewAuthorityClaim{IssuedAt: "2026-11-01T00:00:00Z", ExpiresAt: "2026-12-05T00:00:00Z"}, now)
			var ok bool
			closure, ok = ReadClosures(scope).ReadClosure()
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
	noteClaimHorizon(FilesOrNative(store.FS), &ReviewAuthorityClaim{ExpiresAt: "2026-12-20T00:00:00Z"}, now)
}

// Batch round 14, N22: a claim that changes exactly at the operation clock
// bounds the verdict at that instant.
func TestAClaimEndingAtTheClockBoundsTheVerdict(t *testing.T) {
	store, _, _ := retentionFixture(t)
	bindCurrentReviewFixture(t, store)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	var closure ReadClosure
	err := WithReviewCoordinator(store, func(shared ProjectRead) error {
		return WithReviewScopeOperationView(shared, func(scope ProjectRead) error {
			noteClaimHorizon(FilesOrNative(scope.FS), &ReviewAuthorityClaim{ExpiresAt: now.Format(time.RFC3339Nano)}, now)
			closure, _ = ReadClosures(scope).ReadClosure()
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !closure.ValidUntil.Equal(now) {
		t.Fatalf("valid_until = %v, want %v", closure.ValidUntil, now)
	}
}

// Batch round 14, N5: the stat digest tells a setuid, setgid or sticky
// change apart.
func TestTheStatDigestKeepsTheSpecialBits(t *testing.T) {
	dir := t.TempDir()
	p := dir + "/f"
	if err := os.WriteFile(p, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	before := readClosureInfoDigest(info, nil)
	if err := os.Chmod(p, 0o755|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	info, err = os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSetgid == 0 {
		t.Skip("this file system does not keep setgid on a regular file")
	}
	if readClosureInfoDigest(info, nil) == before {
		t.Fatal("a setgid change left the stat digest unchanged")
	}
}

// Batch round 19, N1001: the closure carries the latest clock the operation
// judged at, the pinned review clock included, so a verdict is not recorded
// with an earlier one.
func TestReadClosureCarriesTheLatestJudgedClock(t *testing.T) {
	store, _, _ := retentionFixture(t)
	bindCurrentReviewFixture(t, store)
	ahead := time.Now().UTC().Add(time.Hour)
	var closure ReadClosure
	err := WithReviewCoordinator(store, func(shared ProjectRead) error {
		return WithReviewScopeOperationView(shared, func(scope ProjectRead) error {
			reviewOperation(atReviewTime(scope, ahead), proofWalk{})
			noteClaimHorizon(FilesOrNative(scope.FS), &ReviewAuthorityClaim{ExpiresAt: "2099-01-01T00:00:00Z"}, ahead.Add(-time.Minute))
			closure, _ = ReadClosures(scope).ReadClosure()
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !closure.JudgedAt.Equal(ahead) {
		t.Fatalf("judged_at = %v, want the pinned review clock %v", closure.JudgedAt, ahead)
	}
}
