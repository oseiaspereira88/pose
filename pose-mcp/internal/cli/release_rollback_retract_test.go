package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Batch round 22, N401: a rollback retracts last first and reports each
// retraction that failed, so an incomplete rollback is not taken as done.
func TestAReleaseRollbackReportsAFailedRetraction(t *testing.T) {
	var order []int
	retract := func(i int, err error) func() error {
		return func() error { order = append(order, i); return err }
	}
	failed := retractRecorded([]func() error{retract(1, nil), retract(2, errors.New("entry b")), retract(3, nil)})
	if !reflect.DeepEqual(order, []int{3, 2, 1}) || !reflect.DeepEqual(failed, []string{"entry b"}) {
		t.Fatalf("N401: order %v, failed %v", order, failed)
	}
}

// Batch round 28, ReleaseRollbackDataLoss: a fragment that cannot go back
// keeps its archived copy, and none is moved over an existing file.
func TestARollbackKeepsAFragmentItCannotRestore(t *testing.T) {
	dir := t.TempDir()
	archive, unreleased := filepath.Join(dir, "archive"), filepath.Join(dir, "unreleased")
	os.MkdirAll(archive, 0o755)
	os.MkdirAll(unreleased, 0o755)
	os.WriteFile(filepath.Join(archive, "a.md"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(archive, "b.md"), []byte("b"), 0o644)
	os.WriteFile(filepath.Join(unreleased, "b.md"), []byte("someone else's"), 0o644)
	failed := restoreArchivedFragments(archive, unreleased, []string{"a.md", "b.md", "gone.md"})
	if len(failed) != 1 || failed[0].path != "b.md" {
		t.Fatalf("ReleaseRollbackDataLoss: unrestored %v", failed)
	}
	if raw, _ := os.ReadFile(filepath.Join(unreleased, "a.md")); string(raw) != "a" {
		t.Fatal("a restorable fragment was not restored")
	}
	if raw, _ := os.ReadFile(filepath.Join(archive, "b.md")); string(raw) != "b" {
		t.Fatal("ReleaseRollbackDataLoss: the archived copy of an unrestored fragment is gone")
	}
	if raw, _ := os.ReadFile(filepath.Join(unreleased, "b.md")); string(raw) != "someone else's" {
		t.Fatal("ReleaseRollbackDataLoss: a fragment was moved over an existing file")
	}
}

// Batch round 30, J12Rollback: one fragment that cannot go back keeps its
// own journal record only; the records of the fragments brought back are
// retracted.
func TestARollbackRetractsTheRecordsOfWhatItRestored(t *testing.T) {
	retracted := map[string]bool{}
	retractOf := map[string]func() error{}
	for _, p := range []string{"a.md", "b.md", "c.md"} {
		retractOf[p] = func() error { retracted[p] = true; return nil }
	}
	failed := retractRestored([]string{"a.md", "b.md", "c.md"}, []unrestoredFragment{{"b.md", "a file is already there"}}, retractOf)
	if len(failed) != 0 || !retracted["a.md"] || !retracted["c.md"] || retracted["b.md"] {
		t.Fatalf("J12Rollback: retracted %v (failed %v)", retracted, failed)
	}
}
