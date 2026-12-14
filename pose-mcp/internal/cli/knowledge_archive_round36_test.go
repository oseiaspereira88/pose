package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// archiveMoves are the moves under test: the platform's and the portable
// one, which other systems use.
var archiveMoves = map[string]func(*os.Root, string, string) (archiveMove, error){
	"platform": moveArchive,
	"portable": portableArchiveMove,
}

// Batch round 36, knowledge Source6: a save that replaced the source after
// its identity was taken is put back, never archived.
func TestASavedSourceIsNotArchived(t *testing.T) {
	for name, move := range archiveMoves {
		t.Run(name, func(t *testing.T) {
			root, note := archiveFixture(t)
			os.MkdirAll(filepath.Join(root, ".pose", "knowledge", "archive"), 0o755)
			project, err := os.OpenRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			defer project.Close()
			relFrom, _ := projectRel(root, note)
			relTo := ".pose/knowledge/archive/" + filepath.Base(note)
			archiveBeforeClaim = func() {
				saved := note + ".saved"
				os.WriteFile(saved, []byte("saved\n"), 0o644)
				os.Rename(saved, note)
			}
			defer func() { archiveBeforeClaim = nil }()
			if m, err := move(project, relFrom, relTo); err == nil {
				m.release()
				t.Fatal("Source6: a replaced source was archived")
			}
			if raw, _ := os.ReadFile(note); string(raw) != "saved\n" {
				t.Fatalf("Source6: the save is not at its name: %q", raw)
			}
			if _, err := os.Lstat(filepath.Join(root, relTo)); !os.IsNotExist(err) {
				t.Fatal("Source6: something was archived")
			}
		})
	}
}

// Batch round 36, knowledge Undo6 and Portable6: each move hashes and
// checks the moved object, and its undo leaves a replacement at the
// destination in place.
func TestEachArchiveMoveIsBoundToTheMovedObject(t *testing.T) {
	for name, move := range archiveMoves {
		t.Run(name, func(t *testing.T) {
			root, note := archiveFixture(t)
			os.MkdirAll(filepath.Join(root, ".pose", "knowledge", "archive"), 0o755)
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
			if !strings.HasPrefix(m.digest, "sha256:") || m.stillMoved == nil || m.stillMoved() != nil {
				t.Fatalf("Portable6: the move is not bound to its object: %q", m.digest)
			}
			to := filepath.Join(root, relTo)
			os.Rename(to, filepath.Join(root, "aside.md"))
			os.WriteFile(to, []byte("unrelated\n"), 0o644)
			if m.stillMoved() == nil {
				t.Fatal("Portable6: a replacement passed as the moved object")
			}
			if m.undo() == nil {
				t.Fatal("Undo6: the undo moved a replacement back")
			}
			if raw, _ := os.ReadFile(to); string(raw) != "unrelated\n" {
				t.Fatal("Undo6: the replacement was not left in place")
			}
			if _, err := os.Lstat(note); !os.IsNotExist(err) {
				t.Fatal("Undo6: something was moved back to the source")
			}
		})
	}
}

// Batch round 36, knowledge Directory6: an archive directory renamed aside
// and recreated after the move leaves an entry that does not resolve, which
// is retracted.
func TestARecreatedArchiveDirectoryIsNotJournaled(t *testing.T) {
	root, note := archiveFixture(t)
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(archive, filepath.Base(note))
	betweenArchiveRecordAndCheck = func() {
		os.Rename(archive, filepath.Join(root, "archive-aside"))
		os.MkdirAll(archive, 0o755)
	}
	defer func() { betweenArchiveRecordAndCheck = nil }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	if err == nil || !strings.Contains(err.Error(), "retracted") {
		t.Fatalf("Directory6: an emptied archive path stayed journaled: %v", err)
	}
	entries, _ := os.ReadDir(posemodel.InstancePath(root, "relocations"))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			t.Fatalf("Directory6: the journal still names the move: %s", e.Name())
		}
	}
}
