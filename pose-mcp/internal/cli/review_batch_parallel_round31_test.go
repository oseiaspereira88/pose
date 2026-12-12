package cli

import "testing"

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
