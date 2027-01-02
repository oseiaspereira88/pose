package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 21, finish N31: an owed regeneration sets aside generated
// edits only once the batch is merged; before the merge they are the
// origin's own and keep the tree unclean.
func TestAnOwedIndexBeforeTheMergeKeepsTheOriginsEdits(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b, err := loadOpenBatch(root)
	if err != nil || b == nil {
		t.Fatal(b, err)
	}
	b.PendingIndex = true
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, root, ".pose/indexes/spec-graph.json", "{\"mine\":true}\n")
	code, doc, _ := runBatch(t, root, "finish", "--abandon")
	if code == 0 || !strings.Contains(doc.Error, "uncommitted changes") {
		t.Fatalf("N31: an unmerged batch set aside the origin's generated edit: %d %s", code, doc.Error)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".pose/indexes/spec-graph.json"))
	if !strings.Contains(string(raw), "mine") {
		t.Fatal("N31: the origin's edit was replaced")
	}
}

// Batch round 21, finish N32: a batch whose worktree is gone still settles
// the regeneration it owes before deleting its branch.
func TestAGoneWorktreeStillSettlesTheOwedIndex(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b, err := loadOpenBatch(root)
	if err != nil || b == nil {
		t.Fatal(b, err)
	}
	groupGit(t, root, "merge", "-q", "--no-edit", b.Branch)
	b.PendingIndex = true
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "worktree", "remove", "--force", b.Worktree)
	writeCloseoutCLIFile(t, root, ".pose/indexes/spec-graph.json", "{\"stale\":true}\n")
	code, doc, out := runBatch(t, root, "finish")
	if code != 0 || doc.Batch.State != "finished" || doc.Batch.PendingIndex {
		t.Fatalf("N32: the owed regeneration did not settle: %d %s", code, out)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".pose/indexes/spec-graph.json"))
	if strings.Contains(string(raw), "stale") {
		t.Fatalf("N32: the finish deleted the branch without regenerating: %s", raw)
	}
}

// Batch round 23, N501: the gone-worktree recovery regenerates under the
// finish's preflight: uncommitted unrelated inputs stop it first.
func TestAGoneWorktreeRegeneratesOnlyFromACleanOrigin(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b, err := loadOpenBatch(root)
	if err != nil || b == nil {
		t.Fatal(b, err)
	}
	groupGit(t, root, "merge", "-q", "--no-edit", b.Branch)
	b.PendingIndex = true
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "worktree", "remove", "--force", b.Worktree)
	writeCloseoutCLIFile(t, root, ".pose/indexes/spec-graph.json", "{\"stale\":true}\n")
	writeCloseoutCLIFile(t, root, "unrelated-input.md", "uncommitted\n")
	code, doc, _ := runBatch(t, root, "finish")
	if code == 0 || !strings.Contains(doc.Error, "uncommitted changes") {
		t.Fatalf("N501: the recovery regenerated over uncommitted inputs: %d %s", code, doc.Error)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".pose/indexes/spec-graph.json"))
	if !strings.Contains(string(raw), "stale") {
		t.Fatal("N501: the recovery regenerated before its preflight")
	}
}

// Batch round 23, prepares N502: without its worktree and branch, a batch is
// finished only over an origin that holds the prepared head.
func TestAGoneBatchIsNotFinishedOverAnOriginWithoutItsHead(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b, err := loadOpenBatch(root)
	if err != nil || b == nil || b.Head == "" {
		t.Fatal(b, err)
	}
	groupGit(t, root, "worktree", "remove", "--force", b.Worktree)
	groupGit(t, root, "branch", "-D", b.Branch)
	if code, doc, _ := runBatch(t, root, "finish"); code == 0 || !strings.Contains(doc.Error, "does not hold the prepared head") {
		t.Fatalf("N502: a batch was finished over an origin without its history: %d %s", code, doc.Error)
	}
	if code, doc, out := runBatch(t, root, "finish", "--abandon"); code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("N502: an explicit abandon did not give the batch up: %s", out)
	}
}

// Batch round 23, prepares N501: a preparing record whose worktree was never
// created is removed by an explicit abandon.
func TestAPreparationStoppedBeforeItsWorktreeIsAbandoned(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	head := strings.TrimSpace(groupGit(t, root, "rev-parse", "HEAD"))
	b := &reviewBatch{Schema: reviewBatchSchema, ID: "20261210T000000-dead", State: batchPreparing, Branch: "pose-batch/20261210T000000-dead", Worktree: filepath.Join(t.TempDir(), "never-created"), Origin: "main", BaseCommit: head, Trailer: "batchspec"}
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code == 0 {
		t.Fatalf("N501: a new prepare did not recognize the stopped one: %s", out)
	}
	if code, doc, out := runBatch(t, root, "finish", "--abandon"); code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("N501: the stopped preparation was not abandoned: %s", out)
	}
}
