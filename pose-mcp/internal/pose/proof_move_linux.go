package pose

import "golang.org/x/sys/unix"

func moveProof(from int, name string, to int, base string) error {
	return unix.Renameat2(from, name, to, base, unix.RENAME_NOREPLACE)
}
