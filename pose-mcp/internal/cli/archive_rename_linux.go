//go:build linux

package cli

import "golang.org/x/sys/unix"

// renameatNoReplace moves from in fromFd to to in toFd without replacing
// what is there.
func renameatNoReplace(fromFd int, from string, toFd int, to string) error {
	return unix.Renameat2(fromFd, from, toFd, to, unix.RENAME_NOREPLACE)
}
