//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 42, relocation Swap21, as batch round 45, relocation Swap24,
// settles it where renameat moves the file out of the held directory (Unix;
// batch round 46, relocation Windows25): the staging directory replaced by a writer of the parent
// between its last check and the rename is not the source of the
// publication. The file this write staged is published from the directory
// it holds, and the replacement is left untouched.
func TestAStagingDirectorySwapBeforeTheRenameIsNotPublished(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	if err := os.WriteFile(target, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	replacement := ""
	beforeHeldDirRename = func(_ *os.Root, staging string) {
		path := filepath.Join(tmp, staging)
		stage := filepath.Dir(path)
		if err := os.Rename(stage, stage+".held"); err != nil {
			return
		}
		os.Mkdir(stage, 0o700)
		os.WriteFile(path, []byte("swapped\n"), 0o644)
		replacement = path
	}
	t.Cleanup(func() { beforeHeldDirRename = nil })
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err != nil {
		t.Fatalf("Swap24: the held staging file was not published: %v", err)
	}
	if replacement == "" {
		t.Fatal("fixture: the staging directory was not replaced")
	}
	if raw, _ := os.ReadFile(target); string(raw) != "new\n" {
		t.Fatalf("Swap24: the replacement directory's file was published: %q", raw)
	}
	if raw, err := os.ReadFile(replacement); err != nil || string(raw) != "swapped\n" {
		t.Fatalf("Swap24: the replacement directory was touched: %q %v", raw, err)
	}
}

// TestAStagingDirectoryReplacedAfterItsMkdirIsNotUsed covers batch round 46,
// relocation Stage25: a directory another writer of the parent puts at the
// staging name before the first look is not private to this write, and
// nothing is published through it.
func TestAStagingDirectoryReplacedAfterItsMkdirIsNotUsed(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	if err := os.WriteFile(target, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	replaced := false
	afterHeldDirMkdir = func(_ *os.Root, stage string) {
		path := filepath.Join(tmp, stage)
		if os.Remove(path) == nil && os.Mkdir(path, 0o700) == nil && os.Chmod(path, 0o777) == nil {
			replaced = true
		}
	}
	t.Cleanup(func() { afterHeldDirMkdir = nil })
	err = publishInHeldDir(dir, target, []byte("new\n"), 0o444)
	if !replaced {
		t.Fatal("fixture: the staging directory was not replaced")
	}
	if err == nil {
		t.Fatal("Stage25: a staging directory open to others was used")
	}
	if raw, _ := os.ReadFile(target); string(raw) != "old\n" {
		t.Fatalf("Stage25: the target changed: %q", raw)
	}
	// The replacement is another's, empty or not, and stays (batch round
	// 47, relocation Cleanup26).
	entries, _ := os.ReadDir(tmp)
	kept := false
	for _, e := range entries {
		kept = kept || (e.IsDir() && IsPublisherStaging(e.Name()))
	}
	if !kept {
		t.Fatal("Cleanup26: the replacement directory was removed")
	}
}
