//go:build linux

package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 34, knowledge Move4: an archive directory replaced by a link
// after the parents were checked is not followed: the move is refused and
// the note stays, never reaching the link's target.
func TestAnArchiveReplacedByALinkAfterTheCheckIsNotFollowed(t *testing.T) {
	root, note := archiveFixture(t)
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	reports := filepath.Join(root, ".pose", "reports", "archive")
	if err := os.MkdirAll(reports, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	betweenArchiveCheckAndMove = func() {
		os.Remove(archive)
		if err := os.Symlink("../reports/archive", archive); err != nil {
			t.Error(err)
		}
	}
	defer func() { betweenArchiveCheckAndMove = nil }()
	to := filepath.Join(archive, filepath.Base(note))
	// The pinned parent refuses the link before anything moves; the
	// check after the move is a second line, not the one relied on.
	if err := archiveRecorded(root, note, to, "knowledge-archive"); err == nil || !strings.Contains(err.Error(), "nothing was moved") {
		t.Fatalf("Move4: an archive swapped for a link was followed: %v", err)
	}
	if _, err := os.Stat(note); err != nil {
		t.Fatalf("Move4: the note moved: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(reports, filepath.Base(note))); err == nil {
		t.Fatal("Move4: the note reached the link's target")
	}
}

// Batch round 34, knowledge Encoding4: a file whose name is not valid
// UTF-8 is not moved: the journal could not record it faithfully.
func TestANonUTF8NameIsNotArchived(t *testing.T) {
	t.Parallel()
	root, _ := archiveFixture(t)
	odd := filepath.Join(root, ".pose", "knowledge", "2020-01-01-note-\xff.md")
	if err := os.WriteFile(odd, []byte("---\ntype: note\nslug: odd\nexpires_at: 2020-02-01\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(odd))
	if err := archiveRecorded(root, odd, to, "knowledge-archive"); err == nil || !strings.Contains(err.Error(), "not valid UTF-8") {
		t.Fatalf("Encoding4: a non-UTF-8 name was archived: %v", err)
	}
	if _, err := os.Lstat(odd); err != nil {
		t.Fatalf("Encoding4: the file moved: %v", err)
	}
}

// Batch round 35, knowledge Identity5: a destination another writer
// replaces once the move is journaled is not left resolving the old path:
// the entry is retracted and the replacement left in place.
func TestAReplacedArchiveIsNotJournaled(t *testing.T) {
	root, note := archiveFixture(t)
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(archive, filepath.Base(note))
	betweenArchiveRecordAndCheck = func() {
		os.Rename(to, filepath.Join(root, "aside.md"))
		os.WriteFile(to, []byte("unrelated\n"), 0o644)
	}
	defer func() { betweenArchiveRecordAndCheck = nil }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	if err == nil || !strings.Contains(err.Error(), "retracted") {
		t.Fatalf("Identity5: a replaced archive stayed journaled: %v", err)
	}
	if raw, _ := os.ReadFile(to); string(raw) != "unrelated\n" {
		t.Fatal("Identity5: the replacement was not left in place")
	}
	entries, err := os.ReadDir(posemodel.InstancePath(root, "relocations"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			t.Fatalf("Identity5: the journal still names the move: %s", e.Name())
		}
	}
}

// Batch round 35, knowledge Identity5: the undo moves back only the moved
// object; a replacement at the destination stays, and the undo fails.
func TestTheArchiveUndoMovesOnlyTheMovedObject(t *testing.T) {
	t.Parallel()
	root, note := archiveFixture(t)
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	relFrom, _ := projectRel(root, note)
	relTo := ".pose/knowledge/archive/" + filepath.Base(note)
	original, _ := os.ReadFile(note)
	sum := sha256.Sum256(original)
	move, err := moveArchive(project, relFrom, relTo, "")
	if err != nil {
		t.Fatal(err)
	}
	defer move.release()
	if move.digest != "sha256:"+hex.EncodeToString(sum[:]) {
		t.Fatalf("Identity5: the move's digest is not the moved object's: %q", move.digest)
	}
	to := filepath.Join(root, filepath.FromSlash(relTo))
	os.Rename(to, filepath.Join(root, "aside.md"))
	os.WriteFile(to, []byte("unrelated\n"), 0o644)
	if err := move.undo(); err == nil {
		t.Fatal("Identity5: the undo reported success over a replacement")
	}
	if _, err := os.Lstat(note); err == nil {
		t.Fatal("Identity5: the replacement was moved back to the note's path")
	}
	if raw, _ := os.ReadFile(to); string(raw) != "unrelated\n" {
		t.Fatal("Identity5: the replacement left the destination")
	}
}
