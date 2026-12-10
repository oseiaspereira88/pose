package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 23, N6Fingerprint: a file is left out of a source's
// fingerprint by its place, not by its name alone.
func TestTheFingerprintLeavesOutByPlaceNotByName(t *testing.T) {
	root := t.TempDir()
	specs := filepath.Join(root, ".pose", "specs")
	os.MkdirAll(filepath.Join(specs, "nested"), 0o755)
	for _, name := range []string{".authority-transfer.lock", ".relocation.x.tmp", "nested/.authority-transfer.lock"} {
		os.WriteFile(filepath.Join(specs, name), []byte("one\n"), 0o644)
	}
	before, err := layoutFingerprint(specs)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".authority-transfer.lock", ".relocation.x.tmp", "nested/.authority-transfer.lock"} {
		os.WriteFile(filepath.Join(specs, name), []byte("two\n"), 0o644)
		after, err := layoutFingerprint(specs)
		if err != nil || after == before {
			t.Fatalf("a change to %s, outside its place, left the fingerprint the same: %v", name, err)
		}
		before = after
	}
	// At its place, the lock is still left out.
	transfers := filepath.Join(root, ".pose", "transfers")
	os.MkdirAll(transfers, 0o755)
	os.WriteFile(filepath.Join(transfers, "t.json"), []byte("{}\n"), 0o644)
	base, _ := layoutFingerprint(transfers)
	os.WriteFile(filepath.Join(transfers, ".authority-transfer.lock"), []byte("held\n"), 0o644)
	if held, err := layoutFingerprint(transfers); err != nil || held != base {
		t.Fatalf("the lock at its place moved the fingerprint: %v", err)
	}
}

// Batch round 23, N6Preview: the preview lists what the apply would refuse
// before its first move.
func TestThePreviewListsWhatTheApplyWouldRefuse(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose", "specs"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "specs", "a.md"), []byte("a\n"), 0o644)
	// A .gitignore that is not a regular file stops the ignore rewrite.
	os.MkdirAll(filepath.Join(root, ".gitignore"), 0o755)
	plan, err := Store{Root: root}.PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Moves) == 0 {
		t.Fatalf("nothing to move: %+v", plan)
	}
	found := false
	for _, c := range plan.Conflicts {
		if len(c) > 13 && c[:13] == "ignore rules:" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the preview did not list the ignore rewrite the apply refuses: %v", plan.Conflicts)
	}
}
