//go:build unix

package pose

import (
	"fmt"
	"os"
	"syscall"
)

// openRegularNoFollow opens path without following a final link and without
// blocking on a FIFO or device, so the caller checks the opened object.
func openRegularNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

// openNonBlockFlag keeps an open from waiting on a FIFO or device.
const openNonBlockFlag = syscall.O_NONBLOCK

// fileIdentity is the device and inode of info, or "".
func fileIdentity(info os.FileInfo) string {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprintf("%d:%d", st.Dev, st.Ino)
	}
	return ""
}

// FileOwnedByCurrentUser reports whether the current user owns info.
func FileOwnedByCurrentUser(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

// openNoFollowFlag makes an open refuse a final symbolic link.
const openNoFollowFlag = syscall.O_NOFOLLOW
