package pose

import "github.com/harne8/pose-mcp/internal/delegation"

// Listing and naming delegated runs (spec pose-delegation-surface R11, and the
// listing pose-delegated-review-completion-signal extends).
//
// A person and an agent follow a task, not a process: an attempt and its
// continuations are one row, shown by their latest run. A reference names a
// row by attempt, by any of its runs, by label or by a prefix of its session.

import ()

// DelegationHistory combines review and task history for a project.
type DelegationHistory struct {
	readRuns     reviewRunsReader
	beginListing func() reservationHistory
}

// Delegations binds the inventory at listing time, so repeated calls do not
// reuse a spent or retired allowance.
func Delegations[S readInput](input S) DelegationHistory {
	s := historySource(projectRead(input))
	return DelegationHistory{
		readRuns:     reviewRunsForScan(s, nil).ReadReviewRuns,
		beginListing: func() reservationHistory { return s.withInventory().reservations() },
	}
}

// ListDelegationAttempts groups every recorded run by attempt, adds the runs
// in progress, and returns the losses the run history reports.
func (s DelegationHistory) ListDelegationAttempts() ([]DelegationAttempt, []string, error) {
	// One allowance for the whole operation (batch round 20, ledger-read-budget N1/N2).
	history := s.beginListing()
	activity := DelegationActivity{Root: history.root}
	// The markers are read before the runs: a run publishes its record before
	// it removes its marker, so a reader that finds no marker for an attempt
	// it saw running finds its record (spec
	// pose-delegated-review-completion-signal R5).
	active, activeLost, activeErr := history.listDelegationActive()
	runs, lost, err := history.readReviewRuns("")
	if err != nil {
		return nil, nil, err
	}
	// Task runs share the lifecycle, never the review history (spec
	// pose-delegation-task R7, R8).
	tasks, taskLost := (DelegationTasks{Root: history.root}).ReadDelegationTaskRuns()
	runs, lost = append(runs, tasks...), append(lost, taskLost...)
	attempts, lost := delegation.GroupAttempts(AttemptSources{
		Runs: runs, Lost: lost, Active: active, ActiveLost: activeLost, ActiveErr: activeErr,
		Session: func(digest string) (string, error) { return readReviewSession(history.root, digest) },
		Events:  activity.ReadDelegationEvents,
		HookFailure: func(runID string) string {
			if hook := activity.ReadDelegationHook(runID); hook != nil {
				return hook.Failure
			}
			return ""
		},
		Live: func(attempt string) ([]DelegationEvent, error) {
			live, _, err := activity.ReadDelegationLiveEvents(attempt, 0)
			return live, err
		},
		Orphans: func() ([]Orphan, []string, error) {
			reserved, lost, err := history.orphanReservations(engineEffects().Now())
			orphans := make([]Orphan, 0, len(reserved))
			for _, a := range reserved {
				orphans = append(orphans, Orphan{AttemptID: a.AttemptID, ReservedAt: a.ReservedAt, Adapter: a.Adapter, Scope: a.Scope, BundleID: a.BundleID})
			}
			return orphans, lost, err
		},
	})
	return attempts, lost, nil
}
