//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Batch round 41, runs N161: a link put at the confirmation's name is
// replaced, never written through.
func TestAShimConfirmationNeverWritesThroughALink(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, BatchShimCleanedName(os.Getpid()))
	if err := os.Symlink(victim, name); err != nil {
		t.Fatal(err)
	}
	writeShimCleaned(dir)
	if got, _ := os.ReadFile(victim); string(got) != "keep" {
		t.Fatalf("N161: the linked file was written: %q", got)
	}
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("N161: the confirmation is not a regular file: %v", err)
	}
	if got, _ := os.ReadFile(name); !strings.HasPrefix(string(got), "cleaned start=") {
		t.Fatalf("N161: the confirmation reads %q", got)
	}
}

// Batch round 41, runs N161: a FIFO at the confirmation's name never
// stalls the shim.
func TestAShimConfirmationNeverWaitsOnAFIFO(t *testing.T) {
	dir := t.TempDir()
	if err := unix.Mkfifo(filepath.Join(dir, BatchShimCleanedName(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { writeShimCleaned(dir); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("N161: the confirmation waited on a FIFO")
	}
}

// Batch round 41, runs N162: a FIFO swapped in after the check never
// stalls the reader.
func TestAConfirmationSwappedForAFIFOIsNotWaitedOn(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, BatchShimCleanedName(4242))
	if err := os.WriteFile(path, []byte("cleaned start=S1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := beforeShimCleanedRead
	defer func() { beforeShimCleanedRead = old }()
	beforeShimCleanedRead = func(p string) {
		_ = os.Remove(p)
		_ = unix.Mkfifo(p, 0o644)
	}
	done := make(chan bool, 1)
	go func() { done <- BatchShimCleanedFor(dir, 4242, "S1") }()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("N162: a FIFO confirmed the cleanup")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("N162: the reader waited on a FIFO")
	}
}
