package cli

import (
	"strings"
	"testing"
)

// Spec pose-review-batch-seals-only-closable-specs R1: a spec whose
// requirement trace is incomplete is not sealed for review, and the batch
// says what to declare.
func TestABatchDoesNotSealASpecWithoutItsTrace(t *testing.T) {
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "beta without its trace", "-m", "POSE-Spec: beta")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	beta := doc.Batch.scope("beta")
	if code != 0 || beta == nil || beta.State != batchFailed || beta.Bundle != "" || !strings.Contains(beta.Reason, "requirement trace incomplete") {
		t.Fatalf("R1: a spec without its trace was sealed or not explained: %d %+v\n%s", code, beta, out)
	}
}
