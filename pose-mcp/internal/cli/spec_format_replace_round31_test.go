package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 31, J13Replace: a spec-format move never replaces a
// destination, even one that appears after the move claimed it, and the
// rollback never replaces a recreated source.
func TestASpecFormatRenameNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	project, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("source\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.md"), []byte("someone else's\n"), 0o644)
	if err := renameNoReplace(project, "a.md", "b.md"); err == nil {
		t.Fatal("J13Replace: a file move replaced an existing destination")
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "b.md")); string(raw) != "someone else's\n" {
		t.Fatalf("J13Replace: the destination was replaced: %q", raw)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(raw) != "source\n" {
		t.Fatalf("J13Replace: the source was lost: %q", raw)
	}
	os.MkdirAll(filepath.Join(dir, "spec"), 0o755)
	os.WriteFile(filepath.Join(dir, "spec", "spec.md"), []byte("spec\n"), 0o644)
	t.Cleanup(func() { betweenClaimAndRename = nil })
	betweenClaimAndRename = func(to string) {
		os.MkdirAll(filepath.Join(dir, to), 0o755)
		os.WriteFile(filepath.Join(dir, to, "late.md"), []byte("late\n"), 0o644)
	}
	if err := renameNoReplace(project, "spec", "moved"); err == nil {
		t.Fatal("J13Replace: a directory move replaced content put in its destination")
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "moved", "late.md")); string(raw) != "late\n" {
		t.Fatalf("J13Replace: the late content was lost: %q", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "spec", "spec.md")); err != nil {
		t.Fatalf("J13Replace: the source directory was lost: %v", err)
	}
}

// Batch round 32, N1403: where the platform moves without replacing in one
// step, a file move is that step: the source is never linked at the
// destination and then removed by name.
func TestAFileMoveIsOneStepWhereThePlatformHasIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	project, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("source\n"), 0o644)
	handled, err := renameNoReplaceAtomic(project, "a.md", "b.md")
	if !handled {
		t.Skip("no one-step move on this platform or file system")
	}
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "b.md")); string(raw) != "source\n" {
		t.Fatalf("N1403: the moved file reads %q", raw)
	}
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("new source\n"), 0o644)
	if handled, err := renameNoReplaceAtomic(project, "a.md", "b.md"); !handled || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("N1403: an occupied destination: %v %v", handled, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(raw) != "new source\n" {
		t.Fatalf("N1403: the source was touched: %q", raw)
	}
}

// Batch round 37, relocation Reservation19: a file put in place of a
// directory move's reservation is not removed when the move then fails.
func TestAFailedDirectoryMoveLeavesWhatReplacedItsReservation(t *testing.T) {
	dir := t.TempDir()
	project, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	os.MkdirAll(filepath.Join(dir, "spec"), 0o755)
	t.Cleanup(func() { betweenClaimAndRename = nil })
	betweenClaimAndRename = func(to string) {
		os.Remove(filepath.Join(dir, to))
		os.WriteFile(filepath.Join(dir, to), []byte("theirs\n"), 0o644)
	}
	if err := renameNoReplace(project, "spec", "moved"); err == nil {
		t.Fatal("fixture: the move over a file succeeded")
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "moved")); err != nil || string(raw) != "theirs\n" {
		t.Fatalf("Reservation19: the file in place of the reservation was removed: %q %v", raw, err)
	}
}
