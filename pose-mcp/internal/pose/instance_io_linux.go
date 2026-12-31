//go:build linux

package pose

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func createInstanceDirAt(fd int, name string) error { return syscall.Mkdirat(fd, name, 0755) }

// openInstanceDirByDescriptor walks clean from projectRoot one component at
// a time, each opened from its parent's descriptor with O_NOFOLLOW, so no
// link is followed even when it resolves inside the project, O_DIRECTORY, so
// any other kind of entry is refused, and O_NONBLOCK, so a FIFO substituted
// for a directory never blocks the open. A component checked and then
// replaced before its opening is refused; one that disappears is a change,
// not an absence. The final descriptor becomes the returned handle through
// its /proc entry, which names that object and no path (batch round 28,
// IO9LinkTraversal, IO9DirectoryOpenBlocks and IO9DisappearingDirectory).
func openInstanceDirByDescriptor(projectRoot, clean string, create *instanceCreators) (*os.Root, bool, error) {
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		return nil, false, nil
	}
	const flags = syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK | syscall.O_CLOEXEC
	fd, err := syscall.Open(projectRoot, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, true, &os.PathError{Op: "open", Path: projectRoot, Err: err}
	}
	if clean != "." {
		for _, comp := range strings.Split(clean, "/") {
			var checked unix.Stat_t
			err := unix.Fstatat(fd, comp, &checked, unix.AT_SYMLINK_NOFOLLOW)
			if errors.Is(err, syscall.ENOENT) && create != nil {
				if merr := create.byDescriptor(fd, comp); merr != nil && !errors.Is(merr, syscall.EEXIST) {
					syscall.Close(fd)
					return nil, true, &os.PathError{Op: "mkdir", Path: comp, Err: merr}
				}
				err = unix.Fstatat(fd, comp, &checked, unix.AT_SYMLINK_NOFOLLOW)
			}
			if err != nil {
				syscall.Close(fd)
				return nil, true, &os.PathError{Op: "lstat", Path: clean, Err: err}
			}
			if checked.Mode&syscall.S_IFMT != syscall.S_IFDIR {
				syscall.Close(fd)
				return nil, true, fmt.Errorf("pose: %s: %s is not a directory of the project (a link or another kind of file)", clean, comp)
			}
			if betweenInstanceDirCheckAndOpen != nil {
				betweenInstanceDirCheckAndOpen(comp)
			}
			next, err := syscall.Openat(fd, comp, flags, 0)
			syscall.Close(fd)
			if err != nil {
				return nil, true, fmt.Errorf("pose: %s: %s changed while it was opened: %v", clean, comp, err)
			}
			var opened syscall.Stat_t
			if err := syscall.Fstat(next, &opened); err != nil || opened.Dev != checked.Dev || opened.Ino != checked.Ino {
				syscall.Close(next)
				return nil, true, fmt.Errorf("pose: %s: %s changed while it was opened", clean, comp)
			}
			fd = next
		}
	}
	defer syscall.Close(fd)
	var held syscall.Stat_t
	if err := syscall.Fstat(fd, &held); err != nil {
		return nil, true, err
	}
	root, err := os.OpenRoot("/proc/self/fd/" + strconv.Itoa(fd))
	if err != nil {
		return nil, true, err
	}
	// A failed stat returns no FileInfo: the error is handled before
	// anything reads it (batch round 30, IO11Stat).
	info, err := root.Stat(".")
	if err != nil {
		root.Close()
		return nil, true, fmt.Errorf("pose: %s changed while it was opened: %w", clean, err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Dev != held.Dev || st.Ino != held.Ino {
		root.Close()
		return nil, true, fmt.Errorf("pose: %s changed while it was opened", clean)
	}
	return root, true, nil
}
