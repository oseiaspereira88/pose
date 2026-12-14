//go:build unix

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 40, knowledge Access10: an archive that cannot be inspected
// after publication proves no replacement: the entry stays, so a purge
// never takes the moved note for an unjournaled report.
func TestAnArchiveThatCannotBeInspectedKeepsItsEntry(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root searches a directory without search permission")
	}
	root, note := archiveFixture(t)
	to := filepath.Join(filepath.Dir(note), "archive", filepath.Base(note))
	archive := filepath.Dir(to)
	betweenArchiveRecordAndCheck = func() {
		os.WriteFile(to+".touch", nil, 0o644)
		os.Chmod(archive, 0o600)
	}
	defer func() { betweenArchiveRecordAndCheck = nil; os.Chmod(archive, 0o755) }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	os.Chmod(archive, 0o755)
	if err == nil || !strings.Contains(err.Error(), "journal entry stays") {
		t.Fatalf("Access10: an archive that could not be inspected lost its entry: %v", err)
	}
	if _, err := os.Lstat(to); err != nil {
		t.Fatalf("Access10: the moved note is not where its entry says: %v", err)
	}
	entries, err := posemodel.Store{Root: root}.ReadRelocations()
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
		t.Fatalf("Access10: the entry was retracted: %+v", entries)
	}
}

// Batch round 40, knowledge Access10: the same holds when the archive can
// no longer be inspected as its published entry is resolved.
func TestAnArchiveUninspectableAtResolutionKeepsItsEntry(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root searches a directory without search permission")
	}
	root, note := archiveFixture(t)
	to := filepath.Join(filepath.Dir(note), "archive", filepath.Base(note))
	archive := filepath.Dir(to)
	beforeArchiveResolve = func() { os.Chmod(archive, 0o600) }
	defer func() { beforeArchiveResolve = nil; os.Chmod(archive, 0o755) }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	os.Chmod(archive, 0o755)
	if err == nil || !strings.Contains(err.Error(), "journal entry stays") {
		t.Fatalf("Access10: an archive uninspectable at resolution lost its entry: %v", err)
	}
	if _, err := os.Lstat(to); err != nil {
		t.Fatalf("Access10: the moved note is not where its entry says: %v", err)
	}
}

// Batch round 40, knowledge Access10: only another object at the archive's
// name is a replacement, in every move.
func TestOnlyAnotherObjectIsAReplacement(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root searches a directory without search permission")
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
			archive := filepath.Join(root, ".pose", "knowledge", "archive")
			os.Chmod(archive, 0o600)
			held := m.held()
			os.Chmod(archive, 0o755)
			if held == nil || errors.Is(held, errArchiveReplaced) {
				t.Fatalf("Access10: an archive that cannot be inspected reads as %v", held)
			}
			to := filepath.Join(root, filepath.FromSlash(relTo))
			os.Rename(to, to+".aside")
			os.WriteFile(to, []byte("another\n"), 0o644)
			if held := m.held(); !errors.Is(held, errArchiveReplaced) {
				t.Fatalf("Access10: another object at the name reads as %v", held)
			}
		})
	}
}

// Batch round 40, knowledge Where10: an undo before publication says where
// the original went when a save took its name.
func TestAnUndoBeforePublicationSaysWhereTheOriginalWent(t *testing.T) {
	root, note := archiveFixture(t)
	to := filepath.Join(filepath.Dir(note), "archive", filepath.Base(note))
	journal := posemodel.InstancePath(root, "relocations")
	afterArchiveMove = func() {
		os.WriteFile(note, []byte("saved again\n"), 0o644)
		os.RemoveAll(journal)
		os.MkdirAll(filepath.Dir(journal), 0o755)
		os.WriteFile(journal, []byte("not a journal\n"), 0o644)
	}
	defer func() { afterArchiveMove = nil }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	if err == nil || !strings.Contains(err.Error(), "the move was undone to ") || !strings.Contains(err.Error(), ".recovered-") {
		t.Fatalf("Where10: the undo did not say where the original went: %v", err)
	}
}
