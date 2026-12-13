//go:build linux

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/unix"
)

// archiveMove is a move of one knowledge file whose parents stay pinned
// until release: the undo goes through the same directories the move did.
type archiveMove struct {
	undo    func() error
	release func()
}

// openDirNoFollow opens rel below root one component at a time, never
// following a link, so a parent replaced by a link is refused rather than
// followed (batch round 34, knowledge Move4).
func openDirNoFollow(root, rel string) (int, error) {
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			unix.Close(fd)
			return -1, fmt.Errorf("%s leaves the project", rel)
		}
		next, err := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		unix.Close(fd)
		if err != nil {
			return -1, fmt.Errorf("its directory %s is a link or cannot be opened: %w", rel, err)
		}
		fd = next
	}
	return fd, nil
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
