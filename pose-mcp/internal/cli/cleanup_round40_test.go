package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 40, reclaims N1: a registration is removed by Git only, so
// one locked after the check keeps its HEAD and index, and is said kept.
func TestARegistrationLockedMeanwhileKeepsItsMetadata(t *testing.T) {
	root := committedRepo(t)
	w := filepath.Join(t.TempDir(), "batch")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	admin, err := worktreeAdminDir(root, w)
	if err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(w)
	beforeRegistrationRetire = func() { os.WriteFile(filepath.Join(admin, "locked"), []byte("in use\n"), 0o644) }
	t.Cleanup(func() { beforeRegistrationRetire = nil })
	if err := forgetBatchWorktree(root, w); err == nil {
		t.Fatal("N1: a registration locked meanwhile was reported removed")
	}
	for _, name := range []string{"HEAD", "index", "locked"} {
		if _, err := os.Lstat(filepath.Join(admin, name)); err != nil {
			t.Fatalf("N1: the locked registration lost %s: %v", name, err)
		}
	}
}
