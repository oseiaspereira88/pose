package pose

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Spec pose-dispatch-git-guard-is-scoped: with a Git that would fetch,
// dispatch is refused before any repository is probed or object read (R1,
// R4); with a Git that never fetches it proceeds as before, whatever a
// repository outside the scope holds.
func TestADispatchNeedsAGitThatNeverFetches(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "probe-model")
	saved := gitHonorsNoLazyFetch
	defer func() { gitHonorsNoLazyFetch = saved }()
	gitHonorsNoLazyFetch = func() bool { return false }
	if _, err := DispatchPlans(f.store).PlanReviewDispatch(f.bundle.BundleID, "review", "fixture labelled notes", "fake", "probe"); err == nil || !strings.Contains(err.Error(), "never fetches") {
		t.Fatalf("R4: a dispatch was planned with a Git that would fetch: %v", err)
	}
	gitHonorsNoLazyFetch = func() bool { return true }
	plan, err := DispatchPlans(f.store).PlanReviewDispatch(f.bundle.BundleID, "review", "fixture labelled notes", "fake", "probe")
	if err != nil {
		t.Fatalf("control: %v", err)
	}
	gitHonorsNoLazyFetch = func() bool { return false }
	if _, err := DispatchRuns(f.store).RunReviewDispatchContext(context.Background(), plan, time.Now); err == nil || !strings.Contains(err.Error(), "never fetches") {
		t.Fatalf("R4: a planned dispatch ran after Git stopped honoring no-fetch: %v", err)
	}
}
