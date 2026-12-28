//go:build windows

package pose

import (
	"context"
	"fmt"
	"os"
	"os/exec"
)

// On Windows the context kills the adapter's process; WaitDelay releases the
// pipes its children may still hold.
func isolateProcessGroup(cmd *exec.Cmd) {}

func killProcessGroup(cmd *exec.Cmd) error                { return nil }
func openReviewAdapterFile(path string) (*os.File, error) { return os.Open(path) }
func reviewSetupCommand(ctx context.Context, source *exec.Cmd) *exec.Cmd {
	cmd := engineEffects().NewProcessContext(ctx, source.Path, source.Args[1:]...)
	cmd.Env = source.Env
	return cmd
}

func reviewProcessGroupAvailable() error { return fmt.Errorf("process-group termination unsupported") }

// openReviewRootFile keeps on Windows the verification by name that the
// descriptor checks replace elsewhere: a link is refused before the open, and
// the opened file must be the one that was checked (spec pose-instance-io-is-
// bound-to-the-checked-object D1; batch round 20, IO-N2). Windows has no
// FIFO to block on.
func openReviewRootFile(root *os.Root, path string) (*os.File, error) {
	// The check below is by name: the operation says so (D1, IO4Windows).
	noteInstanceIOPathCheck()
	before, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if before.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("pose: %s is a link; on Windows the check is made by name", path)
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(before, after) {
		f.Close()
		return nil, fmt.Errorf("pose: %s changed while it was opened; on Windows the check is made by name", path)
	}
	return f, nil
}
