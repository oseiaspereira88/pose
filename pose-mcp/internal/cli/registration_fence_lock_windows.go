//go:build windows

package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockRegistrationFence holds file, a fence, for this process until it is
// closed. Windows lets another process delete a file held open, so the
// open handle alone does not keep a live fence: a byte-range lock does
// (batch round 46, reclaims F2).
func lockRegistrationFence(file *os.File) error {
	var overlapped windows.Overlapped
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	return windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, 1, 0, &overlapped)
}
