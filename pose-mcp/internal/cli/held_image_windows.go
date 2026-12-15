//go:build windows

package cli

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// heldImageChangedSinceStart reports whether the file held may not be the
// image this process runs: it was created or written at or after the
// process started, as a file put at the path after a rename of the running
// one would be (batch round 48, cost N2). An unknown start time is
// uncertain, and the comparison is declined.
func heldImageChangedSinceStart(info os.FileInfo) bool {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
		return true
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return true
	}
	start := time.Unix(0, created.Nanoseconds())
	changed := time.Unix(0, data.CreationTime.Nanoseconds())
	if written := time.Unix(0, data.LastWriteTime.Nanoseconds()); written.After(changed) {
		changed = written
	}
	return replacedAtOrAfter(changed, start)
}
