//go:build unix

package pose

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 30, IO11Conflict: a confined publication over what the writer
// read refuses when the file is no longer that, and publishes nothing.
func TestAConfinedPublicationRefusesBytesItDidNotRead(t *testing.T) {
	root := t.TempDir()
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	path := filepath.Join(root, "settings.json")
	if err := PublishInExpecting(dir, "settings.json", []byte("first"), 0o644, ExpectBytes(nil, false)); err != nil {
		t.Fatal(err)
	}
	if err := PublishInExpecting(dir, "settings.json", []byte("second"), 0o644, ExpectBytes(nil, false)); !errors.Is(err, ErrPublishConflict) {
		t.Fatalf("IO11Conflict: a first creation over an existing file: %v", err)
	}
	os.WriteFile(path, []byte("edited"), 0o644)
	if err := PublishInExpecting(dir, "settings.json", []byte("third"), 0o644, ExpectBytes([]byte("first"), true)); !errors.Is(err, ErrPublishConflict) {
		t.Fatalf("IO11Conflict: an edit after the read was not seen: %v", err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "edited" {
		t.Fatalf("IO11Conflict: the edit was overwritten: %q", raw)
	}
	if err := PublishInExpecting(dir, "settings.json", []byte("fourth"), 0o644, ExpectBytes([]byte("edited"), true)); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 1 {
		t.Fatalf("a refused publication left its staging file: %v", entries)
	}
}

// Batch round 30, IO11Sync and IO11Stage: the directory is synced after the
// rename, and a failure says the publication may not be durable; a staging
// name that no longer names the staged file publishes nothing.
func TestAConfinedPublicationIsDurableAndPublishesWhatItStaged(t *testing.T) {
	root := t.TempDir()
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	PublishSyncHook = func(kind, path string) error {
		if kind == "dir" {
			return errors.New("injected")
		}
		return nil
	}
	err = PublishIn(dir, "record.json", []byte("{}"), 0o600)
	PublishSyncHook = nil
	var durability *PublishDurabilityError
	if !errors.As(err, &durability) {
		t.Fatalf("IO11Sync: a failed directory sync was reported as %v", err)
	}
	// The replacement is another inode, held while the swap happens.
	dir.WriteFile("decoy", []byte("forged"), 0o600)
	betweenStageAndPublish = func(dir *os.Root, staging string) {
		dir.Rename("decoy", staging)
	}
	err = PublishIn(dir, "other.json", []byte("{}"), 0o600)
	betweenStageAndPublish = nil
	if err == nil {
		t.Fatal("IO11Stage: a replaced staging file was published")
	}
	if _, err := os.Lstat(filepath.Join(root, "other.json")); err == nil {
		t.Fatal("IO11Stage: the replacement reached the published name")
	}
}

// Batch round 30, IO11Ignore: a cache ignore rule replaced between its check
// and its opening is refused, not overwritten.
func TestACacheIgnoreRuleThatChangesIsNotOverwritten(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(InstancePath(root, "cache"), 0o755)
	ignore := filepath.Join(InstancePath(root, "cache"), ".gitignore")
	os.WriteFile(ignore, []byte("x"), 0o644)
	os.WriteFile(ignore+".decoy", []byte("*\n"), 0o644)
	betweenRegularCheckAndOpen = func(dir *os.Root, name string) {
		if name == ".gitignore" {
			dir.Rename(".gitignore.decoy", name)
		}
	}
	_, err := EnsureInstanceCache(root)
	betweenRegularCheckAndOpen = nil
	if err == nil {
		t.Fatal("IO11Ignore: a changed ignore rule was taken for other content")
	}
	if _, err := os.Lstat(ignore + ".decoy"); err == nil {
		t.Fatal("fixture: the swap did not happen")
	}
	if raw, _ := os.ReadFile(ignore); string(raw) != "*\n" {
		t.Fatalf("IO11Ignore: the changed rule was overwritten: %q", raw)
	}
}

// Batch round 30, IO11Create: a link put where the lock file goes does not
// make its missing target exist, and the lock is refused.
func TestALockLinkDoesNotCreateItsTarget(t *testing.T) {
	root := t.TempDir()
	betweenLockCheckAndOpen = func(dir *os.Root, base string) { dir.Symlink("target", base) }
	release, err := lockFileAt(filepath.Join(root, "settings.lock"), "settings.lock")
	betweenLockCheckAndOpen = nil
	if err == nil {
		release()
		t.Fatal("IO11Create: a lock was taken through a link")
	}
	if _, err := os.Lstat(filepath.Join(root, "target")); err == nil {
		t.Fatal("IO11Create: the link's target was created")
	}
}

// Batch round 30, IO11Parent: outside Git, the lock directory is reached
// component by component from the project root; a link swapped in for it
// after its check is refused, and no lock lands outside.
func TestTheLockParentIsTheCheckedDirectory(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	os.MkdirAll(InstancePath(root, ".locks"), 0o755)
	locks := InstancePath(root, ".locks")
	restore := InterleaveInstanceDirCheck(func(comp string) {
		if comp == ".locks" {
			os.Rename(locks, locks+".moved")
			os.Symlink(outside, locks)
		}
	})
	release, err := lockInstanceFile(root, "settings.lock")
	restore()
	if err == nil {
		release()
	}
	if _, serr := os.Lstat(filepath.Join(outside, "settings.lock")); serr == nil {
		t.Fatal("IO11Parent: the lock followed a parent swapped after its check")
	}
	if err == nil {
		t.Fatal("IO11Parent: the swapped lock parent was not refused")
	}
}
