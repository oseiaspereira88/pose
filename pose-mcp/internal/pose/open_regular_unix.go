//go:build unix

package pose

import (
	"os"
	"syscall"
)

// openRegularNoFollow opens path without following a final link and without
// blocking on a FIFO or device, so the caller checks the opened object.
func openRegularNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}
