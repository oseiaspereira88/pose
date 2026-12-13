package pose

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Batch round 35, reclaims J2: the runtime lock is held until the runtime
// directory is gone, so no collector takes it for ended mid-teardown.
func TestTheTeardownHoldsTheLockUntilTheRuntimeIsGone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows releases the lock before removing the runtime")
	}
	f := makeContainmentCleanupFixture(t)
	released, presentAtRelease := false, true
	f.ownership.releaseLock = func() {
		released = true
		_, err := os.Lstat(f.tmp)
		presentAtRelease = err == nil
	}
	if err := f.cleanup(); err != nil {
		t.Fatal(err)
	}
	if !released || presentAtRelease {
		t.Fatalf("J2: the lock was released (%v) while the runtime %s stood (%v)", released, f.tmp, presentAtRelease)
	}
}

// Batch round 35, reclaims J1: the collectors' lock is this account's.
func TestTheCollectorsLockIsPerAccount(t *testing.T) {
	if uid := os.Getuid(); uid >= 0 && !strings.Contains(collectorLockFile, "-"+strconv.Itoa(uid)+".") {
		t.Fatalf("J1: the collectors' lock %q is shared across accounts", collectorLockFile)
	}
}

// Batch round 35, reclaims J4: a lockless runtime whose run an active
// delegation marker of the project names is kept, whatever dead owner its
// directory holds.
func TestAnActiveDelegationKeepsItsLocklessRuntime(t *testing.T) {
	s := Store{Root: t.TempDir()}
	attempt := "rat-" + strings.Repeat("0123456789abcdef", 4)
	_, cancel := context.WithCancel(context.Background())
	stop, _, err := s.markDelegationActive(activeRun(attempt), cancel)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	path, ok := reviewRunRuntimeDirPath(attempt)
	if !ok {
		t.Fatal("fixture: no runtime name for the attempt")
	}
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, filepath.Base(path), 100*time.Hour)
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.PID, o.ProcessStart = gone.Process.Pid, "1" })
	old := time.Now().Add(-100 * time.Hour)
	os.Chtimes(filepath.Join(dir, runtimeOwnerFile), old, old)
	os.Chtimes(dir, old, old)
	control, err := ScanLeftovers(tmp, 72, time.Now())
	if err != nil || len(control.Entries) != 1 || control.Entries[0].Decision != LeftoverCollect {
		t.Skipf("the fixture's dead owner is not proven here: %+v %v", control.Entries, err)
	}
	scan, err := ScanLeftoversFor(s.Root, tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("J4: a runtime an active delegation names was collected: %+v %v", scan.Entries, err)
	}
}

// Batch round 35, reclaims J19: a runtime whose run could not confirm its
// processes ended is kept, though its lock is free and it aged out.
func TestAnUnconfirmedTerminationKeepsTheRuntime(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-review-run-1234567890", 200*time.Hour)
	if err := markTerminationUnconfirmed(dir); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-200 * time.Hour)
	os.Chtimes(filepath.Join(dir, TerminationUnconfirmedFile), old, old)
	os.Chtimes(dir, old, old)
	scan, err := ScanLeftovers(tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("J19: an unconfirmed termination's runtime was collectable: %+v %v", scan.Entries, err)
	}
}
