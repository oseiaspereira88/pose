//go:build darwin

package cli

import "golang.org/x/sys/unix"

// renameatNoReplace moves from in fromFd to to in toFd without replacing
// what is there, renameatx_np with RENAME_EXCL: the archive move holds its
// directories on Darwin as on Linux, so its undo follows them (batch round
// 38, knowledge Portable8).
func renameatNoReplace(fromFd int, from string, toFd int, to string) error {
	return unix.RenameatxNp(fromFd, from, toFd, to, unix.RENAME_EXCL)
}
