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

// Batch round 36, reclaims K11: a gitdir that is a FIFO, or too large, is
// refused at once.
func TestAGitdirFileIsReadBounded(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := readGitdirFile(fifo); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("K11: a FIFO gitdir was read")
		}
	case <-time.After(5 * time.Second):
		if f, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
			f.Close()
		}
		t.Fatal("K11: a FIFO gitdir stalled the read")
	}
	big := filepath.Join(dir, "gitdir")
	os.WriteFile(big, []byte(strings.Repeat("x", gitdirFileMaxBytes+1)), 0o600)
	if _, err := readGitdirFile(big); err == nil {
		t.Fatal("K11: an oversized gitdir was read")
	}
}
