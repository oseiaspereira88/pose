package cli

import (
	"os"
	"strings"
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

// stagedWorktree is a registered worktree of root with a staged file, moved
// away from its path; it returns the path and where it was moved.
func stagedWorktree(t *testing.T, root string) (string, string) {
	t.Helper()
	w := filepath.Join(t.TempDir(), "batch")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(w, "staged.txt"), []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", w, "add", "staged.txt").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	away := filepath.Join(t.TempDir(), "away")
	if err := os.Rename(w, away); err != nil {
		t.Fatal(err)
	}
	return w, away
}

func assertStaged(t *testing.T, w, label string) {
	t.Helper()
	out, err := exec.Command("git", "-C", w, "diff", "--cached", "--name-only").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "staged.txt" {
		t.Fatalf("%s: the returned checkout lost its staged change: %v %s", label, err, out)
	}
	if out, err := exec.Command("git", "-C", w, "status", "--porcelain").CombinedOutput(); err != nil {
		t.Fatalf("%s: git status fails in the returned checkout: %v %s", label, err, out)
	}
}

func asidesLeft(t *testing.T) []string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(os.TempDir(), registrationAsidePrefix+"*"))
	return m
}

// Batch round 41, reclaims N1: a checkout that comes back before Git
// removes its registration gets it back, with its index.
func TestACheckoutBackBeforeTheRemovalKeepsItsIndex(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	root := committedRepo(t)
	w, away := stagedWorktree(t, root)
	beforeRegistrationRetire = func() { os.Rename(away, w) }
	t.Cleanup(func() { beforeRegistrationRetire = nil })
	if _, err := removeGoneRegistration(root, w); err == nil || !strings.Contains(err.Error(), "given back") {
		t.Fatalf("N1: the returned checkout's registration was not given back: %v", err)
	}
	if _, err := worktreeAdminDir(root, w); err != nil {
		t.Fatalf("N1: the registration does not name the checkout again: %v", err)
	}
	assertStaged(t, w, "N1")
	if left := asidesLeft(t); len(left) != 0 {
		t.Fatalf("N1: the private directory stayed: %v", left)
	}
}

// Batch round 41, reclaims N4: a removal Git refuses after the move keeps
// the original path, and the next cleanup removes it, or gives it back to
// a checkout that returned.
func TestARefusedRemovalIsTakenUpAgain(t *testing.T) {
	for _, back := range []bool{false, true} {
		t.Run(map[bool]string{false: "gone", true: "back"}[back], func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			root := committedRepo(t)
			w, away := stagedWorktree(t, root)
			admin, err := worktreeAdminDir(root, w)
			if err != nil {
				t.Fatal(err)
			}
			afterRegistrationAside = func() { os.WriteFile(filepath.Join(admin, "locked"), []byte("late\n"), 0o644) }
			t.Cleanup(func() { afterRegistrationAside = nil })
			if _, err := removeGoneRegistration(root, w); err == nil || !strings.Contains(err.Error(), "takes it up again") {
				t.Fatalf("N4: a refused removal was not said: %v", err)
			}
			afterRegistrationAside = nil
			if len(asidesLeft(t)) != 1 {
				t.Fatal("N4: the private directory with the original path is gone")
			}
			os.Remove(filepath.Join(admin, "locked"))
			if back {
				os.Rename(away, w)
			}
			r := cleanupPrunableRegistrations(root, true)
			if len(r.Prunable) != 1 {
				t.Fatalf("N4: the moved registration is not taken up again: %+v", r)
			}
			if back {
				if _, err := worktreeAdminDir(root, w); err != nil {
					t.Fatalf("N4: the returned checkout's registration was not given back: %v", err)
				}
				assertStaged(t, w, "N4")
			} else if _, err := os.Lstat(admin); !os.IsNotExist(err) {
				t.Fatalf("N4: the registration stayed: %v", err)
			}
			if left := asidesLeft(t); len(left) != 0 {
				t.Fatalf("N4: the private directory stayed: %v", left)
			}
		})
	}
}
