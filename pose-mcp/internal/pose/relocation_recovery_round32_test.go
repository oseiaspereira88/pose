package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, N1405: a nested file under the journal, even large and
// deleted in the worktree, is no relocation record: it neither poisons the
// journal nor is read whole.
func TestANestedJournalFileIsNotRecovered(t *testing.T) {
	root := relocationRepo(t)
	writeRelocated(t, root, "b/lib.go", "package lib\n")
	if _, err := (Store{Root: root}).RecordRelocation("a/lib.go", "b/lib.go", "m"); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(InstancePath(root, "relocations"), "sub", "big.json")
	os.MkdirAll(filepath.Dir(nested), 0o755)
	if err := os.WriteFile(nested, []byte(`{"pad":"`+strings.Repeat("x", 200<<10)+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root, "journal")
	os.Remove(nested)
	for _, e := range LoadRelocationsIn(NativeFiles(), root) {
		if e.SchemaVersion == relocationJournalUnreadable {
			t.Fatalf("N1405: a nested file poisoned the journal: %s", e.From)
		}
	}
}
