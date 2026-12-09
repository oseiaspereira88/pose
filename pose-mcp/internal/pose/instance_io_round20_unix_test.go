//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 20, IO-N1: the cache's ignore rule is written through the
// handle the directory was checked with; a link swapped in afterwards does
// not redirect it.
func TestTheCacheIgnoreRuleLandsInTheCheckedDirectory(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	defer func() { afterInstanceCacheChecked = nil }()
	afterInstanceCacheChecked = func(dir string) {
		os.Rename(dir, dir+".moved")
		os.Symlink(outside, dir)
	}
	EnsureInstanceCache(root)
	if _, err := os.Lstat(filepath.Join(outside, ".gitignore")); err == nil {
		t.Fatal("IO-N1: the ignore rule followed a link swapped in after the check")
	}
	if raw, err := os.ReadFile(filepath.Join(InstancePath(root, "cache")+".moved", ".gitignore")); err != nil || string(raw) != cacheIgnoreRule {
		t.Fatalf("IO-N1: the checked directory did not get the ignore rule: %v", err)
	}
}

// Batch round 20, IO-N3/IO-N4: the governance read view, through which
// settings and transcripts are read in production, opens a disk input
// without waiting on a FIFO swapped in after its preflight.
func TestTheReadViewOpensWithoutWaitingOnAFIFO(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "settings.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		if f, err := openGovernanceInput(NativeFiles(), fifo); err == nil {
			f.Close()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		// Unblock the reader so the test process can end.
		if w, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
			w.Close()
		}
		t.Fatal("IO-N3/IO-N4: the read view waited on a FIFO")
	}
}
