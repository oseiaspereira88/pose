package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func archiveFixture(t *testing.T) (root, note string) {
	t.Helper()
	root = t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Dev"}, {"config", "user.email", "dev@example.invalid"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	os.MkdirAll(filepath.Join(root, ".pose", "knowledge", "archive"), 0o755)
	note = filepath.Join(root, ".pose", "knowledge", "2020-01-01-note-old.md")
	os.WriteFile(note, []byte("---\ntype: note\nslug: old\nexpires_at: 2020-02-01\n---\n\n# new\n"), 0o644)
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "note"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return root, note
}

// Batch round 31, Overwrite: archiving under a name the archive already
// holds is refused, and both versions survive.
func TestArchivingNeverReplacesAnArchivedFile(t *testing.T) {
	t.Parallel()
	root, note := archiveFixture(t)
	prior := filepath.Join(root, ".pose", "knowledge", "archive", "2020-01-01-note-old.md")
	os.WriteFile(prior, []byte("prior archive\n"), 0o644)
	var out, errOut bytes.Buffer
	if code := cmdKnowledgeHousekeeping(root, []string{"archive-expired", "--apply"}, &out, &errOut); code == 0 {
		t.Fatalf("Overwrite: an occupied target was accepted: %s", out.String())
	}
	if raw, _ := os.ReadFile(prior); string(raw) != "prior archive\n" {
		t.Fatalf("Overwrite: the prior archive was replaced: %q", raw)
	}
	if _, err := os.Stat(note); err != nil {
		t.Fatalf("Overwrite: the source was lost: %v", err)
	}
}

// Batch round 31, Escape: an archive directory that is a link out of the
// project takes no file outside it.
func TestALinkedArchiveDirectoryTakesNothingOut(t *testing.T) {
	t.Parallel()
	root, note := archiveFixture(t)
	outside := t.TempDir()
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	os.Remove(archive)
	if err := os.Symlink(outside, archive); err != nil {
		t.Skip(err)
	}
	var out, errOut bytes.Buffer
	cmdKnowledgeHousekeeping(root, []string{"archive-expired", "--apply"}, &out, &errOut)
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("Escape: the move left the project: %v", entries)
	}
	if _, err := os.Stat(note); err != nil {
		t.Fatalf("Escape: the source was lost: %v", err)
	}
}

// Batch round 31, Chain: a file archived and then moved with its directory
// is still the destination of the recorded path.
func TestAnArchivedFileMovedWithItsDirectoryIsKept(t *testing.T) {
	t.Parallel()
	root, _ := archiveFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdKnowledgeHousekeeping(root, []string{"archive-expired", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("archive: %s %s", out.String(), errOut.String())
	}
	from, to := filepath.Join(root, ".pose", "knowledge", "archive"), filepath.Join(root, ".pose", "knowledge", "moved")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if _, _, err := posemodel.Evidence((posemodel.Store{Root: root})).RecordRelocationUndoable(".pose/knowledge/archive", ".pose/knowledge/moved", "test-move", true); err != nil {
		t.Fatal(err)
	}
	if held, _ := journaled(root, filepath.Join(to, "2020-01-01-note-old.md")); !held {
		t.Fatal("Chain: the file the recorded path resolves to after the directory hop is not protected")
	}
}

// Batch round 31, Race: a purge waits for an archive move under way, so it
// never removes a file whose journal entry is not written yet.
func TestAPurgeWaitsForTheArchiveLock(t *testing.T) {
	t.Parallel()
	root, _ := archiveFixture(t)
	victim := filepath.Join(root, ".pose", "knowledge", "archive", "x.md")
	os.WriteFile(victim, []byte("x"), 0o644)
	release, err := lockKnowledgeArchive(root)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		var perr error
		purgeLabel(root, victim, true, &perr)
		close(done)
	}()
	select {
	case <-done:
		release()
		t.Fatal("Race: the purge ran while the archive lock was held")
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := os.Stat(victim); err != nil {
		release()
		t.Fatal("Race: the file was removed under the lock")
	}
	release()
	<-done
}

// Batch round 31, Race: an archive move waits for the lock a purge holds.
func TestAnArchiveMoveWaitsForTheArchiveLock(t *testing.T) {
	t.Parallel()
	root, note := archiveFixture(t)
	release, err := lockKnowledgeArchive(root)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		var out, errOut bytes.Buffer
		cmdKnowledgeHousekeeping(root, []string{"archive-expired", "--apply"}, &out, &errOut)
		close(done)
	}()
	time.Sleep(300 * time.Millisecond)
	_, statErr := os.Stat(note)
	release()
	<-done
	if statErr != nil {
		t.Fatal("Race: the archive moved the file while the lock was held")
	}
}
