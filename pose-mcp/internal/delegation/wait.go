package delegation

// The outcome a waiter on a delegated run reads (spec
// pose-delegated-review-completion-signal R2, R5, R8). A run is terminal once
// its record is published and no process runs its attempt: the record is
// published before the marker is removed, so a reader that finds no marker
// finds the record. The exit codes are a public contract (D1).

// Exit codes of pose delegate wait.
const (
	DelegationWaitApproved    = 0
	DelegationWaitChanges     = 10
	DelegationWaitFailed      = 20
	DelegationWaitInterrupted = 30
	DelegationWaitStalled     = 40
	DelegationWaitTimeout     = 50
)

// DelegationWaitResult is the one line a waiter prints.
type DelegationWaitResult struct {
	Attempt   string `json:"attempt"`
	Run       string `json:"run,omitempty"`
	State     string `json:"state"`
	Decision  string `json:"decision,omitempty"`
	Resumable bool   `json:"resumable"`
	ResetAt   string `json:"reset_at,omitempty"`
	Code      int    `json:"exit_code"`
}

type Attempt struct {
	AttemptID, LatestRun, State string
	Active, Exhausted           bool
	Last                        *Run
}
type Run struct {
	Status, Purpose, Decision string
	ExitCode                  int
	InvalidDraft              bool
	Interruption              *Interruption
}
type Interruption struct {
	Resumable bool
	ResetAt   string
}

// DelegationWaitOutcome reads attempt a: terminal is false while a process
// still runs it.
func DelegationWaitOutcome(a Attempt) (DelegationWaitResult, bool) {
	result := DelegationWaitResult{Attempt: a.AttemptID, Run: a.LatestRun, State: a.State}
	switch {
	case a.Active:
		return result, false
	case a.State == "stalled":
		result.Code = DelegationWaitStalled
		return result, true
	}
	latest := a.Last
	if latest == nil {
		// Neither a process nor a record: the marker was removed without a
		// record, which only a lost host leaves behind.
		result.State, result.Code = "stalled", DelegationWaitStalled
		return result, true
	}
	switch latest.Status {
	case "completed":
		// A task concludes nothing (spec pose-delegation-task R7): it succeeded
		// when its agent did.
		if latest.Purpose == "task" {
			if latest.ExitCode != 0 {
				result.Code = DelegationWaitFailed
			}
			break
		}
		result.Decision = latest.Decision
		if latest.InvalidDraft {
			// A draft that does not account for its round decides nothing
			// (spec pose-delegated-review-round-protocol R4).
			result.Decision = "invalid"
		}
		switch result.Decision {
		case "approved":
			result.Code = DelegationWaitApproved
		case "changes-requested", "rejected":
			result.Code = DelegationWaitChanges
		default:
			// A completed run with no decision answers nothing a waiter can act
			// on as a review: it is counted with the failures.
			result.Code = DelegationWaitFailed
		}
	case "interrupted":
		result.Code = DelegationWaitInterrupted
		if i := latest.Interruption; i != nil {
			// A session the nudge did not engage is not resumed again, so
			// the waiter is not told it is (batch round 32, N94).
			result.Resumable, result.ResetAt = i.Resumable && !a.Exhausted, i.ResetAt
		}
	default:
		result.Code = DelegationWaitFailed
	}
	return result, true
}
