package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 33, N1504: moving an archived fragment back never replaces a
// file at its unreleased path: the move itself refuses an occupied name.
func TestARestoredFragmentNeverReplacesASavedOne(t *testing.T) {
	archive, unreleased := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(archive, "a.md"), []byte("archived\n"), 0o644)
	os.WriteFile(filepath.Join(archive, "b.md"), []byte("archived b\n"), 0o644)
	os.WriteFile(filepath.Join(unreleased, "a.md"), []byte("saved meanwhile\n"), 0o644)
	got := restoreArchivedFragments(archive, unreleased, []string{"a.md", "b.md"})
	if len(got) != 1 || got[0].path != "a.md" {
		t.Fatalf("N1504: unrestored %v, want a.md alone", got)
	}
	if raw, _ := os.ReadFile(filepath.Join(unreleased, "a.md")); string(raw) != "saved meanwhile\n" {
		t.Fatalf("N1504: the saved fragment was replaced: %q", raw)
	}
	if raw, _ := os.ReadFile(filepath.Join(unreleased, "b.md")); string(raw) != "archived b\n" {
		t.Fatalf("a free fragment was not moved back: %q", raw)
	}
}
