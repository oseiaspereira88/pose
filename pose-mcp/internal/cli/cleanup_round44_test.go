package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Batch round 44, reclaims V2: the aside replaced after Git's move by a
// real checkout keeps every file of it, its Git pointer included.
func TestAnAsideReplacedByACheckoutKeepsIt(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	root := committedRepo(t)
	w, _ := stagedWorktree(t, root)
	other := filepath.Join(t.TempDir(), "other")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", other).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	pointer, _ := os.ReadFile(filepath.Join(other, ".git"))
	var held string
	afterRegistrationRepair = func() {
		held = filepath.Join(asidesLeft(t)[0], "worktree")
		os.RemoveAll(held)
		if err := os.Rename(other, held); err != nil {
			t.Fatal(err)
		}
	}
	_, err := removeGoneRegistration(root, w)
	afterRegistrationRepair = nil
	if err == nil || !strings.Contains(err.Error(), "cannot be emptied") {
		t.Fatalf("V2: a replaced aside was emptied: %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(held, ".git")); err != nil || string(raw) != string(pointer) {
		t.Fatalf("V2: the checkout's Git pointer was touched: %v %q", err, raw)
	}
}

// Batch round 44, reclaims V2: a private directory replaced by a link to
// another directory is never emptied through the link.
func TestAPrivateDirectoryReplacedByALinkIsNotFollowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory symlink needs privileges on Windows")
	}
	t.Setenv("TMPDIR", t.TempDir())
	root := committedRepo(t)
	w, _ := stagedWorktree(t, root)
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "worktree"), 0o755)
	keep := filepath.Join(other, "worktree", ".git")
	os.WriteFile(keep, []byte("gitdir: elsewhere\n"), 0o644)
	afterRegistrationRepair = func() {
		private := asidesLeft(t)[0]
		os.RemoveAll(private)
		if err := os.Symlink(other, private); err != nil {
			t.Fatal(err)
		}
	}
	_, err := removeGoneRegistration(root, w)
	afterRegistrationRepair = nil
	if err == nil {
		t.Fatal("V2: a private directory replaced by a link was emptied")
	}
	if raw, err := os.ReadFile(keep); err != nil || string(raw) != "gitdir: elsewhere\n" {
		t.Fatalf("V2: a file behind the link was touched: %v %q", err, raw)
	}
}

// Batch round 44, reclaims V3: a fence an interrupted cleanup left at the
// original path is the engine's own: the next removal takes it away and
// completes, never reading it as a returned checkout.
func TestAnInterruptedFenceIsTakenAway(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	root := committedRepo(t)
	w, _ := stagedWorktree(t, root)
	afterRegistrationAside = func() {
		held := filepath.Join(asidesLeft(t)[0], "worktree")
		os.WriteFile(w, []byte(registrationFenceHeader+"\n"+held+"\n"), 0o600)
	}
	_, err := removeGoneRegistration(root, w)
	afterRegistrationAside = nil
	if err != nil {
		t.Fatalf("V3: an interrupted fence stopped the removal: %v", err)
	}
	if _, err := os.Lstat(w); !os.IsNotExist(err) {
		t.Fatalf("V3: the interrupted fence stayed: %v", err)
	}
	if _, err := worktreeAdminDir(root, w); err == nil {
		t.Fatal("V3: the registration stayed")
	}
}

// Batch round 44, reclaims V4: a parent of the original replaced by a link
// is never fenced through, and the registration is kept.
func TestAParentLinkIsNeverFencedThrough(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory symlink needs privileges on Windows")
	}
	t.Setenv("TMPDIR", t.TempDir())
	root := committedRepo(t)
	w, _ := stagedWorktree(t, root)
	elsewhere := t.TempDir()
	afterRegistrationAside = func() {
		parent := filepath.Dir(w)
		os.RemoveAll(parent)
		if err := os.Symlink(elsewhere, parent); err != nil {
			t.Fatal(err)
		}
	}
	_, err := removeGoneRegistration(root, w)
	afterRegistrationAside = nil
	os.Remove(filepath.Dir(w))
	if err == nil || !strings.Contains(err.Error(), "cannot be kept free") {
		t.Fatalf("V4: a linked parent was fenced through: %v", err)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("V4: a fence was put behind the link: %v", entries)
	}
	if left := asidesLeft(t); len(left) != 1 {
		t.Fatalf("V4: the registration was not kept aside: %v", left)
	}
}

// Batch round 44, reclaims V1: a parent renamed away and replaced while
// Git removes the registration is said.
func TestAParentReplacedDuringTheRemovalIsSaid(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	root := committedRepo(t)
	w, _ := stagedWorktree(t, root)
	beforeRegistrationRemove = func() {
		parent := filepath.Dir(w)
		os.Rename(parent, parent+".aside")
		os.Mkdir(parent, 0o755)
	}
	_, err := removeGoneRegistration(root, w)
	beforeRegistrationRemove = nil
	if err == nil || !strings.Contains(err.Error(), "was replaced while Git removed") {
		t.Fatalf("V1: a parent replaced during the removal was not said: %v", err)
	}
}

// Batch round 44, reclaims V20: a record with the right administrative
// directory but an original outside the engine's paths is not the
// engine's.
func TestAnAsideRecordNamingAnotherPathIsNotTheEngines(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	root := committedRepo(t)
	private := filepath.Join(tmp, registrationAsidePrefix+"manual")
	held := filepath.Join(private, "worktree")
	os.Mkdir(private, 0o700)
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", held).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v %s", err, out)
	}
	admin, err := worktreeAdminDir(root, held)
	if err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(t.TempDir(), "unrelated")
	raw := registrationAsideHeader + "\n" + unrelated + "\n" + admin + "\n"
	if err := os.WriteFile(filepath.Join(private, registrationOriginalFile), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(held)
	if _, ok := registrationAsideOriginal(root, held); ok {
		t.Fatal("V20: a record naming an unrelated original was taken for the engine's")
	}
	engine := filepath.Join(tmp, "pose-publish-77", "checkout-2")
	raw = registrationAsideHeader + "\n" + engine + "\n" + admin + "\n"
	os.WriteFile(filepath.Join(private, registrationOriginalFile), []byte(raw), 0o600)
	if _, ok := registrationAsideOriginal(root, held); !ok {
		t.Fatal("fixture: a record naming an engine checkout was refused")
	}
}
