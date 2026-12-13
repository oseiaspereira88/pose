//go:build linux

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

// archiveMove is a move of one knowledge file whose parents stay pinned
// until release: the undo goes through the same directories the move did.
type archiveMove struct {
	undo    func() error
	release func()
}

// moveArchive moves from to to inside project through both parents opened
// without following a link, in one exclusive step; the undo renames back
// through the same descriptors. Where the file system lacks the exclusive
// step, the portable move is used.
func moveArchive(project *os.Root, from, to string) (archiveMove, error) {
	fromFd, err := openDirNoFollow(project.Name(), path.Dir(from))
	if err != nil {
		return archiveMove{}, err
	}
	toFd, err := openDirNoFollow(project.Name(), path.Dir(to))
	if err != nil {
		unix.Close(fromFd)
		return archiveMove{}, err
	}
	release := func() {
		unix.Close(fromFd)
		unix.Close(toFd)
	}
	var st unix.Stat_t
	if err := unix.Fstatat(fromFd, path.Base(from), &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		release()
		return archiveMove{}, err
	} else if st.Mode&unix.S_IFMT != unix.S_IFREG {
		release()
		return archiveMove{}, fmt.Errorf("%s is not a regular file", from)
	}
	err = unix.Renameat2(fromFd, path.Base(from), toFd, path.Base(to), unix.RENAME_NOREPLACE)
	switch {
	case err == nil:
	case errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS), errors.Is(err, unix.EOPNOTSUPP):
		release()
		return portableArchiveMove(project, from, to)
	case errors.Is(err, unix.EEXIST):
		release()
		return archiveMove{}, fmt.Errorf("%s already exists: it is never replaced: %w", to, fs.ErrExist)
	default:
		release()
		return archiveMove{}, &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	undo := func() error {
		return unix.Renameat2(toFd, path.Base(to), fromFd, path.Base(from), unix.RENAME_NOREPLACE)
	}
	return archiveMove{undo: undo, release: release}, nil
}
