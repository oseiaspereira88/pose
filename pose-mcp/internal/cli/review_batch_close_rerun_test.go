package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 27, N601 and close-orders N803: what a stopped close left is
// not committed because of the directory it is in. The resumed close
// commits the outputs its first invocation recorded, with their bytes; an
// unrelated edit made in a close output directory between the invocations
// stays in the worktree, uncommitted.
func TestAStoppedCloseIsRunAgainNotSweptIn(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture's close commit was not refused: %s", out)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	wt := doc.Batch.Worktree
	writeCloseoutCLIFile(t, wt, ".pose/reports/unrelated-edit.md", "someone else's\n")
	_, doc, out = runBatch(t, root, "run", "--agent", "approver")
	if beta := doc.Batch.scope("beta"); beta.State != batchClosed {
		t.Fatalf("the close was not run again: %+v %s", beta, out)
	}
	if strings.Contains(groupGit(t, wt, "log", "--name-only", "--format=", "-4"), "unrelated-edit.md") {
		t.Fatal("N601: an edit the close did not write was committed under its trailer")
	}
	if raw, err := os.ReadFile(filepath.Join(wt, ".pose", "reports", "unrelated-edit.md")); err != nil || string(raw) != "someone else's\n" {
		t.Fatalf("N601: the unrelated edit was lost: %q %v", raw, err)
	}
}
