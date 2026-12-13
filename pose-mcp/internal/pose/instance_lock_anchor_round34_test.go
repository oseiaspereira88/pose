//go:build unix

package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 34, instance-io Anchor15: a valid Git directory put in place
// of the one Git named passes a second lookup, but is not the directory
// discovered: the lock is not anchored there.
func TestAValidGitDirectorySwappedInIsNotTheLockAnchor(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	for _, dir := range []string{root, other} {
		if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	afterCommonDirDiscovered = func(common string) {
		os.Rename(common, common+".moved")
		if err := os.Rename(filepath.Join(other, ".git"), common); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { afterCommonDirDiscovered = nil })
	if r, err := instanceLockRoot(root); err == nil {
		r.Close()
		t.Fatal("Anchor15: the lock was anchored in a Git directory swapped in after discovery")
	}
}

// Batch round 34, instance-io Child15: pose-locks replaced after its first
// witness is not the lock directory, even when the replacement passes
// against itself.
func TestALockDirectoryReplacedAfterItsWitnessIsRefused(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	afterLockDirWitnessed = func(common string) {
		locks := filepath.Join(common, "pose-locks")
		os.Rename(locks, locks+".moved")
		if err := os.Mkdir(locks, 0o755); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { afterLockDirWitnessed = nil })
	if r, err := instanceLockRoot(root); err == nil {
		r.Close()
		t.Fatal("Child15: the lock opened a pose-locks replaced after its witness")
	}
}

// Batch round 35, instance-io Child16: an existing pose-locks is bound to
// its first lookup: one replaced after it is refused.
func TestAnExistingLockDirIsBoundToItsFirstLookup(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	common := filepath.Join(root, ".git")
	if err := os.Mkdir(filepath.Join(common, "pose-locks"), 0o755); err != nil {
		t.Fatal(err)
	}
	afterLockDirWitnessed = func(common string) {
		locks := filepath.Join(common, "pose-locks")
		os.Rename(locks, locks+".moved")
		os.Mkdir(locks, 0o755)
	}
	t.Cleanup(func() { afterLockDirWitnessed = nil })
	if r, err := instanceLockRoot(root); err == nil {
		r.Close()
		t.Fatal("Child16: an existing pose-locks replaced after its first lookup was opened")
	}
}
