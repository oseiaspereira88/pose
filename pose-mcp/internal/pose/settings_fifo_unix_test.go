//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch review settings-unbounded-read: a FIFO at the settings path is
// refused without blocking the read.
func TestSettingsReadRefusesAFIFO(t *testing.T) {
	root := t.TempDir()
	path := SettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() { _, err := SettingsReader(Store{Root: root}).Load(); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a FIFO was read as settings")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a FIFO blocked the settings read")
	}
}
