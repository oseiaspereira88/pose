//go:build linux

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// renameExclusivePath moves from to to in one step that fails on an
// occupied destination; handled is false where the file system has no such
// step (batch round 33, N1503 and N1504).
func renameExclusivePath(from, to string) (handled bool, err error) {
	err = unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS), errors.Is(err, unix.EOPNOTSUPP):
		return false, nil
	case errors.Is(err, unix.EEXIST):
		return true, fmt.Errorf("%s already exists; nothing was moved over it: %w", to, fs.ErrExist)
	}
	return true, &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}
