//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Batch round 36, operator Pipe9: an idle FIFO given to --from is refused
// at once.
func TestAFIFOTriageFileDoesNotStall(t *testing.T) {
	t.Parallel()
	fifo := filepath.Join(t.TempDir(), "decisions")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := readTriageFile(fifo); done <- err }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("Pipe9: a FIFO was read: %v", err)
		}
	case <-time.After(5 * time.Second):
		// Unblock the reader before failing.
		if f, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
			f.Close()
		}
		t.Fatal("Pipe9: an idle FIFO stalled --from")
	}
}
