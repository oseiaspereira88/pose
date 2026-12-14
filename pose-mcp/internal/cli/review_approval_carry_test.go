package cli

import (
	"strings"
	"testing"
)

// Spec pose-review-approval-carries-over-other-scopes-changes R1, R2: an
// approval of a spec in progress stands when another spec's commit changes a
// file the approved spec also changed; a commit of the spec itself sends it
// back to review.
func TestAnApprovalCarriesOverAnotherSpecsChange(t *testing.T) {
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
	if v := verify(); !strings.Contains(v, "review_verify.approved=true") || !strings.Contains(v, "carried") {
		t.Fatalf("R1: another spec's change in a shared file dropped the approval:\n%s", v)
	}
	writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", "package posemcp\n\n// beta changes itself\n")
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "beta changes", "-m", "POSE-Spec: beta")
	if v := verify(); !strings.Contains(v, "review_verify.approved=false") {
		t.Fatalf("R2: the spec's own change kept the approval:\n%s", v)
	}
}

// Batch round 27, RC-01 and RC-02: a commit of the scope itself sends it
// back to review whatever path it touched, and a carried approval still
// needs the policy the run read.
func TestACarriedApprovalStillNeedsItsHistoryAndPolicy(t *testing.T) {
	setup := func(t *testing.T) (string, func() string) {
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
		writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", "package posemcp\n\n// shared with alpha\n")
		groupGit(t, wt, "add", "-A")
		groupGit(t, wt, "commit", "-q", "-m", "alpha touches a shared file", "-m", "POSE-Spec: alpha")
		verify := func() string {
			_, vout, verr := runPoseSplit(t, wt, "review", "verify", "spec:beta")
			return vout + verr
		}
		if v := verify(); !strings.Contains(v, "review_verify.approved=true") {
			t.Fatalf("control: the approval did not carry:\n%s", v)
		}
		return wt, verify
	}
	t.Run("a commit of the scope outside its attributed paths", func(t *testing.T) {
		wt, verify := setup(t)
		writeCloseoutCLIFile(t, wt, "pose-mcp/beta_extra.go", "package posemcp\n")
		groupGit(t, wt, "add", "-A")
		groupGit(t, wt, "commit", "-q", "-m", "beta adds a file", "-m", "POSE-Spec: beta")
		if v := verify(); !strings.Contains(v, "review_verify.approved=false") {
			t.Fatalf("RC-01: a commit of the scope on a path its attribution does not hold kept the approval:\n%s", v)
		}
	})
	t.Run("a changed policy", func(t *testing.T) {
		wt, verify := setup(t)
		writeCloseoutCLIFile(t, wt, ".pose/policy/extra-note.json", "{}\n")
		groupGit(t, wt, "add", "-A")
		groupGit(t, wt, "commit", "-q", "-m", "policy note", "-m", "POSE-Spec: alpha")
		if v := verify(); !strings.Contains(v, "review_verify.approved=false") {
			t.Fatalf("RC-02: a carried approval stood under a policy its run did not read:\n%s", v)
		}
	})
}

// Batch round 28, Carry2Trailer: a trailer that names no existing spec is
// no attribution to another spec; the approval goes back to review.
func TestACarriedApprovalNeedsAnExistingOtherSpec(t *testing.T) {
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
	writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", "package posemcp\n\n// unattributed\n")
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "a change under a made-up trailer", "-m", "POSE-Spec: no-such-spec")
	_, vout, verr := runPoseSplit(t, wt, "review", "verify", "spec:beta")
	if v := vout + verr; !strings.Contains(v, "review_verify.approved=false") {
		t.Fatalf("Carry2Trailer: a trailer naming no spec carried the approval:\n%s", v)
	}
}

// holdBatchClose keeps the approval of slug open in a batch: its close is
// held as a close that cannot run in this batch.
func holdBatchClose(t *testing.T, slug string) {
	t.Helper()
	batchCloseHeld = func(s string) string {
		if s == slug {
			return "the close is held by the test"
		}
		return ""
	}
	t.Cleanup(func() { batchCloseHeld = nil })
}
