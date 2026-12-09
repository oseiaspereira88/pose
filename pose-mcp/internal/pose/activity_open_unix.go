//go:build !windows

package pose

import (
	"os"
	"syscall"
)

// openActivityFile opens a journal file without blocking on a FIFO or a
// device and without following a link: anything but the regular file is
// then refused by activityFileIsChecked before it is read or written (batch
// round 20, activity-events-journal N1/N2).
func openActivityFile(path string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(path, flag|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, perm)
}
