//go:build unix

package pose

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func lockSpecTransferFile(file *os.File) (func(), error) {
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return nil, err
	}
	return func() { _ = unix.Flock(int(file.Fd()), unix.LOCK_UN) }, nil
}

// lockContended reports whether a failed lock attempt is another holder,
// worth waiting for, rather than an error that waiting cannot clear.
func lockContended(err error) bool {
	return errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR)
}
