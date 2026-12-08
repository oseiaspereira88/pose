//go:build windows

package pose

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func lockSpecTransferFile(file *os.File) (func(), error) {
	var overlapped windows.Overlapped
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	if err := windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, 1, 0, &overlapped); err != nil {
		return nil, err
	}
	return func() { _ = windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &overlapped) }, nil
}

// lockContended reports whether a failed lock attempt is another holder,
// worth waiting for, rather than an error that waiting cannot clear.
func lockContended(err error) bool {
	return errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING)
}
