package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// archiveMoves are the moves under test: the platform's and the portable
// one, which other systems use.
var archiveMoves = map[string]func(*os.Root, string, string) (archiveMove, error){
	"platform": func(p *os.Root, from, to string) (archiveMove, error) { return moveArchive(p, from, to, "") },
	"portable": func(p *os.Root, from, to string) (archiveMove, error) { return portableArchiveMove(p, from, to, "") },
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
	t.Parallel()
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
	var aside error
	betweenArchiveRecordAndCheck = func() {
		aside = os.Rename(archive, filepath.Join(root, "archive-aside"))
		os.MkdirAll(archive, 0o755)
	}
	defer func() { betweenArchiveRecordAndCheck = nil }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	// A held archive cannot be renamed aside: the move stands (batch round
	// 39, knowledge Windows9).
	if aside != nil {
		if err != nil {
			t.Fatalf("Windows9: a held archive did not stand: %v", err)
		}
		return
	}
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

// Batch round 37, knowledge Rollback7: a name the journal's resolver
// refuses is not moved at all.
func TestABracketedNameIsNotArchived(t *testing.T) {
	t.Parallel()
	root, _ := archiveFixture(t)
	note := filepath.Join(root, ".pose", "knowledge", "2020-01-01-[audit].md")
	if err := os.WriteFile(note, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(note))
	if err := archiveRecorded(root, note, to, "knowledge-archive"); err == nil || !strings.Contains(err.Error(), "nothing was moved") {
		t.Fatalf("Rollback7: a bracketed name was archived: %v", err)
	}
	if _, err := os.Lstat(note); err != nil {
		t.Fatalf("Rollback7: the file left its place: %v", err)
	}
}

// Batch round 37, knowledge Length7: a name that fits its directories is
// archived whatever its length; the claim name does not grow with it.
func TestALongNameIsArchived(t *testing.T) {
	t.Parallel()
	root, _ := archiveFixture(t)
	note := filepath.Join(root, ".pose", "knowledge", "2020-01-01-"+strings.Repeat("a", 240)+".md")
	if err := os.WriteFile(note, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(note))
	if err := archiveRecorded(root, note, to, "knowledge-archive"); err != nil {
		t.Fatalf("Length7: a long name was refused: %v", err)
	}
	if _, err := os.Lstat(to); err != nil {
		t.Fatalf("Length7: the file is not archived: %v", err)
	}
}

// Batch round 37, knowledge Rollback7: an entry retracted because it no
// longer resolves moves the still-held file back.
func TestARetractedArchiveIsMovedBack(t *testing.T) {
	root, note := archiveFixture(t)
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	// Where the move holds its parents so they cannot be renamed, as on
	// Windows, the archive stays where it is and the move stands (batch
	// round 39, knowledge Windows9).
	var aside error
	betweenArchiveRecordAndCheck = func() {
		aside = os.Rename(archive, filepath.Join(root, "archive-aside"))
		os.MkdirAll(archive, 0o755)
	}
	defer func() { betweenArchiveRecordAndCheck = nil }()
	err := archiveRecorded(root, note, filepath.Join(archive, filepath.Base(note)), "knowledge-archive")
	if aside != nil {
		if err != nil {
			t.Fatalf("Windows9: a held archive did not stand: %v", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), "move undone") {
		t.Fatalf("Rollback7: a retracted archive stayed moved: %v", err)
	}
	if _, err := os.Lstat(note); err != nil {
		t.Fatalf("Rollback7: the file is not back: %v", err)
	}
}

// Batch round 38, knowledge InPlace8: an archived note only touched after
// its entry was published is the same object: the retracted move is
// undone, so its only copy is not left unjournaled.
func TestATouchedArchiveIsMovedBack(t *testing.T) {
	root, note := archiveFixture(t)
	to := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(note))
	betweenArchiveRecordAndCheck = func() {
		later := time.Now().Add(time.Hour)
		os.Chtimes(to, later, later)
	}
	defer func() { betweenArchiveRecordAndCheck = nil }()
	err := archiveRecorded(root, note, to, "knowledge-archive")
	if err == nil || !strings.Contains(err.Error(), "move undone") {
		t.Fatalf("InPlace8: a touched archive stayed moved: %v", err)
	}
	if _, err := os.Lstat(note); err != nil {
		t.Fatalf("InPlace8: the note is not back: %v", err)
	}
}
