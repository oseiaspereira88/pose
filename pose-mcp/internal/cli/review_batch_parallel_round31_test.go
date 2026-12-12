package cli

import (
	"errors"
	"io"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 31, Fit41: with the ceiling following the groups, repeating
// --parallel 2 on a batch of three groups with two done is accepted, and
// the dispatch is limited to the one group left.
func TestARepeatedParallelIsCheckedAgainstTheBatchsGroups(t *testing.T) {
	root := newGitRepo(t)
	t.Cleanup(func() { reviewBatchParallel = 0 })
	if code, out, errOut := runPoseSplit(t, root, "settings", "set", "review.batch_parallel_groups", "groups", "--apply"); code != 0 {
		t.Fatalf("settings set: %s %s", out, errOut)
	}
	b := &reviewBatch{Groups: []reviewBatchGroup{{Name: "a", Done: true}, {Name: "b", Done: true}, {Name: "c"}}}
	reviewBatchParallel = 2
	n, _, err := batchRunParallelism(root, b)
	if err != nil {
		t.Fatalf("Fit41: --parallel 2 on three groups was refused: %v", err)
	}
	if n != 1 {
		t.Fatalf("Fit41: %d workers for one group left", n)
	}
	reviewBatchParallel = 4
	if _, _, err := batchRunParallelism(root, b); err == nil {
		t.Fatal("Fit41: --parallel 4 above three groups was accepted")
	}
}

// Batch round 31, Fit43: a ledger the run cannot read before the refit stops
// the run there, even when a later read would succeed.
func TestAnUnreadLedgerStopsTheRunBeforeTheRefit(t *testing.T) {
	old := batchLedgerRead
	t.Cleanup(func() { batchLedgerRead = old })
	transient := errors.New("transient ledger failure")
	reads := 0
	batchLedgerRead = func(string) ([]posemodel.ReviewRun, error) {
		reads++
		if reads == 1 {
			return nil, transient
		}
		return nil, nil
	}
	root := newGitRepo(t)
	b := &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open", Worktree: root, Groups: []reviewBatchGroup{{Name: "g", Members: []string{"a"}}}, Scopes: []reviewBatchScope{{Slug: "a", State: batchSealed, Group: "g"}}}
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	if _, err := runReviewBatch(root, "agent", "", false, io.Discard); !errors.Is(err, transient) || reads != 1 {
		t.Fatalf("Fit43: the run went on after an unread ledger: %v (%d reads)", err, reads)
	}
}

// Batch round 31, Stop3: a fatal first seal stops the preparation after one
// call; no later scope is sealed.
func TestAFatalSealStopsTheOtherSeals(t *testing.T) {
	old := batchSeal
	t.Cleanup(func() { batchSeal = old })
	calls := 0
	batchSeal = func(_ posemodel.Store, ref, _ string) (int, string, string) {
		calls++
		return 1, "", "the bundle names no implementation execution"
	}
	got := runBatchSeals(posemodel.Store{}, "lead", []batchSealJob{{ref: "spec:a"}, {ref: "spec:b"}, {ref: "spec:c"}})
	if calls != 1 || len(got) != 1 {
		t.Fatalf("Stop3: %d seals after a fatal first one (%d results)", calls, len(got))
	}
}
