package cli

import (
	"strings"
	"testing"
)

// Spec pose-operator-scripts-become-verbs R4: an approved spec whose
// dependencies are not done is not closed, and the batch says what it
// waits for, without running the close.
func TestAnApprovalWhoseDependenciesAreOpenIsNotClosed(t *testing.T) {
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\ndepends_on: alpha\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "beta waits for alpha", "-m", "POSE-Spec: beta")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	beta := doc.Batch.scope("beta")
	if code != 0 || beta == nil || beta.State != batchApproved {
		t.Fatalf("beta was not approved: %d %s", code, out)
	}
	if !strings.Contains(beta.Reason, "waits for its dependencies: alpha (in-progress)") {
		t.Fatalf("R4: the close was not held by its open dependency: %q", beta.Reason)
	}
	if _, err := closingMarkerPath(doc.Batch.Worktree, "beta"); err == nil {
		if out, _ := batchGit(doc.Batch.Worktree, "log", "--format=%s"); strings.Contains(out, "close beta") {
			t.Fatal("R4: the close ran over an open dependency")
		}
	}
	// It cannot close in this batch, so it does not hold the finish.
	if code, doc, out := runBatch(t, root, "finish"); code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("R4: an approval waiting for its dependencies held the finish: %d %s", code, out)
	}
}
