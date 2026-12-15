//go:build unix

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// lockRegistrationFence holds file, a fence, for this process until it is
// closed: a fence held is live, never an interrupted cleanup's (batch round
// 45, reclaims A2).
func lockRegistrationFence(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}
