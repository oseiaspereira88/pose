//go:build unix

package pose

import (
	"fmt"
	"testing"

	"golang.org/x/sys/unix"
)

// Batch round 14, settings N509: only another holder is waited for.
func TestOnlyAnotherHolderIsWaitedFor(t *testing.T) {
	if !lockContended(fmt.Errorf("flock: %w", unix.EWOULDBLOCK)) {
		t.Fatal("a held lock was not waited for")
	}
	if lockContended(fmt.Errorf("flock: %w", unix.EBADF)) || lockContended(fmt.Errorf("flock: %w", unix.ENOLCK)) {
		t.Fatal("an error waiting cannot clear was waited for")
	}
}
