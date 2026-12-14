//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 37, relocation Fifo19: a FIFO put at the published name is
// checked without stalling.
func TestAFIFOAtThePublishedNameDoesNotStall(t *testing.T) {
	tmp := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(tmp, "results.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	staged, _ := os.Stat(tmp)
	done := make(chan bool, 1)
	go func() { done <- publishedIs(dir, "results.json", staged, []byte("x")) }()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("Fifo19: a FIFO passed as the published file")
		}
	case <-time.After(5 * time.Second):
		if f, err := os.OpenFile(filepath.Join(tmp, "results.json"), os.O_WRONLY, 0); err == nil {
			f.Close()
		}
		t.Fatal("Fifo19: a FIFO at the published name stalled the check")
	}
}
