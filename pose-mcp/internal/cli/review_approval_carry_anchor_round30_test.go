package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Batch round 30, C45: the walk anchor of a carried approval is advisory
// provenance the bundle digest leaves out; moving it in the record past an
// untrailed edit of the scope's file, even committed, does not carry the
// approval. The retained review already refuses an edited record; the
// anchor must also precede the record's first landing, a second layer.
func TestAMovedAnchorDoesNotCarryAnApproval(t *testing.T) {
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
	writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", "package posemcp\n\n// an untrailed edit\n")
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "untrailed edit")
	if v := verify(); !strings.Contains(v, "review_verify.approved=false") {
		t.Fatalf("an untrailed edit of the scope's file carried the approval:\n%s", v)
	}
	headOut, _ := exec.Command("git", "-C", wt, "rev-parse", "HEAD").Output()
	head := strings.TrimSpace(string(headOut))
	moved := 0
	filepath.WalkDir(wt, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(filepath.ToSlash(p), "/review-bundles/") || !strings.HasSuffix(p, ".json") {
			return nil
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		// A byte edit of the two advisory fields only, as an operator
		// editing the record would make.
		edited := headField.ReplaceAll(raw, []byte(`"${1}": "`+head+`"`))
		if string(edited) == string(raw) {
			return nil
		}
		os.WriteFile(p, edited, 0o644)
		moved++
		return nil
	})
	if moved == 0 {
		t.Fatal("no bundle record was found to move")
	}
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "records")
	if v := verify(); !strings.Contains(v, "review_verify.approved=false") {
		t.Fatalf("C45: a record whose anchor moved past an untrailed edit carried the approval:\n%s", v)
	}
}

var headField = regexp.MustCompile(`"(head|checkout_head)":\s*"[0-9a-f]{40,64}"`)

// Batch round 30, C43: a carried run proof still verifies the live checkout
// against HEAD: an executable bit Git does not report under
// core.fileMode=false does not hide behind the carry.
func TestACarriedProofStillReadsTheLiveCheckout(t *testing.T) {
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
		t.Fatalf("the approval is not carried to begin with:\n%s", v)
	}
	groupGit(t, wt, "config", "core.fileMode", "false")
	if err := os.Chmod(filepath.Join(wt, "pose-mcp/beta.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if v := verify(); !strings.Contains(v, "review_verify.approved=false") {
		t.Fatalf("C43: a live executable bit hid behind the carry:\n%s", v)
	}
	// Batch round 31, Live: an edit Git is told not to report
	// (assume-unchanged) does not hide behind the carry either.
	if err := os.Chmod(filepath.Join(wt, "pose-mcp/beta.go"), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := verify(); !strings.Contains(v, "review_verify.approved=true") {
		t.Fatalf("the restored mode did not carry again:\n%s", v)
	}
	groupGit(t, wt, "update-index", "--assume-unchanged", "pose-mcp/beta.go")
	writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", "package posemcp\n\n// shared with alpha, and a hidden edit\n")
	if v := verify(); !strings.Contains(v, "review_verify.approved=false") {
		t.Fatalf("Live: an assume-unchanged edit hid behind the carry:\n%s", v)
	}
}
