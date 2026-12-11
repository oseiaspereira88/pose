//go:build linux || darwin

package pose

import "golang.org/x/sys/unix"

// FreeBytes is the space an unprivileged process may still write under
// dir, false when it cannot be read.
func FreeBytes(dir string) (uint64, bool) {
	var info unix.Statfs_t
	if unix.Statfs(dir, &info) != nil {
		return 0, false
	}
	return uint64(info.Bavail) * uint64(info.Bsize), true
}
