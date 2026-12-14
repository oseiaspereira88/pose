//go:build linux || darwin

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 43, knowledge Rotate13: an archive rotated after the move,
// with a namesake put in its new directory, keeps the moved original in the
// rotated one. When the undo fails, the original is renamed out of what a
// purge reads through the directory the move reached; the namesake is left
// as it is, and the guard goes only once the original is kept.
func TestARotatedArchiveKeepsTheOriginalNotItsNamesake(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only directory")
	}
	root, note := archiveFixture(t)
	original, err := os.ReadFile(note)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(note)
	archive := filepath.Join(dir, "archive")
	rotated := archive + "-old"
	target := filepath.Join(archive, filepath.Base(note))
	journal := posemodel.InstancePath(root, "relocations")
	afterArchiveMove = func() {
		if err := os.Rename(archive, rotated); err != nil {
			t.Fatal(err)
		}
		os.Mkdir(archive, 0o755)
		os.WriteFile(target, []byte("namesake\n"), 0o644)
		os.WriteFile(note, []byte("saved again\n"), 0o644)
		os.RemoveAll(journal)
		os.WriteFile(journal, []byte("not a journal\n"), 0o644)
		os.Chmod(dir, 0o500)
	}
	err = archiveRecorded(root, note, target, "knowledge-archive")
	afterArchiveMove = nil
	os.Chmod(dir, 0o755)
	if err == nil || !strings.Contains(err.Error(), "which no purge takes") {
		t.Fatalf("Rotate13: the kept original was not said: %v", err)
	}
	if raw, _ := os.ReadFile(target); string(raw) != "namesake\n" {
		t.Fatalf("Rotate13: the namesake in the new archive was moved: %q", raw)
	}
	entries, _ := os.ReadDir(rotated)
	kept := false
	for _, e := range entries {
		if e.Name() == filepath.Base(note) {
			t.Fatalf("Rotate13: the original is left at its archive name in the rotated directory")
		}
		if raw, _ := os.ReadFile(filepath.Join(rotated, e.Name())); string(raw) == string(original) && strings.Contains(e.Name(), ".unjournaled-") {
			kept = true
		}
	}
	if !kept {
		t.Fatalf("Rotate13: the original was not kept in the rotated directory: %v", entries)
	}
}
