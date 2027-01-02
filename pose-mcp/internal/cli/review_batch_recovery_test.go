package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCloseRecoverySurvivesRetry(t *testing.T) {
	t.Parallel()
	wt := commitFixtureRepo(t)
	s := reviewBatchScope{Slug: "alpha", State: batchApproved}
	for _, name := range []string{"one", "two"} {
		writeCloseoutCLIFile(t, wt, name, name)
		if _, err := stashCloseOutputs(wt, &s, []string{name}); err != nil {
			t.Fatal(err)
		}
		s.Reason = "a later retry"
	}
	b := &reviewBatch{State: "open", Scopes: []reviewBatchScope{s}}
	raw, err := batchRecordBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	var saved reviewBatch
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	ids := saved.Scopes[0].RecoveryStashes
	if len(ids) != 2 || ids[0] == ids[1] || groupGit(t, wt, "show", ids[0]+"^3:one") != "one" {
		t.Fatalf("lost recovery %v", ids)
	}
}
func TestCloseRecoveryUsesOwnStash(t *testing.T) {
	t.Parallel()
	wt := commitFixtureRepo(t)
	head := groupGit(t, wt, "rev-parse", "HEAD")
	other := filepath.Join(t.TempDir(), "other")
	groupGit(t, wt, "worktree", "add", "-q", "--detach", other, head)
	s := reviewBatchScope{Slug: "alpha", State: batchApproved}
	writeCloseoutCLIFile(t, wt, "own.md", "mine")
	id, err := stashCloseOutputs(wt, &s, []string{"own.md"})
	if err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, other, "foreign.md", "theirs")
	groupGit(t, other, "stash", "push", "-q", "--include-untracked", "-m", "another worktree")
	if id == groupGit(t, other, "rev-parse", "refs/stash") {
		t.Fatal("fixture did not advance stash")
	}
	if err := restoreCloseOutputs(wt, head, id); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(wt, "own.md")); err != nil || string(got) != "mine" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(wt, "foreign.md")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := restoreCloseOutputs(wt, head, id); err == nil || !strings.Contains(err.Error(), "changes") {
		t.Fatalf("dirty restore: %v", err)
	}
}

func TestLegacyBatchDependencyStatus(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{State: "open", Scopes: []reviewBatchScope{
		{Slug: "alpha", State: batchChangesRequested, Blockers: []string{"broken path"}},
		{Slug: "beta", State: batchApproved, Reason: "approved; the close waits for its dependencies: other (draft), alpha (in-progress); a later run closes it once they are done"},
	}}
	if got := batchNextAction(b); !strings.Contains(got, "broken path") || strings.Contains(got, "batch run") {
		t.Fatal(got)
	}
	b.Scopes[0].Slug = "alph"
	if got := batchNextAction(b); !strings.Contains(got, "batch run") {
		t.Fatal(got)
	}
}
