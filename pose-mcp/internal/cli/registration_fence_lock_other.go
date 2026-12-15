//go:build !unix

package cli

import "os"

// lockRegistrationFence is a no-op where the system refuses to remove a
// file another process holds open: the fence is held by its open handle.
func lockRegistrationFence(file *os.File) error { return nil }
