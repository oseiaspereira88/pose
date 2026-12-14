//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// round39Aside makes a verified aside of pose-index-111 in a fresh dir.
func round39Aside(t *testing.T) (dir, path, aside string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, "pose-index-111")
	aside = CollectingName("pose-index-111", "0123456789ab")
	if err := os.Mkdir(filepath.Join(dir, aside), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, aside, "f"), []byte("x"), 0o600)
	return dir, path, aside
}

// Batch round 39, reclaims Z1: a recovery deletes only the object its
// removal verified, and only while no run holds its lock.
func TestARecoveryDeletesOnlyTheObjectItVerified(t *testing.T) {
	dir, path, aside := round39Aside(t)
	asidePath := filepath.Join(dir, aside)
	identity := pathIdentity(asidePath)
	if outcome, err := SettleInterruptedCollection(dir, path, aside, "", true, true); err == nil || outcome != SettleKept {
		t.Fatalf("Z1: a recovery with no identity deleted: %v %v", outcome, err)
	}
	os.Rename(asidePath, filepath.Join(dir, "elsewhere"))
	os.Mkdir(asidePath, 0o700)
	if outcome, err := SettleInterruptedCollection(dir, path, aside, identity, true, true); err == nil || outcome != SettleKept {
		t.Fatalf("Z1: a replacement at the aside's name was deleted: %v %v", outcome, err)
	}
	if _, err := os.Lstat(asidePath); err != nil {
		t.Fatalf("Z1: the replacement is gone: %v", err)
	}
	os.Remove(asidePath)
	os.Rename(filepath.Join(dir, "elsewhere"), asidePath)
	release, err := holdRuntimeLock(asidePath)
	if err != nil {
		t.Fatal(err)
	}
	if outcome, err := SettleInterruptedCollection(dir, path, aside, identity, true, true); err == nil || outcome != SettleKept {
		release()
		t.Fatalf("Z1: an aside a run holds was deleted: %v %v", outcome, err)
	}
	release()
	if outcome, err := SettleInterruptedCollection(dir, path, aside, identity, true, true); err != nil || outcome != SettleDeleted {
		t.Fatalf("Z1: the verified aside was not deleted: %v %v", outcome, err)
	}
}

// Batch round 39, reclaims Z6: an aside another project's removal reserved
// is kept by any scan while that removal's intent stands, and a
// reservation is taken once.
func TestAReservedAsideIsKeptByEveryCollector(t *testing.T) {
	dir, _, aside := round39Aside(t)
	owner := t.TempDir()
	if err := reserveAside(dir, aside, owner, "0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	if err := reserveAside(dir, aside, owner, "0123456789abcdef"); err == nil {
		t.Fatal("Z6: an aside was reserved twice")
	}
	intent := InstancePath(owner, "housekeeping/removals/0123456789abcdef.json")
	os.MkdirAll(filepath.Dir(intent), 0o700)
	os.WriteFile(intent, []byte("{}"), 0o600)
	reason := func() string {
		scan, err := ScanLeftoversFor(t.TempDir(), dir, 0, time.Now().Add(1000*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range scan.Entries {
			if filepath.Base(e.Path) == aside {
				return e.Decision + " " + e.Reason
			}
		}
		return ""
	}
	if got := reason(); !strings.Contains(got, "held by an interrupted removal") || !strings.HasPrefix(got, LeftoverKeep) {
		t.Fatalf("Z6: a reserved aside was judged %q", got)
	}
	os.Remove(intent)
	if got := reason(); !strings.HasPrefix(got, LeftoverCollect) {
		t.Fatalf("Z6: a stale reservation still held the aside: %q", got)
	}
	for _, e := range []string{reservationPrefix + aside} {
		if leftoverFamilyOf(e) != "" {
			t.Fatalf("Z6: a reservation %s is a leftover itself", e)
		}
	}
}

// Batch round 39, reclaims Z8: an owner with no directory identity binds
// no directory.
func TestAnOwnerWithoutIdentityBindsNothing(t *testing.T) {
	dir := t.TempDir()
	if ownerBindsDir(StartLockOwner{}, dir) || ownerBindsDir(StartLockOwner{}, filepath.Join(dir, "missing")) {
		t.Fatal("Z8: an owner with no identity bound a directory")
	}
	if !ownerBindsDir(StartLockOwner{Directory: pathIdentity(dir)}, dir) {
		t.Fatal("Z8: an owner with the directory's identity did not bind it")
	}
}

// Batch round 39, reclaims Z9: a run in this process whose lock file was
// replaced still holds its runtime until it releases the original lock.
func TestAReplacedLockFileDoesNotEndARunHere(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pose-review-run-1234567890")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	release, err := writeRuntimeOwner(dir, t.TempDir(), runtimeOwnerReviewOperation)
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, runtimeLockFile)
	os.WriteFile(lock+".new", nil, 0o600)
	os.Rename(lock+".new", lock)
	info, _ := os.Lstat(dir)
	if decision, _, reason := leftoverDecision(dir, info, 0, time.Now()); decision != LeftoverKeep {
		release()
		t.Fatalf("Z9: a run here that still holds its original lock lost its runtime: %s", reason)
	}
	release()
	if decision, _, reason := leftoverDecision(dir, info, 0, time.Now()); decision != LeftoverCollect {
		t.Fatalf("Z9: a released run here kept its runtime: %s", reason)
	}
}
