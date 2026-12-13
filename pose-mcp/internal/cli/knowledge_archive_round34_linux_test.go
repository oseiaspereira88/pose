//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
