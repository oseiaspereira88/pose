//go:build linux

package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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
	// digest is the moved object's content, read through the descriptor
	// held since before the move; "" where the move holds none.
	digest string
	// stillMoved reports whether the destination's name still holds the
	// moved object.
	stillMoved func() error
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
	// The source is opened without following a link and held: the journal
	// hashes this object, and the undo moves back only this object (batch
	// round 35, knowledge Identity5).
	srcFd, err := unix.Openat(fromFd, path.Base(from), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		release()
		return archiveMove{}, err
	}
	held := os.NewFile(uintptr(srcFd), from)
	release = func() {
		held.Close()
		unix.Close(fromFd)
		unix.Close(toFd)
	}
	var st unix.Stat_t
	if err := unix.Fstat(srcFd, &st); err != nil {
		release()
		return archiveMove{}, err
	} else if st.Mode&unix.S_IFMT != unix.S_IFREG {
		release()
		return archiveMove{}, fmt.Errorf("%s is not a regular file", from)
	}
	var named unix.Stat_t
	if err := unix.Fstatat(fromFd, path.Base(from), &named, unix.AT_SYMLINK_NOFOLLOW); err != nil || named.Dev != st.Dev || named.Ino != st.Ino {
		release()
		return archiveMove{}, fmt.Errorf("%s changed while it was opened", from)
	}
	isMoved := func(dirFd int, name string) error {
		var now unix.Stat_t
		if err := unix.Fstatat(dirFd, name, &now, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return err
		}
		if now.Dev != st.Dev || now.Ino != st.Ino {
			return fmt.Errorf("%s no longer holds the archived file: another writer replaced it", name)
		}
		return nil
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
		// Only the moved object goes back: a replacement at the
		// destination's name is left there and the undo fails.
		if err := isMoved(toFd, path.Base(to)); err != nil {
			return err
		}
		return unix.Renameat2(toFd, path.Base(to), fromFd, path.Base(from), unix.RENAME_NOREPLACE)
	}
	if err := isMoved(toFd, path.Base(to)); err != nil {
		return archiveMove{undo: undo, release: release}, fmt.Errorf("the move landed on another object: %w", err)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(io.NewSectionReader(held, 0, 1<<62), archiveDigestMaxBytes+1))
	if err == nil && n > archiveDigestMaxBytes {
		err = fmt.Errorf("%s exceeds %d bytes", to, archiveDigestMaxBytes)
	}
	if err != nil {
		return archiveMove{undo: undo, release: release}, err
	}
	digest := "sha256:" + hex.EncodeToString(h.Sum(nil))
	return archiveMove{undo: undo, release: release, digest: digest, stillMoved: func() error { return isMoved(toFd, path.Base(to)) }}, nil
}

// archiveDigestMaxBytes bounds the archived content hashed, as the journal
// bounds a relocated file.
const archiveDigestMaxBytes = 256 << 20
