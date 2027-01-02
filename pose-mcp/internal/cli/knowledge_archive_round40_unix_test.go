//go:build unix

package cli

import (
	"bytes"
	"time"

	"errors"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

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
	t.Parallel()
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

// Batch round 40, knowledge Long10: a name near the limit still has a
// recovery name, cut at a whole character.
func TestARecoveryNameFitsTheLimit(t *testing.T) {
	t.Parallel()
	for _, name := range []string{strings.Repeat("a", 251) + ".md", strings.Repeat("é", 125) + ".md", strings.Repeat("b", 255)} {
		for _, got := range []string{archiveRecoveryName(name), archiveKeptName(name)} {
			if len(got) > archiveNameMax || !utf8.ValidString(got) {
				t.Fatalf("Long10: %d bytes, valid %v: %q", len(got), utf8.ValidString(got), got)
			}
		}
		if strings.HasSuffix(archiveKeptName(name), ".md") {
			t.Fatal("Long10: a kept name is one a purge reads")
		}
	}
}

// Batch round 40, knowledge Long10: with a long name, a save in its place
// sends the original beside it; when even that fails, the original is
// kept in the archive under a name no purge takes.
func TestALongNamedOriginalIsNeverLeftToAPurge(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only directory")
	}
	for _, blocked := range []bool{false, true} {
		root, _ := archiveFixture(t)
		dir := filepath.Join(root, ".pose", "knowledge")
		note := filepath.Join(dir, "2020-01-01-"+strings.Repeat("n", 238)+".md")
		os.WriteFile(note, []byte("---\nexpires_at: 2020-02-01\n---\n"), 0o644)
		to := filepath.Join(dir, "archive", filepath.Base(note))
		journal := posemodel.InstancePath(root, "relocations")
		afterArchiveMove = func() {
			os.WriteFile(note, []byte("saved again\n"), 0o644)
			os.RemoveAll(journal)
			os.WriteFile(journal, []byte("not a journal\n"), 0o644)
			if blocked {
				os.Chmod(dir, 0o500)
			}
		}
		err := archiveRecorded(root, note, to, "knowledge-archive")
		afterArchiveMove = nil
		os.Chmod(dir, 0o755)
		if err == nil {
			t.Fatal("Long10: the failed publication was not said")
		}
		left, _ := os.ReadDir(filepath.Join(dir, "archive"))
		for _, e := range left {
			if strings.HasSuffix(e.Name(), ".md") {
				t.Fatalf("Long10 (blocked %v): an unjournaled original is left to a purge: %s (%v)", blocked, e.Name(), err)
			}
		}
		if !blocked && !strings.Contains(err.Error(), ".recovered-") {
			t.Fatalf("Long10: the original was not sent beside the save: %v", err)
		}
		if blocked && !strings.Contains(err.Error(), "which no purge takes") {
			t.Fatalf("Long10: the kept original was not said: %v", err)
		}
	}
}

// Batch round 40, knowledge Recovery10: an undo that can neither move the
// original out nor put it back at a refilled archive name says where the
// original is left.
func TestAnUndoNamesWhereTheOriginalIsLeft(t *testing.T) {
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
			to := filepath.Join(root, filepath.FromSlash(relTo))
			beforeArchiveRestore = func() { os.WriteFile(to, []byte("refilled\n"), 0o644) }
			defer func() { beforeArchiveRestore = nil }()
			err = m.undo()
			os.Chmod(dir, 0o755)
			if err == nil || !strings.Contains(err.Error(), "is left at ") || !strings.Contains(err.Error(), ".pose-archiving-") {
				t.Fatalf("Recovery10: where the original is left was not said: %v", err)
			}
		})
	}
}

// Batch round 40, knowledge Read10: a FIFO named like a note stalls neither
// the archive nor the purge.
func TestAFIFONoteStallsNoHousekeeping(t *testing.T) {
	t.Parallel()
	root, _ := archiveFixture(t)
	for _, dir := range []string{filepath.Join(root, ".pose", "knowledge"), filepath.Join(root, ".pose", "knowledge", "archive")} {
		if err := unix.Mkfifo(filepath.Join(dir, "2020-01-01-fifo.md"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"archive-expired", "purge-archived"} {
		done := make(chan struct{})
		go func() {
			var out, errOut bytes.Buffer
			knowledgeHousekeepingAt(root, []string{mode, "--dry-run"}, &out, &errOut, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("Read10: %s stalled on a FIFO", mode)
		}
	}
}
