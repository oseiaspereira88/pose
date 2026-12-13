//go:build darwin

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// renameExclusivePath moves from to to in one step that fails on an
// occupied destination, renamex_np with RENAME_EXCL; handled is false where
// the volume does not support it (batch round 33, N1503 and N1504).
func renameExclusivePath(from, to string) (handled bool, err error) {
	err = unix.RenamexNp(from, to, unix.RENAME_EXCL)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS):
		return false, nil
	case errors.Is(err, unix.EEXIST):
		return true, fmt.Errorf("%s already exists; nothing was moved over it: %w", to, fs.ErrExist)
	}
	return true, &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}
