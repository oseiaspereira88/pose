package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 24, R7Reset: an interrupted member whose run can no longer
// resume is not sealed again and dispatched before its recorded reset; only
// --now does that.
func TestAnUnresumableMemberWaitsForItsReset(t *testing.T) {
	t.Parallel()
	limit := filepath.Join(t.TempDir(), "limited")
	os.WriteFile(limit, nil, 0o644)
	root := batchInstance(t, limit)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, _ := runBatch(t, root, "run", "--agent", "approver")
	beta := doc.Batch.scope("beta")
	interrupted := beta.Run
	wt := doc.Batch.Worktree
	// Supersede the interrupted run's bundle in the batch worktree.
	raw, _ := os.ReadFile(filepath.Join(wt, "pose-mcp", "beta.go"))
	os.WriteFile(filepath.Join(wt, "pose-mcp", "beta.go"), append(raw, []byte("\n// changed\n")...), 0o644)
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "change", "-m", "POSE-Spec: batchspec")
	runPoseSplit(t, wt, "validate", "--strict", "--json-out", ".pose/results/delivery-validation.json")
	runPoseSplit(t, wt, "index")
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "index", "-m", "POSE-Spec: batchspec")
	if code, out, errOut := runPoseSplit(t, wt, "review", "bundle", "spec:beta", "--seal", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("seal: %s %s", out, errOut)
	}
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "seal", "-m", "POSE-Spec: batchspec")
	if _, perr := posemodel.DispatchPlans(posemodel.Store{Root: wt}).PlanReviewResume(interrupted); perr == nil || !strings.Contains(perr.Error(), "superseded") {
		t.Fatalf("the fixture run can still resume: %v", perr)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	b := doc.Batch.scope("beta")
	if code != 0 || b.State != batchInterrupted || b.Run != interrupted || b.ResetAt == "" {
		t.Fatalf("the member was sealed again before its reset: %d %+v %s", code, b, out)
	}
}

// Batch round 24, N601: a failed prepare whose cleanup could not remove its
// worktree keeps the preparing record, so the next prepare is refused; a
// clean rollback removes the record.
func TestAFailedCleanupKeepsThePreparingRecord(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	d, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	stuck := filepath.Join(t.TempDir(), "not-a-worktree")
	os.MkdirAll(stuck, 0o755)
	os.WriteFile(filepath.Join(stuck, "f"), []byte("x"), 0o644)
	b := &reviewBatch{Schema: reviewBatchSchema, ID: "20261210T000000-aaaaaaaa", State: batchPreparing, Branch: "pose-batch/20261210T000000-aaaaaaaa", Worktree: stuck}
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	if left := rollbackPreparation(root, b); !strings.Contains(left, stuck) {
		t.Fatalf("the left worktree was not reported: %q", left)
	}
	if _, err := os.Stat(batchRecordPath(d, b.ID)); err != nil {
		t.Fatalf("the preparing record was removed although the worktree is left: %v", err)
	}
	b.Worktree = filepath.Join(t.TempDir(), "gone")
	if left := rollbackPreparation(root, b); left != "" {
		t.Fatalf("a clean rollback left %s", left)
	}
	if _, err := os.Stat(batchRecordPath(d, b.ID)); !os.IsNotExist(err) {
		t.Fatalf("a clean rollback kept the record: %v", err)
	}
}
