package pose

import (
	"testing"
)

// Batch round 40, relocation-journal seal: a branch cut before the deletion,
// as a review batch branch, merged after it without touching the path, leaves
// the removal standing; the merge differs only from the side that never saw
// the deletion.
func TestAMergeOfABranchCutBeforeTheDeletionLeavesTheRemoval(t *testing.T) {
	root, store, removal := acceptedRemoval(t)
	branch := reviewFixtureGit(t, root, "rev-parse", "--abbrev-ref", "HEAD")
	reviewFixtureGit(t, root, "checkout", "-qb", "batch", removal.Commit+"~1")
	writeReviewFixture(t, root, "notes.txt", "triage\n")
	reviewFixtureGit(t, root, "add", "notes.txt")
	reviewFixtureGit(t, root, "commit", "-qm", "triage")
	reviewFixtureGit(t, root, "checkout", "-q", branch)
	reviewFixtureGit(t, root, "merge", "-q", "--no-ff", "-m", "bring in batch", "batch")
	if why := subjectRefusal(t, store); why != "" {
		t.Fatalf("a merge that keeps the deletion refused the removal: %s", why)
	}
}
