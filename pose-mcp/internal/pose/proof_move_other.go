//go:build unix && !linux && !darwin

package pose

import "golang.org/x/sys/unix"

func moveProof(int, string, int, string) error { return unix.ENOSYS }
