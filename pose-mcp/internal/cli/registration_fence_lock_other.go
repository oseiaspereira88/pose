//go:build !unix && !windows

package cli

import "os"

// lockRegistrationFence is a no-op where no file lock is known: the fence
// is held by its open handle only.
func lockRegistrationFence(file *os.File) error { return nil }
