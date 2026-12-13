//go:build linux

package pose

import (
	"errors"

	"golang.org/x/sys/unix"
)

// renameNoReplacePath renames from to to, failing when to exists: an
// object created at to since is never replaced (batch round 34, reclaims
// C2).
func renameNoReplacePath(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) {
		return renameIfAbsent(from, to)
	}
	return err
}
