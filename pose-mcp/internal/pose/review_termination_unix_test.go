//go:build !windows

package pose

import (
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestReviewGroupRequiresProofOfExit(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	pid := cmd.Process.Pid
	if err := verifyReviewProcessGroup(pid); err == nil {
		t.Fatal("live group accepted")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if err := verifyReviewProcessGroup(pid); err != nil {
		t.Fatal(err)
	}
}

func TestReviewGroupProbeFailsClosed(t *testing.T) {
	calls := 0
	probe := func(pid int, sig syscall.Signal) error {
		if pid != -42 || sig != 0 {
			t.Fatalf("unsafe probe %d %v", pid, sig)
		}
		calls++
		if calls == 1 {
			return nil
		}
		return syscall.ESRCH
	}
	if err := waitReviewGroupEmpty(42, time.Second, probe); err != nil || calls != 2 {
		t.Fatalf("calls %d: %v", calls, err)
	}
	for _, result := range []error{nil, syscall.EPERM} {
		if err := waitReviewGroupEmpty(42, 0, func(int, syscall.Signal) error { return result }); err == nil {
			t.Fatalf("accepted %v", result)
		}
	}
	for _, id := range []int{-1, 0, 1} {
		if err := waitReviewGroupEmpty(id, 0, probe); err == nil {
			t.Fatal(id)
		}
	}
}

func TestReviewTerminationListsLiveGroupMembers(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sleep", "30")
	isolateProcessGroup(cmd)
	var report reviewTermination
	report.watch(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	if err := cmd.Cancel(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if err := report.finish(cmd); err != nil {
		t.Fatal(err)
	}
	if got := report.description(); got != "processes observed at termination: "+strconv.Itoa(cmd.Process.Pid) {
		t.Fatal(got)
	}
}
