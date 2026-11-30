//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Review round 3, N11 (spec
// pose-module-metadata-typed-fields-keep-string-readers): a FIFO where a
// manifest is expected never hangs the doctor.
func TestPackageDependencyDoesNotWaitOnAFIFO(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "web", "package.json"), 0o644); err != nil {
		t.Skipf("FIFOs unavailable: %v", err)
	}
	done := make(chan bool, 1)
	go func() { done <- hasReactDependency(root, "web") }()
	select {
	case got := <-done:
		if got {
			t.Fatal("a FIFO was read as a manifest")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the manifest read waited on a FIFO")
	}
}
