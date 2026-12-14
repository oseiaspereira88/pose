//go:build linux || darwin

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
	// unguard removes the purge guard the move wrote, through the
	// directory it moved into (batch round 42, knowledge Guard12).
	unguard func() error
	undo    func() error
	release func()
	// digest is the moved object's content, read through the descriptor
	// held since before the move; "" where the move holds none.
	digest string
	// stillMoved reports whether the destination's name still holds the
	// moved object, unchanged since it was hashed.
	stillMoved func() error
	// held reports whether the destination's name still holds the moved
	// object, whatever its times: what the undo can still move back
	// (batch round 38, knowledge InPlace8).
	held func() error
	// landed is where the last undo put the moved object back: its
	// source, or a recovery name beside it (batch round 39, knowledge
	// Save9).
	landed func() string
	// keep renames the moved object, still at the destination, to a name
	// beside it no purge takes, through the directory the move reached,
	// and checks it is that object there (batch round 43, knowledge
	// Rotate13).
	keep func(kept string) error
}

// moveArchive moves from to to inside project through both parents opened
// without following a link, in one exclusive step; the undo renames back
// through the same descriptors. Where the file system lacks the exclusive
// step, the portable move is used.
func moveArchive(project *os.Root, from, to, guard string) (archiveMove, error) {
	fromFd, err := openDirNoFollow(project.Name(), path.Dir(from))
	if err != nil {
		return archiveMove{}, err
	}
	toFd, err := openDirNoFollow(project.Name(), path.Dir(to))
	if err != nil {
		unix.Close(fromFd)
		return archiveMove{}, err
	}
	// The purge guard is written through the destination's directory as
	// the move will reach it: a directory rotated meanwhile takes the
	// guard along with what is moved into it (batch round 42, knowledge
	// Guard12).
	var unguard func() error
	release := func() {
		if unguard != nil {
			_ = unguard()
		}
		unix.Close(fromFd)
		unix.Close(toFd)
	}
	if guard != "" {
		gfd, err := unix.Openat(toFd, path.Base(guard), unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
		if err != nil {
			release()
			return archiveMove{}, &archiveGuardError{guard: guard, err: err}
		}
		remove := func() error { return unix.Unlinkat(toFd, path.Base(guard), 0) }
		if err := fillArchiveGuard(os.NewFile(uintptr(gfd), guard), from, remove); err != nil {
			release()
			return archiveMove{}, &archiveGuardError{guard: guard, err: err}
		}
		unguard = remove
		if err := unix.Fsync(toFd); err != nil {
			release()
			return archiveMove{}, &archiveGuardError{guard: guard, err: err}
		}
		if afterArchiveGuard != nil {
			afterArchiveGuard()
		}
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
	closeAll := func() {
		held.Close()
		unix.Close(fromFd)
		unix.Close(toFd)
	}
	release = func() {
		if unguard != nil {
			_ = unguard()
		}
		closeAll()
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
			return fmt.Errorf("%s no longer holds the archived file: another writer replaced it: %w", name, errArchiveReplaced)
		}
		return nil
	}
	// The source is first claimed under a private name in its own
	// directory and checked to be the held object: a save that replaced
	// it after the check above is put back, never archived (batch round
	// 36, knowledge Source6).
	if archiveBeforeClaim != nil {
		archiveBeforeClaim()
	}
	claim := archiveClaimName(path.Base(from))
	err = renameatNoReplace(fromFd, path.Base(from), fromFd, claim)
	switch {
	case err == nil:
	case errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS), errors.Is(err, unix.EOPNOTSUPP), errors.Is(err, unix.ENOTSUP):
		release()
		return portableArchiveMove(project, from, to, guard)
	default:
		release()
		return archiveMove{}, &os.LinkError{Op: "rename", Old: from, New: claim, Err: err}
	}
	if err := isMoved(fromFd, claim); err != nil {
		back := renameatNoReplace(fromFd, claim, fromFd, path.Base(from))
		release()
		if back != nil {
			return archiveMove{}, fmt.Errorf("%s was replaced while it was archived, and the replacement could not be put back from %s: %v", from, claim, back)
		}
		return archiveMove{}, fmt.Errorf("%s was replaced while it was archived; the replacement was put back", from)
	}
	err = renameatNoReplace(fromFd, claim, toFd, path.Base(to))
	if err != nil {
		back := renameatNoReplace(fromFd, claim, fromFd, path.Base(from))
		release()
		if back != nil {
			return archiveMove{}, fmt.Errorf("%s could not be archived (%v), nor put back from %s: %v", from, err, claim, back)
		}
		if errors.Is(err, unix.EEXIST) {
			return archiveMove{}, fmt.Errorf("%s already exists: it is never replaced: %w", to, fs.ErrExist)
		}
		return archiveMove{}, &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	// Moved, the original's guard is the caller's to remove, once the move
	// is recorded or undone.
	release = closeAll
	landed := ""
	undo := func() error {
		// Only the moved object goes back: the destination's name is
		// claimed privately first and checked, so a replacement at it is
		// left there and the undo fails (batch round 36, knowledge
		// Undo6).
		c := archiveClaimName(path.Base(to))
		if err := renameatNoReplace(toFd, path.Base(to), toFd, c); err != nil {
			return err
		}
		if err := isMoved(toFd, c); err != nil {
			if back := renameatNoReplace(toFd, c, toFd, path.Base(to)); back != nil {
				return fmt.Errorf("%v; what replaced it could not be put back and is left at %s (%v)", err, path.Join(path.Dir(to), c), back)
			}
			return err
		}
		if err := renameatNoReplace(toFd, c, fromFd, path.Base(from)); err != nil {
			// A save recreated the source: the original goes beside it
			// under a recovery name, out of the archive a purge empties,
			// never over the save (batch round 39, knowledge Save9).
			var occupied unix.Stat_t
			if unix.Fstatat(fromFd, path.Base(from), &occupied, unix.AT_SYMLINK_NOFOLLOW) == nil {
				r := archiveRecoveryName(path.Base(from))
				rerr := renameatNoReplace(toFd, c, fromFd, r)
				if rerr == nil {
					landed = path.Join(path.Dir(from), r)
					return nil
				}
				// Both names said, not only the first (batch round 39,
				// knowledge Recovery9).
				err = fmt.Errorf("%s is taken (%v), and so is the recovery name %s (%v)", from, err, path.Join(path.Dir(from), r), rerr)
			}
			// A destination refilled meanwhile leaves the original under
			// its private claim, which is said (batch round 40, knowledge
			// Recovery10).
			if beforeArchiveRestore != nil {
				beforeArchiveRestore()
			}
			if back := renameatNoReplace(toFd, c, toFd, path.Base(to)); back != nil {
				return fmt.Errorf("%v; the original could not be put back at %s either and is left at %s (%v)", err, to, path.Join(path.Dir(to), c), back)
			}
			return err
		}
		landed = from
		return nil
	}
	if err := isMoved(toFd, path.Base(to)); err != nil {
		return archiveMove{undo: undo, release: release, unguard: unguard}, fmt.Errorf("the move landed on another object: %w", err)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(io.NewSectionReader(held, 0, 1<<62), archiveDigestMaxBytes+1))
	if err == nil && n > archiveDigestMaxBytes {
		err = fmt.Errorf("%s exceeds %d bytes", to, archiveDigestMaxBytes)
	}
	if err != nil {
		return archiveMove{undo: undo, release: release, unguard: unguard}, err
	}
	var hashed unix.Stat_t
	if err := unix.Fstat(srcFd, &hashed); err != nil {
		return archiveMove{undo: undo, release: release, unguard: unguard}, err
	}
	digest := "sha256:" + hex.EncodeToString(h.Sum(nil))
	stillMoved := func() error {
		if err := isMoved(toFd, path.Base(to)); err != nil {
			return err
		}
		// Written in place since it was hashed, its content is not the
		// journal's (batch round 36, knowledge Directory6).
		var now unix.Stat_t
		if err := unix.Fstat(srcFd, &now); err != nil || now.Size != hashed.Size || now.Mtim != hashed.Mtim || now.Ctim != hashed.Ctim {
			return fmt.Errorf("%s was written to after it was archived", to)
		}
		return nil
	}
	stillHeld := func() error { return isMoved(toFd, path.Base(to)) }
	keep := func(kept string) error {
		if err := renameatNoReplace(toFd, path.Base(to), toFd, kept); err != nil {
			return err
		}
		if err := isMoved(toFd, kept); err != nil {
			if back := renameatNoReplace(toFd, kept, toFd, path.Base(to)); back != nil {
				return fmt.Errorf("%v; what was there could not be put back at %s and is left at %s (%v)", err, to, path.Join(path.Dir(to), kept), back)
			}
			return err
		}
		return nil
	}
	return archiveMove{undo: undo, release: release, unguard: unguard, digest: digest, stillMoved: stillMoved, held: stillHeld, landed: func() string { return landed }, keep: keep}, nil
}
