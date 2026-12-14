//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 41, reclaims N2: an aside replaced by a link to a directory
// outside, after its verification, is never followed.
func TestAnAsideSwappedForALinkIsNotFollowed(t *testing.T) {
	dir, path, aside := round39Aside(t)
	asidePath := filepath.Join(dir, aside)
	identity := pathIdentity(asidePath)
	outside := t.TempDir()
	victim := filepath.Join(outside, "keep")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	beforeAsideOpen = func(a string) {
		os.Rename(a, a+".moved")
		os.Symlink(outside, a)
	}
	t.Cleanup(func() { beforeAsideOpen = nil })
	if outcome, err := SettleInterruptedCollection(dir, path, aside, identity, true, true); err == nil || outcome != SettleKept {
		t.Fatalf("N2: a swapped aside was deleted: %v %v", outcome, err)
	}
	if _, err := os.Lstat(victim); err != nil {
		t.Fatalf("N2: a file outside TMPDIR was deleted through the link: %v", err)
	}
}

// Batch round 41, reclaims N2: the swap between the open check and the
// open is caught by the handle's own identity.
func TestAnAsideSwappedAfterItsCheckIsNotEmptied(t *testing.T) {
	dir, path, aside := round39Aside(t)
	asidePath := filepath.Join(dir, aside)
	identity := pathIdentity(asidePath)
	other := t.TempDir()
	victim := filepath.Join(other, "keep")
	os.WriteFile(victim, []byte("keep"), 0o644)
	info, _ := os.Lstat(asidePath)
	os.Rename(asidePath, asidePath+".moved")
	os.Rename(other, asidePath)
	if err := removeAsideHolding(asidePath, info, func() {}); err == nil {
		t.Fatal("N2: another directory at the aside's name was emptied")
	}
	if _, err := os.Lstat(filepath.Join(asidePath, "keep")); err != nil {
		t.Fatalf("N2: another directory lost a file: %v", err)
	}
	_ = identity
	_ = path
}

// Batch round 41, reclaims N3: what a new holder puts in the aside once the
// lock is released stays.
func TestWhatComesAfterTheLockStays(t *testing.T) {
	dir, path, aside := round39Aside(t)
	asidePath := filepath.Join(dir, aside)
	identity := pathIdentity(asidePath)
	os.WriteFile(filepath.Join(asidePath, runtimeLockFile), nil, 0o600)
	afterAsideReleased = func(a string) { os.WriteFile(filepath.Join(a, "new"), []byte("new"), 0o644) }
	t.Cleanup(func() { afterAsideReleased = nil })
	if outcome, err := SettleInterruptedCollection(dir, path, aside, identity, true, true); err == nil || outcome != SettleKept {
		t.Fatalf("N3: the aside went with a new holder's file: %v %v", outcome, err)
	}
	if _, err := os.Lstat(filepath.Join(asidePath, "new")); err != nil {
		t.Fatalf("N3: a new holder's file was deleted: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(asidePath, runtimeLockFile)); !os.IsNotExist(err) {
		t.Fatalf("N3: the lock was not retired under exclusion: %v", err)
	}
}

// Batch round 41, reclaims N2: a swap once the handle is open changes
// nothing of what the handle deletes.
func TestAnAsideSwappedOnceOpenIsDeletedByItsHandle(t *testing.T) {
	dir, path, aside := round39Aside(t)
	asidePath := filepath.Join(dir, aside)
	identity := pathIdentity(asidePath)
	outside := t.TempDir()
	victim := filepath.Join(outside, "f")
	os.WriteFile(victim, []byte("keep"), 0o644)
	afterAsideOpen = func(a string) {
		os.Rename(a, a+".moved")
		os.Symlink(outside, a)
	}
	t.Cleanup(func() { afterAsideOpen = nil })
	_, _ = SettleInterruptedCollection(dir, path, aside, identity, true, true)
	if _, err := os.Lstat(victim); err != nil {
		t.Fatalf("N2: a file outside TMPDIR was deleted through the link: %v", err)
	}
}

// Batch round 42, reclaims L4: a regular file put at the aside's name once
// the aside was renamed away is never unlinked; an empty directory put
// there is not the one emptied, and stays too.
func TestAFileAtTheAsidesNameOnceRenamedStays(t *testing.T) {
	for _, kind := range []string{"file", "directory"} {
		t.Run(kind, func(t *testing.T) {
			dir, path, aside := round39Aside(t)
			asidePath := filepath.Join(dir, aside)
			identity := pathIdentity(asidePath)
			afterAsideReleased = func(a string) {
				os.Rename(a, a+".moved")
				if kind == "file" {
					os.WriteFile(a, []byte("unrelated"), 0o644)
				} else {
					os.Mkdir(a, 0o755)
				}
			}
			t.Cleanup(func() { afterAsideReleased = nil })
			_, _ = SettleInterruptedCollection(dir, path, aside, identity, true, true)
			if _, err := os.Lstat(asidePath); err != nil {
				t.Fatalf("L4: the %s put at the aside's name was removed: %v", kind, err)
			}
		})
	}
}
