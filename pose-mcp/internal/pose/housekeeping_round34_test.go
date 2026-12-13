package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Batch round 34, reclaims C1: a free runtime lock proves a run ended only
// where that run published its owner; a fresh directory with a lock and no
// owner is judged by the retention, and kept.
func TestAFreeLockWithoutAnOwnerProvesNothing(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-index-7", 0)
	if err := os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(dir)
	if d, _, reason := leftoverDecision(dir, info, 1, time.Now()); d != LeftoverKeep {
		t.Fatalf("C1: a free lock without an owner collected a fresh directory: %s", reason)
	}
}

// Reclaims C1: a start that meets a probe holding its runtime lock waits
// for the probe instead of failing.
func TestAStartWaitsForAProbeOfItsLock(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state, release := takeRuntimeLock(dir)
	if state != runtimeLockFree {
		t.Fatalf("fixture: the lock is %s", state)
	}
	go func() { time.Sleep(200 * time.Millisecond); release() }()
	held, err := holdRuntimeLock(dir)
	if err != nil {
		t.Fatalf("C1: the start failed on a brief probe: %v", err)
	}
	held()
}

// Batch round 34, reclaims C2: collectors of one directory are serialized,
// and a put back never replaces a directory created at the name since.
func TestCollectorsAreSerializedAndNeverReplace(t *testing.T) {
	tmp := t.TempDir()
	mkLeftover(t, tmp, "pose-index-42", 100*time.Hour)
	scan, err := ScanLeftovers(tmp, 1, time.Now())
	if err != nil || len(scan.Entries) != 1 {
		t.Fatalf("scan: %+v %v", scan, err)
	}
	unlock, err := holdCollectorLock(tmp)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- RemoveLeftover(tmp, scan.Entries[0]) }()
	select {
	case err := <-done:
		t.Fatalf("C2: a collector ran while another held the collectors' lock: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	from, to := filepath.Join(tmp, "a"), filepath.Join(tmp, "b")
	os.Mkdir(from, 0o700)
	os.Mkdir(to, 0o700)
	if err := renameNoReplacePath(from, to); err == nil {
		t.Fatal("C2: a put back replaced a directory created at the name")
	}
}

// Batch round 34, reclaims C3: the run's runtime lock is released only once
// its worktree's registration is gone, so no collector moves the checkout
// during its own teardown.
func TestTheTeardownHoldsTheLockUntilTheRegistrationIsGone(t *testing.T) {
	f := makeContainmentCleanupFixture(t)
	registration := ""
	if gitDir, err := os.ReadFile(filepath.Join(f.worktree, ".git")); err == nil {
		registration = filepath.Clean(strings.TrimSpace(strings.TrimPrefix(string(gitDir), "gitdir:")))
	}
	released, registeredAtRelease := false, true
	f.ownership.releaseLock = func() {
		released = true
		_, err := os.Lstat(registration)
		registeredAtRelease = err == nil
	}
	if err := f.cleanup(); err != nil {
		t.Fatal(err)
	}
	if !released || registeredAtRelease || registration == "" {
		t.Fatalf("C3: the lock was released (%v) while the registration %s stood (%v)", released, registration, registeredAtRelease)
	}
}

// Batch round 34, reclaims C11: a producer that only reads its scratch for
// longer than the retention is live while it holds the scratch's lock, and
// its scratch is collected once it ended.
func TestALiveScratchProducerIsKept(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-publish-123", 0)
	release, err := HoldScratchOwner(dir, "", ScratchOwnerPublishOperation)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{filepath.Join(dir, "output.txt"), filepath.Join(dir, runtimeOwnerFile), filepath.Join(dir, runtimeLockFile), dir} {
		os.Chtimes(p, old, old)
	}
	info, _ := os.Lstat(dir)
	if d, _, reason := leftoverDecision(dir, info, 1, time.Now()); d != LeftoverKeep {
		t.Fatalf("C11: a live producer's scratch was collected: %s", reason)
	}
	release()
	if d, _, reason := leftoverDecision(dir, info, 1, time.Now()); d != LeftoverCollect {
		t.Fatalf("C11: an ended producer's scratch was kept: %s", reason)
	}
}

// Batch round 34, reclaims C21: each removal is handed to its record before
// the next removal starts.
func TestEachRemovalIsRecordedBeforeTheNext(t *testing.T) {
	root := t.TempDir()
	tmp := t.TempDir()
	for _, name := range []string{"pose-review-run-0000000041", "pose-review-run-0000000042"} {
		dir := mkLeftover(t, tmp, name, 100*time.Hour)
		writeOwnerFor(t, dir, func(o *StartLockOwner) {})
		os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0o600)
	}
	present := []int{}
	got := AutoCollectLeftovers(root, tmp, time.Now(), func(Leftover) {
		entries, _ := os.ReadDir(tmp)
		n := 0
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "pose-review-run-") {
				n++
			}
		}
		present = append(present, n)
	})
	if len(got.Removed) != 2 || len(present) != 2 || present[0] != 1 || present[1] != 0 {
		t.Fatalf("C21: the records came at %v for %d removals (%+v)", present, len(got.Removed), got)
	}
}

// Batch round 35, settings N73: a free lock beside an owner file that
// cannot be read is kept, as without a lock, never aged out.
func TestAFreeLockWithAMalformedOwnerIsKept(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-review-run-0000000073", 100*time.Hour)
	os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0o600)
	os.WriteFile(filepath.Join(dir, runtimeOwnerFile), []byte("{not json"), 0o600)
	old := time.Now().Add(-100 * time.Hour)
	os.Chtimes(filepath.Join(dir, runtimeLockFile), old, old)
	os.Chtimes(filepath.Join(dir, runtimeOwnerFile), old, old)
	os.Chtimes(dir, old, old)
	info, _ := os.Lstat(dir)
	if decision, _, reason := leftoverDecision(dir, info, 72, time.Now()); decision != LeftoverKeep {
		t.Fatalf("N73: a free lock with a malformed owner aged out: %s", reason)
	}
}
