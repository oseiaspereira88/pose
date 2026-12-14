package pose

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 42, relocation Swap21, as batch round 43, relocation
// Ownership22, settles it: a staging file replaced between its last check
// and its rename puts the replacement at the name, which this write cannot
// prove its own. It is not retried over nor undone, and the prior result
// is kept aside.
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
	if calls != 1 {
		t.Fatalf("Swap21: the write was retried over what it cannot prove its own (%d attempts)", calls)
	}
	assertKeptAside(t, tmp, target, "swapped\n")
}

// assertKeptAside checks that target holds want and that the prior result
// "old\n" is kept at one aside name.
func assertKeptAside(t *testing.T, tmp, target, want string) {
	t.Helper()
	if raw, _ := os.ReadFile(target); string(raw) != want {
		t.Fatalf("what is at the name was changed: %q", raw)
	}
	entries, _ := os.ReadDir(tmp)
	kept := 0
	for _, e := range entries {
		if e.Name() == filepath.Base(target) {
			continue
		}
		if raw, _ := os.ReadFile(filepath.Join(tmp, e.Name())); string(raw) == "old\n" {
			kept++
		}
	}
	if kept != 1 {
		t.Fatalf("the prior result is not kept aside once: %d", kept)
	}
}

// TestAWriterAfterTheRenameIsNeitherUndoneNorOverwritten covers batch round
// 43, relocation Ownership22: another writer's result put at the name
// between this write's rename and its look is not claimed, so a failed
// retry neither restores the prior result over it nor removes it.
func TestAWriterAfterTheRenameIsNeitherUndoneNorOverwritten(t *testing.T) {
	for _, prior := range []bool{true, false} {
		tmp := t.TempDir()
		target := filepath.Join(tmp, "results.json")
		if prior {
			if err := os.WriteFile(target, []byte("old\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		dir, err := os.OpenRoot(tmp)
		if err != nil {
			t.Fatal(err)
		}
		writes := 0
		afterHeldDirRename = func(_ *os.Root, base string) {
			if writes > 0 {
				return
			}
			writes++
			os.WriteFile(target+".other", []byte("other\n"), 0o644)
			os.Rename(target+".other", target)
		}
		calls := 0
		PublishFault = func(string) error {
			calls++
			if calls > 1 {
				return errors.New("injected")
			}
			return nil
		}
		err = publishInHeldDir(dir, target, []byte("new\n"), 0o444)
		afterHeldDirRename, PublishFault = nil, nil
		dir.Close()
		if err == nil {
			t.Fatal("Ownership22: an unproven publication was not said")
		}
		if writes != 1 || calls != 1 {
			t.Fatalf("Ownership22: writes %d, attempts %d", writes, calls)
		}
		if !prior {
			if raw, _ := os.ReadFile(target); string(raw) != "other\n" {
				t.Fatalf("Ownership22: the other writer's result was removed: %q", raw)
			}
			continue
		}
		assertKeptAside(t, tmp, target, "other\n")
	}
}
