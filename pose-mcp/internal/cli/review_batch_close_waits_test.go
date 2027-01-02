package cli

import (
	"testing"
)

// Spec pose-approval-outlives-other-specs-changes R3, which replaces spec
// pose-operator-scripts-become-verbs R4: an approved spec whose
// dependencies are not done closes ahead of them.
func TestAnApprovedSpecClosesAheadOfItsDependencies(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\ndepends_on: alpha\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "beta waits for alpha", "-m", "POSE-Spec: beta")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	beta := doc.Batch.scope("beta")
	if code != 0 || beta == nil || beta.State != batchClosed {
		t.Fatalf("R3: the approved spec did not close ahead of its in-progress dependency: %d %s", code, out)
	}
	// The dependency it closed ahead of is still in progress.
	if alpha := doc.Batch.scope("alpha"); alpha == nil || alpha.State == batchClosed {
		t.Fatalf("R3: the dependency was closed with it: %+v", alpha)
	}
}
