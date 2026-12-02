package pose

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func writeRelocated(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Spec pose-instance-relocation-journal R1, R2: a recorded path resolves to
// where the journal moved it, while the content keeps its digest.
func TestRelocatedPathsResolveThroughTheJournal(t *testing.T) {
	root := t.TempDir()
	store := Store{Root: root}
	writeRelocated(t, root, "new/a.transcript", "sealed bytes")
	if _, err := store.RecordRelocation("old/a.transcript", "new/a.transcript", "layout-migration"); err != nil {
		t.Fatal(err)
	}
	if got, err := store.ResolveRelocatedPath("old/a.transcript"); err != nil || got != "new/a.transcript" {
		t.Fatalf("resolved %q %v", got, err)
	}
	// A second move chains.
	writeRelocated(t, root, "newer/a.transcript", "sealed bytes")
	os.Remove(filepath.Join(root, "new/a.transcript"))
	if _, err := store.RecordRelocation("new/a.transcript", "newer/a.transcript", "archive"); err != nil {
		t.Fatal(err)
	}
	if got, err := store.ResolveRelocatedPath("old/a.transcript"); err != nil || got != "newer/a.transcript" {
		t.Fatalf("chained %q %v", got, err)
	}
	// Recording the same move again is idempotent.
	if _, err := store.RecordRelocation("new/a.transcript", "newer/a.transcript", "archive"); err != nil {
		t.Fatal(err)
	}
	// Changed content at the destination is refused.
	writeRelocated(t, root, "newer/a.transcript", "tampered")
	if _, err := store.ResolveRelocatedPath("old/a.transcript"); err == nil {
		t.Fatal("tampered content resolved")
	}
	// An unrecorded missing path stays missing.
	if _, err := store.ResolveRelocatedPath("never/was"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unrecorded path: %v", err)
	}
}

// R3: two moves of the same path to different places conflict; moves of
// different paths do not.
func TestRelocationJournalFindsDivergentMoves(t *testing.T) {
	root := t.TempDir()
	store := Store{Root: root}
	writeRelocated(t, root, "x/one", "1")
	writeRelocated(t, root, "y/one", "1")
	writeRelocated(t, root, "x/two", "2")
	if _, err := store.RecordRelocation("a/one", "x/one", "m"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordRelocation("a/two", "x/two", "m"); err != nil {
		t.Fatalf("an independent move conflicted: %v", err)
	}
	if _, err := store.RecordRelocation("a/one", "y/one", "m"); !errors.Is(err, ErrRelocationConflict) {
		t.Fatalf("a divergent move was accepted: %v", err)
	}
	// A divergent entry merged from another branch is found on resolve.
	writeRelocated(t, root, RelocationsDir+"/zz-merged.json", `{"schema_version":1,"from":"a/one","to":"y/one","digest":"sha256:other","operation":"m","at":"2026-12-02T00:00:00Z"}`)
	if _, err := store.ResolveRelocatedPath("a/one"); !errors.Is(err, ErrRelocationConflict) {
		t.Fatalf("a merged divergence resolved: %v", err)
	}
	// A path outside the project is refused.
	if _, err := store.RecordRelocation("../escape", "x/one", "m"); err == nil {
		t.Fatal("an escaping path was recorded")
	}
}

// R4: the journal is an index input.
func TestRelocationsAreAnIndexInput(t *testing.T) {
	root := t.TempDir()
	before, ok := IndexInputBindingIn(NativeFiles(), root, "relocations")
	if !ok {
		t.Fatal("no relocations binding")
	}
	writeRelocated(t, root, "x/one", "1")
	if _, err := (Store{Root: root}).RecordRelocation("a/one", "x/one", "m"); err != nil {
		t.Fatal(err)
	}
	after, _ := IndexInputBindingIn(NativeFiles(), root, "relocations")
	if before == after {
		t.Fatal("a recorded move did not change the binding")
	}
}
