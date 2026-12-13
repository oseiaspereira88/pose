package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 33, N3: a registration is forgotten without touching any
// checkout: a worktree present again at its path when the prune runs keeps
// its registration and every file.
func TestAWorktreePresentAgainKeepsItsRegistrationAndFiles(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	if out, err := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	w := filepath.Join(tmp, "pose-review-run-79", "worktree")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	edit := filepath.Join(w, "edit.txt")
	if err := os.WriteFile(edit, []byte("work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := pruneWorktreeRegistration(root, w); err == nil {
		t.Fatal("N3: a present worktree's registration was removed")
	}
	if raw, err := os.ReadFile(edit); err != nil || string(raw) != "work\n" {
		t.Fatalf("N3: the checkout lost its edit: %q %v", raw, err)
	}
	os.RemoveAll(w)
	if _, err := pruneWorktreeRegistration(root, w); err != nil {
		t.Fatalf("a gone worktree's registration was not removed: %v", err)
	}
}
