//go:build darwin

package pose

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// platformProcessStart is pid's start time to the microsecond, from the
// kernel's process table; gone when no process has the pid.
func platformProcessStart(pid int) (string, bool, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if err != nil {
		return "", false, err
	}
	if len(procs) == 0 || int(procs[0].Proc.P_pid) != pid {
		return "", true, nil
	}
	if procs[0].Proc.P_stat == 5 { // SZOMB: ended, not yet reaped
		return "", true, nil
	}
	start := procs[0].Proc.P_starttime
	return fmt.Sprintf("%d.%06d", start.Sec, start.Usec), false, nil
}
