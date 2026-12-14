//go:build unix

package cli

import (
	"os/exec"
	"syscall"
)

// setProcessGroup places the child in its own process group so cancellation
// can terminate descendants too (spec pose-validation-runtime-guardrails).
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessGroup terminates the child's whole process group.
func killProcessGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// terminateProcessGroup asks the child's whole process group to stop, so a
// child that owns descendants in other groups (a review adapter) can end
// them before it exits (batch round 27, N1).
func terminateProcessGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
}

// terminateProcessOnly asks the child alone to stop, through its process
// handle, which never signals a pid its wait already reaped (batch round
// 37, runs Signal12).
func terminateProcessOnly(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Signal(syscall.SIGTERM)
}
