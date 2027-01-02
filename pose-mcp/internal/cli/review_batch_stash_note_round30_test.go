package cli

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 30, N906: the stash recovery commands quote a worktree path
// with a space as one operand.
func TestTheStashNoteQuotesTheWorktree(t *testing.T) {
	t.Parallel()
	wt := filepath.Join(t.TempDir(), "with space")
	if out, err := exec.Command("git", "init", "-q", wt).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if note := batchStashNote(wt, ""); !strings.Contains(note, "git -C "+shellQuote(wt)+" stash") {
		t.Fatalf("N906: the note does not quote the worktree: %s", note)
	}
}
