//go:build linux

package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 36, reclaims K20: a free lock against a live owner keeps the
// runtime.
func TestAFreeLockWithALiveOwnerIsKept(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-review-run-abcdef0123", 100*time.Hour)
	// The live owner is another process: an owner that is this process
	// held the lock here, and the lock just taken shows it released.
	live := exec.Command("sleep", "30")
	if err := live.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { live.Process.Kill(); live.Wait() }()
	writeOwnerFor(t, dir, func(o *StartLockOwner) {
		o.PID = live.Process.Pid
		o.ProcessStart, _ = processStartTime(o.PID)
	})
	if err := os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	scan, err := ScanLeftovers(tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("K20: a free lock against a live owner was collectable: %+v %v", scan.Entries, err)
	}
}
