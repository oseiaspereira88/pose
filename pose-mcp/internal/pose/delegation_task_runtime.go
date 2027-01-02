package pose

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync/atomic"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// taskRuntime binds the task runner to this project and machine.
func (s DelegationTasks) taskRuntime() TaskRuntime {
	return TaskRuntime{
		Host:      ReviewHost(),
		Process:   delegation.TaskProcess{Processes: engineEffects(), Isolate: isolateProcessGroup, Terminate: killProcessGroup},
		RecordDir: func(inProject bool) (string, error) { return taskRunsDir(s.Root, inProject, true) },
		Create:    createTaskFile,
		MarkActive: func(run ReviewRun, cancel context.CancelFunc) (func(...bool), *atomic.Bool, error) {
			return markDelegationActive(s.Root, run, cancel)
		},
		OwnRuntime: s.ownTaskRuntime,
		Live: func(attempt, format string, secrets []string, sessionPattern, session string, limit int64) (io.Writer, func()) {
			live := startDelegationLive(s.Root, attempt, format, secrets, sessionPattern, session, limit)
			if live == nil {
				return nil, nil
			}
			return live, func() {
				live.Close()
				_ = os.Remove(delegationLivePath(s.Root, attempt))
			}
		},
		ReadOutput:     ReadReviewAdapterFile,
		SaveSession:    func(session string) (string, error) { return saveReviewSession(s.Root, session) },
		DraftAttempted: reviewDraftAttempted,
		ExecutionCause: executionCause,
	}
}

// ownTaskRuntime lets housekeeping tell a live run's directory from a killed
// one's by its owner (spec pose-reclaims-its-own-leftovers R1); without one it
// waits for the retention. A run whose owner is not recorded would age out
// under the retention while it runs quietly: it does not start (batch round
// 32, N6).
func (s DelegationTasks) ownTaskRuntime(dir string) (release, confirmEnded func(), err error) {
	releaseOwner, err := writeRuntimeOwner(dir, s.Root, runtimeOwnerTaskOperation)
	if err != nil {
		return nil, nil, fmt.Errorf("pose: the task run's owner is not recorded in %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err == nil {
		err = markRunUnconfirmed(root)
	}
	if err != nil {
		if root != nil {
			root.Close()
		}
		releaseOwner()
		return nil, nil, fmt.Errorf("pose: the task run's runtime %s is not marked before the launch: %w", dir, err)
	}
	return func() {
		root.Close()
		releaseOwner()
	}, func() { _ = clearRunUnconfirmed(root) }, nil
}
