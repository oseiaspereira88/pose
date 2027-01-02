package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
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
	t.Parallel()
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
	// The merge carries the batch trailer; the regenerated index carries
	// POSE-Index and no spec, so it is no change of the batch's spec (ADR
	// 2026-12-15-an-index-commit-carries-pose-index-not-a-spec).
	log := batchLog(t, root, 2)
	if !strings.HasSuffix(log[1], "|batchspec") || !strings.HasSuffix(log[0], "|") {
		t.Fatalf("the finish commits' trailers: %v", log)
	}
	body, _ := exec.Command("git", "-C", root, "log", "-1", "--format=%B").Output()
	generations, specToo := posemodel.IndexCommitTrailers(string(body))
	if len(generations) != 1 || specToo || !strings.HasPrefix(generations[0], "gen-") {
		t.Fatalf("the regenerated index is not a POSE-Index commit: %q", body)
	}
}

// R2: a conflict in any other file aborts the merge, changes nothing and
// names the file.
func TestAFinishStopsOnAConflictOutsideTheIndexes(t *testing.T) {
	t.Parallel()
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

// Batch round 15, finish F02: uncommitted edits in the origin stop the
// finish before it merges, and stay as they were.
func TestAFinishRefusesADirtyOrigin(t *testing.T) {
	t.Parallel()
	root, wt := conflictingBatch(t, ".pose/indexes/spec-graph.json")
	head := groupGit(t, root, "rev-parse", "HEAD")
	writeCloseoutCLIFile(t, root, ".pose/indexes/roadmaps.json", "{\"edited\":true}\n")
	code, doc, _ := runBatch(t, root, "finish", "--abandon")
	if code == 0 || !strings.Contains(doc.Error, "uncommitted changes") {
		t.Fatalf("a dirty origin did not stop the finish: %d %s", code, doc.Error)
	}
	if now := groupGit(t, root, "rev-parse", "HEAD"); now != head {
		t.Fatal("the refused finish moved the branch")
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".pose/indexes/roadmaps.json"))
	if string(raw) != "{\"edited\":true}\n" {
		t.Fatalf("the origin's edit was replaced: %s", raw)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("the refused finish removed the batch worktree")
	}
}

// Batch round 15, finish F01: a merge already in progress in the origin is
// not concluded under the batch's trailer.
func TestAFinishRefusesAMergeInProgress(t *testing.T) {
	t.Parallel()
	root, _ := conflictingBatch(t, ".pose/indexes/spec-graph.json")
	groupGit(t, root, "checkout", "-qb", "other", "HEAD~1")
	writeCloseoutCLIFile(t, root, ".pose/indexes/spec-graph.json", "{\"side\":\"other\"}\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-qm", "other side", "-m", "POSE-Spec: batchspec")
	groupGit(t, root, "checkout", "-q", "-")
	_ = exec.Command("git", "-C", root, "merge", "--no-edit", "other").Run()
	if _, err := os.Stat(filepath.Join(root, ".git", "MERGE_HEAD")); err != nil {
		t.Skip("the fixture merge did not stop in progress")
	}
	head := groupGit(t, root, "rev-parse", "HEAD")
	code, doc, _ := runBatch(t, root, "finish", "--abandon")
	if code == 0 || !strings.Contains(doc.Error, "a merge is in progress") {
		t.Fatalf("a merge in progress did not stop the finish: %d %s", code, doc.Error)
	}
	if now := groupGit(t, root, "rev-parse", "HEAD"); now != head {
		t.Fatal("the finish concluded the other merge")
	}
}

// Batch round 15, finish F03: a regeneration the batch still owes is done
// on the retry, even when the merge itself is already complete.
func TestAFinishRetryRegeneratesAnOwedIndex(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b, err := loadOpenBatch(root)
	if err != nil || b == nil {
		t.Fatal(b, err)
	}
	// The merge took place; its regeneration stopped before its commit.
	groupGit(t, root, "merge", "-q", "--no-edit", b.Branch)
	b.PendingIndex = true
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	// What a stopped regeneration leaves: a generated file not committed.
	writeCloseoutCLIFile(t, root, ".pose/indexes/spec-graph.json", "{\"stale\":true}\n")
	code, doc, out := runBatch(t, root, "finish", "--abandon")
	if code != 0 || doc.Batch.State != "finished" || doc.Batch.PendingIndex {
		t.Fatalf("the owed regeneration did not complete the finish: %d %s", code, out)
	}
	if left := groupGit(t, root, "status", "--porcelain"); left != "" {
		t.Fatalf("the finish left the owed index uncommitted: %s", left)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".pose/indexes/spec-graph.json"))
	if strings.Contains(string(raw), "stale") {
		t.Fatalf("the index was not regenerated: %s", raw)
	}
}

// Batch round 20, N21: the regeneration is recorded as owed before the
// merge commit exists, so a finish that stops right after the merge still
// regenerates on its retry. A post-merge hook copies the batch record as the
// merge leaves it.
func TestTheOwedIndexIsRecordedBeforeTheMerge(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	seen := filepath.Join(t.TempDir(), "record.json")
	hook := filepath.Join(root, ".git", "hooks", "post-merge")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncat \"$(git rev-parse --git-common-dir)\"/pose-batches/*.json > '" + seen + "'\n"
	if err := os.WriteFile(hook, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
		t.Fatalf("finish: %s", out)
	}
	raw, err := os.ReadFile(seen)
	if err != nil {
		t.Fatalf("the merge did not run the hook: %v", err)
	}
	if !strings.Contains(string(raw), `"pending_index": true`) {
		t.Fatalf("N21: the merge commit existed before the owed regeneration was recorded: %s", raw)
	}
}
