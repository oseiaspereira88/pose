package cli

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Spec pose-review-batch-seals-only-closable-specs R1: a spec whose
// requirement trace is incomplete is not sealed for review, and the batch
// says what to declare.
func TestABatchDoesNotSealASpecWithoutItsTrace(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "beta without its trace", "-m", "POSE-Spec: beta")
	// alpha, the companion, has its own change set, so it can be sealed.
	writeCloseoutCLIFile(t, root, "pose-mcp/alpha_test.go", "package posemcp\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "alpha change", "-m", "POSE-Spec: alpha")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	beta := doc.Batch.scope("beta")
	if code != 0 || beta == nil || beta.State != batchFailed || beta.Bundle != "" || !strings.Contains(beta.Reason, "requirement trace incomplete") {
		t.Fatalf("R1: a spec without its trace was sealed or not explained: %d %+v\n%s", code, beta, out)
	}
	// Batch round 27, N2: the reason names the gate's own blocker and the repair
	// (round 28, TraceReprepare: finish this batch, the next one seals it),
	// the scope is in no group, and its companion is sealed.
	if !strings.Contains(beta.Reason, "no `### Requirement trace` subsection") || !strings.Contains(beta.Reason, "pose review batch finish") {
		t.Fatalf("N2: the reason misses the requirement or the repair: %s", beta.Reason)
	}
	for _, g := range doc.Batch.Groups {
		for _, m := range g.Members {
			if m == "beta" || m == "spec:beta" {
				t.Fatalf("N2: the unsealed scope is in group %s", g.Name)
			}
		}
	}
	sealed := false
	for _, s := range doc.Batch.Scopes {
		if s.Slug != "beta" && s.Bundle != "" {
			sealed = true
		}
	}
	if !sealed {
		t.Fatalf("N2: no eligible companion was sealed: %+v", doc.Batch.Scopes)
	}
}

// Batch round 27, N1: the blockers in a reason are escaped, cut and capped.
func TestTraceBlockersAreBounded(t *testing.T) {
	t.Parallel()
	many := []string{"R1\x1b[31m red", strings.Repeat("x", 500)}
	for i := 0; i < 20; i++ {
		many = append(many, "R")
	}
	got := boundTraceBlockers(many)
	if strings.ContainsRune(got, 0x1b) || strings.Contains(got, strings.Repeat("x", 201)) || !strings.Contains(got, "and 12 more") {
		t.Fatalf("N1: %q", got)
	} // Batch round 28, TraceUTF8: a cut never splits a rune.
	if got := boundTraceBlockers([]string{"x" + strings.Repeat("é", 300)}); !utf8.ValidString(got) {
		t.Fatalf("TraceUTF8: the cut split a rune: %q", got[len(got)-8:])
	}
}
