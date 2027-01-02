package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, N13 and N14 of pose-operator-scripts-become-verbs: a
// triage commit the hooks reject leaves no rejected record behind, and a
// batch record that would outgrow what it reads back is refused before any
// record is committed.
func TestARejectedOrOversizedTriageLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f1)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("beta was not held for triage: %d %s", code, out)
	}
	wt := doc.Batch.Worktree
	rel := triageRecordRel(wt, "beta", doc.Batch.scope("beta").Run)
	before := batchLog(t, wt, 1)[0]
	// N13: the hook rejects the commit; the record is not left changed.
	hooks := filepath.Join(root, ".git", "hooks")
	os.MkdirAll(hooks, 0o755)
	hook := filepath.Join(hooks, "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "triage", "beta", "F1", "wait", "--reason", "a rename is its own change"); code == 0 {
		t.Fatalf("N13: a rejected commit was reported as recorded: %s", out)
	}
	if _, err := os.Stat(filepath.Join(wt, filepath.FromSlash(rel))); err == nil {
		t.Fatalf("N13: the rejected record %s was left in the worktree", rel)
	}
	os.Remove(hook)
	// N14: the batch record is inflated close to its bound; a reason that
	// fits its own record would carry the batch record past it.
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	path := batchRecordPath(dir, doc.Batch.ID)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	groups, _ := generic["groups"].([]any)
	if len(groups) == 0 {
		t.Fatal("the batch records no group")
	}
	groups[0].(map[string]any)["reason"] = strings.Repeat("o", 14<<20)
	inflated, _ := json.Marshal(generic)
	if err := os.WriteFile(path, inflated, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "triage", "beta", "F1", "wait", "--reason", strings.Repeat("r", 3<<20)); code == 0 || !strings.Contains(out, "reads back") {
		t.Fatalf("N14: an oversized batch record was not refused: %d %.300s", code, out)
	}
	if now := batchLog(t, wt, 1)[0]; now != before {
		t.Fatalf("N14: a record was committed before the refusal: %q", now)
	}
}
