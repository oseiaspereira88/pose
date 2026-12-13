//go:build unix

package pose

import (
	"os"
	"os/exec"
	"testing"
)

// Batch round 32, Anchor13: the common Git directory is reached without
// following a link, so a .git replaced by one cannot redirect the lock.
func TestALinkedCommonDirectoryIsNotTheLockAnchor(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	r, err := instanceLockRoot(root)
	if err != nil {
		t.Fatalf("a real .git is refused: %v", err)
	}
	r.Close()
	// The common directory is replaced by a link after Git named it.
	elsewhere := t.TempDir()
	afterCommonDirDiscovered = func(common string) {
		os.Rename(common, common+".moved")
		os.Symlink(elsewhere, common)
	}
	t.Cleanup(func() { afterCommonDirDiscovered = nil })
	if r, err := instanceLockRoot(root); err == nil {
		r.Close()
		t.Fatal("Anchor13: a linked .git anchored the lock")
	}
}
