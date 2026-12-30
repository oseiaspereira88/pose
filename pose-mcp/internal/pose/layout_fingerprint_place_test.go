package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	before, err := layoutFingerprint(specs, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".authority-transfer.lock", ".relocation.x.tmp", "nested/.authority-transfer.lock"} {
		os.WriteFile(filepath.Join(specs, name), []byte("two\n"), 0o644)
		after, err := layoutFingerprint(specs, "")
		if err != nil || after == before {
			t.Fatalf("a change to %s, outside its place, left the fingerprint the same: %v", name, err)
		}
		before = after
	}
	// At its place, the lock is still left out.
	transfers := filepath.Join(root, ".pose", "transfers")
	os.MkdirAll(transfers, 0o755)
	os.WriteFile(filepath.Join(transfers, "t.json"), []byte("{}\n"), 0o644)
	base, _ := layoutFingerprint(transfers, layoutFamilyTransfers)
	os.WriteFile(filepath.Join(transfers, ".authority-transfer.lock"), []byte("held\n"), 0o644)
	if held, err := layoutFingerprint(transfers, layoutFamilyTransfers); err != nil || held != base {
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
	plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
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

// Batch round 24, N7-FingerprintFamily: a moved child named transfers or
// relocations is content: its lock-named or staging-named files count.
func TestAChildNamedLikeAFamilyIsFingerprintedAsContent(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, ".pose", "transfers", "relocations")
	os.MkdirAll(child, 0o755)
	os.WriteFile(filepath.Join(child, "a.json"), []byte("{}\n"), 0o644)
	before, err := layoutFingerprint(child, layoutFamilyOf("transfers/relocations"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(child, ".relocation.x.tmp"), []byte("content\n"), 0o644)
	if after, err := layoutFingerprint(child, layoutFamilyOf("transfers/relocations")); err != nil || after == before {
		t.Fatalf("a staging-named file in a child named relocations was left out: %v", err)
	}
}

// Batch round 24, N7-PreviewEmpty: a layout-1 instance with nothing to move
// still has its ignore rewrite checked by the preview, as the apply does.
func TestAnEmptyPreviewListsTheIgnoreConflict(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	os.MkdirAll(filepath.Join(root, ".gitignore"), 0o755)
	plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range plan.Conflicts {
		if len(c) > 13 && c[:13] == "ignore rules:" {
			found = true
		}
	}
	if len(plan.Moves) != 0 || !found {
		t.Fatalf("an empty preview did not list the ignore conflict: %+v", plan)
	}
}

// Batch round 24, N7-PreviewIncoming: a journal record that sends another
// source to a move's destination is listed by the preview, as the final
// verification would refuse it.
func TestThePreviewListsAnIncomingJournalConflict(t *testing.T) {
	root := layoutFixture(t)
	plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	var move LayoutMove
	for _, m := range plan.Moves {
		if m.From != ".pose/relocations" {
			move = m
			break
		}
	}
	commit, err := relocationCommit(root)
	if err != nil {
		t.Fatal(err)
	}
	entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: ".pose/other", To: move.To, Digest: RelocationDirectoryDigest, Operation: "m", At: "2026-12-01T00:00:00Z", Kind: "directory", Commit: commit}
	raw, _ := json.Marshal(entry)
	os.MkdirAll(filepath.Join(root, ".pose", "relocations"), 0o755)
	if err := os.WriteFile(filepath.Join(root, ".pose", "relocations", relocationEntryName(entry)), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err = LayoutFor(Store{Root: root}).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range plan.Conflicts {
		if strings.HasPrefix(c, "journal: ") && strings.Contains(c, "already receives") {
			return
		}
	}
	t.Fatalf("the preview did not list the incoming conflict: %v", plan.Conflicts)
}
