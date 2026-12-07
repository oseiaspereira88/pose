//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Batch review round 10, exclusive-publication-bypasses-umask: a file
// published whole keeps the process umask, as a direct open did.
func TestCreateExclusiveRespectsTheUmask(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	path := filepath.Join(t.TempDir(), "f.json")
	if err := NativeFiles().CreateExclusive(path, []byte("{}"), 0o644, false); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode %o under umask 077, want 600", got)
	}
}
