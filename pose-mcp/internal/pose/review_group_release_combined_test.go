//go:build linux

package pose

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Batch round 27, G44Release: the fallback to a new session, the marker's
// cleared continuation and the release after a hard stop, together. A member
// planned to continue the group's session falls back to a new one; its
// dispatch is then stopped hard and released: the released run keeps its
// group and claims no continuation it never made.
func TestAReleasedFallbackClaimsNoContinuation(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "probe-model")
	s := f.store
	plan, err := DispatchPlans(s).PlanReviewDispatch(f.bundle.BundleID, "review", "fixture labelled notes", "fake", "probe")
	if err != nil {
		t.Fatal(err)
	}
	const from = "rrn-0123456789abcdef"
	plan.thread = &ReviewThread{Round: 2, Mode: ReviewThreadContinued, From: from}
	plan.session = "sess-of-the-group"
	a := DelegatedReviewAttempt{SchemaVersion: 1, BundleID: f.bundle.BundleID, BundleDigest: plan.Bundle.BundleDigest, Scope: plan.Brief.Scope, Adapter: "fake", Ordinal: 2,
		ReservedAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano), Nonce: strings.Repeat("0", 32)}
	a.AttemptID = attemptIdentity(a)
	rel, _ := filepath.Rel(s.Root, reviewAttemptPath(s.Root, a))
	if err := publishLedgerJSON(s.Root, filepath.ToSlash(rel), a); err != nil {
		t.Fatal(err)
	}
	run := ReviewRun{AttemptID: a.AttemptID, Scope: a.Scope, BundleID: a.BundleID, Adapter: "fake", Purpose: DelegationPurposeReview, Group: "g-release",
		StartedAt: a.ReservedAt, Round: 2, Thread: plan.thread}
	stop, _, err := markDelegationActive(s.Root, run, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if err := startFreshAfterLostSession(s.Root, FilesOrNative(s.FS), ReviewSettingsFor(s.Root, s.FS).LoadReviewersPolicyFor, &plan, &run, "the session was lost", "in the moved checkout"); err != nil {
		t.Fatal(err)
	}
	// The hard stop: the dispatch ends and leaves its marker behind.
	stop(true)
	if run.Thread == nil || run.Thread.Mode != ReviewThreadNew {
		t.Fatalf("the fallback did not start a new session: %+v", run.Thread)
	}
	writeDeadMarker(t, s, a.AttemptID)
	released, err := AttemptRecovery(s).ReleaseAbandonedAttempt(a.AttemptID, time.Now(), false)
	if err != nil {
		t.Fatal(err)
	}
	if released.Group != "g-release" {
		t.Fatalf("G44Release: the released fallback lost its group: %+v", released)
	}
	if released.Thread != nil && released.Thread.Mode == ReviewThreadContinued {
		t.Fatalf("G44Release: the released fallback claims the continuation it never made: %+v", released.Thread)
	}
}
