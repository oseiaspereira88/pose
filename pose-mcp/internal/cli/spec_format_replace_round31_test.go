package cli

import (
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
