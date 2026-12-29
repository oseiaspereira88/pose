package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, N1404: an undo removes only the entry its publication
// created; a replacement of the same name is put back and nothing is left
// aside.
func TestAnUndoKeepsAReplacedEntry(t *testing.T) {
	root := relocationRepo(t)
	store := Store{Root: root}
	writeRelocated(t, root, "b/x.txt", "x")
	entry, retract, err := Evidence(store).RecordRelocationUndoable("a/x.txt", "b/x.txt", "m", false)
	if err != nil || retract == nil {
		t.Fatalf("record: %v", err)
	}
	dir := InstancePath(root, "relocations")
	path := filepath.Join(dir, relocationEntryName(entry))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := retract(); err == nil {
		t.Fatal("N1404: the undo of a replaced entry reported success")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "replacement\n" {
		t.Fatalf("N1404: the replacement is gone: %q %v", raw, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".undo") {
			t.Fatalf("the undo left %s aside", e.Name())
		}
	}
}
