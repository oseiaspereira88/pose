//go:build linux

package cli

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// Batch round 32, N3: the descendant scan reads each process's start time
// in the same pass as its parent link, so a later life of the PID is never
// taken for it.
func TestTheDescendantScanBindsEachLife(t *testing.T) {
	t.Parallel()
	parent := exec.Command("sh", "-c", "sleep 5 & wait")
	parent.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-parent.Process.Pid, syscall.SIGKILL); _ = parent.Wait() })
	var found []processHandle
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if found = processDescendants(parent.Process.Pid); len(found) > 0 {
			break
		}
	}
	if len(found) == 0 {
		t.Fatal("fixture: no descendant was found")
	}
	for _, h := range found {
		if h.start == "" || h.start != processStartTime(h.pid) {
			t.Fatalf("N3: descendant %d was scanned with start %q, its life is %q", h.pid, h.start, processStartTime(h.pid))
		}
	}
}

// Batch round 35, runs Scan10: a live process whose stat cannot be read
// makes the scan incomplete.
func TestAnUnreadableProcessMakesTheScanIncomplete(t *testing.T) {
	if _, complete := processDescendantsScan(os.Getpid()); !complete {
		t.Skip("this host's process table is not fully readable")
	}
	self := os.Getpid()
	procStatRead = func(p int) []string {
		if p == self {
			return nil
		}
		return procStat(p)
	}
	defer func() { procStatRead = procStat }()
	if _, complete := processDescendantsScan(1); complete {
		t.Fatal("Scan10: a scan that missed a live process is complete")
	}
}
