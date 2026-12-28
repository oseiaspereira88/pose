package pose

import (
	"os"
	"os/exec"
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
	if _, err := Evidence((Store{Root: root})).RecordRelocation("a/lib.go", "b/lib.go", "m"); err != nil {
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

// Batch round 32, N1401: a committed move whose destination HEAD does not
// hold is not resolved through, even with the destination staged with the
// content the move carried; committed with it, it is.
func TestAMoveEndsAtWhatHeadHolds(t *testing.T) {
	root := relocationRepo(t)
	writeRelocated(t, root, "b/lib.go", "package lib\n")
	if _, err := Evidence((Store{Root: root})).RecordRelocation("a/lib.go", "b/lib.go", "m"); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(root, "b", "lib.go"))
	commitAll(t, root, "journal without its destination")
	writeRelocated(t, root, "b/lib.go", "package lib\n")
	if out, err := exec.Command("git", "-C", root, "add", "b/lib.go").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	trusted := func() bool {
		for _, e := range LoadRelocationsIn(NativeFiles(), root) {
			if e.From == "a/lib.go" {
				return !e.untrusted
			}
		}
		t.Fatal("the committed record is not read")
		return false
	}
	if trusted() {
		t.Fatal("N1401: a move resolved through a destination only staged")
	}
	commitAll(t, root, "destination")
	if !trusted() {
		t.Fatal("a move whose destination HEAD holds is not resolved through")
	}
}
