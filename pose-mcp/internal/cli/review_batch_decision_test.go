package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTriageRetryAfterRejectedCommit(t *testing.T) {
	t.Parallel()
	f := `{"id":"F1","severity":"low","disposition":"follow-up","summary":"name the package","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f, strings.ReplaceAll(f, "F1", "F2"))
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatal(out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || len(doc.Batch.scope("beta").Triage) != 2 {
		t.Fatal(out)
	}
	// Replay a batch saved before structured triage existed.
	legacy, err := loadOpenBatch(root)
	if err != nil {
		t.Fatal(err)
	}
	legacy.scope("beta").Triage = nil
	if err := saveBatch(root, legacy); err != nil {
		t.Fatal(err)
	}
	if _, status, _ := runBatch(t, root, "status"); !strings.Contains(status.NextAction, "batch run") {
		t.Fatal(status.NextAction)
	}
	code, doc, out = runBatch(t, root, "run")
	if code != 0 || len(doc.Batch.scope("beta").Triage) != 2 || !strings.Contains(doc.NextAction, "beta F1") {
		t.Fatal(out)
	}
	hook := filepath.Join(root, ".git/hooks/pre-commit")
	if err := os.MkdirAll(filepath.Dir(hook), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runBatch(t, root, "triage", "beta", "F1", "fix", "--reason", "rejected edit"); code == 0 {
		t.Fatal("accepted rejected decision")
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	code, doc, out = runBatch(t, root, "triage", "beta", "F2", "wait", "--reason", "waiting for migration")
	if code != 0 || !strings.Contains(doc.NextAction, "beta F1") {
		t.Fatal(out)
	}
	s := doc.Batch.scope("beta")
	raw, err := readCommittedTriageRecord(doc.Batch.Worktree, triageRecordRel(doc.Batch.Worktree, "beta", s.Run))
	if err != nil || strings.Contains(string(raw), "rejected edit") {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestCommittedDecisionReadErrors(t *testing.T) {
	t.Parallel()
	s := &reviewBatchScope{Slug: "beta", Run: "rrn-1", Triage: []batchFollowUp{{ID: "F1"}}}
	if err := adoptCommittedTriage(t.TempDir(), "b1", s); err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Fatal(err)
	}
	wt := newGitRepo(t)
	rel := triageRecordRel(wt, s.Slug, s.Run)
	writeCloseoutCLIFile(t, wt, rel, "{")
	groupGit(t, wt, "add", "-f", rel)
	groupGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "malformed")
	if err := adoptCommittedTriage(wt, "b1", s); err == nil || !strings.Contains(err.Error(), "cannot decode") {
		t.Fatal(err)
	}
}
func TestBatchHelpExplainsFix(t *testing.T) {
	t.Parallel()
	for _, sub := range commandHelpCatalog["review"].Subcommands {
		if sub.Name == "batch" && strings.Contains(sub.SummaryEN, "fix sends the scope back for review") && strings.Contains(sub.SummaryPtBR, "fix devolve o escopo para revisão") {
			return
		}
	}
	t.Fatal("missing fix guidance")
}

func TestDecidedDependencyFixPrecedesRetry(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{State: "open", Scopes: []reviewBatchScope{
		{Slug: "alpha", State: batchChangesRequested, Approved: true, Triage: []batchFollowUp{{ID: "F1", Disposition: triageFix, Reason: "wrong size"}}},
		{Slug: "beta", State: batchApproved, Reason: "approved; the close waits for its dependencies: alpha; a later run closes it once they are done"},
	}}
	if got := batchNextAction(b); !strings.Contains(got, "alpha") || !strings.Contains(got, "F1") || strings.Contains(got, "batch run") {
		t.Fatal(got)
	}
}
