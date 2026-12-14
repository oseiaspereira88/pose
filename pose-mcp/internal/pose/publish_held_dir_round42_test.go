package pose

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 42, relocation Swap21: a staging file replaced between its
// last check and its rename puts the replacement at the name; a retry that
// then fails puts the prior result back over it, and keeps it.
func TestAStagingSwapBeforeTheRenameIsUndone(t *testing.T) {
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
	swaps := 0
	beforeHeldDirRename = func(_ *os.Root, staging string) {
		if swaps > 0 {
			return
		}
		swaps++
		path := filepath.Join(tmp, staging)
		os.WriteFile(path+".swap", []byte("swapped\n"), 0o644)
		os.Rename(path+".swap", path)
	}
	calls := 0
	PublishFault = func(string) error {
		calls++
		if calls > 1 {
			return errors.New("injected")
		}
		return nil
	}
	t.Cleanup(func() { beforeHeldDirRename, PublishFault = nil, nil })
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("Swap21: a failed retry was not said")
	}
	if swaps != 1 {
		t.Fatal("fixture: the staging file was not swapped")
	}
	if raw, _ := os.ReadFile(target); string(raw) != "old\n" {
		t.Fatalf("Swap21: the prior result was not put back over the swapped one: %q", raw)
	}
}
