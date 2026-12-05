//go:build !unix

package cli

import "testing"

func assertFIFODoesNotBlock(*testing.T, string, func()) {}

// testProcessAlive cannot probe a process here; the caller's wait ends.
func testProcessAlive(int) bool { return false }
