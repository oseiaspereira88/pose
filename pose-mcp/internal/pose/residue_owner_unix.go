//go:build unix

package pose

import (
	"os"
	"syscall"
)

// ExclusiveResidueFile checks the open descriptor, never a path supplied by a producer.
func ExclusiveResidueFile(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !FileOwnedByCurrentUser(info) {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
