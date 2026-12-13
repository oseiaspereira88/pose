package cli

import (
	"os"
	"testing"
)

// Batch round 28, GroupsRunCoverage: the command-level run resolves
// `groups` with the batch's own group count at its production call site,
// and --parallel lowers it for that run.
func TestABatchRunWithGroupsDispatchesEveryGroup(t *testing.T) {
	for _, tc := range []struct {
		name     string
		parallel string
	}{{"groups", ""}, {"lowered", "1"}} {
		t.Run(tc.name, func(t *testing.T) {
			// The children are pose processes, never this test binary.
			exe := poseBinary(t)
			batchChildExecutable = func() (string, error) { return exe, nil }
			t.Cleanup(func() { batchChildExecutable = os.Executable })
			// The run's --parallel lives in a package variable for the
			// process: it is reset after each subtest, so a later run in
			// this binary never inherits a lowered cap (batch round 34,
			// N801Isolation).
			t.Cleanup(func() { reviewBatchParallel = 0 })
			root := batchInstance(t, "")
			if code, out, errOut := runPoseSplit(t, root, "settings", "set", "review.batch_parallel_groups", "groups", "--apply"); code != 0 {
				t.Fatalf("settings set: %s %s", out, errOut)
			}
			// One member per group gives the fixture's two specs a group each.
			if code, out, errOut := runPoseSplit(t, root, "settings", "set", "review.batch_group_max_members", "1", "--apply"); code != 0 {
				t.Fatalf("settings set: %s %s", out, errOut)
			}
			groupGit(t, root, "add", "-A")
			groupGit(t, root, "commit", "-q", "-m", "parallelism follows the groups", "-m", "POSE-Spec: batchspec")
			// alpha gets a change set of its own, so both specs are sealed.
			writeCloseoutCLIFile(t, root, "pose-mcp/alpha_more.go", "package posemcp\n")
			groupGit(t, root, "add", "pose-mcp/alpha_more.go")
			groupGit(t, root, "commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha")
			if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
				t.Fatalf("prepare: %s", out)
			}
			args := []string{"run", "--agent", "approver"}
			if tc.parallel != "" {
				args = append(args, "--parallel", tc.parallel)
			}
			_, doc, out := runBatch(t, root, args...)
			groups := len(doc.Batch.Groups)
			if groups < 2 {
				t.Fatalf("the fixture has %d group(s); it needs two: %+v", groups, doc.Batch.Scopes)
			}
			want := groups
			if tc.parallel != "" {
				want = 1 // --parallel lowers the groups ceiling for this run
			}
			if doc.Batch.Parallel != want {
				t.Fatalf("GroupsRunCoverage: the run recorded parallelism %d with %d groups (want %d): %s", doc.Batch.Parallel, groups, want, out[max(0, len(out)-800):])
			}
		})
	}
}
