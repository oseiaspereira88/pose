//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 40, reclaims N3: a recovery asks the run's protections again
// under its lock, and holds that lock until the tree but the lock is gone.
func TestARecoveryHoldsTheLockThroughTheDeletion(t *testing.T) {
	dir, path, aside := round39Aside(t)
	asidePath := filepath.Join(dir, aside)
	identity := pathIdentity(asidePath)
	os.WriteFile(filepath.Join(asidePath, runtimeLockFile), nil, 0o600)

	marker := filepath.Join(asidePath, TerminationUnconfirmedFile)
	os.WriteFile(marker, nil, 0o600)
	if outcome, err := SettleInterruptedCollection(dir, path, aside, identity, true, true); err == nil || outcome != SettleKept {
		t.Fatalf("N3: an aside marked unconfirmed was deleted: %v %v", outcome, err)
	}
	if _, err := os.Lstat(filepath.Join(asidePath, "f")); err != nil {
		t.Fatalf("N3: the marked aside lost its tree: %v", err)
	}
	os.Remove(marker)

	var state string
	var left []os.DirEntry
	afterAsideEmptied = func(a string) {
		left, _ = os.ReadDir(a)
		var release func()
		state, release = takeRuntimeLock(a)
		if release != nil {
			release()
		}
	}
	t.Cleanup(func() { afterAsideEmptied = nil })
	if outcome, err := SettleInterruptedCollection(dir, path, aside, identity, true, true); err != nil || outcome != SettleDeleted {
		t.Fatalf("the verified aside was not deleted: %v %v", outcome, err)
	}
	if state != runtimeLockHeld {
		t.Fatalf("N3: the lock was not held through the deletion: %s", state)
	}
	if len(left) != 1 || left[0].Name() != runtimeLockFile {
		t.Fatalf("N3: the lock was released before the tree went: %v", left)
	}
	if _, err := os.Lstat(asidePath); !os.IsNotExist(err) {
		t.Fatalf("the aside stayed: %v", err)
	}
}
