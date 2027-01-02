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
	return delegation.WaitInput(a, draftReviewDecision)
}
func DelegationWaitOutcome(a DelegationAttempt) (DelegationWaitResult, bool) {
	return delegation.DelegationWaitOutcome(DelegationWaitInput(a))
}
