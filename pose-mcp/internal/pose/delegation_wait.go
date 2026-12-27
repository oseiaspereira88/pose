package pose

import "github.com/harne8/pose-mcp/internal/delegation"

type DelegationWaitResult = delegation.DelegationWaitResult

const DelegationWaitApproved = delegation.DelegationWaitApproved
const DelegationWaitChanges = delegation.DelegationWaitChanges
const DelegationWaitFailed = delegation.DelegationWaitFailed
const DelegationWaitInterrupted = delegation.DelegationWaitInterrupted
const DelegationWaitStalled = delegation.DelegationWaitStalled
const DelegationWaitTimeout = delegation.DelegationWaitTimeout

func DelegationWaitInput(a DelegationAttempt) delegation.Attempt {
	in := delegation.Attempt{AttemptID: a.AttemptID, LatestRun: a.LatestRun, State: a.State, Active: a.Active, Exhausted: a.exhausted}
	if r := a.Latest(); r != nil && !a.Active && a.State != DelegationStalled {
		in.Last = &delegation.Run{Status: r.Status, Purpose: r.Purpose, ExitCode: r.ExitCode, InvalidDraft: len(r.DraftProblems) > 0}
		if r.Status == ReviewRunCompleted && r.Purpose != DelegationPurposeTask {
			in.Last.Decision = draftReviewDecision(r.Output)
		}
		if i := r.Interruption; i != nil {
			in.Last.Interruption = &delegation.Interruption{Resumable: i.Resumable, ResetAt: i.ResetAt}
		}
	}
	return in
}
func DelegationWaitOutcome(a DelegationAttempt) (DelegationWaitResult, bool) {
	return delegation.DelegationWaitOutcome(DelegationWaitInput(a))
}
