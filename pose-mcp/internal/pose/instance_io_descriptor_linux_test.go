//go:build linux

package pose

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 28, IO9LinkTraversal, IO9DirectoryOpenBlocks and
// IO9DisappearingDirectory: each component is opened from its parent's
// descriptor without following a link, without blocking on another kind of
// entry, and a component that vanishes after its check is a change.
func TestInstanceDirectoriesOpenByDescriptor(t *testing.T) {
	setup := func(t *testing.T) string {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755); err != nil {
			t.Fatal(err)
		}
		return root
	}
	t.Run("a link to the checked directory", func(t *testing.T) {
		root := setup(t)
		real := filepath.Join(root, ".pose", "real")
		if err := os.Rename(filepath.Join(root, ".pose", "policy"), real); err != nil {
			t.Fatal(err)
		}
		restore := InterleaveInstanceDirCheck(func(comp string) {
			if comp == "real" {
				_ = os.Rename(real, filepath.Join(root, ".pose", "moved"))
				_ = os.Symlink("moved", real)
			}
		})
		defer restore()
		if dir, err := OpenInstanceDir(root, ".pose/real", false); err == nil {
			dir.Close()
			t.Fatal("IO9LinkTraversal: a component replaced by a link to the checked directory was opened")
		}
	})
	t.Run("a FIFO in place of a directory", func(t *testing.T) {
		root := setup(t)
		policy := filepath.Join(root, ".pose", "policy")
		restore := InterleaveInstanceDirCheck(func(comp string) {
			if comp == "policy" {
				_ = os.Remove(policy)
				_ = syscall.Mkfifo(policy, 0o644)
			}
		})
		defer restore()
		done := make(chan error, 1)
		go func() {
			dir, err := OpenInstanceDir(root, ".pose/policy", false)
			if dir != nil {
				dir.Close()
			}
			done <- err
		}()
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("IO9DirectoryOpenBlocks: a FIFO was opened as the directory")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("IO9DirectoryOpenBlocks: the open blocked on a FIFO")
		}
	})
	t.Run("a directory that disappears", func(t *testing.T) {
		root := setup(t)
		policy := filepath.Join(root, ".pose", "policy")
		restore := InterleaveInstanceDirCheck(func(comp string) {
			if comp == "policy" {
				_ = os.Remove(policy)
			}
		})
		defer restore()
		_, err := OpenInstanceDir(root, ".pose/policy", false)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("IO9DisappearingDirectory: a checked directory that vanished read as %v", err)
		}
	})
}

// IO9LinkTraversal: a settings file that is a link, even to a regular file
// beside it, is refused, never read through.
func TestALinkedRegularFileIsNotRead(t *testing.T) {
	root := t.TempDir()
	policy := filepath.Join(root, ".pose", "policy")
	if err := os.MkdirAll(policy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(policy, "target.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.json", filepath.Join(policy, "settings.json")); err != nil {
		t.Fatal(err)
	}
	dir, err := OpenInstanceDir(root, ".pose/policy", false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if _, _, exists, err := ReadRegularIn(dir, "settings.json", 1<<20); !exists || err == nil {
		t.Fatalf("IO9LinkTraversal: a linked file was read: exists=%v err=%v", exists, err)
	}
}
