//go:build linux

package pose

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Batch round 31, Bound12Git: the Git lock directory swapped for a FIFO
// between its check and its opening is refused without blocking.
func TestAFIFOInPlaceOfTheGitLockDirectoryDoesNotHang(t *testing.T) {
	root := relocationRepo(t)
	common := filepath.Join(root, ".git", "pose-locks")
	os.MkdirAll(common, 0o755)
	t.Cleanup(func() { betweenInstanceDirCheckAndOpen = nil })
	betweenInstanceDirCheckAndOpen = func(comp string) {
		if comp != "pose-locks" {
			return
		}
		betweenInstanceDirCheckAndOpen = nil
		os.Remove(common)
		if err := syscall.Mkfifo(common, 0o644); err != nil {
			t.Error(err)
		}
	}
	done := make(chan error, 1)
	go func() {
		dir, err := instanceLockRoot(root)
		if dir != nil {
			dir.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Bound12Git: a FIFO was taken for the lock directory")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Bound12Git: opening the lock directory blocked on a FIFO")
	}
}

// Batch round 31, Bound12Parent: outside Git, an instance directory that is
// a link out of the project makes nothing there, even on refusal.
func TestALinkedInstanceMakesNoLockDirectoryOutside(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".pose")); err != nil {
		t.Fatal(err)
	}
	if dir, err := instanceLockRoot(root); err == nil {
		dir.Close()
		t.Fatal("Bound12Parent: a linked instance directory was accepted")
	} else if !strings.Contains(err.Error(), "not a directory of the project") {
		t.Logf("refused: %v", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("Bound12Parent: the refusal made %v outside the project", entries)
	}
}
