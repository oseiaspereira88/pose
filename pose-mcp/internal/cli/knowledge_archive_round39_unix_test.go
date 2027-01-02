//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 39, knowledge Save9: when the original cannot be moved back
// at all, its journal entry stays, the only record of where it lies.
func TestAnUndoThatFailsKeepsTheEntry(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only directory")
	}
	root, note := archiveFixture(t)
	dir := filepath.Dir(note)
	to := filepath.Join(dir, "archive", filepath.Base(note))
	betweenArchiveRecordAndCheck = func() {
		os.WriteFile(note, []byte("saved again\n"), 0o644)
		os.Chmod(dir, 0o500)
	}
	defer func() { betweenArchiveRecordAndCheck = nil; os.Chmod(dir, 0o755) }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	os.Chmod(dir, 0o755)
	if err == nil || !strings.Contains(err.Error(), "journal entry stays") {
		t.Fatalf("Save9: a failed undo did not keep its entry: %v", err)
	}
	if _, err := os.Lstat(to); err != nil {
		t.Fatalf("Save9: the original is not where its entry says: %v", err)
	}
	entries, err := posemodel.Evidence(posemodel.Store{Root: root}).ReadRelocations()
	if err != nil {
		t.Fatal(err)
	}
	relTo, _ := projectRel(root, to)
	kept := false
	for _, e := range entries {
		if e.To == relTo {
			kept = true
		}
	}
	if !kept {
		t.Fatalf("Save9: the entry was retracted while the original stayed archived: %+v", entries)
	}
}

// Batch round 39, knowledge Recovery9: an undo that finds both the source
// and the recovery name taken says both.
func TestAnUndoNamesBothTakenNames(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only directory")
	}
	for name, move := range archiveMoves {
		t.Run(name, func(t *testing.T) {
			root, note := archiveFixture(t)
			project, err := os.OpenRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			defer project.Close()
			relFrom, _ := projectRel(root, note)
			relTo := ".pose/knowledge/archive/" + filepath.Base(note)
			m, err := move(project, relFrom, relTo)
			if err != nil {
				t.Fatal(err)
			}
			defer m.release()
			os.WriteFile(note, []byte("saved again\n"), 0o644)
			dir := filepath.Dir(note)
			os.Chmod(dir, 0o500)
			defer os.Chmod(dir, 0o755)
			err = m.undo()
			os.Chmod(dir, 0o755)
			if err == nil || !strings.Contains(err.Error(), "recovery name") {
				t.Fatalf("Recovery9: the recovery name's failure was not said: %v", err)
			}
		})
	}
}
