package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Batch round 43, reclaims Q1: from the last look until Git is done, the
// original path is fenced: a checkout cannot be restored there while Git
// removes its HEAD and index, and the fence goes with what it made.
func TestNoCheckoutIsRestoredWhileGitRemovesItsRegistration(t *testing.T) {
	for _, parentGone := range []bool{false, true} {
		t.Setenv("TMPDIR", t.TempDir())
		root := committedRepo(t)
		w, away := stagedWorktree(t, root)
		if parentGone {
			// The checkout's runtime directory is gone with it.
			if err := os.Remove(filepath.Dir(w)); err != nil {
				t.Fatal(err)
			}
		}
		var restored error
		beforeRegistrationRemove = func() {
			restored = os.Rename(away, w)
			if restored == nil {
				return
			}
			if err := os.Mkdir(w, 0o755); err == nil {
				restored = nil
			}
		}
		_, err := removeGoneRegistration(root, w)
		beforeRegistrationRemove = nil
		if restored == nil {
			t.Fatalf("Q1 (parent gone %v): a checkout was restored while Git removed its registration", parentGone)
		}
		if err != nil {
			t.Fatalf("Q1 (parent gone %v): the removal failed: %v", parentGone, err)
		}
		if _, err := os.Lstat(w); !os.IsNotExist(err) {
			t.Fatalf("Q1 (parent gone %v): the fence stayed: %v", parentGone, err)
		}
		if _, err := os.Lstat(filepath.Dir(w)); parentGone != os.IsNotExist(err) {
			t.Fatalf("Q1 (parent gone %v): the parent the fence made was not taken down, or one there before was: %v", parentGone, err)
		}
		if left := asidesLeft(t); len(left) != 0 {
			t.Fatalf("Q1: the private directory stayed: %v", left)
		}
	}
}

// Batch round 43, reclaims Q2: the aside replaced by a link to another
// checkout after Git's move leaves that checkout's Git pointer alone.
func TestAnAsideReplacedByALinkLeavesTheOtherCheckout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory symlink needs privileges on Windows")
	}
	t.Setenv("TMPDIR", t.TempDir())
	root := committedRepo(t)
	w, _ := stagedWorktree(t, root)
	other := filepath.Join(t.TempDir(), "other")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", other).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	pointer, err := os.ReadFile(filepath.Join(other, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	afterRegistrationRepair = func() {
		left := asidesLeft(t)
		if len(left) != 1 {
			t.Fatalf("fixture: asides %v", left)
		}
		held := filepath.Join(left[0], "worktree")
		os.RemoveAll(held)
		if err := os.Symlink(other, held); err != nil {
			t.Fatal(err)
		}
	}
	_, err = removeGoneRegistration(root, w)
	afterRegistrationRepair = nil
	if err == nil || !strings.Contains(err.Error(), "cannot be emptied") {
		t.Fatalf("Q2: a replaced aside was emptied: %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(other, ".git")); err != nil || string(raw) != string(pointer) {
		t.Fatalf("Q2: the other checkout's Git pointer was touched: %v %q", err, raw)
	}
	dropRegistrationAside(filepath.Dir(filepath.Join(asidesLeft(t)[0], "worktree")))
	if raw, err := os.ReadFile(filepath.Join(other, ".git")); err != nil || string(raw) != string(pointer) {
		t.Fatalf("Q2: dropping the aside touched the other checkout's Git pointer: %v %q", err, raw)
	}
}
