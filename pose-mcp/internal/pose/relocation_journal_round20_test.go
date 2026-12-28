package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 20, N2: an entry this call published can be retracted with the
// move it records; one that was already there is not the call's to retract.
func TestARelocationThisCallWroteIsTheOneItRetracts(t *testing.T) {
	root := relocationRepo(t)
	store := Store{Root: root}
	writeRelocated(t, root, "b/x.txt", "x")
	entry, retract, err := Evidence(store).RecordRelocationUndoable("a/x.txt", "b/x.txt", "m", false)
	if err != nil || retract == nil {
		t.Fatalf("record: %v", err)
	}
	if _, again, err := Evidence(store).RecordRelocationUndoable("a/x.txt", "b/x.txt", "m", false); err != nil || again != nil {
		t.Fatalf("N2: a second identical record offered to retract the first: %v", err)
	}
	if err := retract(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(InstancePath(root, "relocations"), relocationEntryName(entry))); !os.IsNotExist(err) {
		t.Fatalf("N2: the retracted entry is still in the journal: %v", err)
	}
	dirEntry, _, err := Evidence(store).RecordRelocationUndoable("c", "b", "m", true)
	if err != nil || dirEntry.Kind != "directory" {
		t.Fatalf("N6: a directory move was not recorded as one: %+v %v", dirEntry, err)
	}
}

// Batch round 20, N3: a move back to a live path ends the chain there.
func TestAMoveBackResolvesToTheLivePath(t *testing.T) {
	root := relocationRepo(t)
	store := Store{Root: root}
	writeRelocated(t, root, "b/s.md", "spec")
	if _, err := Evidence(store).RecordRelocation("a/s.md", "b/s.md", "spec-format"); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	if err := os.Rename(filepath.Join(root, "b", "s.md"), filepath.Join(root, "a", "s.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence(store).RecordRelocation("b/s.md", "a/s.md", "spec-format"); err != nil {
		t.Fatal(err)
	}
	if got, err := Evidence(store).ResolveRelocatedPath("b/s.md"); err != nil || got != "a/s.md" {
		t.Fatalf("N3: the intermediate path did not resolve to the live one: %q %v", got, err)
	}
}

// Batch round 20, N4: the same move made twice from one HEAD writes the same
// bytes, so two branches that both made it merge without conflict.
func TestEqualMovesFromOneHeadWriteTheSameBytes(t *testing.T) {
	root := relocationRepo(t)
	store := Store{Root: root}
	writeRelocated(t, root, "b/x.txt", "x")
	entry, err := Evidence(store).RecordRelocation("a/x.txt", "b/x.txt", "m")
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(InstancePath(root, "relocations"), relocationEntryName(entry))
	first, _ := os.ReadFile(name)
	os.Remove(name)
	time.Sleep(1100 * time.Millisecond)
	if _, err := Evidence(store).RecordRelocation("a/x.txt", "b/x.txt", "m"); err != nil {
		t.Fatal(err)
	}
	if second, _ := os.ReadFile(name); string(first) != string(second) {
		t.Fatalf("N4: equal moves from one HEAD wrote different bytes:\n%s\n%s", first, second)
	}
}

// Batch round 20, N8: only a directory outside Git or an unborn HEAD is
// "nothing to record"; a HEAD that cannot be read is an error.
func TestAnUnreadableHeadIsNotAnAbsentHistory(t *testing.T) {
	if ok, err := RelocationRecordable(t.TempDir()); ok || err != nil {
		t.Fatalf("outside Git: %v %v", ok, err)
	}
	unborn := t.TempDir()
	exec.Command("git", "-C", unborn, "init", "-q").Run()
	if ok, err := RelocationRecordable(unborn); ok || err != nil {
		t.Fatalf("unborn HEAD: %v %v", ok, err)
	}
	root := relocationRepo(t)
	if ok, err := RelocationRecordable(root); !ok || err != nil {
		t.Fatalf("a commit: %v %v", ok, err)
	}
	objects := filepath.Join(root, ".git", "objects")
	if err := os.Chmod(objects, 0); err != nil {
		t.Skip(err)
	}
	defer os.Chmod(objects, 0o755)
	if os.Getuid() == 0 {
		t.Skip("root reads any directory")
	}
	if ok, err := RelocationRecordable(root); ok || err == nil {
		t.Fatalf("N8: an unreadable HEAD was taken for an absent history: %v %v", ok, err)
	}
}

// Batch round 23, N501: a writable path rewritten between two moves still
// resolves to the end of its chain; a content-bound read still refuses it.
func TestAWritablePathRewrittenBetweenMovesResolves(t *testing.T) {
	root := relocationRepo(t)
	store := Store{Root: root}
	writeRelocated(t, root, "b/results.json", "one")
	if _, err := Evidence(store).RecordRelocation("a/results.json", "b/results.json", "m"); err != nil {
		t.Fatal(err)
	}
	writeRelocated(t, root, "c/results.json", "two")
	if err := os.Remove(filepath.Join(root, "b", "results.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence(store).RecordRelocation("b/results.json", "c/results.json", "m"); err != nil {
		t.Fatal(err)
	}
	if got, err := Evidence(store).ResolveRelocatedWritablePath("a/results.json"); err != nil || got != "c/results.json" {
		t.Fatalf("N501: a rewritten writable path did not resolve: %q %v", got, err)
	}
	if _, err := Evidence(store).ResolveRelocatedPath("a/results.json"); err == nil {
		t.Fatal("N501: a content-bound read accepted two contents")
	}
}
