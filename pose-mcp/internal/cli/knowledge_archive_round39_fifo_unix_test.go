//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 39, knowledge Open9: a FIFO put at a name the portable move
// reads never stalls it.
func TestAFIFOAtTheNameNeverStallsTheMove(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "note.md"), 0o600); err != nil {
		t.Skip("no FIFO here")
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	done := make(chan error, 1)
	go func() {
		// The hash opens the name it was given with no check before: a
		// FIFO there must not wait for a writer.
		_, _, err := digestIdentity(project, "note.md", nil)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Open9: a FIFO was read as the note")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Open9: a FIFO stalled the move")
	}
}
