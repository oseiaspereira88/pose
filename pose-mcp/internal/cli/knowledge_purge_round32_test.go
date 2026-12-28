package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 32, N5: a removal that fails is not printed as PURGED, and
// a journal that cannot be read is said as such, not as a resolution.
func TestAPurgeSaysWhatReallyHappened(t *testing.T) {
	root, _ := archiveFixture(t)
	stuck := filepath.Join(root, ".pose", "knowledge", "archive", "stuck.md")
	if err := os.MkdirAll(filepath.Join(stuck, "inner"), 0o755); err != nil { // a non-empty directory cannot be removed
		t.Fatal(err)
	}
	var err error
	// What is not one regular file is kept before any removal, said, since
	// a purge removes only the object it judged (batch round 41, knowledge
	// Identity11).
	if label, note := purgeLabel(root, stuck, true, &err); label != "KEPT" || note == "" {
		t.Fatalf("N5: a failed removal read %q %q (%v)", label, note, err)
	}
	journal := posemodel.InstancePath(root, "relocations")
	if err := os.MkdirAll(journal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(journal, "broken.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if label, note := purgeLabel(root, stuck, false, &err); label != "KEPT" || !strings.Contains(note, "cannot be read") || strings.Contains(note, "resolves a recorded path") {
		t.Fatalf("N5: an unreadable journal read as a resolution: %q %q", label, note)
	}
}

// Batch round 32, N6: the journal's chains are resolved once per journal
// content, not once per purge candidate.
func TestThePurgeResolvesTheJournalOncePerContent(t *testing.T) {
	root, note := archiveFixture(t)
	to := filepath.Join(root, ".pose", "knowledge", "archive")
	if err := archiveRecorded(root, note, filepath.Join(to, filepath.Base(note)), "knowledge-archive"); err != nil {
		t.Fatal(err)
	}
	first, _ := journaled(root, filepath.Join(to, "a.md"))
	cached := journalResolved.resolved
	second, _ := journaled(root, filepath.Join(to, "b.md"))
	if first || second || len(cached) == 0 {
		t.Fatalf("unexpected hold: %v %v %v", first, second, cached)
	}
	journalResolved.resolved[filepath.ToSlash(filepath.Join(".pose", "knowledge", "archive", "c.md"))] = true
	if held, _ := journaled(root, filepath.Join(to, "c.md")); !held {
		t.Fatal("N6: the journal was resolved again for an unchanged content")
	}
}

// Batch round 32, N9: taking the archive lock leaves the checkout clean.
func TestTheArchiveLockLeavesTheCheckoutClean(t *testing.T) {
	root, _ := archiveFixture(t)
	release, err := lockKnowledgeArchive(root)
	if err != nil {
		t.Fatal(err)
	}
	release()
	out, err := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all").Output()
	if err != nil || strings.TrimSpace(string(out)) != "" {
		t.Fatalf("N9: the lock dirtied the checkout: %q %v", out, err)
	}
}

// Batch round 32, N1: a file under a directory the journal moved is held
// with its directory; N2: a file reached through a linked parent is kept.
func TestAMovedDirectoryHoldsItsChildrenAndALinkedParentIsKept(t *testing.T) {
	root, _ := archiveFixture(t)
	old := filepath.Join(root, "old-reports")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "2020-01-01-x.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(root, ".pose", "knowledge", "archive", "reports")
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	if _, _, err := posemodel.Evidence((posemodel.Store{Root: root})).RecordRelocationUndoable("old-reports", ".pose/knowledge/archive/reports", "layout-migration", true); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(moved, "2020-01-01-x.md")
	if held, why := journaled(root, child); !held || !strings.Contains(why, "moved its directory") {
		t.Fatalf("N1: a child of a moved directory is not held: %v %q", held, why)
	}
	var err error
	if label, _ := purgeLabel(root, child, true, &err); label != "KEPT" {
		t.Fatalf("N1: a child of a moved directory was %s", label)
	}
	if _, serr := os.Stat(child); serr != nil {
		t.Fatalf("N1: the child is gone: %v", serr)
	}
	link := filepath.Join(root, "linked")
	if err := os.Symlink(filepath.Join(root, ".pose", "knowledge", "archive"), link); err != nil {
		t.Skip(err)
	}
	other := filepath.Join(root, ".pose", "knowledge", "archive", "2020-01-02-y.md")
	if err := os.WriteFile(other, []byte("y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if label, note := purgeLabel(root, filepath.Join(link, "2020-01-02-y.md"), true, &err); label != "KEPT" || !strings.Contains(note, "is a link") {
		t.Fatalf("N2: a purge through a linked parent read %q %q", label, note)
	}
	if _, serr := os.Stat(other); serr != nil {
		t.Fatalf("N2: the note is gone: %v", serr)
	}
}

// Batch round 32, N3: before the first commit the archive is refused and
// nothing moves, since the move could not be recorded.
func TestAnUnrecordableArchiveMovesNothing(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	from := filepath.Join(root, "note.md")
	if err := os.WriteFile(from, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(root, "archive", "note.md")
	os.MkdirAll(filepath.Dir(to), 0o755)
	if err := archiveRecorded(root, from, to, "knowledge-archive"); err == nil || !strings.Contains(err.Error(), "nothing was moved") {
		t.Fatalf("N3: an unrecordable move: %v", err)
	}
	if _, err := os.Stat(from); err != nil {
		t.Fatalf("N3: the file moved: %v", err)
	}
}

// purgeLabel is purgeLabelIf for the object at path when it is read, as a
// caller judges it.
func purgeLabel(root, path string, apply bool, err *error) (string, string) {
	judged, _ := os.Lstat(path)
	return purgeLabelIf(root, path, apply, err, judged, nil)
}
