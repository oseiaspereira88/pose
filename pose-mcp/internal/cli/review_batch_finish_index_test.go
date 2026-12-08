package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// conflictingBatch prepares a batch and commits a different version of path
// on each side, so the finish's merge conflicts in it.
func conflictingBatch(t *testing.T, path string) (string, string) {
	t.Helper()
	root := batchInstance(t, "")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	if code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	wt := doc.Batch.Worktree
	for i, dir := range []string{wt, root} {
		writeCloseoutCLIFile(t, dir, path, []string{`{"side":"batch"}`, `{"side":"origin"}`}[i]+"\n")
		groupGit(t, dir, "add", "-A")
		groupGit(t, dir, "commit", "-qm", "edit "+path, "-m", "POSE-Spec: batchspec")
	}
	return root, wt
}

// Spec pose-review-batch-finish-regenerates-indexes R1/R3: a conflict only
// in generated indexes is settled by regenerating them, and the finish
// completes.
func TestAFinishRegeneratesConflictingIndexes(t *testing.T) {
	root, wt := conflictingBatch(t, ".pose/indexes/spec-graph.json")
	code, doc, out := runBatch(t, root, "finish", "--abandon")
	if code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("an index-only conflict stopped the finish: %d %s", code, out)
	}
	if left := groupGit(t, root, "status", "--porcelain"); left != "" {
		t.Fatalf("the finish left changes: %s", left)
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "MERGE_HEAD")); err == nil {
		t.Fatal("the merge was left in progress")
	}
	if _, err := os.Stat(wt); err == nil {
		t.Fatal("the batch worktree was kept")
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".pose/indexes/spec-graph.json"))
	if strings.Contains(string(raw), `"side"`) {
		t.Fatalf("the conflicted index was taken from a side, not regenerated: %s", raw)
	}
	for _, line := range batchLog(t, root, 2) {
		if !strings.HasSuffix(line, "|batchspec") {
			t.Fatalf("a finish commit lacks the batch trailer: %v", batchLog(t, root, 2))
		}
	}
}

// R2: a conflict in any other file aborts the merge, changes nothing and
// names the file.
func TestAFinishStopsOnAConflictOutsideTheIndexes(t *testing.T) {
	root, wt := conflictingBatch(t, ".pose/indexes/validation-matrix.json")
	head := groupGit(t, root, "rev-parse", "HEAD")
	code, doc, _ := runBatch(t, root, "finish", "--abandon")
	if code == 0 || !strings.Contains(doc.Error, "validation-matrix.json") {
		t.Fatalf("a conflict outside the indexes did not stop the finish: %d %s", code, doc.Error)
	}
	if now := groupGit(t, root, "rev-parse", "HEAD"); now != head {
		t.Fatal("the stopped finish moved the branch")
	}
	if left := groupGit(t, root, "status", "--porcelain"); left != "" {
		t.Fatalf("the stopped finish left changes: %s", left)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("the stopped finish removed the batch worktree")
	}
}
