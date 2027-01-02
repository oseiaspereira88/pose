package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 28, N704: the stash a stopped close's leftovers went to is
// named by its commit, with how to read and restore it.
func TestTheStashNoteNamesTheStash(t *testing.T) {
	t.Parallel()
	root := commitFixtureRepo(t)
	if err := os.WriteFile(filepath.Join(root, "operator-edit.md"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "stash", "push", "-q", "--include-untracked", "-m", "pose: what a stopped close of spec:beta left")
	id := strings.TrimSpace(groupGit(t, root, "rev-parse", "stash@{0}"))
	note := batchStashNote(root, id)
	if !strings.Contains(note, "in stash "+id) || !strings.Contains(note, "stash apply "+id) {
		t.Fatalf("N704: %s", note)
	}
}
