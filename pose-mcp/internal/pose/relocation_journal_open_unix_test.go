//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 28, JournalObjectBinding: a journal or relocation file that a
// FIFO replaced after its type was checked is opened without waiting, so the
// identity check refuses it; a final link is not followed.
func TestACheckedJournalEntryOpensWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "entry.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip("no FIFO here:", err)
	}
	done := make(chan error, 1)
	go func() {
		f, err := openCheckedEntry(NativeFiles(), fifo)
		if err == nil {
			f.Close()
		}
		done <- err
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		// Unblock the stuck open so the test process can end.
		if w, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close()
		}
		t.Fatal("JournalObjectBinding: opening a FIFO that replaced the checked entry blocked")
	}
	target := filepath.Join(dir, "real.json")
	os.WriteFile(target, []byte("{}"), 0o644)
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if f, err := openCheckedEntry(NativeFiles(), link); err == nil {
		f.Close()
		t.Fatal("JournalObjectBinding: a final link that replaced the checked entry was followed")
	}
}
