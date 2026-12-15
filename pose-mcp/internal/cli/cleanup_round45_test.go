package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Batch round 45, reclaims A2: a fence another cleanup holds is live: a
// concurrent recovery that reads it as an interrupted cleanup's never
// takes it down.
func TestAFenceHeldByAnotherCleanupIsNotTakenDown(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("an open file is not removed on Windows")
	}
	dir := t.TempDir()
	original := filepath.Join(dir, "runtime", "worktree")
	held := filepath.Join(dir, "aside", "worktree")
	fence, err := fenceRegistrationOriginal(original, held)
	if err != nil {
		t.Fatal(err)
	}
	defer fence.remove()
	clearStaleFence(original, held)
	if _, err := os.Lstat(original); err != nil {
		t.Fatalf("A2: a live fence was taken down: %v", err)
	}
	fence.remove()
	if _, err := os.Lstat(original); !os.IsNotExist(err) {
		t.Fatalf("fixture: the fence stayed: %v", err)
	}
	// An interrupted cleanup's fence, held by no one, still goes.
	os.MkdirAll(filepath.Dir(original), 0o700)
	os.WriteFile(original, []byte(registrationFenceHeader+"\n"+held+"\n"), 0o600)
	clearStaleFence(original, held)
	if _, err := os.Lstat(original); !os.IsNotExist(err) {
		t.Fatalf("A2: an interrupted fence stayed: %v", err)
	}
}

// Batch round 45, reclaims A4: the recovery of a fence never goes through
// a parent replaced by a link: a fence of the same text behind the link,
// elsewhere, stays.
func TestAFenceRecoveryIsNotFollowedThroughALinkedParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory symlink needs privileges on Windows")
	}
	dir := t.TempDir()
	original := filepath.Join(dir, "runtime", "worktree")
	held := filepath.Join(dir, "aside", "worktree")
	elsewhere := filepath.Join(dir, "elsewhere")
	os.MkdirAll(elsewhere, 0o700)
	behind := filepath.Join(elsewhere, "worktree")
	os.WriteFile(behind, []byte(registrationFenceHeader+"\n"+held+"\n"), 0o600)
	if err := os.Symlink(elsewhere, filepath.Dir(original)); err != nil {
		t.Fatal(err)
	}
	clearStaleFence(original, held)
	if _, err := os.Lstat(behind); err != nil {
		t.Fatalf("A4: a file behind a linked parent was removed: %v", err)
	}
}

// Batch round 45, reclaims A3: the private directory replaced, after Git's
// repair, by a real directory with a record of its own keeps that record:
// only the directory this process made, and the record it wrote, go.
func TestAReplacedPrivateDirectoryKeepsItsRecord(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	root := committedRepo(t)
	w, _ := stagedWorktree(t, root)
	var replaced string
	afterRegistrationRepair = func() {
		private := asidesLeft(t)[0]
		os.Rename(private, private+".moved")
		os.Mkdir(private, 0o700)
		replaced = filepath.Join(private, registrationOriginalFile)
		os.WriteFile(replaced, []byte("unrelated\n"), 0o600)
	}
	_, err := removeGoneRegistration(root, w)
	afterRegistrationRepair = nil
	if err == nil {
		t.Fatal("A3: a replaced private directory was emptied without a word")
	}
	if raw, err := os.ReadFile(replaced); err != nil || string(raw) != "unrelated\n" {
		t.Fatalf("A3: the replacement's file was removed: %v %q", err, raw)
	}
	// A record of the right name that the engine did not write stays too,
	// in a directory taken up again.
	aside := newRegistrationAsideDir(filepath.Dir(replaced), w, "/nowhere", nil)
	dropRegistrationAside(aside)
	if raw, err := os.ReadFile(replaced); err != nil || string(raw) != "unrelated\n" {
		t.Fatalf("A3: a record the engine did not write was removed: %v %q", err, raw)
	}
}
