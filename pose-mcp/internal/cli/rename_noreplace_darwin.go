//go:build darwin

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

// renameNoReplaceAtomic moves from to to in one exclusive step through both
// parents opened inside project without following a link, renameatx_np with
// RENAME_EXCL: a linked parent never redirects the move (batch round 34,
// relocation N162).
func renameNoReplaceAtomic(project *os.Root, from, to string) (bool, error) {
	fromFd, err := openDirNoFollow(project.Name(), path.Dir(from))
	if err != nil {
		return true, err
	}
	defer unix.Close(fromFd)
	toFd, err := openDirNoFollow(project.Name(), path.Dir(to))
	if err != nil {
		return true, err
	}
	defer unix.Close(toFd)
	err = unix.RenameatxNp(fromFd, path.Base(from), toFd, path.Base(to), unix.RENAME_EXCL)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS):
		return false, nil
	case errors.Is(err, unix.EEXIST):
		return true, fmt.Errorf("%s already exists; nothing was moved over it: %w", path.Clean(to), fs.ErrExist)
	}
	return true, &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}
