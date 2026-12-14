package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, Batch: a carried approval walks from the batch-head
// checkout the run reviewed, so an untrailed edit reverted before the batch
// was prepared does not block drift another scope makes later.
func TestACarryWalksFromTheReviewedBatchHead(t *testing.T) {
	root := batchInstance(t, "")
	holdBatchClose(t, "beta")
	writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\ndepends_on: alpha\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "beta waits for alpha", "-m", "POSE-Spec: beta")
	raw, err := os.ReadFile(filepath.Join(root, "pose-mcp", "beta.go"))
	if err != nil {
		t.Fatal(err)
	}
	original := string(raw)
	writeCloseoutCLIFile(t, root, "pose-mcp/beta.go", original+"// an untrailed edit\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "untrailed edit")
	writeCloseoutCLIFile(t, root, "pose-mcp/beta.go", original)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "untrailed revert")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("beta was not approved with its close held: %d %s", code, out)
	}
	wt := doc.Batch.Worktree
	writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", original+"// shared with alpha\n")
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "alpha touches a shared file", "-m", "POSE-Spec: alpha")
	_, vout, verr := runPoseSplit(t, wt, "review", "verify", "spec:beta")
	if v := vout + verr; !strings.Contains(v, "review_verify.approved=true") || !strings.Contains(v, "carried") {
		t.Fatalf("Batch: drift after the reviewed batch head did not carry:\n%s", v)
	}
}
