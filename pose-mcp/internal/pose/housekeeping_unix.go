//go:build unix

package pose

import (
	"io/fs"
	"os"
	"syscall"
)

// ownedByCurrentUser reports whether info belongs to the user running pose:
// housekeeping never judges another user's directory in a shared TMPDIR.
func ownedByCurrentUser(_ string, info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}
