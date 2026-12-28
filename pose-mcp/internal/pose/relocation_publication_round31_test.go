package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 31, J13Publication: a journal directory swapped for a link
// after its confinement takes no entry outside the project, and an undo
// leaves a replacement of its entry's name in place.
func TestAJournalEntryIsPublishedAndUndoneThroughItsDirectory(t *testing.T) {
	root := relocationRepo(t)
	writeRelocated(t, root, "docs/b.md", "b\n")
	dir := InstancePath(root, "relocations")
	os.MkdirAll(dir, 0o755)
	outside := t.TempDir()
	t.Cleanup(func() { betweenJournalConfineAndLock = nil })
	betweenJournalConfineAndLock = func(dir string) {
		betweenJournalConfineAndLock = nil
		os.Rename(dir, dir+".orig")
		os.Symlink(outside, dir)
	}
	if _, err := Evidence((Store{Root: root})).RecordRelocation("docs/a.md", "docs/b.md", "m"); err == nil {
		t.Fatal("J13Publication: an entry was published through a swapped journal directory")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("J13Publication: the publication wrote outside the project: %v", entries)
	}
	os.Remove(dir)
	os.Rename(dir+".orig", dir)
	_, undo, err := Evidence((Store{Root: root})).RecordRelocationUndoable("docs/a.md", "docs/b.md", "m", false)
	if err != nil || undo == nil {
		t.Fatalf("fixture: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	var name string
	for _, e := range entries {
		name = e.Name()
	}
	path := filepath.Join(dir, name)
	raw, _ := os.ReadFile(path)
	// A new file renamed over the entry, so it is another object even where
	// a freed inode number would be reused.
	os.WriteFile(path+".new", raw, 0o644)
	os.Rename(path+".new", path)
	if err := undo(); err == nil {
		t.Fatal("J13Publication: the undo removed a replacement of its entry")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("J13Publication: the replacement is gone: %v", err)
	}
}
