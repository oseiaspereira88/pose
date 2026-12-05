//go:build unix

package cli

import (
	"os"
	"syscall"
	"testing"
	"time"
)

// assertFIFODoesNotBlock puts a FIFO at path and requires read to return
// (batch review round 3 of pose-delivery-contracts-wait-localized, F4: FIFOs
// exist only where the platform has them).
func assertFIFODoesNotBlock(t *testing.T, path string, read func()) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		return
	}
	defer os.Remove(path)
	done := make(chan struct{})
	go func() { read(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a FIFO blocked the read")
	}
}

// testProcessAlive reports whether pid is a live process.
func testProcessAlive(pid int) bool { return syscall.Kill(pid, 0) == nil }
