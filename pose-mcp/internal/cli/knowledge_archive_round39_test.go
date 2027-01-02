package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 39, knowledge Save9: a save that recreates the source after
// the move is journaled leaves the original beside it under a recovery
// name, out of the archive, and the entry is retracted only once it is.
func TestARecreatedSourceKeepsTheOriginalBesideIt(t *testing.T) {
	root, note := archiveFixture(t)
	original, _ := os.ReadFile(note)
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	to := filepath.Join(archive, filepath.Base(note))
	betweenArchiveRecordAndCheck = func() {
		os.WriteFile(note, []byte("saved again\n"), 0o644)
	}
	defer func() { betweenArchiveRecordAndCheck = nil }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	if err == nil || !strings.Contains(err.Error(), "beside the file saved") {
		t.Fatalf("Save9: the original was not put beside the save: %v", err)
	}
	if saved, _ := os.ReadFile(note); string(saved) != "saved again\n" {
		t.Fatalf("Save9: the save was replaced: %q", saved)
	}
	if _, err := os.Lstat(to); !os.IsNotExist(err) {
		t.Fatalf("Save9: the original stayed in the archive a purge empties: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(note), "2020-01-01-note-old.recovered-*.md"))
	if len(matches) != 1 {
		t.Fatalf("Save9: no recovery copy beside the source: %v", matches)
	}
	if got, _ := os.ReadFile(matches[0]); string(got) != string(original) {
		t.Fatalf("Save9: the recovery copy is not the original: %q", got)
	}
}

// Batch round 39, knowledge Save9: each move's undo puts the original
// beside a save that recreated its source, and says where.
func TestEachUndoLandsBesideARecreatedSource(t *testing.T) {
	t.Parallel()
	for name, move := range archiveMoves {
		t.Run(name, func(t *testing.T) {
			root, note := archiveFixture(t)
			original, _ := os.ReadFile(note)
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
			if err := m.undo(); err != nil {
				t.Fatalf("Save9: the undo failed over a recreated source: %v", err)
			}
			landed := m.landed()
			if landed == relFrom || !strings.Contains(landed, ".recovered-") || filepath.Dir(landed) != filepath.Dir(relFrom) {
				t.Fatalf("Save9: the undo landed at %q", landed)
			}
			if got, _ := os.ReadFile(filepath.Join(root, landed)); string(got) != string(original) {
				t.Fatalf("Save9: the recovery copy is not the original: %q", got)
			}
			if saved, _ := os.ReadFile(note); string(saved) != "saved again\n" {
				t.Fatalf("Save9: the save was replaced: %q", saved)
			}
		})
	}
}
