package cli

import (
	"strings"
	"testing"
)

// Batch round 32, Local6: an edit Git does not report, under
// assume-unchanged, does not carry an approval: every carry holds the
// prepared files to HEAD's bytes.
func TestAHiddenEditDoesNotCarryAnApproval(t *testing.T) {
	root := batchInstance(t, "")
	holdBatchClose(t, "beta")
	writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\ndepends_on: alpha\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "beta waits for alpha", "-m", "POSE-Spec: beta")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("beta was not approved with its close held: %d %s", code, out)
	}
	wt := doc.Batch.Worktree
	verify := func() string {
		_, vout, verr := runPoseSplit(t, wt, "review", "verify", "spec:beta")
		return vout + verr
	}
	writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", "package posemcp\n\n// shared with alpha\n")
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "alpha touches a shared file", "-m", "POSE-Spec: alpha")
	if v := verify(); !strings.Contains(v, "review_verify.approved=true") {
		t.Fatalf("control: the approval did not carry:\n%s", v)
	}
	groupGit(t, wt, "update-index", "--assume-unchanged", "pose-mcp/beta.go")
	writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", "package posemcp\n\n// hidden from status\n")
	if v := verify(); !strings.Contains(v, "review_verify.approved=false") {
		t.Fatalf("Local6: an assume-unchanged edit carried the approval:\n%s", v)
	}
}
