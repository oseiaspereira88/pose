//go:build unix

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 32, N4: a link in the archive does not lend an outside file's
// slug to a citation, and a FIFO there does not stall the check.
func TestAnArchivedLinkDoesNotResolveACitation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	os.MkdirAll(archive, 0o755)
	outside := filepath.Join(t.TempDir(), "unrelated.md")
	os.WriteFile(outside, []byte("---\ntype: note\nslug: old\n---\n"), 0o644)
	if err := os.Symlink(outside, filepath.Join(archive, "2020-01-01-note-old.md")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(archive, "2020-01-02-pipe.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, ".pose", "specs", "cites"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "specs", "cites", "spec.md"), []byte("---\nslug: cites\n---\n\nSee knowledge:old.\n"), 0o644)
	done := make(chan int, 1)
	go func() {
		var out, errOut bytes.Buffer
		done <- validateKnowledgeRefsWith(root, render(&out, &errOut))
	}()
	select {
	case failures := <-done:
		if failures != 1 {
			t.Fatalf("N4: a linked outside file resolved the citation (%d failures)", failures)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("N4: a FIFO in the archive stalled the check")
	}
}
