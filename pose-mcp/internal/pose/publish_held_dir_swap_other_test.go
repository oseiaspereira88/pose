//go:build !unix

package pose

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestAStagingDirectorySwapIsRefusedOrSaid covers batch round 46, relocation
// Windows25: without renameat the file is renamed by the staging
// directory's name. Where the system refuses to move the open directory,
// the staged file is published; where it moves it, the publication does
// not claim the replacement's file as its own and says so.
func TestAStagingDirectorySwapIsRefusedOrSaid(t *testing.T) {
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
	moved := false
	beforeHeldDirRename = func(_ *os.Root, staging string) {
		stage := filepath.Dir(filepath.Join(tmp, staging))
		if os.Rename(stage, stage+".held") != nil {
			return
		}
		moved = true
		os.Mkdir(stage, 0o700)
		os.WriteFile(filepath.Join(tmp, staging), []byte("swapped\n"), 0o644)
	}
	t.Cleanup(func() { beforeHeldDirRename = nil })
	err = publishInHeldDir(dir, target, []byte("new\n"), 0o444)
	if !moved {
		if raw, _ := os.ReadFile(target); err != nil || string(raw) != "new\n" {
			t.Fatalf("Windows25: the held staging file was not published: %q %v", raw, err)
		}
		return
	}
	var uncertain *heldDirUncertainError
	if !errors.As(err, &uncertain) {
		t.Fatalf("Windows25: a moved staging directory was published from without a word: %v", err)
	}
}
