//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 33, N1: an archive directory that is a link is refused at
// archive time, so no move is journaled under an alias the purge would not
// resolve.
func TestArchivingThroughALinkedArchiveIsRefused(t *testing.T) {
	t.Parallel()
	root, note := archiveFixture(t)
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	reports := filepath.Join(root, ".pose", "reports", "archive")
	if err := os.MkdirAll(reports, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Remove(archive)
	if err := os.Symlink("../reports/archive", archive); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(archive, filepath.Base(note))
	if err := archiveRecorded(root, note, to, "knowledge-archive"); err == nil {
		t.Fatal("N1: a note was archived through a linked archive directory")
	}
	if _, err := os.Stat(note); err != nil {
		t.Fatalf("N1: the note moved: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(reports, filepath.Base(note))); err == nil {
		t.Fatal("N1: the note reached the link's target")
	}
}
