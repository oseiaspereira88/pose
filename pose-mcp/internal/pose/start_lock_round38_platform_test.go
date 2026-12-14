//go:build darwin || windows

package pose

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

// Batch round 38, reclaims W9: outside Linux a runtime's owner is proven
// ended by its recorded start: an exited process, or its pid now another
// process's, is gone; a running one with its start is live.
func TestARuntimeOwnerIsJudgedOutsideLinux(t *testing.T) {
	host, _ := os.Hostname()
	self := StartLockOwner{PID: os.Getpid(), Host: host}
	identifyStartLockProcess(&self)
	if self.ProcessStart == "" {
		t.Fatal("W9: the process start was not recorded")
	}
	if liveness, detail := probeRuntimeOwner(self); liveness != LockOwnerActive {
		t.Fatalf("W9: this running process was %s: %s", liveness, detail)
	}
	other := self
	other.ProcessStart = "1"
	if liveness, _ := probeRuntimeOwner(other); liveness != LockOwnerDead {
		t.Fatalf("W9: a pid with another start was %s", liveness)
	}
	name, args := "sleep", []string{"30"}
	if runtime.GOOS == "windows" {
		name, args = "ping", []string{"-n", "30", "127.0.0.1"}
	}
	gone := exec.Command(name, args...)
	if err := gone.Start(); err != nil {
		t.Fatal(err)
	}
	// The child is killed and waited for on every path out (batch round
	// 39, reclaims Z16).
	reaped := false
	reap := func() {
		if !reaped {
			reaped = true
			gone.Process.Kill()
			gone.Wait()
		}
	}
	defer reap()
	ended := StartLockOwner{PID: gone.Process.Pid, Host: host}
	identifyStartLockProcess(&ended)
	if ended.ProcessStart == "" {
		t.Fatal("fixture: the child's start was not read")
	}
	reap()
	if liveness, _ := probeRuntimeOwner(ended); liveness != LockOwnerDead {
		t.Fatalf("W9: an exited owner was %s", liveness)
	}
}
