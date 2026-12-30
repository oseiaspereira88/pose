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
	stop, _, err := markDelegationActive(s.Root, activeRun(attempt), cancel)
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

// Batch round 35, reclaims J19, and round 36, K1: a runtime marked
// unconfirmed is kept while a process of its run may still use it, and
// after: only a person removes it.
func TestAnUnconfirmedTerminationKeepsTheRuntime(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-review-run-1234567890", 200*time.Hour)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := markRunUnconfirmed(root); err != nil {
		t.Fatal(err)
	}
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.PID, o.ProcessStart = gone.Process.Pid, "1" })
	old := time.Now().Add(-200 * time.Hour)
	os.Chtimes(dir, old, old)
	survivor := exec.Command("sleep", "30")
	survivor.Env = append(os.Environ(), "TMPDIR="+dir)
	if err := survivor.Start(); err != nil {
		t.Fatal(err)
	}
	scan, err := ScanLeftovers(tmp, 72, time.Now())
	survivor.Process.Kill()
	survivor.Wait()
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("J19/K1: a runtime a survivor uses was collectable: %+v %v", scan.Entries, err)
	}
	// Batch round 38, reclaims W3: with no process found, the mark still
	// stands: no scan proves the end.
	os.Chtimes(dir, old, old)
	scan, err = ScanLeftovers(tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("W3: a runtime marked unconfirmed was collectable: %+v %v", scan.Entries, err)
	}
}

// Batch round 36, reclaims K19: the mark is never written through a link a
// run left at its name.
func TestTheMarkDoesNotFollowALink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "victim")
	os.WriteFile(outside, []byte("keep"), 0o600)
	os.Symlink(outside, filepath.Join(dir, TerminationUnconfirmedFile))
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if markRunUnconfirmed(root) == nil {
		t.Fatal("K19: the mark was written over a link")
	}
	if raw, _ := os.ReadFile(outside); string(raw) != "keep" {
		t.Fatalf("K19: the target outside the runtime changed: %q", raw)
	}
}

// Batch round 36, reclaims K2: a lockless review runtime whose owner names
// another project is kept while that project's active runs name it, as
// seen from a scan run for a third project.
func TestAnotherProjectsActiveRunKeepsItsRuntime(t *testing.T) {
	a := Store{Root: t.TempDir()}
	attempt := "rat-" + strings.Repeat("fedcba9876543210", 4)
	_, cancel := context.WithCancel(context.Background())
	stop, _, err := markDelegationActive(a.Root, activeRun(attempt), cancel)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	path, _ := reviewRunRuntimeDirPath(attempt)
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, filepath.Base(path), 100*time.Hour)
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.PID, o.ProcessStart, o.Worktree = gone.Process.Pid, "1", a.Root })
	old := time.Now().Add(-100 * time.Hour)
	os.Chtimes(filepath.Join(dir, runtimeOwnerFile), old, old)
	os.Chtimes(dir, old, old)
	scan, err := ScanLeftoversFor(t.TempDir(), tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("K2: another project's active runtime was collectable: %+v %v", scan.Entries, err)
	}
}

// Batch round 37, reclaims S2: a lockless review runtime with no owner
// naming its project may be another project's sharing TMPDIR: it is kept.
func TestAnOwnerlessLocklessRuntimeIsKept(t *testing.T) {
	path, _ := reviewRunRuntimeDirPath("rat-" + strings.Repeat("0123456789abcdef", 4))
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, filepath.Base(path), 100*time.Hour)
	old := time.Now().Add(-100 * time.Hour)
	os.Chtimes(dir, old, old)
	scan, err := ScanLeftoversFor(t.TempDir(), tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("S2: an ownerless runtime was collectable: %+v %v", scan.Entries, err)
	}
}

// Batch round 37, reclaims S3: a dead owner copied into a later directory
// of the same name does not fit it, and a free lock does not outweigh an
// active marker naming the run.
func TestACopiedOwnerAndAFreeLockDoNotCollectALiveRuntime(t *testing.T) {
	attempt := "rat-" + strings.Repeat("0123456789abcdef", 4)
	path, _ := reviewRunRuntimeDirPath(attempt)
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, filepath.Base(path), 100*time.Hour)
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.PID, o.ProcessStart = gone.Process.Pid, "1" })
	raw, _ := os.ReadFile(filepath.Join(dir, runtimeOwnerFile))
	// The earlier directory is kept aside, so the later one is another
	// inode.
	os.Rename(dir, filepath.Join(t.TempDir(), "earlier"))
	os.Mkdir(dir, 0o700)
	os.WriteFile(filepath.Join(dir, runtimeOwnerFile), raw, 0o600)
	old := time.Now().Add(-100 * time.Hour)
	os.Chtimes(filepath.Join(dir, runtimeOwnerFile), old, old)
	os.Chtimes(dir, old, old)
	scan, err := ScanLeftoversFor(t.TempDir(), tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("S3: a copied dead owner collected a fresh directory: %+v %v", scan.Entries, err)
	}

	s := Store{Root: t.TempDir()}
	_, cancel := context.WithCancel(context.Background())
	stop, _, err := markDelegationActive(s.Root, activeRun(attempt), cancel)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	os.RemoveAll(dir)
	os.Mkdir(dir, 0o700)
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.PID, o.ProcessStart, o.Worktree = gone.Process.Pid, "1", s.Root })
	os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0o600)
	os.Chtimes(filepath.Join(dir, runtimeOwnerFile), old, old)
	os.Chtimes(filepath.Join(dir, runtimeLockFile), old, old)
	os.Chtimes(dir, old, old)
	scan, err = ScanLeftoversFor(s.Root, tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("S3: a free lock collected a runtime an active marker names: %+v %v", scan.Entries, err)
	}
}
