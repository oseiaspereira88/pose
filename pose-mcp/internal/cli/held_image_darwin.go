//go:build darwin

package cli

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// heldImageChangedSinceStart reports whether the file held may not be the
// image this process runs: it changed, or came to the path, at or after
// the process started (batch round 48, cost N2). An unknown start time is
// uncertain, and the comparison is declined.
func heldImageChangedSinceStart(info os.FileInfo) bool {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", os.Getpid())
	if err != nil {
		return true
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	start := time.Unix(kp.Proc.P_starttime.Sec, int64(kp.Proc.P_starttime.Usec)*int64(time.Microsecond))
	changed := time.Unix(st.Ctimespec.Unix())
	return replacedAtOrAfter(changed, start)
}
