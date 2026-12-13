//go:build linux

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// renameNoReplaceAtomic moves from to to in one step that fails on an
// occupied destination, renameat2 with RENAME_NOREPLACE, through the
// descriptors of both parents opened inside project: no name is linked and
// later removed, so an editor saving a new source meanwhile keeps it, and no
// cleanup ever deletes a destination by name (batch round 32, N1403).
// handled is false where the file system does not support the flag.
func renameNoReplaceAtomic(project *os.Root, from, to string) (handled bool, err error) {
	// Both parents are opened without following a link, as on Darwin: a
	// linked folder never redirects the move (batch round 34, relocation
	// N162).
	fromFd, err := openDirNoFollow(project.Name(), filepath.ToSlash(filepath.Dir(from)))
	if err != nil {
		return true, err
	}
	defer unix.Close(fromFd)
	toFd, err := openDirNoFollow(project.Name(), filepath.ToSlash(filepath.Dir(to)))
	if err != nil {
		return true, err
	}
	defer unix.Close(toFd)
	err = unix.Renameat2(fromFd, filepath.Base(from), toFd, filepath.Base(to), unix.RENAME_NOREPLACE)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS), errors.Is(err, unix.EOPNOTSUPP):
		return false, nil
	case errors.Is(err, unix.EEXIST):
		return true, fmt.Errorf("%s already exists; nothing was moved over it: %w", filepath.ToSlash(to), fs.ErrExist)
	}
	return true, &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}
